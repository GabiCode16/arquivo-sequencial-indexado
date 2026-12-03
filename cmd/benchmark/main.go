package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"time"

	"asi/core"
	"asi/indices"
	"asi/internal/benchmark"
)

const (
	treeBuildIterations   = 20
	treeRebuildIterations = 20
	hashRebuildIterations = 5
	treeMutationCount     = 100000
	hashMutationCount     = 1000000
)

var benchmarkSink uint64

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
	return ultimo.ProductID, tamanho, primeiro.ProductID, nil
}

func measureMutations(
	saida io.Writer,
	csvSaida *csv.Writer,
	tree *indices.BPTree,
	hash *indices.TabelaHash,
	maxProductID, productFileSize, maxUserID int64,
	productProbeID int64,
	productProbeOffset int64,
	userProbe int64,
) error {
	if maxProductID > math.MaxInt64-treeMutationCount || maxUserID > math.MaxInt64-hashMutationCount {
		return fmt.Errorf("não há espaço para gerar chaves de teste abaixo de MaxInt64")
	}
	initialHashSize := hash.Tamanho()

	start := time.Now()
	for i := int64(1); i <= treeMutationCount; i++ {
		key := maxProductID + i
		offset := productFileSize + (i-1)*core.ProdSize
		if !tree.Inserir(key, offset) {
			return fmt.Errorf("B+tree rejeitou a inclusão de produto sintético %d", key)
		}
	}
	treeInsertDuration := time.Since(start)

	start = time.Now()
	for i := int64(1); i <= treeMutationCount; i++ {
		if !tree.Remover(maxProductID + i) {
			return fmt.Errorf("B+tree não removeu produto sintético %d", maxProductID+i)
		}
	}
	treeDeleteDuration := time.Since(start)
	if offset, found := tree.Buscar(productProbeID); !found || offset != productProbeOffset {
		return fmt.Errorf("B+tree perdeu a chave original %d após as alterações", productProbeID)
	}
	if _, found := tree.Buscar(maxProductID + 1); found {
		return fmt.Errorf("B+tree manteve uma chave sintética após a remoção")
	}

	start = time.Now()
	for i := int64(1); i <= hashMutationCount; i++ {
		key := maxUserID + i
		if !hash.Inserir(key, indices.LocalizacaoHash{Offset: i}) {
			return fmt.Errorf("hash rejeitou a inclusão de usuário sintético %d", key)
		}
		benchmarkSink += uint64(key)
	}
	hashInsertDuration := time.Since(start)
	if hash.Tamanho() != initialHashSize+hashMutationCount {
		return fmt.Errorf("tamanho do hash incoerente após inclusões de teste")
	}

	start = time.Now()
	for i := int64(1); i <= hashMutationCount; i++ {
		key := maxUserID + i
		if !hash.Remover(key) {
			return fmt.Errorf("hash não removeu usuário sintético %d", key)
		}
		benchmarkSink += uint64(key)
	}
	hashDeleteDuration := time.Since(start)
	if hash.Tamanho() != initialHashSize {
		return fmt.Errorf("tamanho do hash incoerente após remoções de teste")
	}
	if _, found := hash.Buscar(userProbe); !found {
		return fmt.Errorf("hash perdeu o usuário original %d após as alterações", userProbe)
	}
	if _, found := hash.Buscar(maxUserID + 1); found {
		return fmt.Errorf("hash manteve uma chave sintética após a remoção")
	}

	start = time.Now()
	var err error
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
			return fmt.Errorf("recriar hash de usuários após alterações: %w", err)
		}
	}
	hashRebuildDuration := time.Since(start) / hashRebuildIterations
	if _, found := rebuiltHash.Buscar(userProbe); !found {
		return fmt.Errorf("hash recriado perdeu o usuário original %d", userProbe)
	}

	fmt.Fprintln(saida, "\n### Alteração e recriação dos índices em memória")
	fmt.Fprintln(saida, "| Índice | Inclusão | Remoção | Reconstrução completa |")
	fmt.Fprintf(saida, "| B+tree de produtos (%d chaves) | %s | %s | %s |\n", treeMutationCount, treeInsertDuration, treeDeleteDuration, treeRebuildDuration)
	fmt.Fprintf(saida, "| Hash de acessos (%d chaves) | %s | %s | %s |\n", hashMutationCount, hashInsertDuration, hashDeleteDuration, hashRebuildDuration)
	fmt.Fprintln(saida, "\nAs chaves de teste são sintéticas e as alterações não modificam os arquivos .dat ou .idx. A reconstrução completa recarrega os índices em memória a partir dos arquivos.")
	if csvSaida != nil {
		for _, linha := range [][]string{
			{"alteracao_B+tree", "B+tree", "", "inclusao", fmt.Sprintf("%d", treeInsertDuration.Nanoseconds()), treeInsertDuration.String()},
			{"alteracao_B+tree", "B+tree", "", "remocao", fmt.Sprintf("%d", treeDeleteDuration.Nanoseconds()), treeDeleteDuration.String()},
			{"recriacao_B+tree", "B+tree", "", "reconstrucao_completa", fmt.Sprintf("%d", treeRebuildDuration.Nanoseconds()), treeRebuildDuration.String()},
			{"alteracao_hash", "Hash", "", "inclusao", fmt.Sprintf("%d", hashInsertDuration.Nanoseconds()), hashInsertDuration.String()},
			{"alteracao_hash", "Hash", "", "remocao", fmt.Sprintf("%d", hashDeleteDuration.Nanoseconds()), hashDeleteDuration.String()},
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

	maxProductID, productFileSize, productProbeID, err := readProductMetadata()
	if err != nil {
		return err
	}
	return measureMutations(
		saida,
		csvSaida,
		tree,
		accesses.hash,
		maxProductID,
		productFileSize,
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
