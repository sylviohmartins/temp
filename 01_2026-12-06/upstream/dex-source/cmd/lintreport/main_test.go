package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunValidatesArguments(t *testing.T) {
	// Cenário: Valida argumentos antes de acessar o perfil
	// Subteste: "help" — Exibe a ajuda
	// Subteste: "missing" — Recusa ausência de argumentos
	// Subteste: "unknown" — Recusa opção desconhecida
	// Subteste: "missing output" — Exige diretório de saída
	// Subteste: "extra" — Recusa argumento posicional extra

	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"help", []string{"-help"}, 0},
		{"missing", nil, 2},
		{"unknown", []string{"-unknown"}, 2},
		{"missing output", []string{"-profile", "lint.json"}, 2},
		{"extra", []string{"-profile", "lint.json", "-output-dir", "quality", "extra"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			if got := run(tc.args, &stderr); got != tc.want || stderr.Len() == 0 {
				t.Fatalf("código de saída: %d, esperado %d: %s", got, tc.want, stderr.String())
			}
		})
	}
}

func TestRunGeneratesReports(t *testing.T) {
	// Cenário: Publica HTML e Code Quality para inventário válido

	root := t.TempDir()
	profile := filepath.Join(root, "lint.json")
	output := filepath.Join(root, "quality")

	if err := os.WriteFile(profile, []byte(`{"Issues":[],"Report":{"Linters":[{"Name":"cyclop","Enabled":true}]}}`), 0600); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	if got := run([]string{"-profile", profile, "-output-dir", output}, &stderr); got != 0 {
		t.Fatalf("código de saída: %d: %s", got, stderr.String())
	}

	html, err := os.ReadFile(filepath.Join(output, "lint.html"))
	if err != nil || !strings.Contains(string(html), "Nenhuma violação identificada") {
		t.Fatalf("HTML inválido: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(output, "gl-code-quality-report.json"))
	if err != nil || strings.TrimSpace(string(raw)) != "[]" {
		t.Fatalf("Code Quality inválido: %s / %v", raw, err)
	}
}

func TestRunReportsFailure(t *testing.T) {
	// Cenário: Retorna erro quando o inventário não existe

	var stderr bytes.Buffer

	root := t.TempDir()
	if got := run([]string{"-profile", filepath.Join(root, "missing.json"), "-output-dir", root}, &stderr); got != 1 ||
		!strings.Contains(stderr.String(), "lintreport:") {
		t.Fatalf("falha não reportada: %d: %s", got, stderr.String())
	}
}
