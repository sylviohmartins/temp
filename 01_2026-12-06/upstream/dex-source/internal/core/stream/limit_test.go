package stream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

type shortWriter struct{}

func TestLimitedWriterEnforcesCumulativeLimit(t *testing.T) {
	// Cenário: CORE-STREAM-004 — Respeita limite cumulativo de escrita
	// Dado um escritor com orçamento acumulado de cinco bytes
	// Quando duas gravações consumirem esse limite e uma terceira o exceder
	// Então deve rejeitar a terceira com ErrLimit
	// E deve preservar exatamente os cinco bytes aceitos

	var output bytes.Buffer

	w := NewLimitedWriter(context.Background(), &output, 5, nil)
	if _, err := w.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}

	if _, err := w.Write([]byte("de")); err != nil {
		t.Fatal(err)
	}

	if _, err := w.Write([]byte("f")); !errors.Is(err, ErrLimit) {
		t.Fatalf("limite não aplicado: %v", err)
	}

	if w.Written() != 5 || output.String() != "abcde" {
		t.Fatalf("escrita inesperada: %q, %d", output.String(), w.Written())
	}
}

func TestLimitedWriterValidatesCancellationAndPreconditions(t *testing.T) {
	// Cenário: CORE-STREAM-013 — Não grava dados após cancelar ou negar precondição
	// Dado um escritor limitado com contexto cancelado ou guarda negada
	// Quando a escrita for solicitada
	// Então deve preservar a causa sem publicar bytes

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var output bytes.Buffer

	w := NewLimitedWriter(ctx, &output, 10, nil)
	if _, err := w.Write([]byte("abc")); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento ignorado: %v", err)
	}

	if output.Len() != 0 {
		t.Fatal("dados publicados após cancelamento")
	}

	guard := errors.New("reserva insuficiente")

	w = NewLimitedWriter(context.Background(), &output, 10, func(int64) error { return guard })
	if _, err := w.Write([]byte("abc")); !errors.Is(err, guard) {
		t.Fatalf("verificação ignorada: %v", err)
	}

	if w.Written() != 0 {
		t.Fatal("houve escrita após rejeição da precondição")
	}
}

func TestLimitedWriterDetectsShortWrite(t *testing.T) {
	// Cenário: CORE-STREAM-014 — Detecta escrita parcial com contagem consistente
	// Dado um destino que aceita menos bytes que o solicitado
	// Quando o escritor limitado gravar conteúdo
	// Então deve retornar io.ErrShortWrite e contabilizar somente os bytes aceitos

	w := NewLimitedWriter(context.Background(), shortWriter{}, 10, nil)
	if _, err := w.Write([]byte("abc")); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("escrita parcial não reportada: %v", err)
	}

	if w.Written() != 2 {
		t.Fatalf("contagem incorreta: %d", w.Written())
	}
}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }
