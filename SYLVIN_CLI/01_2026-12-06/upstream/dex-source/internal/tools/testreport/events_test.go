package testreport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCountsTerminalSubtestsWithoutDuplicatingParent(t *testing.T) {
	// Cenário: TOOL-REPORT-001 — Conta os subtestes sem duplicar a função principal
	// Dado dois subtestes com resultados finais diferentes
	// Quando o relatório for consolidado
	// Então cada subteste deve contar uma única vez
	// E a falha do teste-pai deve ser registrada separadamente

	start := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	path := writeEvents(t,
		testEvent{Time: start, Package: "sample/internal/core/files", Test: "TestFiles", Action: "run"},
		testEvent{Time: start.Add(time.Second), Package: "sample/internal/core/files", Test: "TestFiles/success", Action: "pass", Elapsed: 0.1},
		testEvent{Time: start.Add(2 * time.Second), Package: "sample/internal/core/files", Test: "TestFiles/denied", Action: "fail", Elapsed: 0.2},
		testEvent{Time: start.Add(3 * time.Second), Package: "sample/internal/core/files", Test: "TestFiles", Action: "fail", Elapsed: 0.3},
		testEvent{Time: start.Add(3 * time.Second), Package: "sample/internal/core/files", Action: "fail"},
	)

	run, err := readTestRun(path, "unit")
	if err != nil {
		t.Fatal(err)
	}

	report := buildReport(createModule(t), []*testRun{run})
	if report.Summary.Total != 2 || report.Summary.Passed != 1 || report.Summary.Failed != 1 {
		t.Fatalf("incorrect leaf counts: %+v", report.Summary)
	}

	if len(report.Issues) != 1 {
		t.Fatalf("parent failure is missing: %+v", report.Issues)
	}

	if report.Duration != "3.00 s (observed event span)" {
		t.Fatalf("duration must come from observed timestamps: %s", report.Duration)
	}
}

func TestPreservesIncompleteJSONAsWarning(t *testing.T) {
	// Cenário: TOOL-REPORT-002 — Preserva eventos disponíveis após JSON parcial
	// Dado um arquivo com um resultado válido e um evento incompleto
	// Quando o arquivo for processado
	// Então o resultado real deve permanecer visível
	// E a leitura parcial deve produzir um aviso

	path := writeEvents(t, testEvent{Package: "sample", Test: "TestExisting", Action: "pass"})

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.WriteString("{\"Action\":"); err != nil {
		t.Fatal(err)
	}

	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	run, err := readTestRun(path, "unit")
	if err != nil {
		t.Fatal(err)
	}

	if run.EventCount != 1 || len(run.Warnings) != 1 {
		t.Fatalf("partial stream lost evidence or warnings: %+v", run)
	}

	report := buildReport(createModule(t), []*testRun{run})
	if report.Summary.Total != 1 || report.Summary.Passed != 1 {
		t.Fatalf("partial stream must retain proven result: %+v", report.Summary)
	}
}

func TestPackageFailureWithoutScenarios(t *testing.T) {
	// Cenário: TOOL-REPORT-003 — Mostra falhas de pacote sem inventar cenários
	// Dado um pacote que falhou antes de executar testes
	// Quando o relatório for consolidado
	// Então a falha deve aparecer como diagnóstico
	// E nenhum cenário deve ser criado artificialmente

	path := writeEvents(t,
		testEvent{Package: "sample/internal/core/stream", Action: "build-output", Output: "build failed\n"},
		testEvent{Package: "sample/internal/core/stream", Action: "build-fail"},
	)

	run, err := readTestRun(path, "unit")
	if err != nil {
		t.Fatal(err)
	}

	report := buildReport(createModule(t), []*testRun{run})
	if report.Summary.Total != 0 || len(report.Issues) != 1 {
		t.Fatalf("package failure should not become a fake test: %+v", report)
	}
}

func TestEmptyJSONDoesNotClaimSuccessfulExecution(t *testing.T) {
	// Cenário: TOOL-REPORT-013 — Sinaliza ausência de eventos
	// Dado um arquivo JSON vazio
	// Quando o gerador analisar os resultados
	// Então deve emitir um aviso sem criar cenários aprovados

	path := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}

	run, err := readTestRun(path, "unit")
	if err != nil {
		t.Fatal(err)
	}

	report := buildReport(createModule(t), []*testRun{run})
	if report.Summary.Total != 0 || len(report.Warnings) != 1 ||
		!strings.Contains(report.Warnings[0], "no Go test events") {
		t.Fatalf("empty JSON cannot be treated as success: %+v", report)
	}
}

func TestOutputLimitPreservesUnicode(t *testing.T) {
	// Cenário: Trunca a saída sem cortar caracteres Unicode
	// O limite esperado faz parte do contrato, não da configuração sob teste.
	prefix := strings.Repeat("a", 32*1024-1)

	var output limitedOutput
	output.append(prefix)
	output.append("✓")

	if !output.Truncated || output.Text != prefix {
		t.Fatalf("truncamento Unicode incorreto: bytes=%d, esperado=%d, truncado=%t", len(output.Text), len(prefix), output.Truncated)
	}
}

func TestPreservesOutputWithinLimits(t *testing.T) {
	// Cenário: Preserva saídas curtas sem truncamento
	var output limitedOutput
	output.append("first\n")
	output.append("second\n")

	if output.Text != "first\nsecond\n" || output.Truncated {
		t.Fatalf("small output should remain intact: %+v", output)
	}
}

func TestOutputLimitIgnoresEmptyAndExcessEvents(t *testing.T) {
	// Cenário: Distingue saída exatamente no limite de truncamento efetivo
	prefix := strings.Repeat("a", 32*1024)

	var output limitedOutput
	output.append("")
	output.append(prefix)
	output.append("")

	if output.Text != prefix || output.Truncated {
		t.Fatal("saída vazia não pode indicar truncamento")
	}

	output.append("extra")

	if output.Text != prefix || !output.Truncated {
		t.Fatal("saída excedente deve ser descartada e sinalizada")
	}
}

func TestEventsPreservePackageStatusAndTime(t *testing.T) {
	// Cenário: Preserva estados terminais de pacotes e intervalo observado sem criar testes
	start := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	path := writeEvents(t,
		testEvent{Time: start.Add(2 * time.Second), Package: "sample/a", Action: "pass"},
		testEvent{Time: start, Action: "output", Output: "diagnóstico sem pacote"},
		testEvent{Time: start.Add(time.Second), Package: "sample/b", Action: "skip"},
		testEvent{Time: start.Add(3 * time.Second), Package: "sample/c", Action: "fail"},
	)

	run, err := readTestRun(path, "unit")
	if err != nil {
		t.Fatal(err)
	}

	if run.EventCount != 4 || !run.HasTime || !run.First.Equal(start) ||
		!run.Last.Equal(start.Add(3*time.Second)) || len(run.Packages) != 3 || len(run.Warnings) != 0 {
		t.Fatalf("metadados de execução incorretos: %+v", run)
	}

	for pkg, status := range map[string]string{"sample/a": "pass", "sample/b": "skip", "sample/c": "fail"} {
		if got := run.Packages[pkg]; got == nil || got.Status != status || len(got.Tests) != 0 {
			t.Fatalf("estado incorreto do pacote %s: %+v", pkg, got)
		}
	}
}

func TestEventsRejectMalformedTestName(t *testing.T) {
	// Cenário: Ignora nome de teste inválido preservando resultados comprovados
	path := writeEvents(t,
		testEvent{Package: "sample", Test: "TestBefore", Action: "pass"},
		testEvent{Package: "sample", Test: "/invalid/path", Action: "fail"},
		testEvent{Package: "sample", Test: "TestAfter//nested", Action: "skip"},
	)

	run, err := readTestRun(path, "unit")
	if err != nil {
		t.Fatal(err)
	}

	view := buildReport(createModule(t), []*testRun{run})
	if run.EventCount != 3 || len(view.Warnings) != 1 ||
		!strings.Contains(view.Warnings[0], "invalid test name") ||
		!strings.Contains(view.Warnings[0], "/invalid/path") ||
		view.Summary != (summary{Total: 2, Passed: 1, Skipped: 1}) {
		t.Fatalf("evento inválido não pode corromper resultados: %+v", view)
	}

	for _, item := range view.Groups[0].Cases {
		if item.Function != "TestBefore" && item.Function != "TestAfter//nested" {
			t.Fatalf("identidade de teste alterada: %+v", item)
		}
	}
}

func writeEvents(t *testing.T, events ...testEvent) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "events.json")

	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	for _, event := range events {
		if err := json.NewEncoder(f).Encode(event); err != nil {
			t.Fatal(err)
		}
	}

	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	return path
}

func createModule(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module sample\n\ngo 1.27.4\n"), 0600); err != nil {
		t.Fatal(err)
	}

	return root
}
