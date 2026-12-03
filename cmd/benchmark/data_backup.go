package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"asi/core"
)

type dataFilesBackup struct {
	directory string
	paths     []string
}

func backupDataFiles() (*dataFilesBackup, error) {
	paths := []string{core.ProdPath, core.AcessPath, core.ProdIdxPath, core.AcessIdxPath}
	for _, base := range []string{core.ProdPath, core.AcessPath} {
		extensions, err := filepath.Glob(base + "_*.ext")
		if err != nil {
			return nil, fmt.Errorf("localizar extensões de %s: %w", base, err)
		}
		paths = append(paths, extensions...)
	}

	directory, err := os.MkdirTemp("", "asi-benchmark-backup-")
	if err != nil {
		return nil, fmt.Errorf("criar cópia de segurança temporária: %w", err)
	}
	backup := &dataFilesBackup{directory: directory, paths: paths}
	for index, path := range paths {
		if err := copyFile(path, filepath.Join(directory, fmt.Sprintf("%d", index))); err != nil {
			os.RemoveAll(directory)
			return nil, fmt.Errorf("salvar cópia de segurança de %s: %w", path, err)
		}
	}
	return backup, nil
}

func (backup *dataFilesBackup) restore() error {
	for _, path := range []string{core.ProdPath, core.AcessPath, core.ProdIdxPath, core.AcessIdxPath} {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remover arquivo atualizado %s: %w", path, err)
		}
	}
	for _, base := range []string{core.ProdPath, core.AcessPath} {
		extensions, err := filepath.Glob(base + "_*.ext")
		if err != nil {
			return fmt.Errorf("localizar extensões atualizadas de %s: %w", base, err)
		}
		for _, path := range extensions {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remover extensão atualizada %s: %w", path, err)
			}
		}
	}

	for index, path := range backup.paths {
		if err := copyFile(filepath.Join(backup.directory, fmt.Sprintf("%d", index)), path); err != nil {
			return fmt.Errorf("restaurar arquivo original %s: %w", path, err)
		}
	}
	return nil
}

func (backup *dataFilesBackup) discard() error {
	return os.RemoveAll(backup.directory)
}

func copyFile(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()

	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return err
	}
	output, err := os.Create(destination)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	return nil
}
