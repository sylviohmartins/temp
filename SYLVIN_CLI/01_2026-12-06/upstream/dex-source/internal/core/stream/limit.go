// Package stream oferece operações de transferência de bytes sem conhecer
// provedores, formatos de logs ou contratos de comandos.
package stream

import (
	"context"
	"errors"
	"io"
)

// LimitedWriter impõe limite acumulado, cancelamento e uma verificação opcional
// antes de cada escrita. Não retém o conteúdo transferido em memória.
type LimitedWriter struct {
	ctx         context.Context
	output      io.Writer
	max         int64
	beforeWrite func(int64) error
	written     int64
}

// ErrLimit indica que a próxima escrita ultrapassaria o limite em bytes.
var ErrLimit = errors.New("limite de bytes da transferência excedido")

// NewLimitedWriter configura a escrita limitada. beforeWrite recebe a quantidade
// de bytes da próxima escrita e pode aplicar políticas como reserva de disco.
func NewLimitedWriter(ctx context.Context, output io.Writer, max int64, beforeWrite func(int64) error) *LimitedWriter {
	return &LimitedWriter{ctx: ctx, output: output, max: max, beforeWrite: beforeWrite}
}

// Write respeita cancelamento e limite antes de escrever; contabiliza
// exatamente os bytes aceitos pelo destino, inclusive em caso de erro parcial.
func (w *LimitedWriter) Write(p []byte) (int, error) {
	if w.ctx == nil || w.output == nil || w.max < 1 {
		return 0, errors.New("escritor de fluxo não configurado")
	}

	if err := w.ctx.Err(); err != nil {
		return 0, err
	}

	if int64(len(p)) > w.max-w.written {
		return 0, ErrLimit
	}

	if w.beforeWrite != nil {
		if err := w.beforeWrite(int64(len(p))); err != nil {
			return 0, err
		}
	}

	n, err := w.output.Write(p)

	w.written += int64(n)
	if err == nil && n != len(p) {
		return n, io.ErrShortWrite
	}

	return n, err
}

// Written retorna quantos bytes o destino efetivamente aceitou.
func (w *LimitedWriter) Written() int64 {
	return w.written
}
