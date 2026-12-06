package mutationreport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratePreservesResultsWithoutVerifiedSources(t *testing.T) {
	// Cenário: Publica todos os resultados mesmo sem identidade de fontes confirmada
	root := t.TempDir()
	profile := filepath.Join(root, "gremlins.json")
	output := filepath.Join(root, "reports", "mutation.html")

	if err := os.WriteFile(profile, []byte(sampleProfile), 0600); err != nil {
		t.Fatal(err)
	}

	if err := Generate(Options{Root: root, Profile: profile, Output: output, Scope: "changed"}); err != nil {
		t.Fatal(err)
	}

	html := readHTML(t, output)
	for _, want := range []string{
		"Relatório de testes de mutação", "Escopo: Incremental", "50,00%", "66,67%",
		"Identidade das fontes não confirmada", "Concentração das pendências",
		"Código-fonte não disponível</h2>", "4 pendências</strong>", "6 mutantes no arquivo",
		"Detecção das mutações exercitadas.", "1 arquivo afetado.",
		"Localização</span><span>Operador</span><span>Status</span>",
		"class=\"file-path\">internal/commands/logs/get/run.go</p>",
		"data-file-path=\"internal/commands/logs/get/run.go\"", "id=\"search\"", "id=\"status\"",
		"dex-report-theme", "data-status=\"KILLED\"", "data-status=\"LIVED\"",
		"data-status=\"NOT COVERED\"", "data-status=\"TIMED OUT\"",
		"data-status=\"NOT VIABLE\"", "data-status=\"SKIPPED\"",
		"data-pending=\"true\"", "data-pending=\"false\"",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("HTML não contém %q", want)
		}
	}

	for _, unwanted := range []string{"Código-fonte indisponível para este arquivo.</p>", "id=\"namespace\"", "id=\"order\"", "id=\"operator\"", "Alteração inferida</h3>", "Código-fonte completo</summary>", "<script src="} {
		if strings.Contains(html, unwanted) {
			t.Fatalf("HTML contém controle ou fonte indevida: %q", unwanted)
		}
	}

	if strings.Count(html, "class=\"mutation\"") != 6 {
		t.Fatal("registros de mutação não preservados")
	}
}

func TestGenerateRendersVerifiedSourceSafely(t *testing.T) {
	// Cenário: Destaca exclusivamente o operador e escapa o código em todos os contextos HTML
	root := t.TempDir()

	source := "package sample\nconst label = \"ação\" + \"<script>alert(1)</script>\"\n"
	for name, data := range map[string]string{"go.mod": "module dex\n", "sample.go": source} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}

	line := strings.Split(source, "\n")[1]
	profile := Profile{Module: "dex", Files: []FileProfile{{Path: "sample.go", Mutations: []Mutation{
		{Operator: "ARITHMETIC_BASE", Status: NotCovered, Line: 2, Column: strings.Index(line, "+") + 1},
	}}}, MutantsNotCovered: 1}
	zero := 0.0
	profile.TestEfficacy, profile.MutationsCoverage = &zero, &zero

	data, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}

	input, output := filepath.Join(root, "gremlins.json"), filepath.Join(root, "mutation.html")
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}

	if err := Generate(Options{Root: root, Profile: input, Output: output, Scope: "path", VerifiedSources: true}); err != nil {
		t.Fatal(err)
	}

	html := readHTML(t, output)
	for _, want := range []string{"Constante label", "<mark>&#43;</mark>", "Alteração inferida</h3>", "Código-fonte completo</summary>", "&lt;script&gt;alert(1)&lt;/script&gt;", "Escopo: Por caminho", "1 registro · 1 arquivo", "1 mutante em 1 arquivo.", "1 pendência</strong>", "1 mutante no arquivo", "Não cobertos: <strong>1</strong>"} {
		if !strings.Contains(html, want) {
			t.Fatalf("detalhe não contém %q", want)
		}
	}

	if strings.Contains(html, "Eliminados: <strong>0</strong>") || strings.Contains(html, "1 pendências") || strings.Contains(html, "1 mutantes") {
		t.Fatal("contadores zerados ou flexão incorreta no resumo do arquivo")
	}

	if strings.Contains(html, "<script>alert(1)</script>") || strings.Count(html, "Código-fonte completo</summary>") != 1 {
		t.Fatal("fonte não escapada ou duplicada")
	}
}

func TestGenerateRejectsInvalidInputWithoutReplacingReport(t *testing.T) {
	// Cenário: Preserva o relatório publicado quando uma nova entrada é inválida
	root := t.TempDir()

	input, output := filepath.Join(root, "gremlins.json"), filepath.Join(root, "mutation.html")
	if err := os.WriteFile(input, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(output, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, options := range []Options{
		{},
		{Profile: input, Output: output, Scope: "unknown"},
		{Profile: input, Output: input, Scope: "full"},
		{Profile: input, Output: output, Scope: "full"},
	} {
		if err := Generate(options); err == nil {
			t.Fatalf("entrada inválida aceita: %+v", options)
		}
	}

	if got := readHTML(t, output); got != "previous" {
		t.Fatalf("relatório anterior substituído: %q", got)
	}
}

func TestNewPageRanksFiveFiles(t *testing.T) {
	// Cenário: Exibe os cinco arquivos prioritários e agrega as demais pendências
	report := Report{Files: []FileReport{
		{Path: "a.go", Metrics: Metrics{NotCovered: 10}},
		{Path: "b.go", Metrics: Metrics{NotCovered: 9}},
		{Path: "c.go", Metrics: Metrics{NotCovered: 8}},
		{Path: "d.go", Metrics: Metrics{NotCovered: 7}},
		{Path: "e.go", Metrics: Metrics{NotCovered: 6}},
		{Path: "f.go", Metrics: Metrics{NotCovered: 5}},
		{Path: "g.go", Metrics: Metrics{Killed: 1}},
	}}

	page := newPage(report, "full", false)
	if len(page.Ranking) != 5 || page.Affected != 6 || page.Remaining != 5 || page.Ranking[4].Path != "e.go" {
		t.Fatalf("ranking divergente: %+v", page)
	}
}

func TestGenerateLinksAvailableReports(t *testing.T) {
	// Cenário: Integra a navegação do HTML parcial sem criar links para arquivos ausentes.
	root := t.TempDir()

	input := filepath.Join(root, "gremlins.json")
	if err := os.WriteFile(input, []byte(sampleProfile), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "tests.html"), []byte("report"), 0600); err != nil {
		t.Fatal(err)
	}

	output := filepath.Join(root, "mutation", "path", "mutation.html")
	if err := Generate(Options{Profile: input, Output: output, Scope: "path"}); err != nil {
		t.Fatal(err)
	}

	html := readHTML(t, output)
	if !strings.Contains(html, `href="../../tests.html"`) || strings.Contains(html, `href="../../coverage.html"`) {
		t.Fatal("navegação parcial divergente")
	}
}

func TestGenerateRejectsUnverifiedModuleAndInvalidDestination(t *testing.T) {
	// Cenário: Recusa fontes de outro módulo e destinos que impedem a publicação.
	root := t.TempDir()

	input := filepath.Join(root, "gremlins.json")
	if err := os.WriteFile(input, []byte(sampleProfile), 0600); err != nil {
		t.Fatal(err)
	}

	options := Options{Root: root, Profile: input, Output: filepath.Join(root, "mutation.html"), Scope: "full", VerifiedSources: true}
	if err := Generate(options); err == nil {
		t.Fatal("raiz sem módulo aceita")
	}

	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module other\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := Generate(options); err == nil || !strings.Contains(err.Error(), "módulo das fontes") {
		t.Fatalf("módulo incompatível aceito: %v", err)
	}

	options.VerifiedSources = false

	options.Metadata = filepath.Join(root, "missing.json")
	if err := Generate(options); err == nil {
		t.Fatal("metadados ausentes aceitos")
	}

	options.Metadata = ""

	options.Output = filepath.Join(input, "mutation.html")
	if err := Generate(options); err == nil {
		t.Fatal("arquivo comum aceito como diretório de destino")
	}
}

func TestRenderReportRejectsInvalidTemplate(t *testing.T) {
	// Cenário: Falha de interpretação do template preserva o HTML existente.
	output := filepath.Join(t.TempDir(), "mutation.html")
	if err := os.WriteFile(output, []byte("anterior"), 0600); err != nil {
		t.Fatal(err)
	}

	original := reportTemplate

	t.Cleanup(func() { reportTemplate = original })

	reportTemplate = "{{"

	if err := renderReport(output, reportPage{}); err == nil || !strings.Contains(err.Error(), "interpretar template") {
		t.Fatalf("template inválido aceito: %v", err)
	}

	if readHTML(t, output) != "anterior" {
		t.Fatal("relatório anterior alterado")
	}
}

func TestOperatorLabelsAndLargeCounters(t *testing.T) {
	// Cenário: Apresenta operadores conhecidos em português e preserva identificadores futuros.
	for operator, want := range map[string]string{
		"ARITHMETIC_BASE":       "Alteração de operação",
		"CONDITIONALS_NEGATION": "Negação de condição",
		"CONDITIONALS_BOUNDARY": "Alteração de limite",
		"INCREMENT_DECREMENT":   "Incremento e decremento",
		"INVERT_NEGATIVES":      "Inversão de sinal",
		"FUTURE_OPERATOR":       "FUTURE_OPERATOR",
	} {
		if got := operatorLabel(operator); got != want {
			t.Fatalf("operador %s: %q", operator, got)
		}
	}

	if got := quantityLabel(1234567, "mutante", "mutantes"); got != "1.234.567 mutantes" {
		t.Fatalf("contador divergente: %s", got)
	}
}

func TestDetailForPreservesClosureAndUnavailablePosition(t *testing.T) {
	// Cenário: Identifica funções anônimas e mantém detalhes sem coordenadas válidas.
	content := []byte("package sample\nfunc Run() { _ = func() int {return -1}() }\n")
	line := strings.Split(string(content), "\n")[1]
	mutations := []Mutation{
		{Operator: "INVERT_NEGATIVES", Status: Killed, Line: 2, Column: strings.Index(line, "-") + 1},
		{Operator: "ARITHMETIC_BASE", Status: NotCovered, Line: 99, Column: 1},
	}

	source, err := contextualize("sample.go", content, mutations)
	if err != nil {
		t.Fatal(err)
	}

	file := FileReport{Source: source, Mutations: mutations}

	detail := detailFor(file, 0)
	if detail.Owner != "Run() — função anônima" || !strings.Contains(detail.Mutated, "+1") {
		t.Fatalf("closure divergente: %+v", detail)
	}

	if detail := detailFor(file, 1); detail.Issue == "" || len(detail.Lines) != 0 || detail.Mutated != "" {
		t.Fatalf("posição indisponível inventou código: %+v", detail)
	}

	// Um contexto parcial pode identificar a closure sem uma declaração nomeada.
	source.Contexts[0].Owner = ""
	if detail := detailFor(file, 0); detail.Owner != "Função anônima" {
		t.Fatalf("closure sem declaração: %+v", detail)
	}
}

func TestGenerateRejectsRelativePathsWithoutWorkingDirectory(t *testing.T) {
	// Cenário: Interrompe a geração quando o diretório de trabalho deixa de existir.
	root := t.TempDir()

	cwd := filepath.Join(root, "working")
	if err := os.Mkdir(cwd, 0700); err != nil {
		t.Fatal(err)
	}

	t.Chdir(cwd)

	if err := os.Remove(cwd); err != nil {
		t.Skipf("plataforma não permite remover o diretório corrente: %v", err)
	}

	if _, err := os.Getwd(); err == nil {
		t.Skip("plataforma ainda resolve o diretório removido")
	}

	absolute := filepath.Join(root, "gremlins.json")
	for _, options := range []Options{
		{Profile: "gremlins.json", Output: filepath.Join(root, "mutation.html"), Scope: "full"},
		{Profile: absolute, Output: "mutation.html", Scope: "full"},
	} {
		if err := Generate(options); err == nil || !os.IsNotExist(err) {
			t.Fatalf("diretório removido não pode gerar relatório: %v", err)
		}
	}

	if _, err := os.Stat(filepath.Join(root, "mutation.html")); !os.IsNotExist(err) {
		t.Fatalf("publicação inesperada: %v", err)
	}
}

func readHTML(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}
