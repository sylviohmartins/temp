package sshfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"dex/internal/providers/remote"
)

// MkdirAll cria apenas subpastas dentro das raízes aprovadas para publicação.
// Não acompanha links simbólicos para evitar desvios de caminho.
func (c *Client) MkdirAll(ctx context.Context, directory string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	root, err := remote.MostSpecificRoot(c.roots, directory)
	if err != nil {
		return err
	}

	absolute := path.Clean(directory)

	if err := c.canonicalAllowed(root); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	rel := strings.TrimPrefix(strings.TrimPrefix(absolute, root), "/")
	current := root

	for _, component := range strings.Split(rel, "/") {
		if component == "" {
			continue
		}

		if err := ctx.Err(); err != nil {
			return err
		}

		if !remote.ValidEntryName(component) {
			return errors.New("nome de diretório remoto inválido")
		}

		current = path.Join(current, component)

		if err := c.ensureDirectory(ctx, current); err != nil {
			return err
		}
	}

	return ctx.Err()
}

// OpenCreate jamais trunca nem sobrescreve arquivos existentes.
func (c *Client) OpenCreate(ctx context.Context, filename string) (io.WriteCloser, error) {
	return c.openCreateWithMode(ctx, filename, c.sftp.Chmod)
}

// openCreateWithMode mantém criação e remoção no SFTP real, mas permite
// reproduzir uma revogação de permissão entre O_EXCL e chmod.
func (c *Client) openCreateWithMode(ctx context.Context, filename string, chmod func(string, os.FileMode) error) (io.WriteCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err := remote.CheckAllowedPath(c.roots, filename); err != nil {
		return nil, err
	}

	if err := c.canonicalAllowed(path.Dir(filename)); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if !remote.ValidEntryName(path.Base(filename)) {
		return nil, errors.New("nome de arquivo remoto inválido")
	}

	if _, err := c.sftp.Lstat(filename); err == nil {
		return nil, fmt.Errorf("destino remoto já existe: %s", filename)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	file, err := c.sftp.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return nil, fmt.Errorf("não foi possível criar arquivo remoto sem sobrescrever: %w", err)
	}

	// Depois de O_EXCL, somente este descritor pertence à operação.
	// Fechar e remover o arquivo recém-criado não depende do contexto,
	// que pode ter sido cancelado enquanto o servidor respondia.
	cleanup := func(cause error) (io.WriteCloser, error) {
		return c.cleanupPartial(file, filename, cause)
	}
	if err := ctx.Err(); err != nil {
		return cleanup(err)
	}

	if err := chmod(filename, 0600); err != nil {
		return cleanup(err)
	}

	if err := ctx.Err(); err != nil {
		return cleanup(err)
	}

	return file, nil
}

// Remove é utilizado somente para limpar a publicação criada pela operação em falha.
func (c *Client) Remove(ctx context.Context, filename string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := remote.CheckAllowedPath(c.roots, filename); err != nil {
		return err
	}

	if err := c.canonicalAllowed(path.Dir(filename)); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	return c.sftp.Remove(filename)
}

func (c *Client) ensureDirectory(ctx context.Context, current string) error {
	info, err := c.sftp.Lstat(current)
	if errors.Is(err, os.ErrNotExist) {
		if err = c.sftp.Mkdir(current); err != nil {
			return fmt.Errorf("sem permissão para criar %s: %w", current, err)
		}

		if err := ctx.Err(); err != nil {
			return err
		}

		info, err = c.sftp.Lstat(current)
	}

	if err != nil {
		return err
	}

	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("componente remoto não é um diretório seguro: %s", current)
	}

	if err := c.canonicalAllowed(current); err != nil {
		return err
	}

	return nil
}

func (c *Client) cleanupPartial(file io.Closer, filename string, cause error) (io.WriteCloser, error) {
	closeErr := file.Close()
	removeErr := c.sftp.Remove(filename)

	if closeErr != nil {
		closeErr = fmt.Errorf("falha ao fechar arquivo SFTP parcial: %w", closeErr)
	}

	if removeErr != nil {
		removeErr = fmt.Errorf("falha ao remover arquivo SFTP parcial %s: %w", filename, removeErr)
	}

	return nil, errors.Join(cause, closeErr, removeErr)
}
