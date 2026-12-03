package core

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"asi/indices"
)

// CarregarArvoreBProdutos carrega o índice esparso de produtos em uma árvore B+.
func CarregarArvoreBProdutos() (*indices.BPTree, error) {
	return carregarArvoreBProdutos(ProdPath)
}

// CarregarHashAcessosUsuarios carrega um índice exaustivo de UserID para todas as localizações.
func CarregarHashAcessosUsuarios() (*indices.TabelaHash, error) {
	return carregarHashAcessosUsuarios(AcessPath)
}

func carregarHashAcessosUsuarios(caminho string) (*indices.TabelaHash, error) {
	tabela := &indices.TabelaHash{}
	if err := indexarArquivoAcessos(tabela, caminho, 0, false); err != nil {
		return nil, err
	}

	extensoes, err := filepath.Glob(caminho + "_*.ext")
	if err != nil {
		return nil, fmt.Errorf("localizar extensões de acessos: %w", err)
	}
	for _, caminhoExtensao := range extensoes {
		nomeBase := filepath.Base(caminhoExtensao)
		prefixo := filepath.Base(caminho) + "_"
		if !strings.HasPrefix(nomeBase, prefixo) || !strings.HasSuffix(nomeBase, ".ext") {
			continue
		}
		numero := strings.TrimSuffix(strings.TrimPrefix(nomeBase, prefixo), ".ext")
		bloco, err := strconv.ParseInt(numero, 10, 64)
		if err != nil {
			continue
		}
		if err := indexarArquivoAcessos(tabela, caminhoExtensao, bloco, true); err != nil {
			return nil, err
		}
	}
	return tabela, nil
}

func indexarArquivoAcessos(tabela *indices.TabelaHash, caminho string, bloco int64, emExtensao bool) error {
	dados, err := AbrirArquivo(caminho, ModR, false)
	if err != nil {
		return fmt.Errorf("abrir arquivo de acessos %s: %w", caminho, err)
	}
	defer dados.Close()

	tamanho := ObterTamanhoArquivo(dados)
	if tamanho < 0 || tamanho%AcessSize != 0 {
		return fmt.Errorf("tamanho do arquivo de acessos %s inválido", caminho)
	}

	for offset := int64(0); offset < tamanho; offset += AcessSize {
		acesso, err := LerLinhaAcesso(dados.Reader())
		if err != nil {
			return fmt.Errorf("ler acesso em %s no offset %d: %w", caminho, offset, err)
		}
		if !acesso.Excluido {
			tabela.Inserir(acesso.UserID, indices.LocalizacaoHash{
				Offset:     offset,
				Bloco:      bloco,
				EmExtensao: emExtensao,
			})
		}
	}
	return nil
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
