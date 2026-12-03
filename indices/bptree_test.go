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

func TestBPTreeStressSplitsAndRemoval(t *testing.T) {
	tree := &BPTree{}
	const keyCount = 5000

	for i := int64(keyCount - 1); i >= 0; i-- {
		if !tree.Inserir(i, i*20) {
			t.Fatalf("falha ao inserir chave %d", i)
		}
	}
	for i := int64(0); i < keyCount; i++ {
		offset, found := tree.Buscar(i)
		if !found || offset != i*20 {
			t.Fatalf("chave %d retornou (%d, %t) após divisões", i, offset, found)
		}
	}

	for i := int64(0); i < keyCount; i += 3 {
		if !tree.Remover(i) {
			t.Fatalf("falha ao remover chave %d", i)
		}
	}
	if tree.Remover(-1) {
		t.Fatal("remoção de chave inexistente deveria falhar")
	}
	for i := int64(0); i < keyCount; i++ {
		_, found := tree.Buscar(i)
		if i%3 == 0 && found {
			t.Fatalf("chave removida %d ainda foi encontrada", i)
		}
		if i%3 != 0 && !found {
			t.Fatalf("chave mantida %d não foi encontrada", i)
		}
	}
}
