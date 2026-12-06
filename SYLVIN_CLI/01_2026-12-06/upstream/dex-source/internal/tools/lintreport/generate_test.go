package lintreport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateReports(t *testing.T) {
	// Cenário: Gera relatórios offline sem perder diagnósticos ou modificar o perfil nativo.

	root := t.TempDir()
	input := filepath.Join(root, "native.json")
	output := filepath.Join(root, "reports")
	raw := `{"Issues":[{"FromLinter":"errcheck","Text":"<script>alert(1)</script>","Pos":{"Filename":"a.go","Line":7,"Column":3}},{"FromLinter":"wsl_v5","Text":"spacing","Pos":{"Filename":"b.go","Line":12,"Column":1}}],"Report":{"Linters":[{"Name":"errcheck","Enabled":true},{"Name":"wsl_v5","Enabled":true},{"Name":"cyclop","Enabled":true},{"Name":"typecheck","Enabled":true}]}}`
	writeFixture(t, input, raw)

	if err := Generate(Options{Profile: input, OutputDir: output}); err != nil {
		t.Fatal(err)
	}

	if got := readFixture(t, input); got != raw {
		t.Fatal("perfil nativo foi modificado")
	}

	assertReportHTML(t, readFixture(t, filepath.Join(output, "lint.html")))
	assertGeneratedCodeQuality(t, readFixture(t, filepath.Join(output, "gl-code-quality-report.json")))
}

func TestGenerateRejectsInvalidOptionsAndProfiles(t *testing.T) {
	// Cenário: Recusa argumentos e inventários inválidos sem publicar relatórios

	root := t.TempDir()
	input := filepath.Join(root, "native.json")
	output := filepath.Join(root, "reports")

	for _, options := range []Options{{}, {Profile: input}, {OutputDir: output}, {Profile: input, OutputDir: output}} {
		if err := Generate(options); err == nil {
			t.Errorf("perfil ausente ou opção inválida aceitos: %+v", options)
		}
	}

	writeFixture(t, input, "{}")

	if err := Generate(Options{Profile: input, OutputDir: output}); err == nil {
		t.Fatal("perfil inválido aceito")
	}

	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("artefatos criados sem análise válida: %v", err)
	}
}

func TestGenerateReportsOutputFailures(t *testing.T) {
	// Cenário: Propaga falhas de criação e publicação dos relatórios
	// Subteste: "parent" — Recusa destino que não é diretório
	// Subteste: "lint.html" — Propaga falha de publicação HTML
	// Subteste: "gl-code-quality-report.json" — Propaga falha de publicação Code Quality

	for _, name := range []string{"parent", "lint.html", "gl-code-quality-report.json"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			input := filepath.Join(root, "native.json")
			output := filepath.Join(root, "reports")

			writeFixture(t, input, `{"Issues":[],"Report":{"Linters":[{"Name":"cyclop","Enabled":true}]}}`)

			if name == "parent" {
				writeFixture(t, output, "not a directory")
			} else if err := os.MkdirAll(filepath.Join(output, name), 0700); err != nil {
				t.Fatal(err)
			}

			if err := Generate(Options{Profile: input, OutputDir: output}); err == nil {
				t.Fatalf("falha de publicação ignorada: %s", name)
			}
		})
	}
}

func TestGenerateVerifiesExpectedResult(t *testing.T) {
	// Cenário: Não publica inventário vazio quando o lint indica violações.

	for _, tc := range []struct {
		expected string
		count    int
		valid    bool
	}{
		{"", 0, true},
		{"clean", 0, true},
		{"clean", 1, false},
		{"violations", 0, false},
		{"violations", 1, true},
		{"unknown", 0, false},
	} {
		result := profile{Issues: make([]issue, tc.count)}
		if err := validateExpected(result, tc.expected); (err == nil) != tc.valid {
			t.Errorf("estado %s, ocorrências %d: %v", tc.expected, tc.count, err)
		}
	}
}

func TestGenerateRejectsInconsistentResult(t *testing.T) {
	// Cenário: Recusa inventário vazio quando a análise informou violações

	root := t.TempDir()
	input := filepath.Join(root, "native.json")
	output := filepath.Join(root, "reports")

	writeFixture(t, input, `{"Issues":[],"Report":{"Linters":[{"Name":"cyclop","Enabled":true}]}}`)

	if err := Generate(Options{Profile: input, OutputDir: output, Expected: "violations"}); err == nil || !strings.Contains(err.Error(), "incompatível") {
		t.Fatalf("estado contraditório aceito: %v", err)
	}

	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("relatório publicado para análise inválida: %v", err)
	}
}

func TestRenderReportRejectsInvalidTemplate(t *testing.T) {
	// Cenário: Propaga erro do template sem publicar um HTML inválido

	original := reportTemplate

	t.Cleanup(func() { reportTemplate = original })

	reportTemplate = "{{"
	output := filepath.Join(t.TempDir(), "lint.html")

	if err := renderReport(output, reportPage{}); err == nil || !strings.Contains(err.Error(), "interpretar template") {
		t.Fatalf("template inválido aceito: %v", err)
	}

	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("HTML publicado para template inválido: %v", err)
	}
}

func writeFixture(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func readFixture(t *testing.T, path string) string {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(raw)
}

func assertReportHTML(t *testing.T, html string) {
	t.Helper()

	for _, expected := range []string{
		"Qualidade de código", "a.go:7:3", "b.go:12:1", "errcheck", "wsl_v5", "cyclop",
		"&lt;script&gt;alert(1)&lt;/script&gt;", "--accent:#087454", "data-theme",
		"id=\"search\"", "data-severity=\"major\"", "data-severity=\"minor\"",
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("conteúdo ausente: %s", expected)
		}
	}

	for _, forbidden := range []string{"<script>alert(1)</script>", "<script src=", "<link rel=\"stylesheet\"", "ZgotmplZ"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("conteúdo externo ou inseguro: %s", forbidden)
		}
	}
}

func assertGeneratedCodeQuality(t *testing.T, raw string) {
	t.Helper()

	var findings []finding
	if err := json.Unmarshal([]byte(raw), &findings); err != nil {
		t.Fatal(err)
	}

	if len(findings) != 2 || findings[0].Severity != "major" || findings[1].Severity != "minor" {
		t.Fatalf("inventário incorreto: %+v", findings)
	}

	if findings[0].Location.Path != "a.go" || findings[0].Location.Lines.Begin != 7 || findings[1].Location.Path != "b.go" {
		t.Fatalf("localizações incorretas: %+v", findings)
	}

	if strings.Contains(raw, "\"Column\"") || strings.Contains(raw, "\"column\"") {
		t.Fatal("campo não pertencente ao contrato Code Quality")
	}
}
