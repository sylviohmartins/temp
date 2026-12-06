// Package files reúne operações locais de arquivos independentes dos comandos da CLI.
package files

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MkdirAllSafe cria diretórios privados e recusa componentes existentes que sejam
// links simbólicos ou arquivos. Essa verificação não substitui proteções
// contra alterações concorrentes do sistema de arquivos por outros processos.
func MkdirAllSafe(dir string) error {
	return mkdirAllSafeWithIO(dir, os.Lstat, os.Mkdir)
}

// ValidPathComponent verifica se um nome representa somente um componente
// local, sem separadores, travessia, bytes NUL ou quebras de linha.
// Não faz regras de identidade de domínio nem normaliza o caminho recebido.
func ValidPathComponent(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00\r\n")
}

// PublishExclusive publica um arquivo temporário no destino sem sobrescrevê-lo.
// A origem deve estar no mesmo sistema de arquivos do destino, já sincronizada
// e com acesso restrito. Quem chama permanece responsável por remover a origem.
func PublishExclusive(source, destination string) error {
	if err := os.Link(source, destination); err != nil {
		return fmt.Errorf("não foi possível publicar sem sobrescrever %s: %w", destination, err)
	}

	return nil
}

// mkdirAllSafeWithIO verifica a segurança também quando outro processo cria
// o diretório entre a inspeção e Mkdir. Injeções de I/O são usadas nos testes
// para reproduzir essa concorrência sem alterar arquivos de outros processos.
func mkdirAllSafeWithIO(dir string, lstat func(string) (os.FileInfo, error), mkdir func(string, os.FileMode) error) error {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return err
	}

	cursor := string(filepath.Separator)

	parts := strings.Split(strings.TrimPrefix(filepath.Clean(absolute), string(filepath.Separator)), string(filepath.Separator))
	for _, part := range parts {
		if part == "" {
			continue
		}

		cursor = filepath.Join(cursor, part)

		info, err := lstat(cursor)
		if os.IsNotExist(err) {
			if err := mkdir(cursor, 0700); err != nil && !os.IsExist(err) {
				return err
			}

			info, err = lstat(cursor)
		}

		if err != nil {
			return err
		}

		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("componente do diretório não é seguro: %s", cursor)
		}
	}

	return nil
}
