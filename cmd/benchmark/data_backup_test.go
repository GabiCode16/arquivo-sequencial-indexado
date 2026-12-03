package main

import (
	"os"
	"path/filepath"
	"testing"

	"asi/core"
)

func TestDataFilesBackupRestoresOriginalsAndExtensions(t *testing.T) {
	oldDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	if err := os.Chdir(workspace); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldDirectory); err != nil {
			t.Errorf("restaurar diretório de trabalho: %v", err)
		}
	})

	paths := []string{core.ProdPath, core.AcessPath, core.ProdIdxPath, core.AcessIdxPath}
	for index, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte{byte(index + 1)}, 0600); err != nil {
			t.Fatal(err)
		}
	}
	productExtension := core.CaminhoExtensao(core.ProdPath, 0)
	accessExtension := core.CaminhoExtensao(core.AcessPath, 0)
	if err := os.WriteFile(productExtension, []byte("produto-ext"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(accessExtension, []byte("acesso-ext"), 0600); err != nil {
		t.Fatal(err)
	}

	backup, err := backupDataFiles()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core.ProdPath, []byte("alterado"), 0600); err != nil {
		t.Fatal(err)
	}
	newExtension := core.CaminhoExtensao(core.AcessPath, 1)
	if err := os.WriteFile(newExtension, []byte("extensao-nova"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := backup.restore(); err != nil {
		t.Fatal(err)
	}
	if err := backup.discard(); err != nil {
		t.Fatal(err)
	}

	for index, path := range paths {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(contents) != 1 || contents[0] != byte(index+1) {
			t.Fatalf("conteúdo restaurado de %s = %v", path, contents)
		}
	}
	for path, want := range map[string]string{
		productExtension: "produto-ext",
		accessExtension:  "acesso-ext",
	} {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(contents) != want {
			t.Fatalf("extensão restaurada %s = %q, esperado %q", path, contents, want)
		}
	}
	if _, err := os.Stat(newExtension); !os.IsNotExist(err) {
		t.Fatalf("extensão criada durante o benchmark não foi removida: %v", err)
	}
}
