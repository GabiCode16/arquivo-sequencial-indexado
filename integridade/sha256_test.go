package integridade

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSHA256ArquivoKnownContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dados.bin")
	if err := os.WriteFile(path, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}

	got, err := SHA256Arquivo(path)
	if err != nil {
		t.Fatal(err)
	}
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got != want {
		t.Fatalf("SHA-256 = %s, esperado %s", got, want)
	}
}

func TestSHA256ArquivoMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "inexistente.bin")
	if _, err := SHA256Arquivo(path); err == nil {
		t.Fatal("esperado erro ao calcular hash de arquivo inexistente")
	}
}
