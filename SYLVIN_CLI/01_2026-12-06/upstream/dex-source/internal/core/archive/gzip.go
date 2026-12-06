package archive

import (
	"compress/gzip"
	"io"
	"strings"
)

// OpenMaybeGZIP abre um fluxo gzip pela extensão do nome, sem assumir
// propriedade do leitor original. Quem chama fecha apenas o descompressor
// retornado (quando houver) e continua responsável pelo leitor de origem.
func OpenMaybeGZIP(name string, source io.Reader) (io.Reader, io.Closer, error) {
	if !strings.HasSuffix(strings.ToLower(name), ".gz") {
		return source, nil, nil
	}

	reader, err := gzip.NewReader(source)
	if err != nil {
		return nil, nil, err
	}

	return reader, reader, nil
}
