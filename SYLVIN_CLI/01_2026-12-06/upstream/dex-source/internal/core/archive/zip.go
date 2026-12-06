// Package archive oferece a escrita de arquivos compactados independente
// de fontes remotas, formatos de log e comandos da CLI.
package archive

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"time"
)

// LazyZIPEntry escreve uma entrada ZIP somente quando recebe conteúdo.
// Evita criar arquivos vazios quando filtros não selecionam nenhum byte.
type LazyZIPEntry struct {
	archive  *zip.Writer
	name     string
	modified time.Time
	digest   hash.Hash
	writer   io.Writer
	written  int64
}

// NewLazyZIPEntry prepara uma entrada, sem escrevê-la no ZIP antecipadamente.
// O chamador deve validar o nome da entrada e impedir duplicidades.
func NewLazyZIPEntry(writer *zip.Writer, name string, modified time.Time) *LazyZIPEntry {
	return &LazyZIPEntry{archive: writer, name: name, modified: modified, digest: sha256.New()}
}

// Write compacta bytes preservando o hash do conteúdo original.
func (w *LazyZIPEntry) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	if w.writer == nil {
		header := &zip.FileHeader{Name: w.name, Method: zip.Deflate}
		header.SetMode(0600)

		if !w.modified.IsZero() {
			header.Modified = w.modified
		}

		var err error

		w.writer, err = w.archive.CreateHeader(header)
		if err != nil {
			return 0, err
		}
	}

	n, err := w.writer.Write(p)

	w.written += int64(n)
	if n > 0 {
		_, _ = w.digest.Write(p[:n])
	}

	if err == nil && n != len(p) {
		return n, io.ErrShortWrite
	}

	return n, err
}

// Written informa a quantidade de bytes recebidos antes da compactação.
func (w *LazyZIPEntry) Written() int64 { return w.written }

// SHA256 retorna o hash hexadecimal dos bytes originais escritos na entrada.
func (w *LazyZIPEntry) SHA256() string { return hex.EncodeToString(w.digest.Sum(nil)) }
