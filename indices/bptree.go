package indices

const ordem = 128

type nodoBPTree struct {
	tamanho int
	chaves  [2 * ordem]int64
	offsets [2 * ordem]int64
	filhos  [2*ordem + 1]*nodoBPTree
	pai     *nodoBPTree
}

// BPTree representa uma árvore B+ mantida em memória principal.
type BPTree struct {
	raiz *nodoBPTree
}

func novoNodo() *nodoBPTree {
	return &nodoBPTree{}
}

func contemChave(no *nodoBPTree, chave int64) (int64, bool) {
	for i := 0; no != nil && i < no.tamanho; i++ {
		if no.chaves[i] == chave {
			return no.offsets[i], true
		}
	}
	return 0, false
}

// Buscar procura uma chave e retorna seu offset no arquivo de dados.
func (arvore *BPTree) Buscar(chave int64) (int64, bool) {
	no := arvore.raiz

	for no != nil && no.filhos[0] != nil {
		i := 0
		for i < no.tamanho && no.chaves[i] <= chave {
			i++
		}
		no = no.filhos[i]
	}
	return contemChave(no, chave)
}

// Inserir adiciona uma chave e seu offset; retorna false se ela já existir.
func (arvore *BPTree) Inserir(chave, offset int64) bool {
	if _, existe := arvore.Buscar(chave); existe {
		return false
	}

	no := arvore.raiz
	if no == nil {
		arvore.raiz = novoNodo()
		arvore.raiz.tamanho = 1
		arvore.raiz.chaves[0] = chave
		arvore.raiz.offsets[0] = offset
		return true
	}

	for no.filhos[0] != nil {
		i := 0
		for i < no.tamanho && no.chaves[i] <= chave {
			i++
		}
		no = no.filhos[i]
	}

	if no.tamanho == 2*ordem {
		arvore.dividirNodo(no, chave, offset, nil)
		return true
	}

	i := 0
	for i < no.tamanho && no.chaves[i] < chave {
		i++
	}
	for j := no.tamanho; j > i; j-- {
		no.chaves[j] = no.chaves[j-1]
		no.offsets[j] = no.offsets[j-1]
	}
	no.chaves[i] = chave
	no.offsets[i] = offset
	no.tamanho++
	return true
}

func (arvore *BPTree) dividirNodo(no *nodoBPTree, chave, offset int64, extra *nodoBPTree) {
	var chaves [2*ordem + 1]int64
	var offsets [2*ordem + 1]int64
	var filhos [2*ordem + 2]*nodoBPTree

	for i := 0; i < no.tamanho; i++ {
		chaves[i] = no.chaves[i]
		offsets[i] = no.offsets[i]
	}
	for i := 0; i <= no.tamanho; i++ {
		filhos[i] = no.filhos[i]
	}

	i := no.tamanho - 1
	for i >= 0 && chaves[i] > chave {
		chaves[i+1] = chaves[i]
		offsets[i+1] = offsets[i]
		filhos[i+2] = filhos[i+1]
		i--
	}
	chaves[i+1] = chave
	offsets[i+1] = offset
	filhos[i+2] = extra

	eFolha := no.filhos[0] == nil
	novo := novoNodo()
	chavePromovida := chaves[ordem]

	no.tamanho = ordem
	no.filhos = [2*ordem + 1]*nodoBPTree{}
	for i := 0; i < ordem; i++ {
		no.chaves[i] = chaves[i]
		no.offsets[i] = offsets[i]
		no.filhos[i] = filhos[i]
	}
	no.filhos[ordem] = filhos[ordem]

	if eFolha {
		novo.tamanho = ordem + 1
		for i := 0; i <= ordem; i++ {
			novo.chaves[i] = chaves[ordem+i]
			novo.offsets[i] = offsets[ordem+i]
			novo.filhos[i] = filhos[ordem+i]
		}
		novo.filhos[ordem+1] = filhos[2*ordem+1]
	} else {
		novo.tamanho = ordem
		for i := 0; i < ordem; i++ {
			novo.chaves[i] = chaves[ordem+i+1]
			novo.filhos[i] = filhos[ordem+i+1]
		}
		novo.filhos[ordem] = filhos[2*ordem+1]
	}

	for i := 0; i <= no.tamanho; i++ {
		if no.filhos[i] != nil {
			no.filhos[i].pai = no
		}
	}
	for i := 0; i <= novo.tamanho; i++ {
		if novo.filhos[i] != nil {
			novo.filhos[i].pai = novo
		}
	}

	novo.pai = no.pai
	pai := no.pai

	if pai == nil {
		pai = novoNodo()
		pai.chaves[0] = chavePromovida
		pai.tamanho = 1
		pai.filhos[0] = no
		pai.filhos[1] = novo
		no.pai = pai
		novo.pai = pai
		arvore.raiz = pai
	} else if pai.tamanho == 2*ordem {
		arvore.dividirNodo(pai, chavePromovida, 0, novo)
	} else {
		i := pai.tamanho - 1
		for i >= 0 && pai.chaves[i] > chavePromovida {
			pai.chaves[i+1] = pai.chaves[i]
			pai.filhos[i+2] = pai.filhos[i+1]
			i--
		}
		pai.chaves[i+1] = chavePromovida
		pai.filhos[i+2] = novo
		pai.tamanho++
	}
}

// Remover exclui uma chave e seu offset da árvore.
func (arvore *BPTree) Remover(chave int64) bool {
	no := arvore.raiz

	for no != nil && no.filhos[0] != nil {
		i := 0
		for i < no.tamanho && no.chaves[i] <= chave {
			i++
		}
		no = no.filhos[i]
	}
	if _, existe := contemChave(no, chave); !existe {
		return false
	}

	i := 0
	for i < no.tamanho && no.chaves[i] != chave {
		i++
	}
	for j := i; j < no.tamanho-1; j++ {
		no.chaves[j] = no.chaves[j+1]
		no.offsets[j] = no.offsets[j+1]
	}
	no.tamanho--
	if i == 0 && no.tamanho > 0 {
		arvore.atualizarSeparadores(no)
	}
	arvore.rebalancear(no)
	return true
}

func (arvore *BPTree) atualizarSeparadores(no *nodoBPTree) {
	chave := no.chaves[0]
	filho := no
	for pai := no.pai; pai != nil; pai = pai.pai {
		indice := 0
		for indice <= pai.tamanho && pai.filhos[indice] != filho {
			indice++
		}
		if indice > 0 {
			pai.chaves[indice-1] = chave
			return
		}
		filho = pai
	}
}

func (arvore *BPTree) rebalancear(no *nodoBPTree) {
	if no == nil || no.tamanho >= ordem {
		return
	}

	pai := no.pai
	if pai == nil {
		if no.tamanho == 0 {
			arvore.raiz = no.filhos[0]

			if arvore.raiz != nil {
				arvore.raiz.pai = nil
			}
		}
		return
	}

	i := 0
	for i <= pai.tamanho && pai.filhos[i] != no {
		i++
	}

	var esquerda, direita *nodoBPTree
	var posicaoPai int

	if i == 0 {
		esquerda = no
		direita = pai.filhos[i+1]
		posicaoPai = i
	} else {
		direita = no
		esquerda = pai.filhos[i-1]
		posicaoPai = i - 1
	}

	if esquerda.tamanho > ordem {
		for i := direita.tamanho; i > 0; i-- {
			direita.chaves[i] = direita.chaves[i-1]
			direita.offsets[i] = direita.offsets[i-1]
			direita.filhos[i+1] = direita.filhos[i]
		}
		direita.filhos[1] = direita.filhos[0]
		if direita.filhos[0] == nil {
			direita.chaves[0] = esquerda.chaves[esquerda.tamanho-1]
			direita.offsets[0] = esquerda.offsets[esquerda.tamanho-1]
		} else {
			direita.chaves[0] = pai.chaves[posicaoPai]
		}
		direita.filhos[0] = esquerda.filhos[esquerda.tamanho]

		if direita.filhos[0] != nil {
			direita.filhos[0].pai = direita
		}

		direita.tamanho++
		esquerda.filhos[esquerda.tamanho] = nil
		esquerda.tamanho--

		for direita.filhos[0] != nil {
			direita = direita.filhos[0]
		}

		pai.chaves[posicaoPai] = direita.chaves[0]

	} else if direita.tamanho > ordem {
		if direita.filhos[0] == nil {
			esquerda.chaves[esquerda.tamanho] = direita.chaves[0]
			esquerda.offsets[esquerda.tamanho] = direita.offsets[0]
		} else {
			esquerda.chaves[esquerda.tamanho] = pai.chaves[posicaoPai]
		}
		esquerda.filhos[esquerda.tamanho+1] = direita.filhos[0]

		if esquerda.filhos[esquerda.tamanho+1] != nil {
			esquerda.filhos[esquerda.tamanho+1].pai = esquerda
		}
		esquerda.tamanho++

		for i = 0; i < direita.tamanho-1; i++ {
			direita.chaves[i] = direita.chaves[i+1]
			direita.offsets[i] = direita.offsets[i+1]
			direita.filhos[i] = direita.filhos[i+1]
		}

		direita.filhos[i] = direita.filhos[i+1]
		direita.filhos[direita.tamanho] = nil
		direita.tamanho--

		for direita.filhos[0] != nil {
			direita = direita.filhos[0]
		}

		pai.chaves[posicaoPai] = direita.chaves[0]

	} else {
		eFolha := esquerda.filhos[0] == nil

		if !eFolha {
			esquerda.chaves[esquerda.tamanho] = pai.chaves[posicaoPai]
			esquerda.tamanho++
		}

		for i = 0; i < direita.tamanho; i++ {
			esquerda.chaves[esquerda.tamanho] = direita.chaves[i]
			if eFolha {
				esquerda.offsets[esquerda.tamanho] = direita.offsets[i]
			}
			esquerda.filhos[esquerda.tamanho] = direita.filhos[i]

			if esquerda.filhos[esquerda.tamanho] != nil {
				esquerda.filhos[esquerda.tamanho].pai = esquerda
			}
			esquerda.tamanho++
		}

		esquerda.filhos[esquerda.tamanho] = direita.filhos[i]

		if esquerda.filhos[esquerda.tamanho] != nil {
			esquerda.filhos[esquerda.tamanho].pai = esquerda
		}

		for i := posicaoPai; i < pai.tamanho-1; i++ {
			pai.chaves[i] = pai.chaves[i+1]
			pai.filhos[i+1] = pai.filhos[i+2]
		}
		pai.filhos[pai.tamanho] = nil
		pai.tamanho--
	}

	arvore.rebalancear(pai)
}
