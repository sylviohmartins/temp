package files

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// AtomicOptions define a substituição de um arquivo no mesmo diretório.
// Mode nil mantém as permissões privadas de os.CreateTemp.
// Sync confirma os dados antes da publicação, sem sincronizar o diretório.
type AtomicOptions struct {
	Pattern string
	Label   string
	Mode    *os.FileMode
	Sync    bool
}

type atomicFile interface {
	io.Writer
	Name() string
	Chmod(os.FileMode) error
	Sync() error
	Close() error
}

type atomicIO struct {
	createTemp func(string, string) (atomicFile, error)
	rename     func(string, string) error
	remove     func(string) error
}

// ReplaceAtomic escreve em um temporário e substitui o destino somente após
// gravação e fechamento bem-sucedidos. O diretório pai deve existir.
// A função de escrita não deve fechar o descritor. Não substitui a autorização
// de caminhos nem oferece garantias de atomicidade além de os.Rename.
func ReplaceAtomic(destination string, options AtomicOptions, write func(io.Writer) error) error {
	return replaceAtomic(destination, options, write, atomicIO{
		createTemp: func(dir, pattern string) (atomicFile, error) {
			return os.CreateTemp(dir, pattern)
		},
		rename: os.Rename,
		remove: os.Remove,
	})
}

func replaceAtomic(destination string, options AtomicOptions, write func(io.Writer) error, ops atomicIO) (resultErr error) {
	file, err := ops.createTemp(filepath.Dir(destination), options.Pattern)
	if err != nil {
		return fmt.Errorf("create %s: %w", options.Label, err)
	}

	name := file.Name()

	closed, published := false, false
	defer func() {
		resultErr = cleanupAtomic(file, name, options.Label, ops, closed, published, resultErr)
	}()

	if options.Mode != nil {
		if err := file.Chmod(*options.Mode); err != nil {
			return fmt.Errorf("chmod %s: %w", options.Label, err)
		}
	}

	if err := write(file); err != nil {
		return err
	}

	closed = true

	if err := closeAtomic(file, options); err != nil {
		return err
	}

	if err := ops.rename(name, destination); err != nil {
		return fmt.Errorf("publish %s: %w", options.Label, err)
	}

	published = true

	return nil
}

func closeAtomic(file atomicFile, options AtomicOptions) error {
	if options.Sync {
		if err := SyncAndClose(file); err != nil {
			return fmt.Errorf("sync and close %s: %w", options.Label, err)
		}
	} else if err := file.Close(); err != nil {
		return fmt.Errorf("close %s: %w", options.Label, err)
	}

	return nil
}

func cleanupAtomic(file atomicFile, name, label string, ops atomicIO, closed, published bool, resultErr error) error {
	if !closed {
		if err := file.Close(); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("close %s: %w", label, err))
		}
	}

	if !published {
		if err := ops.remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			resultErr = errors.Join(resultErr, fmt.Errorf("remove %s: %w", label, err))
		}
	}

	return resultErr
}
