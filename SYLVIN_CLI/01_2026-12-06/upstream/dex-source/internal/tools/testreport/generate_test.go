package testreport

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestGenerateRejectsMissingInputsAndInvalidOutputPath(t *testing.T) {
	// Cenário: TOOL-REPORT-010 — Falha com diagnóstico e sem resultado fictício
	// Dado entradas ausentes ou um destino que não permite criar o relatório
	// Quando o gerador for executado
	// Então deve devolver erro e não criar um HTML inválido

	root := createModule(t)

	output := filepath.Join(t.TempDir(), "tests.html")
	if err := Generate(root, "", "", output); err == nil {
		t.Fatal("missing inputs must not create an empty success report")
	}

	if err := Generate(root, filepath.Join(root, "missing.json"), "", output); err == nil {
		t.Fatal("nonexistent input must fail")
	}

	input := writeEvents(t, testEvent{Package: "sample", Test: "TestExample", Action: "pass"})

	blocked := filepath.Join(t.TempDir(), "occupied")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}

	err := Generate(root, input, "", filepath.Join(blocked, "tests.html"))

	var cause *os.PathError
	if err == nil || !errors.As(err, &cause) || !strings.Contains(err.Error(), "prepare report directory") {
		t.Fatalf("invalid output directory must preserve the preparation error: %v", err)
	}

	if got, err := os.ReadFile(blocked); err != nil || string(got) != "not a directory" {
		t.Fatalf("blocked destination must remain unchanged: %q / %v", got, err)
	}

	if entries, err := os.ReadDir(filepath.Dir(blocked)); err != nil || len(entries) != 1 || entries[0].Name() != "occupied" {
		t.Fatalf("preparation failure must not leave temporary files: %v / %v", entries, err)
	}

	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("invalid inputs should not publish a report: %v", err)
	}
}

func TestGeneratesSafeOfflineHTML(t *testing.T) {
	// Cenário: TOOL-REPORT-004 — Escapa a saída dos testes no HTML
	// Dado um teste que emite conteúdo semelhante a HTML executável
	// Quando o relatório offline for gerado
	// Então a saída deve ser exibida como texto e não executada

	root := createModule(t)
	path := writeEvents(t,
		testEvent{Package: "sample", Test: "TestUnsafeOutput", Action: "output", Output: "<script>alert('unsafe')</script>"},
		testEvent{Package: "sample", Test: "TestUnsafeOutput", Action: "fail"},
	)

	out := filepath.Join(t.TempDir(), "tests.html")
	if err := Generate(root, path, "", out); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	html := string(data)
	if strings.Contains(html, "<script>alert('unsafe')</script>") ||
		!strings.Contains(html, "&lt;script&gt;alert") ||
		!strings.Contains(html, "TestUnsafeOutput") {
		t.Fatal("HTML did not escape output or lost the failed test")
	}
}

func TestGenerateUsesDexThemeOffline(t *testing.T) {
	// Cenário: TOOL-REPORT-025 — Mantém a identidade visual e a troca de tema offline
	// Dado um relatório gerado somente com os eventos locais do Go
	// Quando o HTML for renderizado
	// Então deve oferecer os temas do Dex sem depender de recursos externos

	root := createModule(t)
	input := writeEvents(t, testEvent{Package: "sample", Test: "TestTheme", Action: "pass"})

	output := filepath.Join(t.TempDir(), "tests.html")
	if err := Generate(root, input, "", output); err != nil {
		t.Fatal(err)
	}

	html, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}

	page := string(html)
	for _, marker := range []string{
		"--accent:#087454", "--accent:#90e2b5",
		"--bg:#fff", "--bg:#101815",
		"Inter,ui-sans-serif", "prefers-color-scheme:dark",
		`id="theme-toggle"`, `aria-label="Ativar tema escuro"`,
		`data-theme="dark"`, "dex-testreport-theme",
		"localStorage.getItem", "localStorage.setItem",
		"TestTheme", "Cenários por responsabilidade",
		`lang="pt-BR"`, "Todos os status", "Todas as suítes",
		"Relatório de execução dos testes",
	} {
		if !strings.Contains(page, marker) {
			t.Errorf("expected offline report feature %q", marker)
		}
	}

	for _, external := range []string{"<script src=", "<link rel=\"stylesheet\"", "@import url(", "https://fonts."} {
		if strings.Contains(page, external) {
			t.Errorf("report must remain self-contained: %q", external)
		}
	}
}

func TestGenerateWarnsAboutUnavailableSourceMetadata(t *testing.T) {
	// Cenário: TOOL-REPORT-011 — Mantém resultados sem acesso aos fontes BDD
	// Dado um JSON válido sem go.mod na raiz indicada
	// Quando o gerador for executado
	// Então deve preservar os resultados e informar a limitação dos metadados

	root := t.TempDir()
	input := writeEvents(t, testEvent{Package: "sample", Test: "TestExample", Action: "pass"})

	output := filepath.Join(t.TempDir(), "tests.html")
	if err := Generate(root, input, "", output); err != nil {
		t.Fatal(err)
	}

	html, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(html), "BDD source unavailable") ||
		!strings.Contains(string(html), "TestExample") {
		t.Fatal("missing source metadata must not suppress proven test results")
	}
}

func TestGeneratesEditorialAuditFromDisplayedTestTitles(t *testing.T) {
	// Cenário: TOOL-REPORT-030 — Audita títulos reais sem supor o idioma do fallback
	// Dado funções com e sem título editorial e subtestes BDD parcialmente documentados
	// Quando os resultados forem consolidados no HTML e na auditoria textual
	// Então ambos devem contar os mesmos cenários e preservar os identificadores Go

	root := createModule(t)

	dir := filepath.Join(root, "internal", "core", "files")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}

	source := `package files
import "testing"
func TestDocumented(t *testing.T) {
	// Cenário: Exibe a seleção confirmada
	t.Helper()
}
func TestFallback(t *testing.T) { t.Helper() }
func TestVariations(t *testing.T) {
	// Cenário: CORE-FILES-015 — Recusa opções inválidas
	// Dado um conjunto de opções
	// Quando cada opção for validada
	// Então deve recusar entradas incorretas
	for _, tc := range []struct { name string }{
		// Cenário: Recusa opção desconhecida
		{"unknown"},
		{"without title"},
	} {
		t.Run(tc.name, func(t *testing.T) { t.Helper() })
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "audit_test.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}

	input := writeEvents(t,
		testEvent{Package: "sample/internal/core/files", Test: "TestDocumented", Action: "pass"},
		testEvent{Package: "sample/internal/core/files", Test: "TestFallback", Action: "pass"},
		testEvent{Package: "sample/internal/core/files", Test: "TestVariations/unknown", Action: "pass"},
		testEvent{Package: "sample/internal/core/files", Test: "TestVariations/without_title", Action: "pass"},
	)
	base := t.TempDir()
	html := filepath.Join(base, "tests.html")

	audit := filepath.Join(base, "audit", "editorial-audit.txt")
	if err := GenerateWithEditorialAudit(root, input, "", html, audit); err != nil {
		t.Fatal(err)
	}

	page, err := os.ReadFile(html)
	if err != nil {
		t.Fatal(err)
	}

	output, err := os.ReadFile(audit)
	if err != nil {
		t.Fatal(err)
	}

	assertEditorialAuditTitles(t, string(output), page)

	if err := GenerateWithEditorialAudit(root, input, "", filepath.Join(base, "other.html"),
		filepath.Join(base, "tests.html", "blocked.txt")); err == nil {
		t.Fatal("invalid audit destination must not report successful publication")
	}
}

func TestGenerateDisplaysInterruptedExecution(t *testing.T) {
	// Cenário: Exibe interrupções no HTML sem alterar os totais dos subtestes

	root := createModule(t)
	input := writeEvents(t,
		testEvent{Package: "sample", Action: "start"},
		testEvent{Package: "sample", Test: "TestParent", Action: "run"},
		testEvent{Package: "sample", Test: "TestParent", Action: "output", Output: "<script>interrupted</script>"},
		testEvent{Package: "sample", Test: "TestParent/child", Action: "pass"},
	)

	output := filepath.Join(t.TempDir(), "tests.html")
	if err := Generate(root, input, "", output); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}

	page := string(raw)
	for _, expected := range []string{
		"Problemas de pacotes e testes principais (2)",
		"unit · sample/TestParent (incompleto)",
		"unit · sample (incompleto)",
		"Teste principal observado sem resultado terminal",
		"Pacote observado sem resultado terminal",
		"&lt;script&gt;interrupted&lt;/script&gt;",
		`<div class="card"><div class="number">1</div><div class="label">Cenários</div></div>`,
		`<div class="card pass"><div class="number">1</div><div class="label">Aprovados</div></div>`,
	} {
		if !strings.Contains(page, expected) {
			t.Errorf("missing execution evidence: %s", expected)
		}
	}

	if strings.Contains(page, "<script>interrupted</script>") {
		t.Fatal("execution output must remain escaped")
	}
}

func TestGenerateLinksAvailableCoverage(t *testing.T) {
	// Cenário: Exibe navegação para cobertura somente quando o HTML correspondente existe

	root := createModule(t)
	input := writeEvents(t, testEvent{Package: "sample", Test: "TestExample", Action: "pass"})
	dir := t.TempDir()
	output := filepath.Join(dir, "tests.html")

	coverage := filepath.Join(dir, "coverage.html")
	if err := os.WriteFile(filepath.Join(dir, "mutation.html"), []byte("<!doctype html>"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, content := range []string{"", "<!doctype html><title>Coverage</title>"} {
		if err := os.WriteFile(coverage, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}

		if err := Generate(root, input, "", output); err != nil {
			t.Fatal(err)
		}

		data, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}

		if strings.Contains(string(data), `href="coverage.html"`) != (content != "") || !strings.Contains(string(data), `href="mutation.html"`) {
			t.Fatal("unexpected navigation availability")
		}
	}

	if err := os.Remove(coverage); err != nil {
		t.Fatal(err)
	}

	if err := Generate(root, input, "", output); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(output)
	if err != nil || strings.Contains(string(data), `href="coverage.html"`) {
		t.Fatalf("missing coverage must not be linked: %v", err)
	}
}

func TestPresentationLabelsStaySeparateFromTestData(t *testing.T) {
	// Cenário: Apresenta rótulos em português sem modificar estados internos

	labels := []struct {
		name string
		got  string
		want string
	}{
		// Cenário: Apresenta estado de aprovação em português
		{name: "success", got: statusLabel("pass"), want: "Aprovado"},
		// Cenário: Apresenta estado de falha em português
		{name: "failure", got: statusLabel("fail"), want: "Falhou"},
		// Cenário: Apresenta estado ignorado em português
		{name: "skipped", got: statusLabel("skip"), want: "Ignorado"},
		// Cenário: Apresenta estado incompleto em português
		{name: "incomplete", got: statusLabel("incomplete"), want: "Incompleto"},
		// Cenário: Preserva estado desconhecido sem inventar tradução
		{name: "unknown status", got: statusLabel("other"), want: "other"},
		// Cenário: Apresenta suíte unitária em português
		{name: "unit", got: suiteLabel("unit"), want: "Unitário"},
		// Cenário: Apresenta suíte de integração em português
		{name: "integration", got: suiteLabel("integration"), want: "Integração"},
		// Cenário: Apresenta escopo combinado em português
		{name: "combined", got: suiteLabel("unit + integration"), want: "Unitário + integração"},
		// Cenário: Preserva identificador de suíte desconhecida
		{name: "unknown suite", got: suiteLabel("custom"), want: "custom"},
		// Cenário: Apresenta utilitário compartilhado em português
		{name: "shared capability", got: capabilityLabel("shared utility"), want: "utilitário compartilhado"},
		// Cenário: Preserva capacidade desconhecida
		{name: "unknown capability", got: capabilityLabel("other"), want: "other"},
		// Cenário: Apresenta execução local em português
		{name: "local run", got: metadataLabel("Local execution"), want: "Execução local"},
		// Cenário: Apresenta metadado indisponível em português
		{name: "unavailable", got: metadataLabel("Unavailable"), want: "Indisponível"},
		// Cenário: Apresenta intervalo observado em português
		{name: "event span", got: metadataLabel("0.20 s (observed event span)"), want: "0.20 s (intervalo observado)"},
		// Cenário: Preserva identificador do pipeline GitLab
		{name: "pipeline", got: metadataLabel("GitLab pipeline 123"), want: "Pipeline GitLab 123"},
		// Cenário: Preserva identificador do job GitLab
		{name: "job", got: metadataLabel("GitLab job 456"), want: "Job GitLab 456"},
	}
	for _, tc := range labels {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Fatalf("label mismatch: got %q, want %q", tc.got, tc.want)
			}
		})
	}
}

func TestRenderPreservesOutputOnTemplateFailure(t *testing.T) {
	// Cenário: Preserva relatório anterior quando o template está ausente ou inválido

	for _, tc := range []struct {
		name      string
		templates fstest.MapFS
		want      string
	}{
		// Cenário: Não substitui relatório quando o template não existe
		{"missing", fstest.MapFS{}, "load HTML template"},
		// Cenário: Não substitui relatório quando a sintaxe do template é inválida
		{"invalid", fstest.MapFS{"report.html": &fstest.MapFile{Data: []byte("{{if}}")}}, "parse HTML template"},
		// Cenário: Não substitui relatório quando o template referencia campo inexistente
		{"execution", fstest.MapFS{"report.html": &fstest.MapFile{Data: []byte("prefix {{.UnknownField}}")}}, "render report"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()

			output := filepath.Join(dir, "tests.html")
			if err := os.WriteFile(output, []byte("previous"), 0600); err != nil {
				t.Fatal(err)
			}

			err := renderReport(output, reportView{}, tc.templates)
			if err == nil || !strings.Contains(err.Error(), tc.want) ||
				(tc.name == "missing" && !errors.Is(err, os.ErrNotExist)) {
				t.Fatalf("template error must preserve stage and cause: %v", err)
			}

			assertTemplateFailurePreservesReport(t, output, dir)
		})
	}
}

func TestGeneratePreservesDestinationOnPublicationFailure(t *testing.T) {
	// Cenário: Não substitui diretório existente nem deixa HTML temporário após falha
	root := createModule(t)
	input := writeEvents(t, testEvent{Package: "sample", Test: "TestExample", Action: "pass"})
	dir := t.TempDir()

	output := filepath.Join(dir, "tests.html")
	if err := os.Mkdir(output, 0700); err != nil {
		t.Fatal(err)
	}

	previous := filepath.Join(output, "keep.txt")
	if err := os.WriteFile(previous, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}

	err := Generate(root, input, "", output)

	var pathErr *os.LinkError
	if err == nil || !strings.Contains(err.Error(), "publish report") || !errors.As(err, &pathErr) {
		t.Fatalf("falha de publicação deve ser preservada: %v", err)
	}

	if got, err := os.ReadFile(previous); err != nil || string(got) != "preserve" {
		t.Fatalf("destino anterior modificado: %q / %v", got, err)
	}

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "tests.html" {
		t.Fatalf("arquivo temporário não removido: %v / %v", entries, err)
	}
}

func TestGenerateRejectsUnwritableDirectory(t *testing.T) {
	// Cenário: Preserva HTML anterior quando não pode criar arquivo temporário
	root := createModule(t)
	input := writeEvents(t, testEvent{Package: "sample", Test: "TestExample", Action: "pass"})
	dir := t.TempDir()

	output := filepath.Join(dir, "tests.html")
	if err := os.WriteFile(output, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Error(err)
		}
	})

	probe, err := os.CreateTemp(dir, ".probe-")
	if err == nil {
		if err := probe.Close(); err != nil {
			t.Fatal(err)
		}

		if err := os.Remove(probe.Name()); err != nil {
			t.Fatal(err)
		}

		t.Skip("ambiente permite escrita mesmo sem permissão de diretório")
	}

	if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}

	err = Generate(root, input, "", output)
	if !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), "create report") {
		t.Fatalf("falha de criação não preservada: %v", err)
	}

	if got, err := os.ReadFile(output); err != nil || string(got) != "previous" {
		t.Fatalf("HTML anterior modificado: %q / %v", got, err)
	}
}

func assertEditorialAuditTitles(t *testing.T, report string, page []byte) {
	t.Helper()

	for _, expected := range []string{
		"Cenários executados: 4",
		"Títulos com descrição editorial: 2",
		"Títulos usando fallback Go: 2",
		"Funções sem título: 1",
		"Subtestes sem título: 1",
		"[FUNÇÃO] TestFallback",
		"[SUBTESTE] TestVariations/without_title",
		"TestVariations/unknown",
	} {
		if expected == "TestVariations/unknown" {
			if strings.Contains(report, expected) {
				t.Fatal("documented subtests must not be listed as fallback")
			}

			continue
		}

		if !strings.Contains(report, expected) {
			t.Errorf("missing audit evidence: %q", expected)
		}
	}

	for _, expected := range []string{"Exibe a seleção confirmada", "Recusa opção desconhecida", "without title"} {
		if !strings.Contains(string(page), expected) {
			t.Errorf("generated HTML lost displayed title %q", expected)
		}
	}
}

func assertTemplateFailurePreservesReport(t *testing.T, output, dir string) {
	t.Helper()

	if got, err := os.ReadFile(output); err != nil || string(got) != "previous" {
		t.Fatalf("previous report altered: %q / %v", got, err)
	}

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "tests.html" {
		t.Fatalf("unexpected temporary files: %v / %v", entries, err)
	}
}
