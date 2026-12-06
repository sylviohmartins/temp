// Package storage verifica o espaço livre e calcula margens de segurança para operações com arquivos.
package storage

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"syscall"
)

const GiB int64 = 1 << 30

// Probe informa o espaço livre disponível para um processo sem privilégios no sistema
// de arquivos do caminho. Destinos inexistentes usam o ancestral real mais próximo.
func Probe(path string) (int64, string, error) {
	return probeWithIO(path, filepath.Abs, os.Lstat, syscall.Statfs)
}

// probeWithIO permite verificar falhas reais do sistema de arquivos sem
// depender de mounts, permissões especiais ou alterações globais no CI.
func probeWithIO(path string, absolutePath func(string) (string, error),
	lstat func(string) (os.FileInfo, error),
	statfs func(string, *syscall.Statfs_t) error,
) (int64, string, error) {
	if path == "" {
		return 0, "", errors.New("caminho do diretório de trabalho obrigatório")
	}

	absolute, err := absolutePath(path)
	if err != nil {
		return 0, "", err
	}

	cur, err := existingDirectory(absolute, lstat)
	if err != nil {
		return 0, "", err
	}

	var stat syscall.Statfs_t
	if err := statfs(cur, &stat); err != nil {
		return 0, "", err
	}

	size := int64(stat.Bsize)
	if size <= 0 || stat.Bavail > uint64(math.MaxInt64/size) {
		return 0, "", errors.New("tamanho do sistema de arquivos excede o intervalo suportado")
	}

	return int64(stat.Bavail) * size, cur, nil
}

func existingDirectory(absolute string, lstat func(string) (os.FileInfo, error)) (string, error) {
	cur := absolute
	for {
		info, err := lstat(cur)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return "", errors.New("links simbólicos não são permitidos no caminho do diretório de trabalho")
			}

			if !info.IsDir() {
				return "", errors.New("o caminho do diretório de trabalho deve indicar uma pasta")
			}

			break
		}

		if !os.IsNotExist(err) {
			return "", err
		}

		parent := filepath.Dir(cur)
		if parent == cur {
			return "", errors.New("nenhum diretório ancestral existente encontrado")
		}

		cur = parent
	}

	return cur, nil
}
