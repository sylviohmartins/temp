package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIReportsExistingResults(t *testing.T) {
	// Cenário: TOOL-CLI-001 — Gera relatório por meio do ponto de entrada
	// Dado um arquivo JSON com um teste aprovado
	// Quando o gerador for executado com entradas válidas
	// Então deve gerar um HTML offline e retornar sucesso

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module sample\n\ngo 1.27.4\n"), 0600); err != nil {
		t.Fatal(err)
	}

	input := filepath.Join(dir, "unit.json")
	if err := os.WriteFile(input, []byte("{\"Action\":\"pass\",\"Package\":\"sample\",\"Test\":\"TestOperation\",\"Elapsed\":0.1}\n"), 0600); err != nil {
		t.Fatal(err)
	}

	output := filepath.Join(dir, "reports", "tests.html")

	var stderr bytes.Buffer

	code := run([]string{"-root", dir, "-unit", input, "-output", output}, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("failed CLI execution: code=%d, stderr=%s", code, stderr.String())
	}

	html, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(html), "TestOperation") ||
		!strings.Contains(string(html), "Aprovado") {
		t.Fatal("generated HTML lost execution results")
	}
}

func TestCLICreatesOptionalEditorialAudit(t *testing.T) {
	// Cenário: TOOL-CLI-003 — Gera auditoria editorial sem alterar o HTML de execução
	// Dado um resultado Go sem comentário de cenário
	// Quando a auditoria opcional for solicitada
	// Então deve registrar o fallback e manter o nome Go original no HTML

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module sample\n\ngo 1.27.4\n"), 0600); err != nil {
		t.Fatal(err)
	}

	input := filepath.Join(dir, "unit.json")
	if err := os.WriteFile(input, []byte("{\"Action\":\"pass\",\"Package\":\"sample\",\"Test\":\"TestWithoutTitle\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}

	output := filepath.Join(dir, "tests.html")
	audit := filepath.Join(dir, "audit.txt")

	var stderr bytes.Buffer

	code := run([]string{"-root", dir, "-unit", input, "-output", output,
		"-editorial-audit", audit}, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("optional audit failed: code=%d stderr=%s", code, stderr.String())
	}

	data, err := os.ReadFile(audit)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(data), "Títulos usando fallback Go: 1") ||
		!strings.Contains(string(data), "TestWithoutTitle") {
		t.Fatalf("audit does not reflect the Go fallback: %s", data)
	}

	if _, err := os.Stat(output); err != nil {
		t.Fatalf("HTML must still be generated: %v", err)
	}
}

func TestCLIRejectsInvalidInputsWithoutFalseSuccess(t *testing.T) {
	// Cenário: TOOL-CLI-002 — Retorna erro sem criar sucesso fictício
	// Dado parâmetros ausentes ou um arquivo JSON inexistente
	// Quando o gerador for executado
	// Então deve devolver um código de erro com diagnóstico

	var stderr bytes.Buffer
	if code := run(nil, &stderr); code != 2 || !strings.Contains(stderr.String(), "Usage:") {
		t.Fatalf("missing inputs must fail with usage: code=%d, stderr=%s", code, stderr.String())
	}

	stderr.Reset()

	if code := run([]string{"-not-a-flag"}, &stderr); code != 2 || !strings.Contains(stderr.String(), "flag provided but not defined") {
		t.Fatalf("unknown flag must fail: code=%d, stderr=%s", code, stderr.String())
	}

	stderr.Reset()

	if code := run([]string{"-unit", filepath.Join(t.TempDir(), "missing.json"), "-output", "ignored.html"}, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "testreport:") {
		t.Fatalf("missing JSON must produce a diagnostic: code=%d, stderr=%s", code, stderr.String())
	}

	stderr.Reset()

	if code := run([]string{"-help"}, &stderr); code != 0 || !strings.Contains(stderr.String(), "Usage of testreport") {
		t.Fatalf("help must be successful: code=%d, stderr=%s", code, stderr.String())
	}
}
