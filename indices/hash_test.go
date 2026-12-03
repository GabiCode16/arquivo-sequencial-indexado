package indices

import "testing"

func TestTabelaHashInsertSearchDuplicateRemove(t *testing.T) {
	hash := &TabelaHash{}
	first := LocalizacaoHash{Offset: 10, Bloco: 0}
	second := LocalizacaoHash{Offset: 20, Bloco: 2, EmExtensao: true}

	if !hash.Inserir(42, first) {
		t.Fatal("falha ao inserir a primeira localização")
	}
	if !hash.Inserir(42, second) {
		t.Fatal("falha ao inserir a segunda localização da mesma chave")
	}
	if hash.Inserir(42, first) {
		t.Fatal("localização duplicada deveria falhar")
	}

	locations, found := hash.Buscar(42)
	if !found {
		t.Fatal("chave não encontrada")
	}
	if len(locations) != 2 {
		t.Fatalf("quantidade de localizações = %d, esperado 2", len(locations))
	}
	locations[0] = LocalizacaoHash{Offset: -1}
	again, found := hash.Buscar(42)
	if !found || again[0].Offset == -1 {
		t.Fatal("Buscar não deve expor o estado interno por meio do slice retornado")
	}

	if !hash.Remover(42) {
		t.Fatal("falha ao remover a chave")
	}
	if hash.Remover(42) {
		t.Fatal("remoção duplicada deveria falhar")
	}
	if _, found := hash.Buscar(42); found {
		t.Fatal("chave removida ainda foi encontrada")
	}
	if hash.Tamanho() != 0 {
		t.Fatalf("tamanho = %d, esperado 0", hash.Tamanho())
	}
}

func TestTabelaHashResizePreservesAllKeys(t *testing.T) {
	hash := &TabelaHash{}
	const keyCount = 100

	for i := int64(1); i <= keyCount; i++ {
		if !hash.Inserir(i, LocalizacaoHash{Offset: i * 70}) {
			t.Fatalf("falha ao inserir chave %d", i)
		}
	}
	if hash.Tamanho() != keyCount {
		t.Fatalf("tamanho = %d, esperado %d", hash.Tamanho(), keyCount)
	}
	if len(hash.baldes) <= capacidadeInicialHash {
		t.Fatalf("hash não foi redimensionado: capacidade = %d", len(hash.baldes))
	}

	for i := int64(1); i <= keyCount; i++ {
		locations, found := hash.Buscar(i)
		if !found || len(locations) != 1 || locations[0].Offset != i*70 {
			t.Fatalf("chave %d foi perdida ou retornada incorretamente", i)
		}
	}
}

func TestTabelaHashEmptyOperations(t *testing.T) {
	hash := &TabelaHash{}
	if hash.Remover(1) {
		t.Fatal("remover em hash vazio deveria falhar")
	}
	if locations, found := hash.Buscar(1); found || locations != nil {
		t.Fatal("buscar em hash vazio deveria falhar")
	}
}
