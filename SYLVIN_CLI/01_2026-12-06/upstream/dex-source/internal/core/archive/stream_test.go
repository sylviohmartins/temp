package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"testing"
	"time"

	"dex/internal/core/stream"
)

type controlledZIPDestination struct {
	bytes.Buffer
	closed int
}

func TestZIPWriterFinalizesWithoutClosingDestination(t *testing.T) {
	// Cenário: CORE-ARCHIVE-006 — Finaliza ZIP sem fechar o destino externo
	// Dado um pacote ZIP com dados e callback de integridade
	// Quando o escritor finalizar o pacote
	// Então deve calcular metadados íntegros sem fechar o destino de publicação

	destination := &controlledZIPDestination{}

	var checks int

	writer := NewZIPWriter(context.Background(), destination, 1<<20, func(next int64) error {
		if next < 0 {
			t.Fatalf("escrita não pode ter tamanho negativo: %d", next)
		}

		checks++

		return nil
	})
	modified := time.Date(2026, 11, 22, 13, 0, 0, 0, time.UTC)
	entry := writer.NewEntry("app/entrada.log", modified)

	content := []byte("evento de teste\n")
	if _, err := entry.Write(content); err != nil {
		t.Fatal(err)
	}

	empty := writer.NewEntry("app/sem-dados.log", time.Time{})
	if _, err := empty.Write(nil); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	if checks == 0 || destination.closed != 0 {
		t.Fatalf("callback precisa ser executado sem fechar destino: checks=%d close=%d", checks, destination.closed)
	}

	encoded := destination.Bytes()

	digest := sha256.Sum256(encoded)
	if writer.Written() != int64(len(encoded)) || writer.SHA256() != hex.EncodeToString(digest[:]) {
		t.Fatalf("metadados do ZIP físico divergentes: bytes=%d tamanho=%d", writer.Written(), len(encoded))
	}

	assertZIPContent(t, encoded, content, modified)
}

func TestZIPWriterPropagatesLimitAndCancellation(t *testing.T) {
	// Cenário: CORE-ARCHIVE-004 — Propaga falhas de limite e cancelamento sem fechar o destino
	// Dados limites de escrita, políticas de validação e contexto cancelado
	// Quando a compactação tentar escrever em cada condição
	// Então deve preservar o erro correspondente
	// E não deve fechar o destino pertencente ao chamador

	failure := errors.New("destino sem espaço")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for _, tc := range []struct {
		name  string
		ctx   context.Context
		max   int64
		check func(int64) error
		want  error
	}{
		// Cenário: Propaga limite físico excedido sem fechar destino
		{"physical limit", context.Background(), 1, nil, stream.ErrLimit},
		// Cenário: Propaga falha da política de escrita sem fechar destino
		{"write policy", context.Background(), 1 << 20, func(int64) error { return failure }, failure},
		// Cenário: Preserva cancelamento da compactação sem fechar destino
		{"cancelamento", ctx, 1 << 20, nil, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			destination := &controlledZIPDestination{}
			writer := NewZIPWriter(tc.ctx, destination, tc.max, tc.check)
			entry := writer.NewEntry("arquivo.log", time.Time{})

			_, err := entry.Write([]byte("dados do arquivo"))
			if err == nil {
				err = writer.Close()
			}

			if !errors.Is(err, tc.want) {
				t.Fatalf("falha esperada %v, obtida %v", tc.want, err)
			}

			if destination.closed != 0 {
				t.Fatal("erro de compactação não autoriza fechamento do destino")
			}
		})
	}
}

func (d *controlledZIPDestination) Close() error {
	d.closed++
	return nil
}

func assertZIPContent(t *testing.T, encoded, content []byte, modified time.Time) {
	t.Helper()

	reader, err := zip.NewReader(bytes.NewReader(encoded), int64(len(encoded)))
	if err != nil {
		t.Fatal(err)
	}

	if len(reader.File) != 1 || reader.File[0].Name != "app/entrada.log" {
		t.Fatalf("somente a entrada com dados deve existir: %v", reader.File)
	}

	if !reader.File[0].Modified.Equal(modified) {
		t.Fatalf("data da entrada não preservada: %v", reader.File[0].Modified)
	}

	rc, err := reader.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := rc.Close(); err != nil {
			t.Error(err)
		}
	}()

	got, err := io.ReadAll(rc)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("conteúdo ZIP divergente: %q / %v", got, err)
	}
}
