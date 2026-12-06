package ftpfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"path"

	"github.com/jlaffaye/ftp"

	"dex/internal/providers/remote"
)

func (c *Client) List(ctx context.Context, directory string) ([]remote.Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err := c.checkSymlinkParents(ctx, directory, true); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	items, err := c.conn.List(directory)

	if cancelErr := ctx.Err(); cancelErr != nil {
		return nil, cancelErr
	}

	if err != nil {
		return nil, fmt.Errorf("falha na listagem de diretório FTP: %w", err)
	}

	result, err := convertFTPEntries(directory, items)
	if err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

// convertFTPEntries não confia em nomes, tipos ou tamanhos enviados pelo
// servidor. A conversão independente da rede permite validar inclusive
// metadados que alguns servidores FTP anunciam incorretamente.
func convertFTPEntries(directory string, items []*ftp.Entry) ([]remote.Entry, error) {
	result := make([]remote.Entry, 0, len(items))
	for _, item := range items {
		if item == nil || !remote.ValidEntryName(item.Name) {
			continue
		}

		if item.Size > math.MaxInt64 {
			return nil, errors.New("tamanho do arquivo remoto excede o limite suportado")
		}

		result = append(result, remote.Entry{
			Name: item.Name, Path: path.Join(directory, item.Name),
			Size: int64(item.Size), Modified: item.Time,
			Directory: item.Type == ftp.EntryTypeFolder,
			Link:      item.Type == ftp.EntryTypeLink,
		})
	}

	return result, nil
}
func (c *Client) Open(ctx context.Context, file string, offset int64) (io.ReadCloser, error) {
	if offset < 0 {
		return nil, errors.New("deslocamento negativo")
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err := c.checkSymlinkParents(ctx, file, false); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var (
		r   *ftp.Response
		err error
	)
	if offset == 0 {
		r, err = c.conn.Retr(file)
	} else {
		r, err = c.conn.RetrFrom(file, uint64(offset))
	}

	if err != nil {
		if cancelErr := ctx.Err(); cancelErr != nil {
			return nil, cancelErr
		}

		return nil, fmt.Errorf("falha na leitura do arquivo FTP: %w", err)
	}

	if err := ctx.Err(); err != nil {
		if closeErr := r.Close(); closeErr != nil {
			return nil, errors.Join(err, fmt.Errorf("falha ao fechar leitura FTP cancelada: %w", closeErr))
		}

		return nil, err
	}

	return r, nil
}
