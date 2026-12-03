package benchmark

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"asi/core"
	"asi/indices"
)

func TestActiveUserIDsIncludesExtensionsAndSkipsExcluded(t *testing.T) {
	mainPath := filepath.Join(t.TempDir(), "acessos.dat")
	writeAccessRecords(t, mainPath, []core.AcessoRecord{
		{EventID: 1, UserID: 42},
		{EventID: 2, UserID: 42},
		{EventID: 3, UserID: 7, Excluido: true},
	})
	writeAccessRecords(t, core.CaminhoExtensao(mainPath, 3), []core.AcessoRecord{
		{EventID: 4, UserID: 7},
	})

	ids, err := activeUserIDs(mainPath)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []int64{42, 7}) {
		t.Fatalf("IDs ativos = %v, esperado [42 7]", ids)
	}
}

func TestSamplePositionsFourAndFiveSamples(t *testing.T) {
	tests := []struct {
		name string
		size int
		want []int
	}{
		{name: "cinco_amostras", size: 10, want: []int{0, 2, 4, 6, 9}},
		{name: "quatro_amostras", size: 4, want: []int{0, 1, 2, 3}},
		{name: "menos_que_cinco", size: 2, want: []int{0, 1}},
		{name: "vazio", size: 0, want: []int{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := samplePositions(tt.size)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("samplePositions(%d) = %v, esperado %v", tt.size, got, tt.want)
			}
		})
	}
}

func TestSampleIDs(t *testing.T) {
	ids := []int64{10, 20, 30, 40, 50}
	got := sampleIDs(ids)
	want := []int64{10, 20, 30, 40, 50}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sampleIDs = %v, esperado %v", got, want)
	}
}

func TestSameLocations(t *testing.T) {
	left := []indices.LocalizacaoHash{
		{Offset: 10, Bloco: 0},
		{Offset: 80, Bloco: 3, EmExtensao: true},
	}
	if !sameLocations(left, left) {
		t.Fatal("localizações iguais deveriam ser consideradas iguais")
	}
	if sameLocations(left, left[:1]) {
		t.Fatal("quantidades diferentes deveriam falhar")
	}
	if sameLocations(left, []indices.LocalizacaoHash{{Offset: 10, Bloco: 0}, {Offset: 99, Bloco: 3, EmExtensao: true}}) {
		t.Fatal("localizações diferentes deveriam falhar")
	}
}

func TestCompareQueriesRejectsNilIndexes(t *testing.T) {
	if err := CompareQueries(&bytes.Buffer{}, nil, nil); err == nil {
		t.Fatal("CompareQueries deveria falhar com índices não carregados")
	}
}

func TestCompareQueriesCSVCompleteFlow(t *testing.T) {
	oldWorkingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tempDirectory := t.TempDir()
	if err := os.Chdir(tempDirectory); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWorkingDirectory); err != nil {
			t.Errorf("restaurar diretório: %v", err)
		}
	})

	if err := os.MkdirAll("dados", 0755); err != nil {
		t.Fatal(err)
	}
	productFile, err := os.Create(core.ProdPath)
	if err != nil {
		t.Fatal(err)
	}
	for i := int64(0); i < core.BlockSize; i++ {
		record := core.ProdutoRecord{ProductID: 1000 + i, Elo: -1, Delimiter: '\n'}
		if err := binary.Write(productFile, binary.LittleEndian, record); err != nil {
			productFile.Close()
			t.Fatal(err)
		}
	}
	if err := productFile.Close(); err != nil {
		t.Fatal(err)
	}

	indexFile, err := os.Create(core.ProdIdxPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(indexFile, binary.LittleEndian, core.ProdutoIdx{ProductID: 1000, Offset: 0}); err != nil {
		indexFile.Close()
		t.Fatal(err)
	}
	if err := indexFile.Close(); err != nil {
		t.Fatal(err)
	}

	accessFile, err := os.Create(core.AcessPath)
	if err != nil {
		t.Fatal(err)
	}
	for i := int64(1); i <= 4; i++ {
		record := core.AcessoRecord{EventID: i, UserID: 42, Elo: -1, Delimiter: '\n'}
		if err := binary.Write(accessFile, binary.LittleEndian, record); err != nil {
			accessFile.Close()
			t.Fatal(err)
		}
	}
	if err := accessFile.Close(); err != nil {
		t.Fatal(err)
	}

	tree, err := core.CarregarArvoreBProdutos()
	if err != nil {
		t.Fatal(err)
	}
	hash, err := core.CarregarHashAcessosUsuarios()
	if err != nil {
		t.Fatal(err)
	}

	var markdown bytes.Buffer
	var csvBuffer bytes.Buffer
	csvWriter := csv.NewWriter(&csvBuffer)
	if err := csvWriter.Write([]string{"categoria", "indice", "chave", "operacao", "tempo_ns", "tempo_legivel"}); err != nil {
		t.Fatal(err)
	}
	if err := CompareQueriesCSV(&markdown, csvWriter, tree, hash); err != nil {
		t.Fatal(err)
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		t.Fatal(err)
	}

	csvReader := csv.NewReader(&csvBuffer)
	rowCount := 0
	for {
		_, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		rowCount++
	}
	if rowCount < 3 {
		t.Fatalf("CSV possui %d linhas de dados, esperado pelo menos 3", rowCount-1)
	}
	if markdown.Len() == 0 {
		t.Fatal("saida Markdown das consultas esta vazia")
	}
}

func writeAccessRecords(t *testing.T, path string, records []core.AcessoRecord) {
	t.Helper()
	var contents bytes.Buffer
	for i := range records {
		if err := binary.Write(&contents, binary.LittleEndian, &records[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, contents.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}
