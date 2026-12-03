package core

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"asi/indices"
)

func writeTestProducts(t *testing.T, path string, records []ProdutoRecord) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for _, record := range records {
		if err := binary.Write(file, binary.LittleEndian, record); err != nil {
			t.Fatal(err)
		}
	}
}

func writeTestAccesses(t *testing.T, path string, records []AcessoRecord) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for _, record := range records {
		if err := binary.Write(file, binary.LittleEndian, record); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCarregarArvoreBProdutosFromBlocks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "produtos.dat")
	records := make([]ProdutoRecord, int(BlockSize))
	records[0].ProductID = 100
	for i := int64(1); i < BlockSize; i++ {
		records[i].ProductID = 100 + i
	}
	records = append(records, make([]ProdutoRecord, int(BlockSize))...)
	records[BlockSize].ProductID = 200
	writeTestProducts(t, path, records)

	tree, err := carregarArvoreBProdutos(path)
	if err != nil {
		t.Fatal(err)
	}
	if offset, found := tree.Buscar(100); !found || offset != 0 {
		t.Fatalf("primeiro produto = offset %d, found %t", offset, found)
	}
	if offset, found := tree.Buscar(200); !found || offset != BlockSize*ProdSize {
		t.Fatalf("produto no segundo bloco = offset %d, found %t", offset, found)
	}
}

func TestCarregarHashAcessosUsuariosMainAndExtension(t *testing.T) {
	mainPath := filepath.Join(t.TempDir(), "acessos.dat")
	writeTestAccesses(t, mainPath, []AcessoRecord{
		{EventID: 1, UserID: 42},
		{EventID: 2, UserID: 42},
		{EventID: 3, UserID: 7, Excluido: true},
	})
	writeTestAccesses(t, CaminhoExtensao(mainPath, 3), []AcessoRecord{
		{EventID: 4, UserID: 42},
	})

	hash, err := carregarHashAcessosUsuarios(mainPath)
	if err != nil {
		t.Fatal(err)
	}
	locations, found := hash.Buscar(42)
	if !found {
		t.Fatal("usuário 42 não foi encontrado")
	}
	if len(locations) != 3 {
		t.Fatalf("usuário 42 possui %d localizações, esperado 3", len(locations))
	}
	if locations[2].Bloco != 3 || !locations[2].EmExtensao {
		t.Fatalf("localização da extensão inconsistente: %+v", locations[2])
	}
	if _, found := hash.Buscar(7); found {
		t.Fatal("usuário excluído não deveria ser indexado")
	}
}

func TestCarregarArvoreBProdutosRejectsDuplicateAtBlockStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "produtos.dat")
	records := make([]ProdutoRecord, int(2*BlockSize))
	records[0].ProductID = 10
	records[BlockSize].ProductID = 10
	writeTestProducts(t, path, records)

	if _, err := carregarArvoreBProdutos(path); err == nil {
		t.Fatal("esperado erro para chave duplicada no início dos blocos")
	}
}

func TestMemoryIndexesRebuildAfterSyntheticMutations(t *testing.T) {
	productPath := filepath.Join(t.TempDir(), "produtos.dat")
	productRecords := make([]ProdutoRecord, int(2*BlockSize))
	productRecords[0] = ProdutoRecord{ProductID: 100, Elo: -1, Delimiter: '\n'}
	productRecords[BlockSize] = ProdutoRecord{ProductID: 200, Elo: -1, Delimiter: '\n'}
	writeTestProducts(t, productPath, productRecords)

	tree, err := carregarArvoreBProdutos(productPath)
	if err != nil {
		t.Fatal(err)
	}
	if !tree.Inserir(999, 9999) {
		t.Fatal("falha ao inserir chave sintética na B+tree")
	}
	if !tree.Remover(999) {
		t.Fatal("falha ao remover chave sintética da B+tree")
	}
	rebuiltTree, err := carregarArvoreBProdutos(productPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, found := rebuiltTree.Buscar(999); found {
		t.Fatal("chave sintética reapareceu na B+tree reconstruída")
	}
	if _, found := rebuiltTree.Buscar(200); !found {
		t.Fatal("chave original foi perdida pela reconstrução da B+tree")
	}

	accessPath := filepath.Join(t.TempDir(), "acessos.dat")
	writeTestAccesses(t, accessPath, []AcessoRecord{{EventID: 1, UserID: 42, Elo: -1, Delimiter: '\n'}})
	hash, err := carregarHashAcessosUsuarios(accessPath)
	if err != nil {
		t.Fatal(err)
	}
	if !hash.Inserir(999, indices.LocalizacaoHash{Offset: 999}) {
		t.Fatal("falha ao inserir usuário sintético na Hash")
	}
	if !hash.Remover(999) {
		t.Fatal("falha ao remover usuário sintético da Hash")
	}
	rebuiltHash, err := carregarHashAcessosUsuarios(accessPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, found := rebuiltHash.Buscar(999); found {
		t.Fatal("usuário sintético reapareceu na Hash reconstruída")
	}
	if _, found := rebuiltHash.Buscar(42); !found {
		t.Fatal("usuário original foi perdido pela reconstrução da Hash")
	}
}

func TestMemoryIndexesSizes(t *testing.T) {
	mainPath := filepath.Join(t.TempDir(), "acessos.dat")
	writeTestAccesses(t, mainPath, []AcessoRecord{{EventID: 1, UserID: 42}})
	hash, err := carregarHashAcessosUsuarios(mainPath)
	if err != nil {
		t.Fatal(err)
	}
	if hash.Tamanho() != 1 {
		t.Fatalf("tamanho da hash = %d, esperado 1", hash.Tamanho())
	}
}
