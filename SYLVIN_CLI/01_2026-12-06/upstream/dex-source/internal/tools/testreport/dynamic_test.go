package testreport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadsAnnotatedTableSubtestsWithoutRenamingGoCases(t *testing.T) {
	// Cenário: TOOL-REPORT-027 — Apresenta títulos por linha de tabela sem renomear subtestes
	// Dado um cenário BDD com variações parametrizadas e títulos editoriais opcionais
	// Quando o relatório for gerado a partir dos nomes executados pelo Go
	// Então deve preservar a identidade BDD compartilhada, o título por linha e o fallback
	// E deve ignorar entradas duplicadas ou não associáveis com segurança

	root := createModule(t)

	dir := filepath.Join(root, "internal", "core", "files")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}

	source := `package files
import "testing"
func TestFilters(t *testing.T) {
    // Cenário: CORE-FILES-091 — Recusa filtros inválidos
    // Dado filtros inválidos
    // Quando a operação validar cada filtro
    // Então deve rejeitar a entrada
    for _, tc := range []struct { name, input string }{
        // Cenário: Recusa expressão regular inválida
        {"invalid regex", "["},
        // Cenário: Recusa período conflitante
        {"conflicting period", "2h"},
        {"missing start", ""},
    } {
        t.Run(tc.name, func(t *testing.T) { t.Helper() })
    }
}
func TestNamedRows(t *testing.T) {
    cases := []struct { name string; input string }{
        // Cenário: Conserva o nome do recurso
        {name: "resource label", input: "a"},
        {name: "fallback", input: "b"},
    }
    for _, scenario := range cases {
        t.Run(scenario.name, func(t *testing.T) { t.Helper() })
    }
}
func TestDuplicateNames(t *testing.T) {
    for _, tc := range []struct { name string }{
        // Cenário: Primeiro nome duplicado
        {"same"},
        // Cenário: Segundo nome duplicado
        {"same"},
    } {
        t.Run(tc.name, func(t *testing.T) { t.Helper() })
    }
}
func TestUnrelated(t *testing.T) {
    for _, tc := range []struct { value string; name string }{
        // Cenário: Não deve associar o primeiro campo ao nome
        {"not-a-name", "actual"},
    } {
        t.Run(tc.name, func(t *testing.T) { t.Helper() })
    }
}
`
	if err := os.WriteFile(filepath.Join(dir, "parameterized_test.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}

	found, notices := loadScenarios(root, "sample", "sample/internal/core/files")
	if len(notices) != 0 {
		t.Fatalf("unexpected source warnings: %v", notices)
	}

	expected := map[string]string{
		"TestFilters/invalid_regex":      "Recusa expressão regular inválida",
		"TestFilters/conflicting_period": "Recusa período conflitante",
		"TestNamedRows/resource_label":   "Conserva o nome do recurso",
	}
	assertAnnotatedTableMetadata(t, found, expected)

	var events []testEvent
	for _, name := range []string{
		"TestFilters/invalid_regex", "TestFilters/conflicting_period", "TestFilters/missing_start",
		"TestNamedRows/resource_label", "TestNamedRows/fallback",
		"TestDuplicateNames/same", "TestDuplicateNames/same#01", "TestUnrelated/actual",
	} {
		events = append(events, testEvent{Package: "sample/internal/core/files", Test: name, Action: "pass"})
	}

	run, err := readTestRun(writeEvents(t, events...), "unit")
	if err != nil {
		t.Fatal(err)
	}

	report := buildReport(root, []*testRun{run})
	if report.Summary.Total != len(events) || len(report.Warnings) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}

	result := dynamicReportCases(report)

	assertAnnotatedTableResults(t, result, expected)
}

func TestReadsLiteralModesStagesAndProtocolSubtests(t *testing.T) {
	// Cenário: TOOL-REPORT-029 — Associa títulos apenas a nomes dinâmicos verificáveis
	// Dado loops literais de modos, etapas e protocolos com títulos opcionais
	// Quando o relatório localizar os subtestes executados pelo Go
	// Então deve preservar títulos, identidade BDD e fallback para casos ambíguos

	root := createModule(t)

	dir := filepath.Join(root, "internal", "core", "files")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}

	source := `package files
import "testing"
func TestModes(t *testing.T) {
	// Cenário: CORE-FILES-080 — Valida modalidades de coleta
	// Dado modalidades distintas
	// Quando a coleta for simulada
	// Então deve preservar o resultado correspondente
	for _, mode := range []string{
		// Cenário: Coleta arquivos completos
		"files",
		// Cenário: Filtra somente eventos
		"events",
		"raw",
	} {
		t.Run(mode, func(t *testing.T) { t.Helper() })
	}
}
func TestStages(t *testing.T) {
	stages := []string{
		// Cenário: Recusa publicação sem espaço livre
		"disk full",
		"retry",
	}
	for _, stage := range stages {
		t.Run(stage, func(t *testing.T) { t.Helper() })
	}
}
func TestProtocols(t *testing.T) {
	for _, tc := range []struct { protocol string; expected bool }{
		// Cenário: Inspeciona origem por SSH
		{"ssh", true},
		// Cenário: Preserva candidatos FTP sem inspeção
		{"ftp", false},
	} {
		t.Run(tc.protocol, func(t *testing.T) { t.Helper() })
	}
}
func TestNamedProtocol(t *testing.T) {
	cases := []struct { name string; protocol string }{
		// Cenário: Rejeita acesso remoto por Telnet
		{name:"unsafe", protocol:"telnet"},
	}
	for _, tc := range cases {
		t.Run(tc.protocol, func(t *testing.T) { t.Helper() })
	}
}
func TestAmbiguous(t *testing.T) {
	for _, mode := range []string{
		// Cenário: Primeiro caso de nome repetido
		"same",
	} {
		t.Run(mode, func(t *testing.T) { t.Helper() })
	}
	for _, stage := range []string{
		// Cenário: Segundo caso de nome repetido
		"same",
	} {
		t.Run(stage, func(t *testing.T) { t.Helper() })
	}
}
func TestUnsupported(t *testing.T) {
	for _, mode := range []string{
		// Cenário: Não deve associar nome calculado
		"complex",
	} {
		t.Run(mode+"-suffix", func(t *testing.T) { t.Helper() })
	}
}
func TestNonString(t *testing.T) {
	for _, enabled := range []bool{false,true} {
		t.Run(map[bool]string{true:"on",false:"off"}[enabled], func(t *testing.T) { t.Helper() })
	}
}
func TestNonFirstPositional(t *testing.T) {
	for _, tc := range []struct { name string; protocol string }{
		// Cenário: Não associar o protocolo ao primeiro campo posicional
		{"not protocol", "sftp"},
	} {
		t.Run(tc.protocol, func(t *testing.T) { t.Helper() })
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "literal_test.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}

	found, warnings := loadScenarios(root, "sample", "sample/internal/core/files")
	if len(warnings) != 0 {
		t.Fatalf("unexpected source warnings: %v", warnings)
	}

	expected := map[string]string{
		"TestModes/files":          "Coleta arquivos completos",
		"TestModes/events":         "Filtra somente eventos",
		"TestStages/disk_full":     "Recusa publicação sem espaço livre",
		"TestProtocols/ssh":        "Inspeciona origem por SSH",
		"TestProtocols/ftp":        "Preserva candidatos FTP sem inspeção",
		"TestNamedProtocol/telnet": "Rejeita acesso remoto por Telnet",
	}
	assertLiteralTableMetadata(t, found, expected)

	names := []string{"TestModes/files", "TestModes/events", "TestModes/raw",
		"TestStages/disk_full", "TestStages/retry", "TestProtocols/ssh", "TestProtocols/ftp",
		"TestNamedProtocol/telnet", "TestAmbiguous/same", "TestAmbiguous/same#01",
		"TestUnsupported/complex-suffix", "TestNonString/on", "TestNonFirstPositional/sftp"}

	events := make([]testEvent, 0, len(names))
	for _, name := range names {
		events = append(events, testEvent{Package: "sample/internal/core/files", Test: name, Action: "pass"})
	}

	run, err := readTestRun(writeEvents(t, events...), "unit")
	if err != nil {
		t.Fatal(err)
	}

	report := buildReport(root, []*testRun{run})
	if report.Summary.Total != len(events) || len(report.Warnings) != 0 {
		t.Fatalf("unexpected report total or warnings: %+v", report)
	}

	got := dynamicReportCases(report)

	assertLiteralTableResults(t, got, expected)
}

func TestReadsExplicitDynamicSubtestTitles(t *testing.T) {
	// Cenário: Associa títulos explícitos por caminho executado e preserva fallback em casos ambíguos

	root := createModule(t)

	source := `package sample
import "testing"
func TestDynamic(t *testing.T) {
	// Cenário: SAMPLE-DYNAMIC-001 — Valida entradas dinâmicas
	// Dadas entradas parametrizadas
	// Dada uma fixture válida
	// Dados caminhos explícitos
	// Quando os subtestes forem executados
	// Então deve preservar os resultados
	// Subteste: "fixture/valid" — Aceita fixture válida
	// Subteste: "#00" — Aceita entrada vazia
	// Subteste: "duplicate" — Primeiro título
	// Subteste: "duplicate" — Segundo título
	// Subteste: "missing" —
	// Subteste: "invalid" — SAMPLE-DYNAMIC-002 — Identificador proibido
	// Subteste: "broken — Sem aspas finais
	// Subteste: "" — Caminho vazio
	// Subteste: "line\nfeed" — Caminho com quebra literal
	// Subteste: "static" — Não substitui título estático
	// Subteste: "not-executed" — Não cria resultado
	t.Run("static", func(t *testing.T) {
		// Cenário: Mantém título estático
		t.Helper()
	})
	for _, name := range []string{"fixture/valid", "", "duplicate", "missing", "invalid", "unknown"} {
		t.Run(name, func(t *testing.T) { t.Helper() })
	}
	// Subteste: "unknown" — Fora do bloco inicial
}
`
	if err := os.WriteFile(filepath.Join(root, "dynamic_test.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}

	found, warnings := loadScenarios(root, "sample", "sample")
	if len(warnings) != 0 {
		t.Fatalf("unexpected source warnings: %v", warnings)
	}

	assertExplicitSubtestMetadata(t, found)

	run := &testRun{Suite: "unit", Packages: make(map[string]*packageRun)}
	for _, name := range []string{"fixture/valid", "#00", "duplicate", "unknown", "static"} {
		run.consume(testEvent{Package: "sample", Test: "TestDynamic/" + name, Action: "pass"})
	}

	view := buildReport(root, []*testRun{run})
	if view.Summary.Total != 5 || len(view.Warnings) != 0 {
		t.Fatalf("metadata cannot invent results: %+v", view)
	}

	assertExplicitSubtestResults(t, view)
}

func TestDynamicTableAssociationBoundaries(t *testing.T) {
	// Cenário: Associa títulos somente a nomes estáticos e inequívocos
	for _, tc := range []struct {
		name, body, suffix, title string
	}{
		// Cenário: Reconhece tabela literal declarada com var
		{"var-literal", `var cases = []string{
			// Cenário: Preserva declaração literal
			"one",
		}
		for _, name := range cases { t.Run(name, func(t *testing.T){}) }`, "one", "Preserva declaração literal"},
		// Cenário: Não infere títulos em intervalo calculado por função
		{"call-range", `for _, name := range makeNames() { t.Run(name, func(t *testing.T){}) }`, "one", ""},
		// Cenário: Recusa associação quando tabela é substituída por expressão
		{"reassigned-expression", `cases := []string{
			// Cenário: Título de entrada anterior
			"one",
		}
		cases = makeNames()
		for _, name := range cases { t.Run(name, func(t *testing.T){}) }`, "one", ""},
		// Cenário: Recusa associação quando declaração múltipla substitui tabela
		{"multiple-assignment", `cases := []string{
			// Cenário: Título anterior
			"one",
		}
		n := 0
		cases, n = makeNames(), 1
		_ = n
		for _, name := range cases { t.Run(name, func(t *testing.T){}) }`, "one", ""},
		// Cenário: Recusa associação entre duas tabelas literais sucessivas
		{"reassigned-literal", `cases := []string{
			// Cenário: Título anterior
			"one",
		}
		cases = []string{"one"}
		for _, name := range cases { t.Run(name, func(t *testing.T){}) }`, "one", ""},
		// Cenário: Não infere nomes vindos de variável global
		{"global-table", `for _, name := range globalNames { t.Run(name, func(t *testing.T){}) }`, "one", ""},
		// Cenário: Não associa título a nome de outro objeto
		{"foreign-selector", `other := struct{name string}{"one"}
		for _, row := range []struct{name string}{
			// Cenário: Título não correspondente
			{"one"},
		} { _ = row; t.Run(other.name, func(t *testing.T){}) }`, "one", ""},
		// Cenário: Ignora chamadas Run que não pertencem ao teste
		{"foreign-run", `for _, name := range []string{
			// Cenário: Reconhece somente chamada de teste
			"one",
		} { other := runner{}; other.Run(name); t.Run(name, func(t *testing.T){}) }`, "one", "Reconhece somente chamada de teste"},
		// Cenário: Não interpreta valor de tipo textual nomeado como string literal
		{"named-string-type", `type label = string
		for _, name := range []label{
			// Cenário: Nome não demonstrável pelo contrato
			"one",
		} { t.Run(name, func(t *testing.T){}) }`, "one", ""},
		// Cenário: Não associa títulos a chamada de teste com assinatura inválida
		{"invalid-run-arity", `for _, name := range []string{
			// Cenário: Título sem execução válida
			"one",
		} { t.Run(name) }`, "one", ""},
		// Cenário: Não associa comentário comum como título de tabela
		{"ordinary-comment", `for _, name := range []string{
			// Comentário técnico sem título editorial
			"one",
		} { t.Run(name, func(t *testing.T){}) }`, "one", ""},
		// Cenário: Não cria identificador BDD para linha de tabela
		{"row-bdd-id", `for _, name := range []string{
			// Cenário: SAMPLE-ROW-001 — Identidade indevida
			"one",
		} { t.Run(name, func(t *testing.T){}) }`, "one", ""},
		// Cenário: Não associa anotação explícita sem separador editorial
		{"explicit-separator", `// Subteste: "one" - Separador não aceito
		t.Run("one", func(t *testing.T){})`, "one", ""},
		// Cenário: Preserva título estático em colisão com título de tabela
		{"static-priority", `t.Run("one", func(t *testing.T){
			// Cenário: Título estático
		})
		for _, name := range []string{
			// Cenário: Título de tabela
			"one",
		} { t.Run(name, func(t *testing.T){}) }`, "one", "Título estático"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := createModule(t)

			const preamble = "package sample\nimport \"testing\"\nfunc makeNames() []string { return []string{\"one\"} }\nvar globalNames = makeNames()\ntype runner struct{}\nfunc (runner) Run(string) {}\n"

			code := preamble + "func TestSample(t *testing.T) {\n" + tc.body + "\n}\n"
			if err := os.WriteFile(filepath.Join(root, "sample_test.go"), []byte(code), 0600); err != nil {
				t.Fatal(err)
			}

			found, warnings := loadScenarios(root, "sample", "sample")
			if len(warnings) != 0 {
				t.Fatalf("fonte sintaticamente válida não deve emitir avisos: %v", warnings)
			}

			key := "TestSample/" + tc.suffix

			assertDynamicTableAssociation(t, found, key, tc.title)
		})
	}
}

func TestLiteralStringRejectsInvalidNames(t *testing.T) {
	// Cenário: Recusa literais inválidos sem inferir nomes de subtestes

	if literalString(`"válido"`) != "válido" || literalString(`"\q"`) != "" {
		t.Fatal("literal inválido não deve produzir um nome")
	}
}

func assertAnnotatedTableMetadata(t *testing.T, found map[string]scenario, expected map[string]string) {
	t.Helper()

	for name, title := range expected {
		if got := found[name]; got.Title != title || got.ID != "" || got.Source != "internal/core/files/parameterized_test.go" {
			t.Errorf("incorrect table title for %s: %+v", name, got)
		}
	}

	for _, name := range []string{"TestFilters/missing_start", "TestNamedRows/fallback", "TestDuplicateNames/same", "TestUnrelated/actual"} {
		if _, exists := found[name]; exists {
			t.Errorf("unannotated, duplicated or ambiguous table row must retain Go fallback: %s", name)
		}
	}
}

func assertLiteralTableMetadata(t *testing.T, found map[string]scenario, expected map[string]string) {
	t.Helper()

	for name, title := range expected {
		if found[name].Title != title || found[name].ID != "" || found[name].Source != "internal/core/files/literal_test.go" {
			t.Errorf("missing static title for %s: %+v", name, found[name])
		}
	}

	for _, name := range []string{"TestModes/raw", "TestStages/retry", "TestAmbiguous/same",
		"TestUnsupported/complex-suffix", "TestNonString/on", "TestNonFirstPositional/sftp"} {
		if _, exists := found[name]; exists {
			t.Errorf("unexpected title for ambiguous or unannotated case %s", name)
		}
	}
}

func dynamicReportCases(report reportView) map[string]reportCase {
	result := make(map[string]reportCase)

	for _, group := range report.Groups {
		for _, item := range group.Cases {
			result[item.Function] = item
		}
	}

	return result
}

func assertAnnotatedTableResults(t *testing.T, result map[string]reportCase, expected map[string]string) {
	t.Helper()

	for name, title := range expected {
		got := result[name]
		if got.Name != title || got.Function != name || (strings.HasPrefix(name, "TestFilters/") &&
			(got.Identifier != "CORE-FILES-091" || len(got.Steps) != 3)) {
			t.Errorf("subtest presentation changed identity or BDD metadata %s: %+v", name, got)
		}
	}

	if result["TestFilters/missing_start"].Name != "missing start" ||
		result["TestFilters/missing_start"].Identifier != "CORE-FILES-091" ||
		result["TestNamedRows/fallback"].Name != "fallback" ||
		result["TestDuplicateNames/same#01"].Name != "same#01" {
		t.Fatalf("table fallback or parent identity changed: %+v", result)
	}
}

func assertLiteralTableResults(t *testing.T, got map[string]reportCase, expected map[string]string) {
	t.Helper()

	for name, title := range expected {
		item := got[name]
		if item.Name != title || item.Function != name {
			t.Errorf("display title changed Go test name for %s: %+v", name, item)
		}

		if strings.HasPrefix(name, "TestModes/") &&
			(item.Identifier != "CORE-FILES-080" || len(item.Steps) != 3) {
			t.Errorf("BDD metadata must be inherited by modes: %+v", item)
		}
	}

	if got["TestModes/raw"].Name != "raw" || got["TestModes/raw"].Identifier != "CORE-FILES-080" ||
		got["TestStages/retry"].Name != "retry" || got["TestAmbiguous/same"].Name != "same" ||
		got["TestAmbiguous/same#01"].Name != "same#01" {
		t.Fatalf("subtest fallback or BDD identity changed: %+v", got)
	}
}

func assertExplicitSubtestMetadata(t *testing.T, found map[string]scenario) {
	t.Helper()

	if found["TestDynamic/fixture/valid"].Title != "Aceita fixture válida" ||
		found["TestDynamic/#00"].Title != "Aceita entrada vazia" ||
		found["TestDynamic/static"].Title != "Mantém título estático" ||
		found["TestDynamic/fixture/valid"].ID != "" ||
		found["TestDynamic/fixture/valid"].Source != "dynamic_test.go" {
		t.Fatalf("incorrect explicit metadata: %+v", found)
	}

	for _, name := range []string{"duplicate", "missing", "invalid", "unknown", "line\nfeed"} {
		if _, ok := found["TestDynamic/"+name]; ok {
			t.Fatalf("unexpected association for %q", name)
		}
	}
}

func assertExplicitSubtestResults(t *testing.T, view reportView) {
	t.Helper()

	for _, group := range view.Groups {
		for _, result := range group.Cases {
			wantFallback := result.Function == "TestDynamic/duplicate" || result.Function == "TestDynamic/unknown"
			if result.Fallback != wantFallback || result.Identifier != "SAMPLE-DYNAMIC-001" ||
				len(result.Steps) != 5 || result.Steps[0] != "Dadas entradas parametrizadas" ||
				result.Steps[1] != "Dada uma fixture válida" || result.Steps[2] != "Dados caminhos explícitos" {
				t.Fatalf("unexpected fallback or parent BDD: %+v", result)
			}
		}
	}
}

func assertDynamicTableAssociation(t *testing.T, found map[string]scenario, key, title string) {
	t.Helper()

	got, exists := found[key]
	if title == "" {
		if exists {
			t.Fatalf("associação indevida para %s: %+v", key, got)
		}

		return
	}

	if !exists || got.Title != title || got.ID != "" || got.Source != "sample_test.go" || len(got.Steps) != 0 {
		t.Fatalf("metadados incorretos: %+v", got)
	}
}
