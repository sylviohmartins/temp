// Package remote define os contratos de leitura e escrita de arquivos remotos.
package remote

import (
	"context"
	"io"
	"time"
)

type Entry struct {
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	Size      int64     `json:"size"`
	Modified  time.Time `json:"modified,omitempty"`
	Directory bool      `json:"directory"`
	Link      bool      `json:"link,omitempty"`
}
type Client interface {
	List(ctx context.Context, directory string) ([]Entry, error)
	Open(ctx context.Context, file string, offset int64) (io.ReadCloser, error)
	Close() error
}

// WriteClient é uma capacidade opcional: a leitura nunca implica escrita.
// OpenCreate deve falhar se o destino já existir, inclusive links simbólicos.
type WriteClient interface {
	MkdirAll(ctx context.Context, directory string) error
	OpenCreate(ctx context.Context, file string) (io.WriteCloser, error)
	Remove(ctx context.Context, file string) error
}
