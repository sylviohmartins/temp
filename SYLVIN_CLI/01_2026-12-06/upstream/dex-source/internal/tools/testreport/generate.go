package testreport

import (
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"dex/internal/core/files"
	"dex/internal/tools/reporting"
)

//go:embed report.html
var reportFiles embed.FS

// Generate converte eventos reais do Go em um relatório HTML offline.
func Generate(root, unit, integration, output string) error {
	return generate(root, unit, integration, output, "")
}

// GenerateWithEditorialAudit gera o mesmo HTML e um inventário dos títulos com fallback.
func GenerateWithEditorialAudit(root, unit, integration, output, auditPath string) error {
	return generate(root, unit, integration, output, auditPath)
}

func generate(root, unit, integration, output, auditPath string) error {
	if output == "" || (unit == "" && integration == "") {
		return fmt.Errorf("output and at least one test JSON input are required")
	}

	runs := make([]*testRun, 0, 2)

	for _, input := range []struct{ path, suite string }{{unit, "unit"}, {integration, "integration"}} {
		if input.path == "" {
			continue
		}

		run, err := readTestRun(input.path, input.suite)
		if err != nil {
			return err
		}

		runs = append(runs, run)
	}

	view := buildReport(root, runs)
	if err := renderReport(output, view, reportFiles); err != nil {
		return err
	}

	fmt.Printf("Cenários: %d | Aprovados: %d | Falhas: %d | Ignorados: %d | Incompletos: %d\n",
		view.Summary.Total, view.Summary.Passed, view.Summary.Failed, view.Summary.Skipped, view.Summary.Incomplete)
	fmt.Printf("Problemas de execução: %d | Avisos: %d\n", len(view.Issues), len(view.Warnings))
	fmt.Printf("Testes (HTML): %s\n", output)

	if auditPath != "" {
		summary, err := writeEditorialAudit(view, auditPath)
		if err != nil {
			return err
		}

		fmt.Printf("Auditoria editorial: %d com título | %d fallback\n", summary.documented, summary.functions+summary.subtests)
		fmt.Printf("Auditoria: %s\n", auditPath)
	}

	return nil
}

// renderReport prepara o template e publica o HTML sem alterar a origem dos dados.
func renderReport(output string, view reportView, templates fs.FS) error {
	data, err := fs.ReadFile(templates, "report.html")
	if err != nil {
		return fmt.Errorf("load HTML template: %w", err)
	}

	tmpl, err := template.New("report").Funcs(reporting.ThemeFuncs()).Funcs(template.FuncMap{
		"reportNavigation": func() (template.HTML, error) { return reporting.Navigation(output, "tests") },
		"statusLabel":      statusLabel,
		"suiteLabel":       suiteLabel,
		"capabilityLabel":  capabilityLabel,
		"metadataLabel":    metadataLabel,
	}).Parse(string(data))
	if err != nil {
		return fmt.Errorf("parse HTML template: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return fmt.Errorf("prepare report directory: %w", err)
	}

	return files.ReplaceAtomic(output, files.AtomicOptions{
		Pattern: ".testreport-*.html", Label: "report",
	}, func(w io.Writer) error {
		if err := tmpl.Execute(w, view); err != nil {
			return fmt.Errorf("render report: %w", err)
		}

		return nil
	})
}

func statusLabel(value string) string {
	switch value {
	case "pass":
		return "Aprovado"
	case "fail":
		return "Falhou"
	case "skip":
		return "Ignorado"
	case "incomplete":
		return "Incompleto"
	default:
		return value
	}
}

func suiteLabel(value string) string {
	switch value {
	case "unit":
		return "Unitário"
	case "integration":
		return "Integração"
	case "unit + integration":
		return "Unitário + integração"
	default:
		return value
	}
}

func capabilityLabel(value string) string {
	return reporting.CapabilityLabel(value)
}

func metadataLabel(value string) string {
	switch {
	case value == "Unavailable":
		return "Indisponível"
	case value == "Local execution":
		return "Execução local"
	case strings.HasPrefix(value, "GitLab pipeline "):
		return "Pipeline GitLab " + strings.TrimPrefix(value, "GitLab pipeline ")
	case strings.HasPrefix(value, "GitLab job "):
		return "Job GitLab " + strings.TrimPrefix(value, "GitLab job ")
	default:
		return strings.Replace(value, "(observed event span)", "(intervalo observado)", 1)
	}
}
