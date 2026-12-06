package stream

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// CopyExact transfere exatamente size bytes entre um leitor e um escritor.
// Respeita o contexto, permite validar cada bloco antes de gravar e retorna
// o total efetivamente escrito. Nunca fecha a origem nem o destino.
func CopyExact(ctx context.Context, destination io.Writer, source io.Reader, size int64, beforeWrite func(int64) error) (int64, error) {
	if ctx == nil || destination == nil || source == nil {
		return 0, errors.New("leitor, escritor e contexto são obrigatórios")
	}

	if size < 0 {
		return 0, errors.New("tamanho da transferência inválido")
	}

	const bufferSize = 256 * 1024

	buffer := make([]byte, bufferSize)

	var written int64
	for written < size {
		if err := ctx.Err(); err != nil {
			return written, err
		}

		take := min(int64(len(buffer)), size-written)

		n, readErr := source.Read(buffer[:int(take)])
		if n > 0 {
			nw, err := writeBlock(ctx, destination, buffer[:n], beforeWrite)

			written += nw
			if err != nil {
				return written, err
			}
		}

		if err := transferReadError(readErr, written, size); err != nil {
			return written, err
		}

		if n == 0 {
			return written, io.ErrNoProgress
		}
	}

	return written, nil
}

func writeBlock(ctx context.Context, destination io.Writer, block []byte, beforeWrite func(int64) error) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	if beforeWrite != nil {
		if err := beforeWrite(int64(len(block))); err != nil {
			return 0, err
		}
	}

	nw, err := destination.Write(block)
	if err != nil {
		return int64(nw), err
	}

	if nw != len(block) {
		return int64(nw), io.ErrShortWrite
	}

	return int64(nw), nil
}

func transferReadError(readErr error, written, size int64) error {
	if readErr != nil && written < size {
		if errors.Is(readErr, io.EOF) {
			return fmt.Errorf("origem terminou após %d de %d bytes: %w", written, size, io.ErrUnexpectedEOF)
		}

		return readErr
	}

	return nil
}
