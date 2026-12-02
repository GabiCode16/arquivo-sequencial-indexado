package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"time"

	"asi/core"
	"asi/indices"
)

const (
	queryCount          = 5
	diskQueryIterations = 100
	memoryIterations    = 1000000
	treeBuildIterations = 20
	treeMutationCount   = 100000
	hashMutationCount   = 1000000
)

var benchmarkSink uint64

type produtoSample struct {
	id     int64
	offset int64
}

type acessoIndex struct {
	hash      *indices.TabelaHash
	activeIDs []int64
	maxID     int64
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

func buildAccessHash() (result acessoIndex, err error) {
	start := time.Now()
	arquivo, err := core.AbrirArquivo(core.AcessPath, core.ModR, false)
	if err != nil {
		return result, fmt.Errorf("abrir acessos para criar hash: %w", err)
	}
	defer func() {
		if closeErr := arquivo.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("fechar acessos: %w", closeErr))
		}
		result.duration = time.Since(start)
	}()

	tamanho := core.ObterTamanhoArquivo(arquivo)
	if tamanho < 0 || tamanho%core.AcessSize != 0 {
		return result, fmt.Errorf("tamanho do arquivo de acessos inválido")
	}
	result.hash = &indices.TabelaHash{}
	for {
		record, readErr := core.LerLinhaAcesso(arquivo.Reader())
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return result, fmt.Errorf("ler acesso para criar hash: %w", readErr)
		}
		if record.EventID > result.maxID {
			result.maxID = record.EventID
		}
		if record.Excluido {
			continue
		}
		key := int(record.EventID)
		if int64(key) != record.EventID {
			return result, fmt.Errorf("ID de evento %d não cabe no tipo int da tabela hash", record.EventID)
		}
		if !result.hash.Inserir(key) {
			return result, fmt.Errorf("ID de evento duplicado no hash: %d", record.EventID)
		}
		result.activeIDs = append(result.activeIDs, record.EventID)
	}
	return result, nil
}

func loadProductSamples() ([]produtoSample, int64, error) {
	indice, err := core.AbrirArquivo(core.ProdIdxPath, core.ModR, false)
	if err != nil {
		return nil, 0, fmt.Errorf("abrir índice parcial de produtos: %w", err)
	}
	defer indice.Close()
	dados, err := core.AbrirArquivo(core.ProdPath, core.ModR, false)
	if err != nil {
		return nil, 0, fmt.Errorf("abrir produtos para selecionar consultas: %w", err)
	}
	defer dados.Close()

	tamanho := core.ObterTamanhoArquivo(indice)
	if tamanho < 0 || tamanho%core.IdxSize != 0 {
		return nil, 0, fmt.Errorf("tamanho do índice parcial de produtos inválido")
	}
	entries := tamanho / core.IdxSize
	if entries == 0 {
		return nil, 0, fmt.Errorf("índice parcial de produtos vazio")
	}

	active := make([]produtoSample, 0, int(entries))
	for position := int64(0); position < entries; position++ {
		entry, err := core.LerLinhaProdutoIdx(indice.Reader())
		if err != nil {
			return nil, 0, fmt.Errorf("ler entrada %d do índice parcial: %w", position, err)
		}
		if entry.Offset < 0 || entry.Offset%core.ProdSize != 0 {
			return nil, 0, fmt.Errorf("offset inválido na entrada %d do índice parcial", position)
		}
		if _, err := core.SeekStart(dados, entry.Offset); err != nil {
			return nil, 0, fmt.Errorf("posicionar produto no offset %d: %w", entry.Offset, err)
		}
		record, err := core.LerLinhaProduto(dados.Reader())
		if err != nil {
			return nil, 0, fmt.Errorf("ler produto no offset %d: %w", entry.Offset, err)
		}
		if record.ProductID != entry.ProductID {
			return nil, 0, fmt.Errorf("índice parcial inconsistente no offset %d", entry.Offset)
		}
		if !record.Excluido {
			active = append(active, produtoSample{id: entry.ProductID, offset: entry.Offset})
		}
	}
	positions := samplePositions(len(active))
	samples := make([]produtoSample, 0, len(positions))
	for _, position := range positions {
		samples = append(samples, active[position])
	}
	return samples, entries, nil
}

func samplePositions(size int) []int {
	count := size
	if count > queryCount {
		count = queryCount
	}
	positions := make([]int, 0, count)
	for i := 0; i < count; i++ {
		position := 0
		if count > 1 {
			position = i * (size - 1) / (count - 1)
		}
		positions = append(positions, position)
	}
	return positions
}

func sampleAccessIDs(ids []int64) []int64 {
	positions := samplePositions(len(ids))
	samples := make([]int64, 0, len(positions))
	for _, position := range positions {
		samples = append(samples, ids[position])
	}
	return samples
}

func measureProductQueries(samples []produtoSample, tree *indices.BPTree) error {
	fmt.Println("\n### Produtos: índice parcial em arquivo versus B+tree em memória (média por consulta)")
	fmt.Println("| ID do produto | Índice parcial | B+tree |")
	for _, sample := range samples {
		var record core.ProdutoRecord
		start := time.Now()
		for i := 0; i < diskQueryIterations; i++ {
			found, message := core.BuscarProdutoPorID(sample.id, &record)
			if !found || record.ProductID != sample.id {
				return fmt.Errorf("consulta pelo índice parcial do produto %d falhou: %s", sample.id, message)
			}
		}
		fileDuration := time.Since(start) / diskQueryIterations

		start = time.Now()
		for i := 0; i < memoryIterations; i++ {
			offset, found := tree.Buscar(sample.id)
			if !found || offset != sample.offset {
				return fmt.Errorf("consulta B+tree do produto %d retornou offset inconsistente", sample.id)
			}
			benchmarkSink += uint64(offset)
		}
		treeDuration := time.Since(start) / memoryIterations
		fmt.Printf("| %d | %d ns | %d ns |\n", sample.id, fileDuration.Nanoseconds(), treeDuration.Nanoseconds())
	}
	return nil
}

func searchAccessExhaustive(id int64) (bool, error) {
	arquivo, err := core.AbrirArquivo(core.AcessPath, core.ModR, false)
	if err != nil {
		return false, fmt.Errorf("abrir acessos para busca exaustiva: %w", err)
	}
	defer arquivo.Close()

	tamanho := core.ObterTamanhoArquivo(arquivo)
	if tamanho < 0 || tamanho%core.AcessSize != 0 {
		return false, fmt.Errorf("tamanho do arquivo de acessos inválido")
	}
	reader := bufio.NewReader(arquivo.Reader())
	for {
		record, readErr := core.LerLinhaAcesso(reader)
		if errors.Is(readErr, io.EOF) {
			return false, nil
		}
		if readErr != nil {
			return false, fmt.Errorf("ler acesso na busca exaustiva: %w", readErr)
		}
		if record.EventID == id {
			return !record.Excluido, nil
		}
		if record.EventID > id {
			return false, nil
		}
	}
}

func measureAccessQueries(samples []int64, hash *indices.TabelaHash) error {
	fmt.Println("\n### Acessos: busca exaustiva no arquivo versus hash em memória (média por consulta)")
	fmt.Println("| ID do evento | Busca exaustiva | Hash |")
	for _, id := range samples {
		start := time.Now()
		for i := 0; i < diskQueryIterations; i++ {
			found, err := searchAccessExhaustive(id)
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("busca exaustiva não encontrou acesso ativo %d", id)
			}
		}
		diskDuration := time.Since(start) / diskQueryIterations

		start = time.Now()
		for i := 0; i < memoryIterations; i++ {
			if !hash.Buscar(int(id)) {
				return fmt.Errorf("hash não encontrou acesso %d", id)
			}
			benchmarkSink += uint64(id)
		}
		hashDuration := time.Since(start) / memoryIterations
		fmt.Printf("| %d | %d ns | %d ns |\n", id, diskDuration.Nanoseconds(), hashDuration.Nanoseconds())
	}
	return nil
}

func readProductMetadata() (int64, int64, error) {
	dados, err := core.AbrirArquivo(core.ProdPath, core.ModR, false)
	if err != nil {
		return 0, 0, fmt.Errorf("abrir produtos para os testes de alteração: %w", err)
	}
	defer dados.Close()

	tamanho := core.ObterTamanhoArquivo(dados)
	if tamanho <= 0 || tamanho%core.ProdSize != 0 {
		return 0, 0, fmt.Errorf("tamanho do arquivo de produtos inválido")
	}
	if _, err := core.SeekStart(dados, tamanho-core.ProdSize); err != nil {
		return 0, 0, fmt.Errorf("posicionar último produto: %w", err)
	}
	record, err := core.LerLinhaProduto(dados.Reader())
	if err != nil {
		return 0, 0, fmt.Errorf("ler último produto: %w", err)
	}
	return record.ProductID, tamanho, nil
}

func measureMutations(
	tree *indices.BPTree,
	hash *indices.TabelaHash,
	maxProductID, productFileSize, maxAccessID int64,
	productProbe produtoSample,
	accessProbe int64,
) error {
	if maxProductID > math.MaxInt64-treeMutationCount || maxAccessID > math.MaxInt64-hashMutationCount {
		return fmt.Errorf("não há espaço para gerar chaves de teste abaixo de MaxInt64")
	}
	if maxAccessID > int64(^uint(0)>>1)-hashMutationCount {
		return fmt.Errorf("IDs sintéticos não cabem no tipo int da tabela hash")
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
	if offset, found := tree.Buscar(productProbe.id); !found || offset != productProbe.offset {
		return fmt.Errorf("B+tree perdeu a chave original %d após as alterações", productProbe.id)
	}
	if _, found := tree.Buscar(maxProductID + 1); found {
		return fmt.Errorf("B+tree manteve uma chave sintética após a remoção")
	}

	start = time.Now()
	for i := int64(1); i <= hashMutationCount; i++ {
		key := int(maxAccessID + i)
		if !hash.Inserir(key) {
			return fmt.Errorf("hash rejeitou a inclusão de acesso sintético %d", maxAccessID+i)
		}
		benchmarkSink += uint64(key)
	}
	hashInsertDuration := time.Since(start)
	if hash.Tamanho() != initialHashSize+hashMutationCount {
		return fmt.Errorf("tamanho do hash incoerente após inclusões de teste")
	}

	start = time.Now()
	for i := int64(1); i <= hashMutationCount; i++ {
		key := int(maxAccessID + i)
		if !hash.Remover(key) {
			return fmt.Errorf("hash não removeu acesso sintético %d", maxAccessID+i)
		}
		benchmarkSink += uint64(key)
	}
	hashDeleteDuration := time.Since(start)
	if hash.Tamanho() != initialHashSize {
		return fmt.Errorf("tamanho do hash incoerente após remoções de teste")
	}
	if !hash.Buscar(int(accessProbe)) {
		return fmt.Errorf("hash perdeu a chave original %d após as alterações", accessProbe)
	}
	if hash.Buscar(int(maxAccessID + 1)) {
		return fmt.Errorf("hash manteve uma chave sintética após a remoção")
	}

	fmt.Println("\n### Alteração dos índices em memória")
	fmt.Printf("| Índice | Inclusão | Remoção |\n")
	fmt.Printf("| B+tree de produtos (%d chaves) | %s | %s |\n", treeMutationCount, treeInsertDuration, treeDeleteDuration)
	fmt.Printf("| Hash de acessos (%d chaves) | %s | %s |\n", hashMutationCount, hashInsertDuration, hashDeleteDuration)
	fmt.Println("\nAs chaves de teste são sintéticas e as alterações não modificam os arquivos .dat ou .idx.")
	return nil
}

func run() error {
	tree, treeDuration, err := buildProductBPlusTree()
	if err != nil {
		return err
	}
	productSamples, productIndexEntries, err := loadProductSamples()
	if err != nil {
		return err
	}
	if len(productSamples) == 0 {
		return fmt.Errorf("não há entradas no índice parcial de produtos")
	}

	accesses, err := buildAccessHash()
	if err != nil {
		return err
	}
	if len(accesses.activeIDs) == 0 {
		return fmt.Errorf("o arquivo não contém acessos ativos para indexar")
	}

	fmt.Println("### Criação dos índices em memória")
	fmt.Println("| Índice | Registros/chaves | Tempo de criação |")
	fmt.Printf("| B+tree esparsa de produtos | %d | %s |\n", productIndexEntries, treeDuration)
	fmt.Printf("| Hash de acessos | %d | %s |\n", accesses.hash.Tamanho(), accesses.duration)

	if err := measureProductQueries(productSamples, tree); err != nil {
		return err
	}
	if err := measureAccessQueries(sampleAccessIDs(accesses.activeIDs), accesses.hash); err != nil {
		return err
	}

	maxProductID, productFileSize, err := readProductMetadata()
	if err != nil {
		return err
	}
	return measureMutations(
		tree,
		accesses.hash,
		maxProductID,
		productFileSize,
		accesses.maxID,
		productSamples[0],
		accesses.activeIDs[0],
	)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "Falha na avaliação dos índices: %v\n", err)
		os.Exit(1)
	}
}
