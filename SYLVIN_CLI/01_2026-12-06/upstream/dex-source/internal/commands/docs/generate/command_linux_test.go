//go:build linux

package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// O diretório corrente pode desaparecer enquanto o Dex está em execução.
// Reproduzir a situação neste processo permite medir a cobertura do comando;
// a restauração do cwd é obrigatória mesmo quando o teste falha.
func TestReferenceGenerationRejectsRemovedWorkingDirectory(t *testing.T) {
	// Cenário: DOC-GEN-001 — Recusa geração sem diretório de trabalho válido
	// Dado um processo cujo diretório corrente foi removido
	// Quando a geração da referência CLI for iniciada
	// Então deve propagar a falha de diretório indisponível
	// E não deve informar publicação concluída

	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	work, err := os.MkdirTemp("", "dex-docs-cwd-*")
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Chdir(work); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chdir(original); err != nil {
			t.Errorf("não foi possível restaurar o diretório original: %v", err)
		}
	})

	if err := os.Remove(work); err != nil {
		t.Fatal(err)
	}

	if current, err := os.Getwd(); err == nil {
		t.Fatalf("a pré-condição exige um cwd removido: %s", current)
	}

	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.AddCommand(New())
	root.SetArgs([]string{"generate", "--output", filepath.Join("docs", "reference")})

	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "getwd") {
		t.Fatalf("sem cwd válido não deve haver publicação de referência: %v", err)
	}
}
