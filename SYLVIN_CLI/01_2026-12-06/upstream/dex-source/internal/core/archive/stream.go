package archive

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"time"

	"dex/internal/core/stream"
)

// ZIPWriter compacta entradas em fluxo, limita os bytes do pacote
// e calcula a integridade do ZIP físico, independentemente do conteúdo.
type ZIPWriter struct {
	writer  *zip.Writer
	limited *stream.LimitedWriter
	digest  hash.Hash
}

// NewZIPWriter prepara a compactação sem assumir a propriedade do destino.
// O chamador continua responsável pelo fechamento, publicação e descarte
// do arquivo ou conexão usados para armazenar o ZIP.
func NewZIPWriter(ctx context.Context, dst io.Writer, maxBytes int64, beforeWrite func(int64) error) *ZIPWriter {
	digest := sha256.New()
	limited := stream.NewLimitedWriter(ctx, io.MultiWriter(dst, digest), maxBytes, beforeWrite)

	return &ZIPWriter{writer: zip.NewWriter(limited), limited: limited, digest: digest}
}

// NewEntry prepara uma entrada que só será escrita ao receber conteúdo.
// O chamador valida o nome e a unicidade das entradas.
func (w *ZIPWriter) NewEntry(name string, modified time.Time) *LazyZIPEntry {
	return NewLazyZIPEntry(w.writer, name, modified)
}

// Close finaliza o diretório central; não fecha o destino subjacente.
func (w *ZIPWriter) Close() error {
	return w.writer.Close()
}

// Written retorna os bytes físicos do ZIP, incluindo o diretório central
// depois de um Close bem-sucedido.
func (w *ZIPWriter) Written() int64 {
	return w.limited.Written()
}

// SHA256 retorna o hash dos bytes físicos confirmados pelo destino.
func (w *ZIPWriter) SHA256() string {
	return hex.EncodeToString(w.digest.Sum(nil))
}
