package main

import (
	"bytes"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIReportsUnorderedTests(t *testing.T) {
	// Cenário: TOOL-ORDER-001 — Identifica declarações fora da ordem sem editá-las
	// Dado um arquivo de teste com um tipo após os testes
	// Quando a análise for executada sem fix
	// Então deve falhar sem modificar o arquivo

	root, path := testRoot(t, `package sample
import "testing"
func TestReady(t *testing.T) {}
type fixture struct{}
`)

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	exit := run([]string{"-root", root}, &stdout, &stderr)
	if exit != 1 || !strings.Contains(stderr.String(), "fora de ordem") {
		t.Fatalf("unordered declarations must fail: exit=%d stderr=%q", exit, stderr.String())
	}

	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("read-only analysis modified a test: %v", err)
	}
}

func TestCLIFixesTestsAndReportsSuccess(t *testing.T) {
	// Cenário: TOOL-ORDER-002 — Corrige a ordem e mantém a verificação idempotente
	// Dado um arquivo de teste com tipos após os cenários
	// Quando a correção for aplicada duas vezes
	// Então a segunda execução não deve modificar o arquivo

	root, path := testRoot(t, `package sample
import "testing"
func TestReady(t *testing.T) {
	// Cenário: TOOL-ORDER-003 — Exemplo de caso
	t.Helper()
}
type fixture struct{}
`)

	var stdout, stderr bytes.Buffer
	if exit := run([]string{"-root", root, "-fix"}, &stdout, &stderr); exit != 0 ||
		!strings.Contains(stdout.String(), "1 reorganizados") {
		t.Fatalf("fix failed: exit=%d output=%q error=%q", exit, stdout.String(), stderr.String())
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Index(string(content), "type fixture") > strings.Index(string(content), "func TestReady") ||
		!strings.Contains(string(content), "Cenário: TOOL-ORDER-003") {
		t.Fatal("fix lost the declaration order or its BDD comment")
	}

	stdout.Reset()
	stderr.Reset()

	if exit := run([]string{"-root", root, "-fix"}, &stdout, &stderr); exit != 0 ||
		!strings.Contains(stdout.String(), "0 reorganizados") {
		t.Fatalf("second fix must be idempotent: exit=%d output=%q error=%q", exit, stdout.String(), stderr.String())
	}

	stdout.Reset()

	if exit := run([]string{"-root", root}, &stdout, &stderr); exit != 0 ||
		!strings.Contains(stdout.String(), "arquivos aprovados") {
		t.Fatalf("reordered file must pass: exit=%d output=%q error=%q", exit, stdout.String(), stderr.String())
	}
}

func TestCLIRejectsInvalidArguments(t *testing.T) {
	// Cenário: Recusa argumentos inválidos ao executar o organizador de testes
	var stdout, stderr bytes.Buffer
	if exit := run([]string{"-unknown"}, &stdout, &stderr); exit != 2 {
		t.Fatalf("unknown flag must fail with usage: %d", exit)
	}

	stderr.Reset()

	if exit := run([]string{"extra"}, &stdout, &stderr); exit != 2 ||
		!strings.Contains(stderr.String(), "Usage:") {
		t.Fatalf("extra argument must fail: exit=%d error=%q", exit, stderr.String())
	}

	stderr.Reset()

	if exit := run([]string{"-root", filepath.Join(t.TempDir(), "missing")}, &stdout, &stderr); exit != 1 ||
		!strings.Contains(stderr.String(), "testorder:") {
		t.Fatalf("missing root must fail clearly: exit=%d error=%q", exit, stderr.String())
	}

	stderr.Reset()

	if exit := run([]string{"-help"}, &stdout, &stderr); exit != 0 {
		t.Fatalf("help should succeed: exit=%d error=%q", exit, stderr.String())
	}
}

func TestCLILimitsReportedIssues(t *testing.T) {
	// Cenário: Limita diagnósticos a 30 declarações sem ocultar o total de achados

	for _, tc := range []struct {
		name  string
		count int
	}{
		// Cenário: Exibe todos os achados quando o limite é atingido
		{"exact-limit", 30},
		// Cenário: Informa um achado adicional após o limite
		{"one-over-limit", 31},
		// Cenário: Informa a quantidade exata de achados não detalhados
		{"multiple-over-limit", 35},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var source strings.Builder
			source.WriteString("package sample\nimport \"testing\"\nfunc TestReady(t *testing.T) {}\n")

			for i := 1; i <= tc.count; i++ {
				fmt.Fprintf(&source, "type fixture%02d struct{}\n", i)
			}

			root, path := testRoot(t, source.String())

			var stdout, stderr bytes.Buffer

			code := run([]string{"-root", root}, &stdout, &stderr)
			diagnostic := stderr.String()

			header := fmt.Sprintf("Organização dos testes: %d declarações fora de ordem (1 arquivos verificados).\n", tc.count)
			if code != 1 || stdout.Len() != 0 || !strings.HasPrefix(diagnostic, header) ||
				strings.Count(diagnostic, "fora do grupo esperado") != 30 {
				t.Fatalf("quantidade de diagnósticos incorreta: código=%d, stdout=%q, stderr=%q", code, stdout.String(), diagnostic)
			}

			assertLimitedDiagnostics(t, path, diagnostic, tc.count)

			if got, err := os.ReadFile(path); err != nil || string(got) != source.String() {
				t.Fatalf("verificação não pode modificar o arquivo: %v", err)
			}
		})
	}
}

func TestCLIRejectsUnavailableSuccessOutput(t *testing.T) {
	// Cenário: Retorna falha quando não consegue emitir o resultado da organização

	root, _ := testRoot(t, "package sample\nimport \"testing\"\nfunc TestReady(t *testing.T) {}\n")
	for _, args := range [][]string{{"-root", root}, {"-root", root, "-fix"}} {
		var stderr bytes.Buffer

		writer := &terminalfixture.RejectedOutput{Fragment: "Organização dos testes"}
		if code := run(args, writer, &stderr); code != 1 || !writer.Failed || !strings.Contains(stderr.String(), "closed pipe") {
			t.Fatalf("saída indisponível deve falhar: %d / %q", code, stderr.String())
		}
	}
}

func assertLimitedDiagnostics(t *testing.T, path, diagnostic string, count int) {
	t.Helper()

	for i := 1; i <= 30; i++ {
		want := fmt.Sprintf("  %s:%d: type fixture%02d fora do grupo esperado\n", path, i+3, i)
		if !strings.Contains(diagnostic, want) {
			t.Fatalf("diagnóstico ausente: %q", want)
		}
	}

	if count == 30 {
		if strings.Contains(diagnostic, "... e mais") {
			t.Fatalf("limite exato não deve indicar achados adicionais: %q", diagnostic)
		}
	} else {
		want := fmt.Sprintf("... e mais %d achados.\n", count-30)
		if !strings.HasSuffix(diagnostic, want) || strings.Contains(diagnostic, "type fixture31") {
			t.Fatalf("resumo dos achados adicionais incorreto: %q", diagnostic)
		}
	}
}

func testRoot(t *testing.T, source string) (string, string) {
	t.Helper()

	root := t.TempDir()
	for _, directory := range []string{"cmd", "internal", "schemas", "tests"} {
		if err := os.Mkdir(filepath.Join(root, directory), 0700); err != nil {
			t.Fatal(err)
		}
	}

	path := filepath.Join(root, "sample_test.go")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}

	return root, path
}
