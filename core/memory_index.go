package core

import (
	"fmt"

	"asi/indices"
)

// CarregarArvoreBProdutos carrega o índice esparso de produtos em uma árvore B+.
func CarregarArvoreBProdutos() (*indices.BPTree, error) {
	return carregarArvoreBProdutos(ProdPath)
}

func carregarArvoreBProdutos(caminho string) (*indices.BPTree, error) {
	dados, err := AbrirArquivo(caminho, ModR, false)
	if err != nil {
		return nil, fmt.Errorf("abrir arquivo de produtos: %w", err)
	}
	defer dados.Close()

	tamanho := ObterTamanhoArquivo(dados)
	if tamanho < 0 || tamanho%ProdSize != 0 {
		return nil, fmt.Errorf("tamanho do arquivo de produtos inválido")
	}

	arvore := &indices.BPTree{}
	for offset := int64(0); offset < tamanho; offset += BlockSize * ProdSize {
		if _, err := SeekStart(dados, offset); err != nil {
			return nil, fmt.Errorf("posicionar produto no offset %d: %w", offset, err)
		}
		produto, err := LerLinhaProduto(dados.Reader())
		if err != nil {
			return nil, fmt.Errorf("ler produto no offset %d: %w", offset, err)
		}
		if !arvore.Inserir(produto.ProductID, offset) {
			return nil, fmt.Errorf("chave de produto duplicada %d no offset %d", produto.ProductID, offset)
		}
	}
	return arvore, nil
}
