package main

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"asi/core"
)

func TestMeasureMutationsWritesAndRestoresRealRecords(t *testing.T) {
	oldDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldDirectory); err != nil {
			t.Errorf("restaurar diretório de trabalho: %v", err)
		}
	})

	writeMutationBenchmarkFixture(t)
	originalFiles := make(map[string][]byte)
	for _, path := range []string{core.ProdPath, core.AcessPath, core.ProdIdxPath, core.AcessIdxPath} {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		originalFiles[path] = contents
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
	if err := writeCSVHeader(csvWriter); err != nil {
		t.Fatal(err)
	}
	if err := measureMutations(&markdown, csvWriter, tree, hash, core.BlockSize-1, core.BlockSize-1, 1, 0, 1); err != nil {
		t.Fatal(err)
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		t.Fatal(err)
	}

	for path, original := range originalFiles {
		current, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(current, original) {
			t.Errorf("arquivo %s não foi restaurado byte a byte", path)
		}
	}

	if !strings.Contains(markdown.String(), "10 registros") || !strings.Contains(markdown.String(), "Remoção lógica de registros") {
		t.Fatalf("saída Markdown não descreve a mutação real: %s", markdown.String())
	}
	reader := csv.NewReader(&csvBuffer)
	rows := 0
	inserts, removals := 0, 0
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		rows++
		if len(row) != 6 {
			t.Fatalf("linha CSV possui %d colunas, esperado 6", len(row))
		}
		if row[0] == "inclusao_registros" {
			inserts++
			if row[2] != "10" {
				t.Errorf("quantidade de inclusões no CSV = %q, esperado 10", row[2])
			}
		}
		if row[0] == "remocao_registros" {
			removals++
			if row[2] != "10" {
				t.Errorf("quantidade de remoções no CSV = %q, esperado 10", row[2])
			}
		}
	}
	if rows != 7 || inserts != 2 || removals != 2 {
		t.Fatalf("CSV: linhas=%d inclusões=%d remoções=%d; esperado 7, 2, 2", rows, inserts, removals)
	}
}

func TestMeasureMutationsRestoresFilesAfterPartialFailure(t *testing.T) {
	oldDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldDirectory); err != nil {
			t.Errorf("restaurar diretório de trabalho: %v", err)
		}
	})

	writeMutationBenchmarkFixture(t)
	tree, err := core.CarregarArvoreBProdutos()
	if err != nil {
		t.Fatal(err)
	}
	hash, err := core.CarregarHashAcessosUsuarios()
	if err != nil {
		t.Fatal(err)
	}

	accesses, err := os.OpenFile(core.AcessPath, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accesses.Write([]byte{0xff}); err != nil {
		accesses.Close()
		t.Fatal(err)
	}
	if err := accesses.Close(); err != nil {
		t.Fatal(err)
	}

	paths := []string{core.ProdPath, core.AcessPath, core.ProdIdxPath, core.AcessIdxPath}
	originalFiles := make(map[string][]byte, len(paths))
	for _, path := range paths {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		originalFiles[path] = contents
	}

	var output bytes.Buffer
	err = measureMutations(&output, nil, tree, hash, core.BlockSize-1, core.BlockSize-1, 1, 0, 1)
	if err == nil {
		t.Fatal("esperava falha ao ler o registro de acesso truncado")
	}
	if !strings.Contains(err.Error(), "ler arquivo de acessos") {
		t.Fatalf("falha ocorreu em ponto inesperado: %v", err)
	}
	for path, original := range originalFiles {
		current, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if !bytes.Equal(current, original) {
			t.Errorf("arquivo %s não foi restaurado após falha parcial", path)
		}
	}
}

func writeMutationBenchmarkFixture(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll("dados", 0755); err != nil {
		t.Fatal(err)
	}

	products, err := os.Create(core.ProdPath)
	if err != nil {
		t.Fatal(err)
	}
	for id := int64(1); id < core.BlockSize; id++ {
		record := core.ProdutoRecord{ProductID: id, Elo: -1, Delimiter: '\n'}
		if err := binary.Write(products, binary.LittleEndian, record); err != nil {
			products.Close()
			t.Fatal(err)
		}
	}
	if err := products.Close(); err != nil {
		t.Fatal(err)
	}

	productIndex, err := os.Create(core.ProdIdxPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(productIndex, binary.LittleEndian, core.ProdutoIdx{ProductID: 1, Offset: 0}); err != nil {
		productIndex.Close()
		t.Fatal(err)
	}
	if err := productIndex.Close(); err != nil {
		t.Fatal(err)
	}

	accesses, err := os.Create(core.AcessPath)
	if err != nil {
		t.Fatal(err)
	}
	for id := int64(1); id < core.BlockSize; id++ {
		record := core.AcessoRecord{EventID: id, UserID: id, Elo: -1, Delimiter: '\n'}
		if err := binary.Write(accesses, binary.LittleEndian, record); err != nil {
			accesses.Close()
			t.Fatal(err)
		}
	}
	if err := accesses.Close(); err != nil {
		t.Fatal(err)
	}

	accessIndex, err := os.Create(core.AcessIdxPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(accessIndex, binary.LittleEndian, core.AcessoIdx{EventID: 1, Offset: 0}); err != nil {
		accessIndex.Close()
		t.Fatal(err)
	}
	if err := accessIndex.Close(); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{core.ProdPath, core.AcessPath} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		expectedSize := int64(core.BlockSize-1) * core.ProdSize
		if path == core.AcessPath {
			expectedSize = int64(core.BlockSize-1) * core.AcessSize
		}
		if info.Size() != expectedSize {
			t.Fatalf("tamanho do fixture %s = %d, esperado %d", filepath.Base(path), info.Size(), expectedSize)
		}
	}
}
