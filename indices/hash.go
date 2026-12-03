package indices

const capacidadeInicialHash = 17

type LocalizacaoHash struct {
	Offset     int64
	Bloco      int64
	EmExtensao bool
}

type entradaHash struct {
	chave        int64
	localizacoes []LocalizacaoHash
	proxima      *entradaHash
}

// TabelaHash representa um índice exaustivo em memória principal.
type TabelaHash struct {
	baldes  []*entradaHash
	tamanho int
}

// Buscar retorna todas as localizações associadas a uma chave.
func (tabela *TabelaHash) Buscar(chave int64) ([]LocalizacaoHash, bool) {
	if len(tabela.baldes) == 0 {
		return nil, false
	}
	for entrada := tabela.baldes[tabela.indice(chave)]; entrada != nil; entrada = entrada.proxima {
		if entrada.chave == chave {
			return append([]LocalizacaoHash(nil), entrada.localizacoes...), true
		}
	}
	return nil, false
}

// Inserir adiciona uma localização à chave. Retorna false se a localização já existir.
func (tabela *TabelaHash) Inserir(chave int64, localizacao LocalizacaoHash) bool {
	if len(tabela.baldes) == 0 {
		tabela.baldes = make([]*entradaHash, capacidadeInicialHash)
	}

	indice := tabela.indice(chave)
	for entrada := tabela.baldes[indice]; entrada != nil; entrada = entrada.proxima {
		if entrada.chave == chave {
			for _, existente := range entrada.localizacoes {
				if existente == localizacao {
					return false
				}
			}
			entrada.localizacoes = append(entrada.localizacoes, localizacao)
			return true
		}
	}

	tabela.baldes[indice] = &entradaHash{
		chave:        chave,
		localizacoes: []LocalizacaoHash{localizacao},
		proxima:      tabela.baldes[indice],
	}
	tabela.tamanho++
	if tabela.tamanho*4 > len(tabela.baldes)*3 {
		tabela.redimensionar(len(tabela.baldes)*2 + 1)
	}
	return true
}

// Remover exclui uma chave e seu offset; retorna false se ela não estiver na tabela.
func (tabela *TabelaHash) Remover(chave int64) bool {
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

func (tabela *TabelaHash) indice(chave int64) int {
	return int(uint64(chave) % uint64(len(tabela.baldes)))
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
