package testreport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClassifiesRealPackageResponsibilities(t *testing.T) {
	// Cenário: TOOL-REPORT-006 — Organiza pacotes conforme sua responsabilidade
	// Dado pacotes de comandos, providers, core e integração
	// Quando o relatório classificar as origens
	// Então deve preservar namespace, comando e capacidade
	// Subteste: "dex/internal/commands/logs/get/service" — Classifica serviço de coleta de logs
	// Subteste: "dex/internal/commands/logs/shared/collect" — Classifica coleta compartilhada de logs
	// Subteste: "dex/internal/commands/config" — Classifica raiz do namespace config
	// Subteste: "dex/internal/providers/sshfs" — Classifica provedor SSH/SFTP
	// Subteste: "dex/internal/core/files" — Classifica utilitário compartilhado de arquivos
	// Subteste: "dex/internal/shared/inventory/v5" — Classifica inventário v5
	// Subteste: "dex/tests/integration" — Classifica suíte de integração PTY
	// Subteste: "dex/internal/tools/testreport" — Classifica ferramenta interna de relatórios
	// Subteste: "dex/example/other" — Mantém pacote desconhecido sem classificação

	cases := []struct {
		name, suite                    string
		namespace, command, capability string
	}{
		{"dex/internal/commands/logs/get/service", "unit", "logs", "get", "service"},
		{"dex/internal/commands/logs/shared/collect", "unit", "logs", "shared", "collect"},
		{"dex/internal/commands/config", "unit", "config", "root", "command"},
		{"dex/internal/providers/sshfs", "unit", "providers", "sshfs", "provider"},
		{"dex/internal/core/files", "unit", "core", "files", "shared utility"},
		{"dex/internal/shared/inventory/v5", "unit", "inventory", "v5", "inventory"},
		{"dex/tests/integration", "integration", "integration", "terminal", "PTY"},
		{"dex/internal/tools/testreport", "unit", "tooling", "testreport", "reporting"},
		{"dex", "unit", "cli", "root", "entrypoint"},
		{"dex/example/other", "unit", "other", "unclassified", "other"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			namespace, command, capability := classifyPackage("dex", tc.name, tc.suite)
			if namespace != tc.namespace || command != tc.command || capability != tc.capability {
				t.Fatalf("unexpected classification: %s/%s/%s", namespace, command, capability)
			}
		})
	}
}

func TestSharesBDDWithParametrizedSubtests(t *testing.T) {
	// Cenário: TOOL-REPORT-007 — Compartilha BDD entre variações da mesma função
	// Dado um comentário BDD na função principal e dois subtestes
	// Quando os resultados forem apresentados
	// Então as duas variações devem preservar o mesmo ID sem falso aviso de duplicidade

	root := createModule(t)

	dir := filepath.Join(root, "internal", "core", "files")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}

	code := `package files
import "testing"
func TestCopy(t *testing.T) {
    // Cenário: CORE-FILES-010 — Mantém integridade
    // Dado uma origem válida
    // Quando copiar
    // Então deve preservar os dados
    t.Run("success", func(t *testing.T) {})
    t.Run("empty", func(t *testing.T) {})
}`
	if err := os.WriteFile(filepath.Join(dir, "copy_test.go"), []byte(code), 0600); err != nil {
		t.Fatal(err)
	}

	path := writeEvents(t,
		testEvent{Package: "sample/internal/core/files", Test: "TestCopy/success", Action: "pass"},
		testEvent{Package: "sample/internal/core/files", Test: "TestCopy/empty", Action: "skip"},
		testEvent{Package: "sample/internal/core/files", Test: "TestCopy", Action: "pass"},
	)

	run, err := readTestRun(path, "unit")
	if err != nil {
		t.Fatal(err)
	}

	view := buildReport(root, []*testRun{run})
	if len(view.Warnings) != 0 || view.Summary.Total != 2 || view.Summary.Skipped != 1 || len(view.Groups) != 1 {
		t.Fatalf("incorrect report: %+v", view)
	}

	for _, tc := range view.Groups[0].Cases {
		if tc.Identifier != "CORE-FILES-010" || len(tc.Steps) != 3 ||
			strings.Contains(tc.Name, "Mantém integridade") {
			t.Fatalf("subtest lost inherited ID or its own name: %+v", tc)
		}
	}
}

func TestInformsIncompleteAndUnclassifiedResults(t *testing.T) {
	// Cenário: TOOL-REPORT-008 — Não transforma evento incompleto em aprovação
	// Dado um teste iniciado sem resultado terminal
	// Quando o relatório for consolidado
	// Então deve indicar estado incompleto e responsabilidade desconhecida

	root := createModule(t)
	path := writeEvents(t, testEvent{Package: "sample/unknown/category", Test: "TestStarted", Action: "run"})

	run, err := readTestRun(path, "unit")
	if err != nil {
		t.Fatal(err)
	}

	view := buildReport(root, []*testRun{run})
	if view.Summary.Incomplete != 1 || view.Summary.Passed != 0 || view.Groups[0].Command != "unclassified" {
		t.Fatalf("incomplete run marked as success: %+v", view)
	}
}

func TestCombinesIndependentTestSuites(t *testing.T) {
	// Cenário: TOOL-REPORT-009 — Consolida suítes sem reclassificar testes
	// Dado resultados unitários e de integração separados
	// Quando o resumo for construído
	// Então ambos devem conservar o tipo de execução real

	unit, err := readTestRun(writeEvents(t, testEvent{Package: "sample", Test: "TestUnit", Action: "pass"}), "unit")
	if err != nil {
		t.Fatal(err)
	}

	integration, err := readTestRun(writeEvents(t, testEvent{Package: "sample/tests/integration", Test: "TestTerminal", Action: "pass"}), "integration")
	if err != nil {
		t.Fatal(err)
	}

	view := buildReport(createModule(t), []*testRun{unit, integration})
	if view.Scope != "unit + integration" || view.Summary.Total != 2 || len(view.Groups) != 2 {
		t.Fatalf("invalid suite combination: %+v", view)
	}
}

func TestReportDetectsInterruptedExecution(t *testing.T) {
	// Cenário: Preserva resultados terminais e identifica interrupções entre eventos JSON válidos

	for _, tc := range []struct {
		name   string
		events []testEvent
		want   summary
		issues []string
	}{
		// Cenário: Sinaliza pacote iniciado sem executar cenários
		{"package-start", []testEvent{
			{Package: "sample", Action: "start"},
			{Package: "sample", Action: "output", Output: "preparando pacote"},
		}, summary{}, []string{"unit · sample (incompleto)"}},
		// Cenário: Preserva aprovação do subteste sem ocultar interrupção do pai e do pacote
		{"parent-interrupted", []testEvent{
			{Package: "sample", Action: "start"},
			{Package: "sample", Test: "TestParent", Action: "run"},
			{Package: "sample", Test: "TestParent", Action: "output", Output: "preparando encerramento"},
			{Package: "sample", Test: "TestParent/child", Action: "pass"},
		}, summary{Total: 1, Passed: 1}, []string{"unit · sample/TestParent (incompleto)", "unit · sample (incompleto)"}},
		// Cenário: Sinaliza ausência do resultado do pacote mesmo com teste aprovado
		{"package-interrupted", []testEvent{
			{Package: "sample", Action: "start"},
			{Package: "sample", Test: "TestDone", Action: "pass"},
		}, summary{Total: 1, Passed: 1}, []string{"unit · sample (incompleto)"}},
		// Cenário: Preserva falha terminal do pacote e identifica pai interrompido
		{"parent-with-package-failure", []testEvent{
			{Package: "sample", Action: "start"},
			{Package: "sample", Test: "TestParent", Action: "run"},
			{Package: "sample", Test: "TestParent/child", Action: "pass"},
			{Package: "sample", Action: "fail", Output: "timeout"},
		}, summary{Total: 1, Passed: 1}, []string{"unit · sample/TestParent (incompleto)", "unit · sample (package failure)"}},
		// Cenário: Não duplica teste folha incompleto como problema de teste principal
		{"leaf-interrupted", []testEvent{
			{Package: "sample", Action: "start"},
			{Package: "sample", Test: "TestLeaf", Action: "run"},
		}, summary{Total: 1, Incomplete: 1}, []string{"unit · sample (incompleto)"}},
		// Cenário: Não sinaliza segmento de nome implícito como teste interrompido
		{"implicit-segment", []testEvent{
			{Package: "sample", Action: "start"},
			{Package: "sample", Test: "TestParent", Action: "run"},
			{Package: "sample", Test: "TestParent/a/b", Action: "pass"},
			{Package: "sample", Test: "TestParent", Action: "pass"},
			{Package: "sample", Action: "pass"},
		}, summary{Total: 1, Passed: 1}, nil},
		// Cenário: Aceita resultados terminais de pacotes ignorados sem criar cenários
		{"skipped-package", []testEvent{
			{Package: "sample", Action: "start"},
			{Package: "sample", Action: "skip"},
		}, summary{}, nil},
		// Cenário: Identifica interrupção de teste principal aninhado sem duplicar cenários
		{"nested-parent", []testEvent{
			{Package: "sample", Action: "start"},
			{Package: "sample", Test: "TestParent", Action: "run"},
			{Package: "sample", Test: "TestParent/nested", Action: "run"},
			{Package: "sample", Test: "TestParent/nested/leaf", Action: "skip"},
			{Package: "sample", Test: "TestParent", Action: "pass"},
			{Package: "sample", Action: "pass"},
		}, summary{Total: 1, Skipped: 1}, []string{"unit · sample/TestParent/nested (incompleto)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run, err := readTestRun(writeEvents(t, tc.events...), "unit")
			if err != nil {
				t.Fatal(err)
			}

			view := buildReport(createModule(t), []*testRun{run})
			if view.Summary != tc.want || len(view.Issues) != len(tc.issues) || len(view.Warnings) != 0 {
				t.Fatalf("unexpected report: %+v", view)
			}

			assertInterruptedReportIssues(t, view, tc.issues, tc.name)
		})
	}
}

func TestReportUsesExplicitCIIdentity(t *testing.T) {
	// Cenário: Prioriza pipeline e utiliza job somente quando não há pipeline
	for _, tc := range []struct{ name, pipeline, job, want string }{
		// Cenário: Prioriza identificador de pipeline
		{"pipeline", "123", "456", "GitLab pipeline 123"},
		// Cenário: Preserva identificador de job sem pipeline
		{"job", "", "456", "GitLab job 456"},
		// Cenário: Identifica execução local sem metadados de CI
		{"local", "", "", "Local execution"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CI_PIPELINE_ID", tc.pipeline)
			t.Setenv("CI_JOB_ID", tc.job)

			view := buildReport(createModule(t), nil)
			if view.RunID != tc.want || view.Summary.Total != 0 ||
				view.StartedAt != "Unavailable" || view.Duration != "Unavailable" {
				t.Fatalf("metadados de execução incorretos: %+v", view)
			}
		})
	}
}

func TestReportSortsResultsAcrossSuitesAndPackages(t *testing.T) {
	// Cenário: Ordena cenários de mesma responsabilidade sem fundir suítes ou pacotes
	unit := &testRun{Suite: "unit", Packages: make(map[string]*packageRun)}

	integration := &testRun{Suite: "integration", Packages: make(map[string]*packageRun)}
	for _, run := range []*testRun{unit, integration} {
		for _, pkg := range []string{"external/z/files", "external/a/files"} {
			for _, name := range []string{"TestZulu", "TestAlpha"} {
				run.consume(testEvent{Package: pkg, Test: name, Action: "pass"})
			}
		}
	}

	view := buildReport(createModule(t), []*testRun{unit, integration})
	if view.Summary != (summary{Total: 8, Passed: 8}) || len(view.Groups) != 1 || len(view.Warnings) != 0 {
		t.Fatalf("consolidação alterou resultados: %+v", view)
	}

	assertReportCaseOrder(t, view)
}

func TestReportWarnsAboutTruncatedPackageFailure(t *testing.T) {
	// Cenário: Sinaliza truncamento de diagnóstico de pacote mesmo com teste falho
	run, err := readTestRun(writeEvents(t,
		testEvent{Package: "sample", Action: "output", Output: strings.Repeat("a", outputLimit+1)},
		testEvent{Package: "sample", Test: "TestFailure", Action: "fail"},
		testEvent{Package: "sample", Action: "fail"},
	), "unit")
	if err != nil {
		t.Fatal(err)
	}

	view := buildReport(createModule(t), []*testRun{run})
	if view.Summary != (summary{Total: 1, Failed: 1}) || len(view.Issues) != 0 ||
		len(view.Warnings) != 1 || view.Warnings[0] != "sample: package output was truncated" {
		t.Fatalf("diagnóstico truncado deve ser sinalizado sem duplicar falha: %+v", view)
	}
}

func assertInterruptedReportIssues(t *testing.T, view reportView, issues []string, name string) {
	t.Helper()

	for i, want := range issues {
		if view.Issues[i].Label != want {
			t.Fatalf("unexpected diagnostic: %+v; want %s", view.Issues[i], want)
		}

		if strings.Contains(want, "(incompleto)") && !strings.Contains(view.Issues[i].Detail, "sem resultado terminal") {
			t.Fatalf("missing interruption reason: %+v", view.Issues[i])
		}
	}

	if name == "parent-interrupted" && !strings.Contains(view.Issues[0].Detail, "preparando encerramento") {
		t.Fatal("parent output must remain available")
	}

	if name == "package-start" && !strings.Contains(view.Issues[0].Detail, "preparando pacote") {
		t.Fatal("package output must remain available")
	}
}

func assertReportCaseOrder(t *testing.T, view reportView) {
	t.Helper()

	i := 0

	for _, suite := range []string{"integration", "unit"} {
		for _, pkg := range []string{"external/a/files", "external/z/files"} {
			for _, name := range []string{"TestAlpha", "TestZulu"} {
				item := view.Groups[0].Cases[i]
				if item.Suite != suite || item.Package != pkg || item.Function != name {
					t.Fatalf("ordem incorreta na posição %d: %+v", i, item)
				}

				i++
			}
		}
	}
}
