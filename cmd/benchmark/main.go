package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"asi/core"
	"asi/indices"
	"asi/internal/benchmark"
)

const (
	treeBuildIterations   = 20
	treeRebuildIterations = 20
	hashRebuildIterations = 5
	recordMutationCount   = 10
)

type acessoIndex struct {
	hash      *indices.TabelaHash
	activeIDs []int64
	maxUserID int64
	duration  time.Duration
}

func buildProductBPlusTree() (*indices.BPTree, time.Duration, error) {
	start := time.Now()
	var tree *indices.BPTree
	for i := 0; i < treeBuildIterations; i++ {
		var err error
		tree, err = core.CarregarArvoreBProdutos()
		if err != nil {
			return nil, 0, fmt.Errorf("criar B+tree de produtos: %w", err)
		}
	}
	return tree, time.Since(start) / treeBuildIterations, nil
}

func buildAccessHash() (acessoIndex, error) {
	start := time.Now()
	hash, err := core.CarregarHashAcessosUsuarios()
	if err != nil {
		return acessoIndex{}, fmt.Errorf("criar hash de usuários: %w", err)
	}
	result := acessoIndex{hash: hash, duration: time.Since(start)}
	result.activeIDs, err = benchmark.ActiveUserIDs()
	if err != nil {
		return acessoIndex{}, fmt.Errorf("selecionar usuários para consulta: %w", err)
	}
	for _, userID := range result.activeIDs {
		if userID > result.maxUserID {
			result.maxUserID = userID
		}
	}
	return result, nil
}

func readProductMetadata() (int64, int64, int64, error) {
	dados, err := core.AbrirArquivo(core.ProdPath, core.ModR, false)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("abrir produtos para os testes de alteração: %w", err)
	}
	defer dados.Close()

	tamanho := core.ObterTamanhoArquivo(dados)
	if tamanho <= 0 || tamanho%core.ProdSize != 0 {
		return 0, 0, 0, fmt.Errorf("tamanho do arquivo de produtos inválido")
	}
	if _, err := core.SeekStart(dados, tamanho-core.ProdSize); err != nil {
		return 0, 0, 0, fmt.Errorf("posicionar último produto: %w", err)
	}
	ultimo, err := core.LerLinhaProduto(dados.Reader())
	if err != nil {
		return 0, 0, 0, fmt.Errorf("ler último produto: %w", err)
	}
	if _, err := core.SeekStart(dados, 0); err != nil {
		return 0, 0, 0, fmt.Errorf("posicionar primeiro produto: %w", err)
	}
	primeiro, err := core.LerLinhaProduto(dados.Reader())
	if err != nil {
		return 0, 0, 0, fmt.Errorf("ler primeiro produto: %w", err)
	}
	maxProductID := ultimo.ProductID
	extensoes, err := filepath.Glob(core.ProdPath + "_*.ext")
	if err != nil {
		return 0, 0, 0, fmt.Errorf("localizar extensões de produtos: %w", err)
	}
	for _, caminho := range extensoes {
		extensao, err := core.AbrirArquivo(caminho, core.ModR, false)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("abrir extensão de produtos %s: %w", caminho, err)
		}
		for {
			produto, err := core.LerLinhaProduto(extensao.Reader())
			if err == core.EOF {
				break
			}
			if err != nil {
				extensao.Close()
				return 0, 0, 0, fmt.Errorf("ler extensão de produtos %s: %w", caminho, err)
			}
			if produto.ProductID > maxProductID {
				maxProductID = produto.ProductID
			}
		}
		if err := extensao.Close(); err != nil {
			return 0, 0, 0, fmt.Errorf("fechar extensão de produtos %s: %w", caminho, err)
		}
	}
	return maxProductID, tamanho, primeiro.ProductID, nil
}

func readMaxAccessEventID() (int64, error) {
	paths, err := filepath.Glob(core.AcessPath + "_*.ext")
	if err != nil {
		return 0, fmt.Errorf("localizar extensões de acessos: %w", err)
	}
	paths = append([]string{core.AcessPath}, paths...)
	var maximum int64
	for _, path := range paths {
		file, err := core.AbrirArquivo(path, core.ModR, false)
		if err != nil {
			return 0, fmt.Errorf("abrir arquivo de acessos %s: %w", path, err)
		}
		for {
			access, err := core.LerLinhaAcesso(file.Reader())
			if err == core.EOF {
				break
			}
			if err != nil {
				file.Close()
				return 0, fmt.Errorf("ler arquivo de acessos %s: %w", path, err)
			}
			if access.EventID > maximum {
				maximum = access.EventID
			}
		}
		if err := file.Close(); err != nil {
			return 0, fmt.Errorf("fechar arquivo de acessos %s: %w", path, err)
		}
	}
	return maximum, nil
}

func appendProductRecord(product core.ProdutoRecord) (int64, error) {
	data, err := core.AbrirArquivo(core.ProdPath, core.ModRW, false)
	if err != nil {
		return 0, fmt.Errorf("abrir produtos para inclusão: %w", err)
	}
	offset := core.ObterTamanhoArquivo(data)
	if offset < 0 || offset%core.ProdSize != 0 {
		data.Close()
		return 0, fmt.Errorf("tamanho inválido do arquivo de produtos")
	}
	if _, err := core.SeekStart(data, offset); err != nil {
		data.Close()
		return 0, err
	}
	product.Excluido = false
	product.Elo = -1
	product.Delimiter = '\n'
	if err := core.GravarProduto(data, product); err != nil {
		data.Close()
		return 0, err
	}
	if err := data.Close(); err != nil {
		return 0, err
	}
	if offset/core.ProdSize%core.BlockSize == 0 {
		index, err := core.AbrirArquivo(core.ProdIdxPath, core.ModRW, false)
		if err != nil {
			return 0, fmt.Errorf("abrir índice de produtos para inclusão: %w", err)
		}
		indexOffset := core.ObterTamanhoArquivo(index)
		if _, err := core.SeekStart(index, indexOffset); err != nil {
			index.Close()
			return 0, err
		}
		if err := core.GravarProdutoIdx(index, core.ProdutoIdx{ProductID: product.ProductID, Offset: offset}); err != nil {
			index.Close()
			return 0, err
		}
		if err := index.Close(); err != nil {
			return 0, err
		}
	}
	return offset, nil
}

func appendAccessRecord(access core.AcessoRecord) (int64, error) {
	data, err := core.AbrirArquivo(core.AcessPath, core.ModRW, false)
	if err != nil {
		return 0, fmt.Errorf("abrir acessos para inclusão: %w", err)
	}
	offset := core.ObterTamanhoArquivo(data)
	if offset < 0 || offset%core.AcessSize != 0 {
		data.Close()
		return 0, fmt.Errorf("tamanho inválido do arquivo de acessos")
	}
	if _, err := core.SeekStart(data, offset); err != nil {
		data.Close()
		return 0, err
	}
	access.Excluido = false
	access.Elo = -1
	access.Delimiter = '\n'
	if err := core.GravarAcesso(data, access); err != nil {
		data.Close()
		return 0, err
	}
	if err := data.Close(); err != nil {
		return 0, err
	}
	if offset/core.AcessSize%core.BlockSize == 0 {
		index, err := core.AbrirArquivo(core.AcessIdxPath, core.ModRW, false)
		if err != nil {
			return 0, fmt.Errorf("abrir índice de acessos para inclusão: %w", err)
		}
		indexOffset := core.ObterTamanhoArquivo(index)
		if _, err := core.SeekStart(index, indexOffset); err != nil {
			index.Close()
			return 0, err
		}
		if err := core.GravarAcessoIdx(index, core.AcessoIdx{EventID: access.EventID, Offset: offset}); err != nil {
			index.Close()
			return 0, err
		}
		if err := index.Close(); err != nil {
			return 0, err
		}
	}
	return offset, nil
}

func validateProductPartialIndex() error {
	data, err := core.AbrirArquivo(core.ProdPath, core.ModR, false)
	if err != nil {
		return fmt.Errorf("abrir produtos para validar índice parcial: %w", err)
	}
	defer data.Close()
	dataSize := core.ObterTamanhoArquivo(data)
	index, err := core.AbrirArquivo(core.ProdIdxPath, core.ModR, false)
	if err != nil {
		return fmt.Errorf("abrir índice parcial de produtos: %w", err)
	}
	defer index.Close()
	indexSize := core.ObterTamanhoArquivo(index)
	expectedEntries := (dataSize/core.ProdSize + core.BlockSize - 1) / core.BlockSize
	if dataSize < 0 || dataSize%core.ProdSize != 0 || indexSize != expectedEntries*core.IdxSize {
		return fmt.Errorf("índice parcial de produtos não foi atualizado após inclusão")
	}
	if _, err := core.SeekStart(index, indexSize-core.IdxSize); err != nil {
		return err
	}
	entry, err := core.LerLinhaProdutoIdx(index.Reader())
	if err != nil {
		return err
	}
	if entry.Offset != (expectedEntries-1)*core.BlockSize*core.ProdSize {
		return fmt.Errorf("offset da última entrada parcial de produtos é %d", entry.Offset)
	}
	if _, err := core.SeekStart(data, entry.Offset); err != nil {
		return err
	}
	product, err := core.LerLinhaProduto(data.Reader())
	if err != nil {
		return err
	}
	if product.ProductID != entry.ProductID {
		return fmt.Errorf("chave do índice parcial de produtos não corresponde ao registro")
	}
	return nil
}

func validateAccessPartialIndex() error {
	data, err := core.AbrirArquivo(core.AcessPath, core.ModR, false)
	if err != nil {
		return fmt.Errorf("abrir acessos para validar índice parcial: %w", err)
	}
	defer data.Close()
	dataSize := core.ObterTamanhoArquivo(data)
	index, err := core.AbrirArquivo(core.AcessIdxPath, core.ModR, false)
	if err != nil {
		return fmt.Errorf("abrir índice parcial de acessos: %w", err)
	}
	defer index.Close()
	indexSize := core.ObterTamanhoArquivo(index)
	expectedEntries := (dataSize/core.AcessSize + core.BlockSize - 1) / core.BlockSize
	if dataSize < 0 || dataSize%core.AcessSize != 0 || indexSize != expectedEntries*core.IdxSize {
		return fmt.Errorf("índice parcial de acessos não foi atualizado após inclusão")
	}
	if _, err := core.SeekStart(index, indexSize-core.IdxSize); err != nil {
		return err
	}
	entry, err := core.LerLinhaAcessoIdx(index.Reader())
	if err != nil {
		return err
	}
	if entry.Offset != (expectedEntries-1)*core.BlockSize*core.AcessSize {
		return fmt.Errorf("offset da última entrada parcial de acessos é %d", entry.Offset)
	}
	if _, err := core.SeekStart(data, entry.Offset); err != nil {
		return err
	}
	access, err := core.LerLinhaAcesso(data.Reader())
	if err != nil {
		return err
	}
	if access.EventID != entry.EventID {
		return fmt.Errorf("chave do índice parcial de acessos não corresponde ao registro")
	}
	return nil
}

func measureMutations(
	saida io.Writer,
	csvSaida *csv.Writer,
	tree *indices.BPTree,
	hash *indices.TabelaHash,
	maxProductID, maxUserID int64,
	productProbeID int64,
	productProbeOffset int64,
	userProbe int64,
) (resultErr error) {
	if maxProductID > math.MaxInt64-recordMutationCount || maxUserID > math.MaxInt64-recordMutationCount {
		return fmt.Errorf("não há espaço para gerar chaves de teste abaixo de MaxInt64")
	}
	backup, err := backupDataFiles()
	if err != nil {
		return err
	}
	defer func() {
		if err := backup.restore(); err != nil {
			message := fmt.Sprintf("falha ao restaurar arquivos originais; cópia de segurança preservada em %s: %v", backup.directory, err)
			if resultErr != nil {
				resultErr = fmt.Errorf("%v; %s", resultErr, message)
			} else {
				resultErr = fmt.Errorf("%s", message)
			}
			return
		}
		if err := backup.discard(); err != nil && resultErr == nil {
			resultErr = fmt.Errorf("remover cópia de segurança: %w", err)
		}
	}()

	type productMutation struct {
		id int64
	}
	products := make([]productMutation, 0, recordMutationCount)
	start := time.Now()
	for i := int64(1); i <= recordMutationCount; i++ {
		productID := maxProductID + i
		product := core.ProdutoRecord{ProductID: productID, Elo: -1, Delimiter: '\n'}
		offset, err := appendProductRecord(product)
		if err != nil {
			return err
		}
		if !tree.Inserir(productID, offset) {
			return fmt.Errorf("B+tree rejeitou produto gravado %d", productID)
		}
		products = append(products, productMutation{id: productID})
	}
	treeInsertDuration := time.Since(start)
	if err := validateProductPartialIndex(); err != nil {
		return err
	}

	maxEventID, err := readMaxAccessEventID()
	if err != nil {
		return err
	}
	if maxEventID > math.MaxInt64-recordMutationCount {
		return fmt.Errorf("não há espaço para gerar IDs de eventos abaixo de MaxInt64")
	}
	type accessMutation struct {
		eventID int64
		userID  int64
	}
	accesses := make([]accessMutation, 0, recordMutationCount)
	start = time.Now()
	for i := int64(1); i <= recordMutationCount; i++ {
		userID := maxUserID + i
		access := core.AcessoRecord{EventID: maxEventID + i, UserID: userID, Elo: -1, Delimiter: '\n'}
		offset, err := appendAccessRecord(access)
		if err != nil {
			return err
		}
		blockOffset := offset / (core.BlockSize * core.AcessSize) * (core.BlockSize * core.AcessSize)
		if !hash.Inserir(userID, indices.LocalizacaoHash{Offset: offset, Bloco: blockOffset}) {
			return fmt.Errorf("Hash rejeitou acesso gravado para usuário %d", userID)
		}
		accesses = append(accesses, accessMutation{eventID: access.EventID, userID: userID})
	}
	hashInsertDuration := time.Since(start)
	if err := validateAccessPartialIndex(); err != nil {
		return err
	}

	productData, err := core.AbrirArquivo(core.ProdPath, core.ModRW, false)
	if err != nil {
		return fmt.Errorf("abrir produtos para remoção: %w", err)
	}
	start = time.Now()
	for _, mutation := range products {
		removed, message := core.RemoverProduto(productData, mutation.id)
		if !removed || !strings.HasPrefix(message, "[Sucesso]") {
			productData.Close()
			return fmt.Errorf("remover produto gravado %d: %s", mutation.id, message)
		}
		if !tree.Remover(mutation.id) {
			productData.Close()
			return fmt.Errorf("remover produto %d da B+tree", mutation.id)
		}
	}
	treeDeleteDuration := time.Since(start)
	if err := productData.Close(); err != nil {
		return fmt.Errorf("fechar produtos após remoção: %w", err)
	}
	if offset, found := tree.Buscar(productProbeID); !found || offset != productProbeOffset {
		return fmt.Errorf("B+tree perdeu a chave original %d após as alterações", productProbeID)
	}
	for _, mutation := range products {
		var product core.ProdutoRecord
		found, _, _ := core.LocalizarProduto(mutation.id, &product)
		if !found || !product.Excluido {
			return fmt.Errorf("produto %d não foi gravado como removido", mutation.id)
		}
		if _, found := tree.Buscar(mutation.id); found {
			return fmt.Errorf("B+tree manteve produto removido %d", mutation.id)
		}
	}

	accessData, err := core.AbrirArquivo(core.AcessPath, core.ModRW, false)
	if err != nil {
		return fmt.Errorf("abrir acessos para remoção: %w", err)
	}
	start = time.Now()
	for _, mutation := range accesses {
		removed, message := core.RemoverAcesso(accessData, mutation.eventID)
		if !removed || !strings.HasPrefix(message, "[Sucesso]") {
			accessData.Close()
			return fmt.Errorf("remover acesso gravado %d: %s", mutation.eventID, message)
		}
		if !hash.Remover(mutation.userID) {
			accessData.Close()
			return fmt.Errorf("remover usuário %d da Hash", mutation.userID)
		}
	}
	hashDeleteDuration := time.Since(start)
	if err := accessData.Close(); err != nil {
		return fmt.Errorf("fechar acessos após remoção: %w", err)
	}
	if _, found := hash.Buscar(userProbe); !found {
		return fmt.Errorf("Hash perdeu o usuário original %d após as alterações", userProbe)
	}
	for _, mutation := range accesses {
		var access core.AcessoRecord
		found, _, _ := core.LocalizarAcesso(mutation.eventID, &access)
		if !found || !access.Excluido {
			return fmt.Errorf("acesso %d não foi gravado como removido", mutation.eventID)
		}
		if _, found := hash.Buscar(mutation.userID); found {
			return fmt.Errorf("Hash manteve usuário removido %d", mutation.userID)
		}
	}

	start = time.Now()
	var rebuiltTree *indices.BPTree
	for i := 0; i < treeRebuildIterations; i++ {
		rebuiltTree, err = core.CarregarArvoreBProdutos()
		if err != nil {
			return fmt.Errorf("recriar B+tree de produtos após alterações: %w", err)
		}
	}
	treeRebuildDuration := time.Since(start) / treeRebuildIterations
	if offset, found := rebuiltTree.Buscar(productProbeID); !found || offset != productProbeOffset {
		return fmt.Errorf("B+tree recriada perdeu a chave original %d", productProbeID)
	}

	start = time.Now()
	var rebuiltHash *indices.TabelaHash
	for i := 0; i < hashRebuildIterations; i++ {
		rebuiltHash, err = core.CarregarHashAcessosUsuarios()
		if err != nil {
			return fmt.Errorf("recriar Hash de usuários após alterações: %w", err)
		}
	}
	hashRebuildDuration := time.Since(start) / hashRebuildIterations
	if _, found := rebuiltHash.Buscar(userProbe); !found {
		return fmt.Errorf("Hash recriada perdeu o usuário original %d", userProbe)
	}

	fmt.Fprintln(saida, "\n### Inclusão, remoção lógica e recriação dos índices")
	fmt.Fprintln(saida, "| Índice | Inclusão de registros | Remoção lógica de registros | Reconstrução completa |")
	fmt.Fprintf(saida, "| B+tree de produtos (%d registros) | %s | %s | %s |\n", recordMutationCount, treeInsertDuration, treeDeleteDuration, treeRebuildDuration)
	fmt.Fprintf(saida, "| Hash de acessos (%d registros) | %s | %s | %s |\n", recordMutationCount, hashInsertDuration, hashDeleteDuration, hashRebuildDuration)
	fmt.Fprintln(saida, "\nOs registros de teste foram gravados nos arquivos reais, removidos logicamente e os índices em memória foram atualizados. Os arquivos originais são restaurados ao fim do benchmark.")
	if csvSaida != nil {
		for _, linha := range [][]string{
			{"inclusao_registros", "B+tree", fmt.Sprintf("%d", recordMutationCount), "inclusao", fmt.Sprintf("%d", treeInsertDuration.Nanoseconds()), treeInsertDuration.String()},
			{"remocao_registros", "B+tree", fmt.Sprintf("%d", recordMutationCount), "remocao_logica", fmt.Sprintf("%d", treeDeleteDuration.Nanoseconds()), treeDeleteDuration.String()},
			{"recriacao_B+tree", "B+tree", "", "reconstrucao_completa", fmt.Sprintf("%d", treeRebuildDuration.Nanoseconds()), treeRebuildDuration.String()},
			{"inclusao_registros", "Hash", fmt.Sprintf("%d", recordMutationCount), "inclusao", fmt.Sprintf("%d", hashInsertDuration.Nanoseconds()), hashInsertDuration.String()},
			{"remocao_registros", "Hash", fmt.Sprintf("%d", recordMutationCount), "remocao_logica", fmt.Sprintf("%d", hashDeleteDuration.Nanoseconds()), hashDeleteDuration.String()},
			{"recriacao_hash", "Hash", "", "reconstrucao_completa", fmt.Sprintf("%d", hashRebuildDuration.Nanoseconds()), hashRebuildDuration.String()},
		} {
			if err := csvSaida.Write(linha); err != nil {
				return err
			}
		}
	}
	return nil
}

func run() error {
	if err := os.MkdirAll("resultados", 0755); err != nil {
		return fmt.Errorf("criar diretório de resultados: %w", err)
	}
	arquivo, err := os.Create("resultados/benchmark.md")
	if err != nil {
		return fmt.Errorf("criar arquivo de resultados: %w", err)
	}
	defer arquivo.Close()

	arquivoCSV, err := os.Create("resultados/benchmark.csv")
	if err != nil {
		return fmt.Errorf("criar arquivo CSV de resultados: %w", err)
	}
	defer arquivoCSV.Close()
	csvSaida := csv.NewWriter(arquivoCSV)
	defer csvSaida.Flush()
	if err := writeCSVHeader(csvSaida); err != nil {
		return err
	}

	saida := io.MultiWriter(os.Stdout, arquivo)
	fmt.Fprintln(saida, "# Resultados do benchmark dos índices")

	tree, treeDuration, err := buildProductBPlusTree()
	if err != nil {
		return err
	}
	accesses, err := buildAccessHash()
	if err != nil {
		return err
	}
	if len(accesses.activeIDs) == 0 {
		return fmt.Errorf("o arquivo não contém acessos ativos para indexar")
	}

	fmt.Fprintln(saida, "## Criação dos índices em memória")
	fmt.Fprintln(saida, "| Índice | Tempo de criação |")
	fmt.Fprintf(saida, "| B+tree esparsa de produtos | %s |\n", treeDuration)
	fmt.Fprintf(saida, "| Hash de usuários dos acessos (%d chaves) | %s |\n", accesses.hash.Tamanho(), accesses.duration)
	if err := csvSaida.Write([]string{"criacao", "B+tree", "", "construcao", fmt.Sprintf("%d", treeDuration.Nanoseconds()), treeDuration.String()}); err != nil {
		return err
	}
	if err := csvSaida.Write([]string{"criacao", "Hash", fmt.Sprintf("%d", accesses.hash.Tamanho()), "construcao", fmt.Sprintf("%d", accesses.duration.Nanoseconds()), accesses.duration.String()}); err != nil {
		return err
	}

	if err := benchmark.CompareQueriesCSV(saida, csvSaida, tree, accesses.hash); err != nil {
		return err
	}

	maxProductID, _, productProbeID, err := readProductMetadata()
	if err != nil {
		return err
	}
	return measureMutations(
		saida,
		csvSaida,
		tree,
		accesses.hash,
		maxProductID,
		accesses.maxUserID,
		productProbeID,
		0,
		accesses.activeIDs[0],
	)
}

func writeCSVHeader(csvSaida *csv.Writer) error {
	return csvSaida.Write([]string{"categoria", "indice", "chave", "operacao", "tempo_ns", "tempo_legivel"})
}

func writeCSVRow(csvSaida *csv.Writer, row []string) error {
	return csvSaida.Write(row)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "Falha na avaliação dos índices: %v\n", err)
		os.Exit(1)
	}
}
