package benchmark

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"asi/core"
	"asi/indices"
)

const (
	queryCount           = 5
	diskQueryIterations  = 100
	accessScanIterations = 10
	memoryIterations     = 1000000
)

var benchmarkSink uint64

type produtoSample struct {
	id     int64
	offset int64
}

// ActiveUserIDs retorna os IDs de usuários com pelo menos um acesso ativo.
func ActiveUserIDs() ([]int64, error) {
	return activeUserIDs(core.AcessPath)
}

func activeUserIDs(caminho string) ([]int64, error) {
	ids := make([]int64, 0)
	vistos := make(map[int64]struct{})
	err := scanAccessFiles(caminho, func(record core.AcessoRecord, _ indices.LocalizacaoHash) error {
		if record.Excluido {
			return nil
		}
		if _, ok := vistos[record.UserID]; !ok {
			vistos[record.UserID] = struct{}{}
			ids = append(ids, record.UserID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// CompareQueries imprime comparações de cinco consultas pareadas nos índices em arquivo e em memória.
func CompareQueries(saida io.Writer, tree *indices.BPTree, hash *indices.TabelaHash) error {
	return compareQueries(saida, nil, tree, hash)
}

// CompareQueriesCSV compara as consultas e grava os tempos no CSV fornecido.
func CompareQueriesCSV(saida io.Writer, csvSaida *csv.Writer, tree *indices.BPTree, hash *indices.TabelaHash) error {
	return compareQueries(saida, csvSaida, tree, hash)
}

func compareQueries(saida io.Writer, csvSaida *csv.Writer, tree *indices.BPTree, hash *indices.TabelaHash) error {
	if tree == nil || hash == nil {
		return fmt.Errorf("índices em memória não carregados")
	}
	produtos, err := loadProductSamples()
	if err != nil {
		return err
	}
	if len(produtos) == 0 {
		return fmt.Errorf("não há produtos ativos para consultar")
	}
	usuarios, err := ActiveUserIDs()
	if err != nil {
		return err
	}
	if len(usuarios) == 0 {
		return fmt.Errorf("não há usuários com acessos ativos para consultar")
	}
	if err := measureProductQueries(saida, csvSaida, produtos, tree); err != nil {
		return err
	}
	return measureAccessQueries(saida, csvSaida, sampleIDs(usuarios), hash)
}

func scanAccessFiles(caminho string, visit func(core.AcessoRecord, indices.LocalizacaoHash) error) error {
	if err := scanAccessFile(caminho, 0, false, visit); err != nil {
		return err
	}

	extensoes, err := filepath.Glob(caminho + "_*.ext")
	if err != nil {
		return fmt.Errorf("localizar extensões de acessos: %w", err)
	}
	prefixo := filepath.Base(caminho) + "_"
	for _, caminhoExtensao := range extensoes {
		nome := filepath.Base(caminhoExtensao)
		if !strings.HasPrefix(nome, prefixo) || !strings.HasSuffix(nome, ".ext") {
			continue
		}
		numero := strings.TrimSuffix(strings.TrimPrefix(nome, prefixo), ".ext")
		bloco, err := strconv.ParseInt(numero, 10, 64)
		if err != nil {
			continue
		}
		if err := scanAccessFile(caminhoExtensao, bloco, true, visit); err != nil {
			return err
		}
	}
	return nil
}

func scanAccessFile(
	caminho string,
	bloco int64,
	emExtensao bool,
	visit func(core.AcessoRecord, indices.LocalizacaoHash) error,
) error {
	arquivo, err := core.AbrirArquivo(caminho, core.ModR, false)
	if err != nil {
		return fmt.Errorf("abrir arquivo de acessos %s: %w", caminho, err)
	}
	defer arquivo.Close()

	tamanho := core.ObterTamanhoArquivo(arquivo)
	if tamanho < 0 || tamanho%core.AcessSize != 0 {
		return fmt.Errorf("tamanho do arquivo de acessos %s inválido", caminho)
	}
	reader := bufio.NewReader(arquivo.Reader())
	for offset := int64(0); offset < tamanho; offset += core.AcessSize {
		record, err := core.LerLinhaAcesso(reader)
		if err != nil {
			return fmt.Errorf("ler acesso em %s no offset %d: %w", caminho, offset, err)
		}
		localizacao := indices.LocalizacaoHash{
			Offset:     offset,
			Bloco:      bloco,
			EmExtensao: emExtensao,
		}
		if err := visit(record, localizacao); err != nil {
			return err
		}
	}
	return nil
}

func loadProductSamples() ([]produtoSample, error) {
	indice, err := core.AbrirArquivo(core.ProdIdxPath, core.ModR, false)
	if err != nil {
		return nil, fmt.Errorf("abrir índice parcial de produtos: %w", err)
	}
	defer indice.Close()
	dados, err := core.AbrirArquivo(core.ProdPath, core.ModR, false)
	if err != nil {
		return nil, fmt.Errorf("abrir produtos para selecionar consultas: %w", err)
	}
	defer dados.Close()

	tamanho := core.ObterTamanhoArquivo(indice)
	if tamanho < 0 || tamanho%core.IdxSize != 0 {
		return nil, fmt.Errorf("tamanho do índice parcial de produtos inválido")
	}
	entries := tamanho / core.IdxSize
	if entries == 0 {
		return nil, fmt.Errorf("índice parcial de produtos vazio")
	}

	ativos := make([]produtoSample, 0, int(entries))
	for position := int64(0); position < entries; position++ {
		entry, err := core.LerLinhaProdutoIdx(indice.Reader())
		if err != nil {
			return nil, fmt.Errorf("ler entrada %d do índice parcial: %w", position, err)
		}
		if entry.Offset < 0 || entry.Offset%core.ProdSize != 0 {
			return nil, fmt.Errorf("offset inválido na entrada %d do índice parcial", position)
		}
		if _, err := core.SeekStart(dados, entry.Offset); err != nil {
			return nil, fmt.Errorf("posicionar produto no offset %d: %w", entry.Offset, err)
		}
		record, err := core.LerLinhaProduto(dados.Reader())
		if err != nil {
			return nil, fmt.Errorf("ler produto no offset %d: %w", entry.Offset, err)
		}
		if record.ProductID != entry.ProductID {
			return nil, fmt.Errorf("índice parcial inconsistente no offset %d", entry.Offset)
		}
		if !record.Excluido {
			ativos = append(ativos, produtoSample{id: entry.ProductID, offset: entry.Offset})
		}
	}

	posicoes := samplePositions(len(ativos))
	amostras := make([]produtoSample, 0, len(posicoes))
	for _, posicao := range posicoes {
		amostras = append(amostras, ativos[posicao])
	}
	return amostras, nil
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

func sampleIDs(ids []int64) []int64 {
	positions := samplePositions(len(ids))
	samples := make([]int64, 0, len(positions))
	for _, position := range positions {
		samples = append(samples, ids[position])
	}
	return samples
}

func measureProductQueries(saida io.Writer, csvSaida *csv.Writer, samples []produtoSample, tree *indices.BPTree) error {
	fmt.Fprintln(saida, "\n### Produtos: índice parcial em arquivo versus B+tree em memória (média por consulta)")
	fmt.Fprintln(saida, "| ID do produto | Índice parcial | B+tree |")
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
		fmt.Fprintf(saida, "| %d | %d ns | %d ns |\n", sample.id, fileDuration.Nanoseconds(), treeDuration.Nanoseconds())
		if csvSaida != nil {
			if err := csvSaida.Write([]string{"consulta_produto", "indice_parcial", fmt.Sprintf("%d", sample.id), "consulta", fmt.Sprintf("%d", fileDuration.Nanoseconds()), fileDuration.String()}); err != nil {
				return err
			}
			if err := csvSaida.Write([]string{"consulta_produto", "B+tree", fmt.Sprintf("%d", sample.id), "consulta", fmt.Sprintf("%d", treeDuration.Nanoseconds()), treeDuration.String()}); err != nil {
				return err
			}
		}
	}
	return nil
}

func searchAccessExhaustive(userID int64) ([]indices.LocalizacaoHash, error) {
	localizacoes := make([]indices.LocalizacaoHash, 0)
	err := scanAccessFiles(core.AcessPath, func(record core.AcessoRecord, localizacao indices.LocalizacaoHash) error {
		if record.UserID == userID && !record.Excluido {
			localizacoes = append(localizacoes, localizacao)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("buscar usuário %d sequencialmente: %w", userID, err)
	}
	return localizacoes, nil
}

func measureAccessQueries(saida io.Writer, csvSaida *csv.Writer, samples []int64, hash *indices.TabelaHash) error {
	fmt.Fprintln(saida, "\n### Acessos por usuário: busca sequencial versus hash em memória (média por consulta)")
	fmt.Fprintln(saida, "| ID do usuário | Busca sequencial | Hash |")
	for _, userID := range samples {
		esperadas, err := searchAccessExhaustive(userID)
		if err != nil {
			return err
		}
		obtidas, encontrado := hash.Buscar(userID)
		if !encontrado || !sameLocations(esperadas, obtidas) {
			return fmt.Errorf("hash retornou localizações inconsistentes para usuário %d", userID)
		}

		start := time.Now()
		for i := 0; i < accessScanIterations; i++ {
			localizacoes, err := searchAccessExhaustive(userID)
			if err != nil {
				return err
			}
			if len(localizacoes) != len(esperadas) {
				return fmt.Errorf("busca sequencial retornou quantidade inconsistente para usuário %d", userID)
			}
		}
		diskDuration := time.Since(start) / accessScanIterations

		hashIterations := memoryIterations
		if len(esperadas) > 1 {
			hashIterations /= len(esperadas)
			if hashIterations == 0 {
				hashIterations = 1
			}
		}
		start = time.Now()
		for i := 0; i < hashIterations; i++ {
			localizacoes, encontrado := hash.Buscar(userID)
			if !encontrado || len(localizacoes) != len(esperadas) {
				return fmt.Errorf("hash não retornou os acessos do usuário %d", userID)
			}
			benchmarkSink += uint64(len(localizacoes))
		}
		hashDuration := time.Since(start) / time.Duration(hashIterations)
		fmt.Fprintf(saida, "| %d | %d ns | %d ns |\n", userID, diskDuration.Nanoseconds(), hashDuration.Nanoseconds())
		if csvSaida != nil {
			if err := csvSaida.Write([]string{"consulta_acesso", "busca_sequencial", fmt.Sprintf("%d", userID), "consulta", fmt.Sprintf("%d", diskDuration.Nanoseconds()), diskDuration.String()}); err != nil {
				return err
			}
			if err := csvSaida.Write([]string{"consulta_acesso", "Hash", fmt.Sprintf("%d", userID), "consulta", fmt.Sprintf("%d", hashDuration.Nanoseconds()), hashDuration.String()}); err != nil {
				return err
			}
		}
	}
	return nil
}

func sameLocations(left, right []indices.LocalizacaoHash) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
