package main

import (
	"bytes"
	"encoding/csv"
	"testing"
)

func TestWriteCSVHeader(t *testing.T) {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	if err := writeCSVHeader(writer); err != nil {
		t.Fatal(err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		t.Fatal(err)
	}

	reader := csv.NewReader(&buffer)
	record, err := reader.Read()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"categoria", "indice", "chave", "operacao", "tempo_ns", "tempo_legivel"}
	if len(record) != len(want) {
		t.Fatalf("quantidade de colunas = %d, esperado %d", len(record), len(want))
	}
	for i := range want {
		if record[i] != want[i] {
			t.Fatalf("coluna %d = %q, esperado %q", i, record[i], want[i])
		}
	}
}

func TestWriteCSVRow(t *testing.T) {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	row := []string{"criacao", "B+tree", "", "construcao", "238350", "238.35us"}
	if err := writeCSVRow(writer, row); err != nil {
		t.Fatal(err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		t.Fatal(err)
	}

	record, err := csv.NewReader(&buffer).Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(record) != len(row) {
		t.Fatalf("quantidade de campos = %d, esperado %d", len(record), len(row))
	}
	for i := range row {
		if record[i] != row[i] {
			t.Fatalf("campo %d = %q, esperado %q", i, record[i], row[i])
		}
	}
}
