package integridade

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

// SHA256Arquivo calcula o digest SHA-256 de um arquivo sem carregá-lo inteiro na memória.
func SHA256Arquivo(caminho string) (string, error) {
	arquivo, err := os.Open(caminho)
	if err != nil {
		return "", fmt.Errorf("abrir arquivo %s: %w", caminho, err)
	}
	defer arquivo.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, arquivo); err != nil {
		return "", fmt.Errorf("calcular SHA-256 de %s: %w", caminho, err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
