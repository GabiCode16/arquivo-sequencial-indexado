package indices

import "testing"

func TestBPTreeInsertSearchAndRemove(t *testing.T) {
	tree := &BPTree{}
	const keyCount = 1000

	for i := int64(0); i < keyCount; i++ {
		if !tree.Inserir(i, i*10) {
			t.Fatalf("falha ao inserir chave %d", i)
		}
	}
	if tree.Inserir(500, 0) {
		t.Fatal("inserção de chave duplicada deveria falhar")
	}
	for i := int64(0); i < keyCount; i++ {
		if offset, found := tree.Buscar(i); !found || offset != i*10 {
			t.Fatalf("busca da chave %d retornou (%d, %t)", i, offset, found)
		}
	}

	for i := int64(0); i < keyCount; i += 2 {
		if !tree.Remover(i) {
			t.Fatalf("falha ao remover chave %d", i)
		}
	}
	for i := int64(0); i < keyCount; i++ {
		offset, found := tree.Buscar(i)
		if i%2 == 0 {
			if found {
				t.Fatalf("chave removida %d ainda foi encontrada", i)
			}
			continue
		}
		if !found || offset != i*10 {
			t.Fatalf("chave mantida %d retornou (%d, %t)", i, offset, found)
		}
	}
}
