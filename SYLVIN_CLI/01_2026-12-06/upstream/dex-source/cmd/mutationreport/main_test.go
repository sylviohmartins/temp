package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunValidatesArguments(t *testing.T) {
	// Cenário: Valida os argumentos internos do gerador antes de acessar os artefatos
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		// Cenário: Apresenta a ajuda sem executar o gerador
		{"help", []string{"-help"}, 0},
		// Cenário: Recusa argumentos obrigatórios ausentes
		{"missing", nil, 2},
		// Cenário: Recusa escopo desconhecido
		{"invalid scope", []string{"-profile", "gremlins.json", "-output", "mutation.html", "-scope", "unknown"}, 2},
		// Cenário: Recusa opção desconhecida
		{"unknown", []string{"-unknown"}, 2},
		// Cenário: Recusa argumento posicional excedente
		{"extra", []string{"-profile", "gremlins.json", "-output", "mutation.html", "-scope", "full", "extra"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			if got := run(tc.args, &stderr); got != tc.want || stderr.Len() == 0 {
				t.Fatalf("código de saída: %d, esperado %d: %s", got, tc.want, stderr.String())
			}
		})
	}
}

func TestRunGeneratesReport(t *testing.T) {
	// Cenário: Gera HTML com o resultado existente sem executar mutações
	root := t.TempDir()
	profile := filepath.Join(root, "gremlins.json")
	output := filepath.Join(root, "mutation.html")

	data := `{"go_module":"dex","test_efficacy":0,"mutations_coverage":0,"files":[]}`
	if err := os.WriteFile(profile, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	if got := run([]string{"-profile", profile, "-scope", "full", "-output", output}, &stderr); got != 0 {
		t.Fatalf("código de saída: %d: %s", got, stderr.String())
	}

	if html, err := os.ReadFile(output); err != nil || !strings.Contains(string(html), "Relatório de testes de mutação") {
		t.Fatalf("relatório ausente: %v", err)
	}
}

func TestRunReportsFailure(t *testing.T) {
	// Cenário: Retorna falha quando o JSON não está disponível
	var stderr bytes.Buffer

	root := t.TempDir()
	if got := run([]string{"-profile", filepath.Join(root, "missing.json"), "-scope", "full", "-output", filepath.Join(root, "mutation.html")}, &stderr); got != 1 ||
		!strings.Contains(stderr.String(), "mutationreport:") {
		t.Fatalf("falha não reportada: %d: %s", got, stderr.String())
	}
}
