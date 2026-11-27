package indices

const capacidadeInicialHash = 17

type entradaHash struct {
	chave   int
	proxima *entradaHash
}

// TabelaHash representa um índice exaustivo em memória principal.
type TabelaHash struct {
	baldes  []*entradaHash
	tamanho int
}

// Buscar procura uma chave na tabela.
func (tabela *TabelaHash) Buscar(chave int) bool {
	if len(tabela.baldes) == 0 {
		return false
	}
	for entrada := tabela.baldes[tabela.indice(chave)]; entrada != nil; entrada = entrada.proxima {
		if entrada.chave == chave {
			return true
		}
	}
	return false
}

// Inserir adiciona uma chave e retorna false se ela já estiver na tabela.
func (tabela *TabelaHash) Inserir(chave int) bool {
	if len(tabela.baldes) == 0 {
		tabela.baldes = make([]*entradaHash, capacidadeInicialHash)
	}

	indice := tabela.indice(chave)
	for entrada := tabela.baldes[indice]; entrada != nil; entrada = entrada.proxima {
		if entrada.chave == chave {
			return false
		}
	}

	tabela.baldes[indice] = &entradaHash{
		chave:   chave,
		proxima: tabela.baldes[indice],
	}
	tabela.tamanho++
	if tabela.tamanho*4 > len(tabela.baldes)*3 {
		tabela.redimensionar(len(tabela.baldes)*2 + 1)
	}
	return true
}

// Remover exclui uma chave e retorna false se ela não estiver na tabela.
func (tabela *TabelaHash) Remover(chave int) bool {
	if len(tabela.baldes) == 0 {
		return false
	}

	indice := tabela.indice(chave)
	var anterior *entradaHash
	for entrada := tabela.baldes[indice]; entrada != nil; entrada = entrada.proxima {
		if entrada.chave == chave {
			if anterior == nil {
				tabela.baldes[indice] = entrada.proxima
			} else {
				anterior.proxima = entrada.proxima
			}
			tabela.tamanho--
			return true
		}
		anterior = entrada
	}
	return false
}

// Tamanho retorna a quantidade de chaves armazenadas.
func (tabela *TabelaHash) Tamanho() int {
	return tabela.tamanho
}

func (tabela *TabelaHash) indice(chave int) int {
	return int(uint(chave) % uint(len(tabela.baldes)))
}

func (tabela *TabelaHash) redimensionar(capacidade int) {
	baldesAntigos := tabela.baldes
	tabela.baldes = make([]*entradaHash, capacidade)
	for _, inicio := range baldesAntigos {
		for entrada := inicio; entrada != nil; {
			proxima := entrada.proxima
			indice := tabela.indice(entrada.chave)
			entrada.proxima = tabela.baldes[indice]
			tabela.baldes[indice] = entrada
			entrada = proxima
		}
	}
}
