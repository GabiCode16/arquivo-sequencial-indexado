package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"asi/core"
	"asi/indices"
	"asi/integridade"
	"asi/internal/benchmark"
)

// Opções de navegação do menu e configurações de formatação do console.
const (
	optProd             = "1"
	optInsProd          = "2"
	optRemProd          = "3"
	optInsAcess         = "4"
	optRemAcess         = "5"
	optListProd         = "6"
	optListAcess        = "7"
	optAcess            = "8"
	optProdAcess        = "9"
	optBuscaDiretaProd  = "10"
	optBuscaDiretaAcess = "11"
	optEtapa1           = "1"
	optEtapa2           = "2"
	optExit             = "0"
	idBase              = 10
	idBits              = 64
	treeBuildIterations = 20
	floatBits           = 64
	textPad             = " \x00"
)

var arvoreBMaisProdutos *indices.BPTree
var hashAcessosUsuarios *indices.TabelaHash

func main() {
	var err error
	arvoreBMaisProdutos, err = core.CarregarArvoreBProdutos()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Não foi possível carregar o índice B+ de produtos: %v\n", err)
		return
	}
	hashAcessosUsuarios, err = core.CarregarHashAcessosUsuarios()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Não foi possível carregar o índice Hash de usuários: %v\n", err)
		return
	}

	entrada := bufio.NewScanner(os.Stdin)

	for {
		fmt.Println("\n=== Arquivo Sequencial-Indexado ===")
		fmt.Printf("%s - Etapa 1\n", optEtapa1)
		fmt.Printf("%s - Etapa 2: Comparar consultas dos índices\n", optEtapa2)
		fmt.Printf("%s - Sair\n", optExit)
		fmt.Print("Opção: ")

		if !entrada.Scan() {
			if err := entrada.Err(); err != nil {
				fmt.Fprintf(os.Stderr, "Erro ao ler opção: %v\n", err)
			}
			return
		}

		switch strings.TrimSpace(entrada.Text()) {
		case optEtapa1:
			executarEtapa1(entrada)
		case optEtapa2:
			executarEtapa2()
		case optExit:
			return
		default:
			fmt.Println("Opção inválida.")
		}
	}
}

func executarEtapa1(entrada *bufio.Scanner) {
	for {
		fmt.Println("\n=== Etapa 1 ===")
		fmt.Printf("%s - Consultar produto por ID\n", optProd)
		fmt.Printf("%s - Inserir produto\n", optInsProd)
		fmt.Printf("%s - Remover produto\n", optRemProd)
		fmt.Printf("%s - Inserir acesso\n", optInsAcess)
		fmt.Printf("%s - Remover acesso\n", optRemAcess)
		fmt.Printf("%s - Exibir produtos\n", optListProd)
		fmt.Printf("%s - Exibir acessos\n", optListAcess)
		fmt.Printf("%s - Consultar acesso por ID\n", optAcess)
		fmt.Printf("%s - Consultar produto associado a acesso\n", optProdAcess)
		fmt.Printf("%s - Pesquisa binária direta de produto\n", optBuscaDiretaProd)
		fmt.Printf("%s - Pesquisa binária direta de acesso\n", optBuscaDiretaAcess)
		fmt.Printf("%s - Voltar ao menu principal\n", optExit)
		fmt.Print("Opção: ")

		if !entrada.Scan() {
			if err := entrada.Err(); err != nil {
				fmt.Fprintf(os.Stderr, "Erro ao ler opção: %v\n", err)
			}
			return
		}

		switch strings.TrimSpace(entrada.Text()) {
		case optProd:
			consultarProduto(entrada)
		case optInsProd:
			inserir(entrada, true)
		case optRemProd:
			remover(entrada, true)
		case optInsAcess:
			inserir(entrada, false)
		case optRemAcess:
			remover(entrada, false)
		case optListProd:
			exibir(entrada, true)
		case optListAcess:
			exibir(entrada, false)
		case optAcess:
			consultarAcesso(entrada)
		case optProdAcess:
			consultarProdutoDoAcesso(entrada)
		case optBuscaDiretaProd:
			consultarProdutoDireto(entrada)
		case optBuscaDiretaAcess:
			consultarAcessoDireto(entrada)
		case optExit:
			return
		default:
			fmt.Println("Opção inválida.")
		}
	}
}

func executarEtapa2() {
	var err error
	inicio := time.Now()
	for i := 0; i < treeBuildIterations; i++ {
		arvoreBMaisProdutos, err = core.CarregarArvoreBProdutos()
		if err != nil {
			fmt.Printf("Não foi possível carregar a B+tree de produtos: %v\n", err)
			return
		}
	}
	tempoArvore := time.Since(inicio) / treeBuildIterations

	inicio = time.Now()
	hashAcessosUsuarios, err = core.CarregarHashAcessosUsuarios()
	tempoHash := time.Since(inicio)
	if err != nil {
		fmt.Printf("Não foi possível carregar a Hash de usuários: %v\n", err)
		return
	}

	fmt.Println("\n=== Etapa 2: criação e comparação dos índices ===")
	fmt.Println("### Criação dos índices em memória")
	fmt.Println("| Índice | Tempo de criação |")
	fmt.Printf("| B+tree esparsa de produtos | %s |\n", tempoArvore)
	fmt.Printf("| Hash de usuários dos acessos (%d chaves) | %s |\n", hashAcessosUsuarios.Tamanho(), tempoHash)

	fmt.Println("\n### Hash criptográfico SHA-256 dos arquivos")
	fmt.Println("| Arquivo | SHA-256 |")
	for _, caminho := range []string{core.ProdPath, core.AcessPath, core.ProdIdxPath, core.AcessIdxPath} {
		digest, err := integridade.SHA256Arquivo(caminho)
		if err != nil {
			fmt.Printf("Não foi possível calcular SHA-256 de %s: %v\n", caminho, err)
			return
		}
		fmt.Printf("| %s | %s |\n", caminho, digest)
	}

	if err := benchmark.CompareQueries(os.Stdout, arvoreBMaisProdutos, hashAcessosUsuarios); err != nil {
		fmt.Printf("Não foi possível comparar as consultas: %v\n", err)
	}
}

func exibir(entrada *bufio.Scanner, produto bool) {
	limite, err := lerLimite(entrada)
	if err != nil {
		fmt.Printf("Não foi possível exibir os registros: %v\n", err)
		return
	}

	var exibidos int64
	if produto {
		exibidos, err = core.ListarProdutos(os.Stdout, limite)
	} else {
		exibidos, err = core.ListarAcessos(os.Stdout, limite)
	}
	if err != nil {
		fmt.Printf("Não foi possível exibir os registros: %v\n", err)
		return
	}
	fmt.Printf("Total exibido: %d registro(s).\n", exibidos)
}

func lerLimite(entrada *bufio.Scanner) (int64, error) {
	fmt.Print("Quantidade de registros (0 para todos): ")
	if !entrada.Scan() {
		if err := entrada.Err(); err != nil {
			return 0, err
		}
		return 0, io.EOF
	}
	limite, err := strconv.ParseInt(strings.TrimSpace(entrada.Text()), idBase, idBits)
	if err != nil || limite < 0 {
		return 0, fmt.Errorf("informe uma quantidade inteira não negativa")
	}
	return limite, nil
}

func lerIDConsulta(entrada *bufio.Scanner, rotulo string) (int64, bool) {
	fmt.Print(rotulo)
	if !entrada.Scan() {
		if err := entrada.Err(); err != nil {
			fmt.Fprintf(os.Stderr, "Erro ao ler o ID: %v\n", err)
		}
		return 0, false
	}

	id, err := strconv.ParseInt(strings.TrimSpace(entrada.Text()), idBase, idBits)
	if err != nil {
		fmt.Printf("ID inválido. Informe um número inteiro de %d bits.\n", idBits)
		return 0, false
	}
	return id, true
}

func consultarAcesso(entrada *bufio.Scanner) {
	eventID, ok := lerIDConsulta(entrada, "ID do evento: ")
	if !ok {
		return
	}

	var acesso core.AcessoRecord
	inicio := time.Now()
	encontrado, mensagem := core.BuscarAcessoPorID(eventID, &acesso)
	duracao := time.Since(inicio)
	if !encontrado {
		fmt.Printf("Falha na consulta: %s\nTempo da pesquisa indexada: %s\n", mensagem, duracao)
		return
	}

	fmt.Printf(
		"\nAcesso encontrado\nEvento: %d\nUsuário: %d\nProduto: %d\nTipo: %s\nData/hora: %s\n",
		acesso.EventID,
		acesso.UserID,
		acesso.ProductID,
		strings.Trim(string(acesso.EventType[:]), textPad),
		strings.Trim(string(acesso.EventTime[:]), textPad),
	)
	fmt.Printf("Tempo da pesquisa indexada: %s\n", duracao)
}

func consultarProdutoDoAcesso(entrada *bufio.Scanner) {
	eventID, ok := lerIDConsulta(entrada, "ID do evento: ")
	if !ok {
		return
	}

	var acesso core.AcessoRecord
	var produto core.ProdutoRecord
	encontrado, mensagem := core.BuscarProdutoDoAcesso(eventID, &acesso, &produto)
	if !encontrado {
		fmt.Printf("Falha na consulta: %s\n", mensagem)
		return
	}

	fmt.Printf(
		"\nProduto associado ao acesso\nEvento: %d\nData/hora: %s\nProduto: %d\nMarca: %s\n",
		acesso.EventID,
		strings.Trim(string(acesso.EventTime[:]), textPad),
		produto.ProductID,
		strings.Trim(string(produto.Brand[:]), textPad),
	)
}

func consultarProduto(entrada *bufio.Scanner) {
	fmt.Print("ID do produto: ")
	if !entrada.Scan() {
		if err := entrada.Err(); err != nil {
			fmt.Fprintf(os.Stderr, "Erro ao ler o ID: %v\n", err)
		}
		return
	}

	productID, err := strconv.ParseInt(strings.TrimSpace(entrada.Text()), idBase, idBits)
	if err != nil {
		fmt.Printf("ID inválido. Informe um número inteiro de %d bits.\n", idBits)
		return
	}

	produto, encontrado, err, duracao := buscarProduto(productID)
	if err != nil {
		fmt.Printf("Falha na consulta: %v\nTempo da pesquisa indexada: %s\n", err, duracao)
		if errors.Is(err, os.ErrNotExist) {
			fmt.Println("Confira se os arquivos .dat existem e gere os índices com: go run ./cmd/indices")
		}
		return
	}
	if !encontrado {
		fmt.Printf("Produto com ID %d não encontrado.\nTempo da pesquisa indexada: %s\n", productID, duracao)
		return
	}

	fmt.Printf("\nProduto encontrado\nID: %d\nMarca: %s\nCategoria: %s\nPreço: %.2f\nTempo da pesquisa indexada: %s\n",
		produto.ProductID,
		strings.Trim(string(produto.Brand[:]), textPad),
		strings.Trim(string(produto.CategoryCode[:]), textPad),
		produto.Price,
		duracao,
	)
}

func buscarProduto(productID int64) (core.ProdutoRecord, bool, error, time.Duration) {
	var produto core.ProdutoRecord
	inicio := time.Now()
	encontrado, mensagem := core.BuscarProdutoPorID(productID, &produto)
	duracao := time.Since(inicio)
	if encontrado {
		return produto, true, nil, duracao
	}
	if strings.HasPrefix(mensagem, "[Erro]") {
		return core.ProdutoRecord{}, false, errors.New(mensagem), duracao
	}
	return produto, false, nil, duracao
}

func consultarProdutoDireto(entrada *bufio.Scanner) {
	id, ok := lerIDConsulta(entrada, "ID do produto: ")
	if !ok {
		return
	}

	var produto core.ProdutoRecord
	inicio := time.Now()
	encontrado, err := core.BuscarProdutoBinario(id, &produto)
	duracao := time.Since(inicio)
	if err != nil {
		fmt.Printf("Falha na pesquisa direta: %v\nTempo da pesquisa direta: %s\n", err, duracao)
		return
	}
	if !encontrado {
		fmt.Printf("Produto com ID %d não encontrado.\nTempo da pesquisa direta: %s\n", id, duracao)
		return
	}
	if produto.Excluido {
		fmt.Printf("Produto com ID %d está excluído logicamente.\nTempo da pesquisa direta: %s\n", id, duracao)
		return
	}
	fmt.Printf(
		"\nProduto encontrado\nID: %d\nMarca: %s\nCategoria: %s\nPreço: %.2f\nTempo da pesquisa direta: %s\n",
		produto.ProductID,
		strings.Trim(string(produto.Brand[:]), textPad),
		strings.Trim(string(produto.CategoryCode[:]), textPad),
		produto.Price,
		duracao,
	)
}

func consultarAcessoDireto(entrada *bufio.Scanner) {
	id, ok := lerIDConsulta(entrada, "ID do evento: ")
	if !ok {
		return
	}

	var acesso core.AcessoRecord
	inicio := time.Now()
	encontrado, err := core.BuscarAcessoBinario(id, &acesso)
	duracao := time.Since(inicio)
	if err != nil {
		fmt.Printf("Falha na pesquisa direta: %v\nTempo da pesquisa direta: %s\n", err, duracao)
		return
	}
	if !encontrado {
		fmt.Printf("Acesso com ID %d não encontrado.\nTempo da pesquisa direta: %s\n", id, duracao)
		return
	}
	if acesso.Excluido {
		fmt.Printf("Acesso com ID %d está excluído logicamente.\nTempo da pesquisa direta: %s\n", id, duracao)
		return
	}
	fmt.Printf(
		"\nAcesso encontrado\nEvento: %d\nUsuário: %d\nProduto: %d\nTipo: %s\nData/hora: %s\nTempo da pesquisa direta: %s\n",
		acesso.EventID,
		acesso.UserID,
		acesso.ProductID,
		strings.Trim(string(acesso.EventType[:]), textPad),
		strings.Trim(string(acesso.EventTime[:]), textPad),
		duracao,
	)
}

func abrirArquivos(produto, escrita bool) (*core.File, *core.File, error) {
	path, idx := core.ProdPath, core.ProdIdxPath
	if !produto {
		path, idx = core.AcessPath, core.AcessIdxPath
	}
	modo := core.ModR
	if escrita {
		modo = core.ModRW
	}
	dados, err := core.AbrirArquivo(path, modo, false)
	if err != nil {
		return nil, nil, fmt.Errorf("abrir %s: %w", path, err)
	}
	indice, err := core.AbrirArquivo(idx, modo, false)
	if err != nil {
		dados.Close()
		return nil, nil, fmt.Errorf("abrir %s: %w", idx, err)
	}
	return dados, indice, nil
}

func inserir(entrada *bufio.Scanner, produto bool) {
	var p core.ProdutoRecord
	var a core.AcessoRecord
	var err error
	if produto {
		p, err = lerProduto(entrada)
	} else {
		a, err = lerAcesso(entrada)
	}
	if err != nil {
		fmt.Printf("Não foi possível inserir: %v\n", err)
		return
	}
	dados, indice, err := abrirArquivos(produto, true)
	if err != nil {
		fmt.Printf("Não foi possível inserir: %v\n", err)
		return
	}
	defer dados.Close()
	defer indice.Close()
	if produto {
		mensagem := core.InserirProduto(dados, indice, p)
		if strings.HasPrefix(mensagem, "[Erro]") {
			fmt.Printf("Não foi possível inserir: %s\n", mensagem)
			return
		}
	} else {
		mensagem := core.InserirAcesso(dados, indice, a)
		if strings.HasPrefix(mensagem, "[Erro]") {
			fmt.Printf("Não foi possível inserir: %s\n", mensagem)
			return
		}
	}
	fmt.Println("Registro inserido.")
}

func remover(entrada *bufio.Scanner, produto bool) {
	rotulo := "ID do produto: "
	if !produto {
		rotulo = "ID do evento: "
	}
	id, err := lerID(entrada, rotulo)
	if err != nil {
		fmt.Printf("Não foi possível remover: %v\n", err)
		return
	}
	dados, indice, err := abrirArquivos(produto, true)
	if err != nil {
		fmt.Printf("Não foi possível remover: %v\n", err)
		return
	}
	defer dados.Close()
	defer indice.Close()
	var removido bool
	var mensagem string
	if produto {
		removido, mensagem = core.RemoverProduto(dados, id)
	} else {
		removido, mensagem = core.RemoverAcesso(dados, id)
	}
	if !removido {
		fmt.Printf("Não foi possível remover: %s\n", mensagem)
	} else {
		fmt.Println("Registro excluído logicamente.")
	}
}

func lerCampo(entrada *bufio.Scanner, rotulo string) (string, error) {
	fmt.Print(rotulo)
	if !entrada.Scan() {
		if err := entrada.Err(); err != nil {
			return "", err
		}
		return "", io.EOF
	}
	return strings.TrimSpace(entrada.Text()), nil
}

func lerID(entrada *bufio.Scanner, rotulo string) (int64, error) {
	texto, err := lerCampo(entrada, rotulo)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(texto, idBase, idBits)
}

func lerTexto(entrada *bufio.Scanner, rotulo string, destino []byte) error {
	texto, err := lerCampo(entrada, rotulo)
	if err != nil {
		return err
	}
	if len(texto) > len(destino) {
		return fmt.Errorf("%s máximo de %d bytes", rotulo, len(destino))
	}
	for i := range destino {
		destino[i] = ' '
	}
	copy(destino, texto)
	return nil
}

func lerProduto(entrada *bufio.Scanner) (core.ProdutoRecord, error) {
	var p core.ProdutoRecord
	var err error
	if p.ProductID, err = lerID(entrada, "ID do produto: "); err != nil {
		return p, err
	}
	if err = lerTexto(entrada, "Marca: ", p.Brand[:]); err != nil {
		return p, err
	}
	if err = lerTexto(entrada, "Categoria: ", p.CategoryCode[:]); err != nil {
		return p, err
	}
	preco, err := lerCampo(entrada, "Preço (use ponto decimal): ")
	if err != nil {
		return p, err
	}
	p.Price, err = strconv.ParseFloat(preco, floatBits)
	return p, err
}

func lerAcesso(entrada *bufio.Scanner) (core.AcessoRecord, error) {
	var a core.AcessoRecord
	var err error
	if a.EventID, err = lerID(entrada, "ID do evento: "); err != nil {
		return a, err
	}
	if a.UserID, err = lerID(entrada, "ID do usuário: "); err != nil {
		return a, err
	}
	if a.ProductID, err = lerID(entrada, "ID do produto: "); err != nil {
		return a, err
	}
	if err = lerTexto(entrada, "Tipo de evento: ", a.EventType[:]); err != nil {
		return a, err
	}
	err = lerTexto(entrada, "Data/hora (AAAA-MM-DD HH:MM:SS): ", a.EventTime[:])
	return a, err
}
