package coverreport

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestGenerateOfflineCoverage(t *testing.T) {
	// Cenário: Gera HTML autocontido com métricas, agrupamentos, lacunas e código escapado
	// Dado um perfil de cobertura e o código-fonte correspondente
	// Quando o gerador publicar o relatório
	// Então deve apresentar os valores reais e preservar a identidade visual
	// E o conteúdo do código não pode ser interpretado como HTML

	root := t.TempDir()
	writeSourceFixture(t, root, "go.mod", "module dex\n")

	line := "func Run() { println(\"ação <script>\") }"
	writeSourceFixture(t, root, "internal/commands/config/validate/command.go", "package validate\n"+line+"\n")
	profile := filepath.Join(root, "coverage.out")
	text := fmt.Sprintf("mode: set\ndex/internal/commands/config/validate/command.go:2.12,2.%d 2 0\n", len(line)+1)
	writeSourceFixture(t, root, "coverage.out", text)
	output := filepath.Join(root, "reports", "coverage.html")
	writeSourceFixture(t, root, "reports/tests.html", "<!doctype html>")
	writeSourceFixture(t, root, "reports/mutation.html", "<!doctype html>")
	t.Setenv("CI_PIPELINE_ID", "1234")
	t.Setenv("CI_JOB_ID", "")

	if err := Generate(Options{Root: root, Profile: profile, Output: output, Scope: ScopeCombined}); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}

	html := string(data)
	for _, expected := range []string{
		"lang=\"pt-BR\"", "Relatório de cobertura de código", "Unitário &#43; integração",
		"Pipeline GitLab 1234", "0,0%", "config / validate", "command.go", "Run()",
		"2:12", "Instruções não cobertas", "Concentração das lacunas",
		"id=\"theme-toggle\"", "dex-report-theme", "prefers-color-scheme:dark",
		"href=\"tests.html\"", "href=\"mutation.html\"", "class=\"source-template\"", "class=\"uncovered\"",
		"ação &lt;script&gt;",
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("missing HTML content: %q", expected)
		}
	}

	for _, unexpected := range []string{"ZgotmplZ", "ação <script>", "<script src=", "<link rel=\"stylesheet\""} {
		if strings.Contains(html, unexpected) {
			t.Errorf("unexpected HTML content: %q", unexpected)
		}
	}
}

func TestGenerateWithoutSourceOrTests(t *testing.T) {
	// Cenário: Mantém lacunas e alerta de código indisponível sem criar link para relatório ausente

	root := t.TempDir()
	writeSourceFixture(t, root, "go.mod", "module dex\n")
	writeSourceFixture(t, root, "coverage.out", "mode: set\ndex/missing.go:2.1,3.1 3 0\n")
	output := filepath.Join(root, "coverage.html")

	t.Setenv("CI_PIPELINE_ID", "")
	t.Setenv("CI_JOB_ID", "5678")

	if err := Generate(Options{Root: root, Profile: filepath.Join(root, "coverage.out"), Output: output, Scope: ScopeIntegration}); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}

	html := string(data)
	if !strings.Contains(html, "Avisos do relatório (1)") ||
		!strings.Contains(html, "3 instruções estão em arquivos sem detalhamento confiável") ||
		!strings.Contains(html, "Job GitLab 5678") ||
		!strings.Contains(html, `<td class="gap-owner">Não disponível</td>`) ||
		strings.Contains(html, "href=\"tests.html\"") ||
		strings.Contains(html, "<template class=\"source-template\">") {
		t.Fatal("unexpected handling of unavailable artifacts")
	}
}

func TestGenerateEmptyProfile(t *testing.T) {
	// Cenário: Exibe ausência de instruções sem indicar cobertura completa

	root := t.TempDir()
	writeSourceFixture(t, root, "go.mod", "module dex\n")
	writeSourceFixture(t, root, "coverage.out", "mode: set\n")
	output := filepath.Join(root, "coverage.html")

	t.Setenv("CI_PIPELINE_ID", "")
	t.Setenv("CI_JOB_ID", "")

	if err := Generate(Options{Root: root, Profile: filepath.Join(root, "coverage.out"), Output: output, Scope: ScopeUnit}); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}

	html := string(data)
	if !strings.Contains(html, "Nenhuma instrução instrumentada neste perfil.") ||
		!strings.Contains(html, "Nenhum arquivo instrumentado neste perfil.") ||
		!strings.Contains(html, "Execução: Local") || strings.Contains(html, "100,0%") {
		t.Fatal("incorrect empty profile presentation")
	}
}

func TestCoverageVerifierExplainsFunctionTotals(t *testing.T) {
	// Cenário: Distingue instruções fora de funções nomeadas de divergências não explicadas

	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("verificação do pipeline exige shell POSIX")
	}

	script, err := filepath.Abs("../../../scripts/coverage-verify.sh")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, source, blocks, override, corrupt, want string
		warning, rejected                             bool
	}{
		// Cenário: Explica inicializador não coberto fora das funções nomeadas
		{"missed-initializer", "package example\nvar value = func() int { return 1 }()\nfunc Run() { println(value) }\n", "2.24,2.35 1 0\n3.12,3.30 2 1\n", "", "", "Nota: instruções fora de funções nomeadas: 1 (0 cobertas)", false, false},
		// Cenário: Explica inicializador coberto mesmo quando a função não executa
		{"covered-initializer", "package example\nvar value = func() int { return 1 }()\nfunc Run() { println(value) }\n", "2.24,2.35 1 1\n3.12,3.30 2 0\n", "", "", "Nota: instruções fora de funções nomeadas: 1 (1 cobertas)", false, false},
		// Cenário: Preserva aviso quando o resumo não corresponde à partição por função
		{"unexplained", "package example\nvar value = func() int { return 1 }()\nfunc Run() { println(value) }\n", "2.24,2.35 1 0\n3.12,3.30 2 1\n", "66.7%", "", "Aviso: divergência não explicada", true, false},
		// Cenário: Não emite diagnóstico de divergência quando os totais concordam
		{"same-total", "package example\nfunc Run() { println(1) }\n", "2.12,2.25 1 1\n", "", "", "Cobertura verificada: 100.0%", false, false},
		// Cenário: Não atribui divergência a inicializadores quando a fonte está indisponível
		{"missing-source", "", "2.12,2.25 1 1\n", "0.0%", "", "Aviso: não foi possível verificar a divergência", true, false},
		// Cenário: Recusa metadados de partição incompatíveis com o perfil
		{"invalid-partition", "package example\nfunc Run() { println(1) }\n", "2.12,2.25 1 1\n", "", "data-unassigned-total=\"2\"", "Partição de cobertura inválida", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := coverageVerifierFixture(t, tc.source, tc.blocks, tc.override)

			output := filepath.Join(root, "coverage.html")
			if err := Generate(Options{Root: root, Profile: filepath.Join(root, "coverage.out"), Output: output, Scope: ScopeIntegration}); err != nil {
				t.Fatal(err)
			}

			if tc.corrupt != "" {
				corruptCoveragePartition(t, root, output, tc.corrupt)
			}

			result, err := exec.Command("sh", script, root).CombinedOutput()

			assertCoverageVerifierResult(t, result, err, tc.name, tc.want, tc.warning, tc.rejected)
		})
	}
}

func TestGeneratePreservesPreviousOutputOnFailure(t *testing.T) {
	// Cenário: Não sobrescreve o relatório anterior quando a geração não é válida

	root := t.TempDir()
	writeSourceFixture(t, root, "go.mod", "module dex\n")
	writeSourceFixture(t, root, "invalid.out", "invalid\n")
	writeSourceFixture(t, root, "coverage.html", "previous")

	output := filepath.Join(root, "coverage.html")
	if err := Generate(Options{Root: root, Profile: filepath.Join(root, "invalid.out"), Output: output, Scope: ScopeUnit}); err == nil {
		t.Fatal("invalid profile accepted")
	}

	data, err := os.ReadFile(output)
	if err != nil || string(data) != "previous" {
		t.Fatalf("previous report changed: %q, %v", data, err)
	}
}

func TestGenerateRejectsMissingInputs(t *testing.T) {
	// Cenário: Recusa opções incompletas e módulo indisponível

	root := t.TempDir()
	for _, options := range []Options{
		{},
		{Root: root, Profile: "coverage.out", Output: "coverage.html", Scope: ScopeUnit},
	} {
		if err := Generate(options); err == nil {
			t.Fatal("invalid options accepted")
		}
	}
}

func TestRankGaps(t *testing.T) {
	// Cenário: Ordena pacotes pela quantidade de lacunas e consolida os demais

	report := Report{Groups: []Group{{Packages: []PackageCoverage{
		{Path: "z", Metrics: Metrics{Statements: 10, CoveredStatements: 5}},
		{Path: "a", Metrics: Metrics{Statements: 10, CoveredStatements: 5}},
		{Path: "b", Metrics: Metrics{Statements: 12, CoveredStatements: 2}},
		{Path: "c", Metrics: Metrics{Statements: 4}},
		{Path: "d", Metrics: Metrics{Statements: 3}},
		{Path: "e", Metrics: Metrics{Statements: 2}},
		{Path: "f", Metrics: Metrics{Statements: 1}},
		{Path: "complete", Metrics: Metrics{Statements: 2, CoveredStatements: 2}},
	}}}}

	want := []gapRank{{"b", 10}, {"a", 5}, {"z", 5}, {"c", 4}, {"d", 3}, {"Demais pacotes", 3}}
	if got := rankGaps(report); !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected ranking: %+v", got)
	}
}

func TestPresentationLabels(t *testing.T) {
	// Cenário: Formata números, percentuais, estados e nomes de métodos sem alterar identificadores

	if numberLabel(1234567) != "1.234.567" ||
		percentageLabel(Metrics{Statements: 8, CoveredStatements: 5}) != "62,5%" ||
		percentageLabel(Metrics{}) != "—" ||
		stateLabel(CoverageComplete) != "Completa" || stateLabel(CoveragePartial) != "Parcial" ||
		stateLabel(CoverageZero) != "Sem cobertura" || stateLabel(CoverageNotInstrumented) != "Sem instruções medidas" ||
		functionName(Function{Name: "Load", Receiver: "*Store[T]"}) != "(*Store[T]).Load()" ||
		functionName(Function{Name: "init"}) != "init()" {
		t.Fatal("unexpected presentation labels")
	}
}

func TestCoverageDisplayLabels(t *testing.T) {
	// Cenário: Simplifica caminhos e apresenta contagens sem alterar os identificadores técnicos

	if relativePath("dex", "dex/internal/core/files") != "internal/core/files" ||
		relativePath("dex", "dex-extra/file.go") != "dex-extra/file.go" ||
		relativePath("", "dex/file.go") != "dex/file.go" ||
		relativePath("dex", "dex") != "dex" ||
		packageCount(1) != "1 pacote" || packageCount(2) != "2 pacotes" ||
		packageCount(0) != "0 pacotes" ||
		shareLabel(175, 357) != "49,0%" || shareLabel(0, 0) != "—" {
		t.Fatal("unexpected display labels")
	}
}

func TestGenerateRejectsInvalidScopeAndMissingProfile(t *testing.T) {
	// Cenário: Não publica relatório quando perfil ou escopo são inválidos

	root := t.TempDir()
	writeSourceFixture(t, root, "go.mod", "module dex\n")
	writeSourceFixture(t, root, "valid.out", "mode: set\n")

	cases := []struct {
		name    string
		profile string
		scope   Scope
	}{
		// Cenário: Recusa perfil inexistente
		{"missing profile", "missing.out", ScopeUnit},
		// Cenário: Recusa escopo incompatível
		{"invalid scope", "valid.out", "invalid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			output := filepath.Join(root, "coverage.html")

			err := Generate(Options{Root: root, Profile: filepath.Join(root, tc.profile), Output: output, Scope: tc.scope})
			if err == nil {
				t.Fatal("invalid generation accepted")
			}

			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("unexpected output: %v", err)
			}
		})
	}
}

func TestRenderReportRejectsInvalidDestination(t *testing.T) {
	// Cenário: Informa falha de publicação sem deixar arquivo temporário

	root := t.TempDir()
	writeSourceFixture(t, root, "occupied", "file")

	cases := []struct {
		name   string
		output string
	}{
		// Cenário: Recusa diretório de saída ocupado por arquivo
		{"parent is file", filepath.Join(root, "occupied", "coverage.html")},
		// Cenário: Recusa publicação sobre diretório existente
		{"output is directory", root},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := renderReport(tc.output, reportPage{}); err == nil {
				t.Fatal("invalid destination accepted")
			}
		})
	}
}

func TestRenderReportPreservesOutputOnTemplateFailure(t *testing.T) {
	// Cenário: Preserva relatório anterior quando uma coordenada impede renderizar o código

	root := t.TempDir()
	writeSourceFixture(t, root, "coverage.html", "previous")
	output := filepath.Join(root, "coverage.html")
	file := FileCoverage{
		Path:   "dex/source.go",
		Source: &SourceFile{Content: []byte("a")},
		Blocks: []Block{{Range: SourceRange{Start: Position{Line: 1, Column: 1}, End: Position{Line: 1, Column: 4}}}},
	}

	page := reportPage{Report: Report{Groups: []Group{{Packages: []PackageCoverage{{Files: []FileCoverage{file}}}}}}}
	if err := renderReport(output, page); err == nil {
		t.Fatal("invalid source rendered")
	}

	data, err := os.ReadFile(output)
	if err != nil || string(data) != "previous" {
		t.Fatalf("previous output changed: %q, %v", data, err)
	}

	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary output leaked: %v, %v", entries, err)
	}
}

func TestRenderReportRejectsMalformedTemplate(t *testing.T) {
	// Cenário: Recusa template inválido sem substituir o relatório anterior

	root := t.TempDir()
	writeSourceFixture(t, root, "coverage.html", "previous")
	output := filepath.Join(root, "coverage.html")
	original := reportTemplate

	t.Cleanup(func() { reportTemplate = original })

	reportTemplate = "{{"

	err := renderReport(output, reportPage{})
	if err == nil || !strings.Contains(err.Error(), "parse coverage template") {
		t.Fatalf("esperada falha de compilação do template: %v", err)
	}

	data, err := os.ReadFile(output)
	if err != nil || string(data) != "previous" {
		t.Fatalf("relatório anterior alterado: %q / %v", data, err)
	}

	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 {
		t.Fatalf("template inválido não pode deixar arquivos temporários: %v / %v", entries, err)
	}
}

func TestGenerateExplorerMetadata(t *testing.T) {
	// Cenário: Publica dados do explorador sem duplicar arquivos ou modificar as métricas globais
	// Dado arquivos com cobertura completa, parcial e zero, e funções homônimas
	// Quando gerar o HTML do relatório
	// Então cada arquivo deve fornecer seus contadores e sua identidade para filtros
	// E as lacunas devem manter suas coordenadas e o código-fonte deve existir uma única vez

	root := t.TempDir()
	writeSourceFixture(t, root, "go.mod", "module dex\n")

	content := "package example\nfunc Run() { println(1) }\n"
	for _, path := range []string{"internal/core/files/a.go", "internal/core/files/b.go", "internal/commands/host/inspect/a.go"} {
		writeSourceFixture(t, root, path, content)
	}

	profile := "mode: set\n" +
		"dex/internal/core/files/a.go:2.12,2.15 1 1\n" +
		"dex/internal/core/files/a.go:2.15,2.25 2 0\n" +
		"dex/internal/core/files/b.go:2.12,2.25 1 1\n" +
		"dex/internal/commands/host/inspect/a.go:2.12,2.25 3 0\n"
	writeSourceFixture(t, root, "coverage.out", profile)

	output := filepath.Join(root, "coverage.html")
	if err := Generate(Options{Root: root, Profile: filepath.Join(root, "coverage.out"), Output: output, Scope: ScopeUnit}); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}

	html := string(data)
	for _, expected := range []string{
		`data-namespace="host" data-command="inspect"`,
		`data-path="dex/internal/core/files/a.go" data-total="3" data-missing="2" data-gaps="1" data-state="partial"`,
		`data-path="dex/internal/core/files/b.go" data-total="1" data-missing="0" data-gaps="0" data-state="complete"`,
		`data-path="dex/internal/commands/host/inspect/a.go" data-total="3" data-missing="3" data-gaps="1" data-state="zero"`,
		`data-function="Run()" data-line="2" data-missing="2"`,
		`data-panel="functions" data-count="1"`, `data-panel="gaps" data-count="1"`,
		`<td class="gap-owner">Run()</td><td class="gap-interval">2:15 – 2:25`,
		`aria-label="Tabela de lacunas"`, `aria-label="Tabela de funções e métodos"`,
		`function selectFunction(row)`, `new Option("Posição no código", "source")`,
		`data-copy-path="internal/core/files/a.go"`, `data-line="2" data-coverage="covered"`,
		`data-line="2" data-coverage="uncovered"`, `data-line="1" data-coverage="neutral"`,
		`data-coverage="uncovered"><span class="line-number">2</span>`,
		`data-coverage="covered"><span class="line-number">2</span>`,
		`uncovered: "Contém trecho não coberto"`, `covered: "Contém trecho coberto"`,
		`number.setAttribute("aria-label", "Linha "`,
		`id="remove-package"`, `id="package-name"`, `selectedPackage = selectedPackageLabel = "";`,
		`selectedPackageLabel = button.textContent;`, `Remover filtro de pacote: `,
		`detailHeader.append(copyButton);`, `copyButton.hidden = panels[i] !== source;`,
		`Marcadores laterais: presença de trechos medidos.`, `scrollbar-color:var(--unknown) var(--surface)`,
		`color-mix(in srgb,var(--ok) 12%,var(--code-bg))`,
		`Copiar caminho`, `navigator.clipboard.writeText`, `Selecione e copie o caminho manualmente.`,
		`function nextIndex()`, `function previousIndex()`, `Próxima lacuna`,
		`data-start-line="2" data-start-column="15" data-end-line="2" data-end-column="25"`,
		`id="view-files"`, `id="namespace"`, `id="command"`, `id="state"`, `id="threshold"`, `id="order"`,
		`id="clear-filters"`, `id="expand-all"`, `id="collapse-all"`,
		`data-panel="functions"`, `data-panel="gaps"`, `data-panel="source"`,
		`id="flat-list" class="flat-list" hidden></div>`,
		`max="7" value="2"`, "28,6%", "2 de 7 instruções",
		`data-rank-path="dex/internal/core/files"`,
		`const nextLayout = view + "/" + order.value;`,
		`<span class="rank-name">internal/core/files</span>`, `2 <span class="rank-share">(40,0%)</span>`,
		`host / inspect <span class="muted">· comando</span>`, `1 pacote`,
		`class="gap-value has-gaps"`, `class="flat-context" title="dex/internal/core/files/a.go">internal/core/files/a.go`,
		`.heading .flat-context {display:none}`, `.flat-list .heading .flat-context {display:block}`,
		`class="sort-control">Ordenação`, `class="card pass"><div class="number">2</div><div class="label">Blocos cobertos`,
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("missing explorer contract: %q", expected)
		}
	}

	if strings.Count(html, `<details class="file" data-path=`) != 3 ||
		strings.Count(html, `<template class="source-template">`) != 3 ||
		strings.Contains(html, `class="line-number" aria-label=`) ||
		strings.Contains(html, `class="line-number" title=`) ||
		strings.Contains(html, "ZgotmplZ") || strings.Contains(html, "<script src=") {
		t.Fatal("unexpected duplicate file, source template, or external script")
	}
}

func TestGenerateRejectsUnwritableDirectory(t *testing.T) {
	// Cenário: Preserva relatório anterior quando não pode criar arquivo temporário
	root := t.TempDir()
	writeSourceFixture(t, root, "go.mod", "module dex\n")
	writeSourceFixture(t, root, "coverage.out", "mode: set\n")
	dir := filepath.Join(root, "reports")
	writeSourceFixture(t, root, "reports/coverage.html", "previous")

	output := filepath.Join(dir, "coverage.html")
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

		t.Skip("ambiente permite escrita mesmo sem permissão")
	}

	if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}

	err = Generate(Options{Root: root, Profile: filepath.Join(root, "coverage.out"), Output: output, Scope: ScopeUnit})
	if !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), "create coverage report") {
		t.Fatalf("causa de falha não preservada: %v", err)
	}

	if got, err := os.ReadFile(output); err != nil || string(got) != "previous" {
		t.Fatalf("relatório anterior alterado: %q / %v", got, err)
	}
}

func TestGeneratePreservesDirectoryOnPublicationFailure(t *testing.T) {
	// Cenário: Preserva destino existente e remove temporário quando publicação falha
	root := t.TempDir()
	writeSourceFixture(t, root, "go.mod", "module dex\n")
	writeSourceFixture(t, root, "coverage.out", "mode: set\n")
	writeSourceFixture(t, root, "reports/coverage.html/keep.txt", "preserve")
	dir := filepath.Join(root, "reports")
	output := filepath.Join(dir, "coverage.html")
	err := Generate(Options{Root: root, Profile: filepath.Join(root, "coverage.out"), Output: output, Scope: ScopeUnit})

	var cause *os.LinkError
	if err == nil || !errors.As(err, &cause) || !strings.Contains(err.Error(), "publish coverage report") {
		t.Fatalf("falha de publicação não preservada: %v", err)
	}

	if got, err := os.ReadFile(filepath.Join(output, "keep.txt")); err != nil || string(got) != "preserve" {
		t.Fatalf("destino anterior alterado: %q / %v", got, err)
	}

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "coverage.html" {
		t.Fatalf("temporário não removido: %v / %v", entries, err)
	}
}

func coverageVerifierFixture(t *testing.T, source, blocks, override string) string {
	t.Helper()

	root := t.TempDir()
	writeSourceFixture(t, root, "go.mod", "module dex\n")
	writeSourceFixture(t, root, "tests.html", "<a href=\"coverage.html\">Coverage</a>")

	if source != "" {
		writeSourceFixture(t, root, "file.go", source)
	}

	var profile strings.Builder
	profile.WriteString("mode: set\n")

	for _, block := range strings.Split(strings.TrimSpace(blocks), "\n") {
		fmt.Fprintln(&profile, "dex/file.go:"+block)
	}

	writeSourceFixture(t, root, "coverage.out", profile.String())

	summary := coverageVerifierSummary(t, root, profile.String(), override)

	writeSourceFixture(t, root, "summary.txt", summary)

	return root
}

func coverageVerifierSummary(t *testing.T, root, profile, override string) string {
	t.Helper()

	summary := "total: (statements) " + override + "\n"
	if override == "" {
		native := strings.ReplaceAll(profile, "dex/file.go", filepath.ToSlash(filepath.Join(root, "file.go")))
		writeSourceFixture(t, root, "native.out", native)

		out, err := exec.Command("go", "tool", "cover", "-func="+filepath.Join(root, "native.out")).CombinedOutput()
		if err != nil {
			t.Fatalf("go tool cover: %v / %s", err, out)
		}

		summary = string(out)
	}

	return summary
}

func assertCoverageVerifierResult(t *testing.T, result []byte, err error, name, want string, warning, rejected bool) {
	t.Helper()

	got := string(result)
	if (err != nil) != rejected || !strings.Contains(got, want) ||
		strings.Contains(got, "Aviso:") != warning {
		t.Fatalf("unexpected verification: %v / %s", err, got)
	}

	if name == "same-total" && strings.Contains(got, "Funções nomeadas (Go):") {
		t.Fatalf("matching totals must not be repeated: %s", got)
	}
}

func corruptCoveragePartition(t *testing.T, root, output, corrupt string) {
	t.Helper()

	raw, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}

	changed := strings.Replace(string(raw), "data-unassigned-total=\"0\"", corrupt, 1)
	if changed == string(raw) {
		t.Fatal("missing partition metadata")
	}

	writeSourceFixture(t, root, "coverage.html", changed)
}
