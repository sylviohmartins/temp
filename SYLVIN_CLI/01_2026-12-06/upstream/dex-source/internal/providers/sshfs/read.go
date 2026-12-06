package sshfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"

	"dex/internal/providers/remote"
)

func (c *Client) List(ctx context.Context, directory string) ([]remote.Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err := c.canonicalAllowed(directory); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	items, err := c.sftp.ReadDirContext(ctx, directory)
	if cancelErr := ctx.Err(); cancelErr != nil {
		return nil, cancelErr
	}

	if err != nil {
		return nil, fmt.Errorf("falha na listagem SFTP: %w", err)
	}

	results := make([]remote.Entry, 0, len(items))
	for _, info := range items {
		if !remote.ValidEntryName(info.Name()) {
			continue
		}

		results = append(results, remote.Entry{
			Name: info.Name(), Path: path.Join(directory, info.Name()), Size: info.Size(),
			Modified: info.ModTime(), Directory: info.IsDir(),
			Link: info.Mode()&os.ModeSymlink != 0,
		})
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return results, nil
}
func (c *Client) Open(ctx context.Context, file string, offset int64) (io.ReadCloser, error) {
	if offset < 0 {
		return nil, errors.New("deslocamento de arquivo negativo")
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err := c.canonicalAllowed(file); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	info, err := c.sftp.Lstat(file)
	if err != nil {
		return nil, fmt.Errorf("falha ao consultar metadados SFTP: %w", err)
	}

	if !info.Mode().IsRegular() {
		return nil, errors.New("origem SFTP não é um arquivo regular")
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	f, err := c.sftp.Open(file)
	if err != nil {
		if cancelErr := ctx.Err(); cancelErr != nil {
			return nil, cancelErr
		}

		return nil, fmt.Errorf("falha ao abrir arquivo SFTP: %w", err)
	}

	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return nil, errors.Join(err, f.Close())
		}
	}

	if err := ctx.Err(); err != nil {
		// A abertura consumiu um descritor; cancelamento não deve entregá-lo
		// ao chamador nem ocultar uma falha ao fechá-lo.
		return nil, errors.Join(err, f.Close())
	}

	return f, nil
}
