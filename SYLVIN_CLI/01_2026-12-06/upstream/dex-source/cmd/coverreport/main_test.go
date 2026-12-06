package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunValidatesArguments(t *testing.T) {
	// Cenário: Exige perfil, escopo e saída antes de executar o gerador

	cases := []struct {
		name string
		args []string
		want int
	}{
		// Cenário: Exibe ajuda sem erro
		{"help", []string{"-help"}, 0},
		// Cenário: Recusa argumentos obrigatórios ausentes
		{"missing", nil, 2},
		// Cenário: Recusa escopo desconhecido
		{"scope", []string{"-profile", "coverage.out", "-output", "coverage.html", "-scope", "wrong"}, 2},
		// Cenário: Recusa argumento posicional extra
		{"extra", []string{"-profile", "coverage.out", "-output", "coverage.html", "-scope", "unit", "extra"}, 2},
		// Cenário: Recusa argumento desconhecido
		{"unknown", []string{"-unknown"}, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			if got := run(tc.args, &stderr); got != tc.want || stderr.Len() == 0 {
				t.Fatalf("got %d, want %d: %s", got, tc.want, stderr.String())
			}
		})
	}
}

func TestRunGeneratesReport(t *testing.T) {
	// Cenário: Gera relatório local com argumentos válidos e retorna sucesso

	root := t.TempDir()
	profile := filepath.Join(root, "coverage.out")

	output := filepath.Join(root, "coverage.html")
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module dex\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(profile, []byte("mode: set\n"), 0600); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	if got := run([]string{"-root", root, "-profile", profile, "-output", output, "-scope", "unit"}, &stderr); got != 0 {
		t.Fatalf("unexpected exit: %d: %s", got, stderr.String())
	}

	if data, err := os.ReadFile(output); err != nil || !strings.Contains(string(data), "Relatório de cobertura de código") {
		t.Fatalf("missing report: %v", err)
	}
}

func TestRunReportsGenerationFailure(t *testing.T) {
	// Cenário: Retorna código de falha quando o gerador não encontra o módulo

	var stderr bytes.Buffer

	got := run([]string{"-root", t.TempDir(), "-profile", "missing.out", "-output", "coverage.html", "-scope", "unit"}, &stderr)
	if got != 1 || !strings.Contains(stderr.String(), "coverreport:") {
		t.Fatalf("unexpected exit: %d: %s", got, stderr.String())
	}
}
