package reporting

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadModule(t *testing.T) {
	// Cenário: Identifica o módulo Go declarado na raiz do projeto

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("// module comment\nmodule example.org/dex\n\ngo 1.27.4\n"), 0600); err != nil {
		t.Fatal(err)
	}

	got, err := ReadModule(root)
	if err != nil || got != "example.org/dex" {
		t.Fatalf("unexpected module: %q, %v", got, err)
	}
}

func TestReadModuleRejectsMissingPaths(t *testing.T) {
	// Cenário: Informa ausência da raiz ou do arquivo go.mod

	cases := []struct {
		name string
		root string
	}{
		// Cenário: Recusa raiz inexistente
		{"root", filepath.Join(t.TempDir(), "missing")},
		// Cenário: Recusa raiz sem arquivo go.mod
		{"module file", t.TempDir()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := ReadModule(tc.root); !os.IsNotExist(err) || got != "" {
				t.Fatalf("unexpected module: %q, %v", got, err)
			}
		})
	}
}

func TestReadModuleRejectsInvalidInput(t *testing.T) {
	// Cenário: Recusa arquivo sem declaração de módulo ou com falha de leitura

	cases := []struct {
		name    string
		content string
	}{
		// Cenário: Recusa arquivo sem diretiva module
		{"missing directive", "go 1.27.4\n"},
		// Cenário: Propaga erro de leitura de linha excessivamente longa
		{"oversized line", strings.Repeat("x", 128<<10)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}

			if got, err := ReadModule(root); err == nil || got != "" {
				t.Fatalf("unexpected module: %q, %v", got, err)
			}
		})
	}
}
