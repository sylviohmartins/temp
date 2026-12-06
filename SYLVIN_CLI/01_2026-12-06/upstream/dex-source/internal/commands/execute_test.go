package commands

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

type unavailableHelpWriter struct{}

func TestExecutePropagatesHelpWriteFailure(t *testing.T) {
	// Cenário: Retorna falha quando a ajuda não pode ser escrita

	for _, args := range [][]string{{"--help"}, {"logs", "--help"}, {"help", "host"}} {
		root := NewRoot("test", "", "")
		root.SetArgs(args)
		root.SetOut(unavailableHelpWriter{})
		root.SetErr(io.Discard)

		if err := Execute(context.Background(), root); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("falha de ajuda não propagada: %v / %v", args, err)
		}
	}
}

func TestExecutePreservesSuccessfulHelpAndCommandErrors(t *testing.T) {
	// Cenário: Mantém ajuda bem-sucedida e falha original do comando

	root := NewRoot("test", "", "")

	var body bytes.Buffer
	root.SetOut(&body)
	root.SetArgs([]string{"--help"})

	if err := Execute(context.Background(), root); err != nil || !strings.Contains(body.String(), "Dex CLI") {
		t.Fatalf("ajuda não preservada: %v / %q", err, body.String())
	}

	root = NewRoot("test", "", "")
	root.SetArgs([]string{"--invalid-flag"})

	if err := Execute(context.Background(), root); err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Fatalf("erro original não preservado: %v", err)
	}
}

func TestDirectCobraHelpReportsFailure(t *testing.T) {
	// Cenário: Comunica falha no stderr quando a API de ajuda não retorna erro

	root := NewRoot("test", "", "")
	root.SetOut(unavailableHelpWriter{})

	var body bytes.Buffer
	root.SetErr(&body)

	if err := root.Help(); err != nil || !strings.Contains(body.String(), io.ErrClosedPipe.Error()) {
		t.Fatalf("falha de apresentação não comunicada: %v / %q", err, body.String())
	}
}

func (unavailableHelpWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}
