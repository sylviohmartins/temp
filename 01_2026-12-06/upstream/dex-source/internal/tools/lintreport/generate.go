package lintreport

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"

	"dex/internal/core/files"
	"dex/internal/tools/reporting"
)

type Options struct {
	Profile   string
	OutputDir string
	Expected  string // clean, violations ou vazio para conversão independente
}

type reportPage struct {
	Findings []finding
	Linters  []linterCount
	Files    int
	Major    int
	Minor    int
}

type linterCount struct {
	Name  string
	Count int
}

//go:embed report.html
var reportTemplate string

// Generate converte o resultado de uma análise concluída em HTML e Code Quality.
// O chamador prepara um diretório exclusivo por execução antes de publicar os artefatos.
func Generate(options Options) error {
	if options.Profile == "" || options.OutputDir == "" {
		return errors.New("informe o perfil e o diretório dos relatórios de lint")
	}

	raw, err := os.ReadFile(options.Profile)
	if err != nil {
		return fmt.Errorf("ler perfil de lint: %w", err)
	}

	result, err := decodeProfile(bytes.NewReader(raw))
	if err != nil {
		return err
	}

	if err := validateExpected(result, options.Expected); err != nil {
		return err
	}

	page := newPage(result)

	if err := os.MkdirAll(options.OutputDir, 0700); err != nil {
		return err
	}

	if err := renderReport(filepath.Join(options.OutputDir, "lint.html"), page); err != nil {
		return err
	}

	return writeCodeQuality(filepath.Join(options.OutputDir, "gl-code-quality-report.json"), page.Findings)
}

func validateExpected(result profile, expected string) error {
	switch expected {
	case "":
		return nil
	case "clean":
		if len(result.Issues) == 0 {
			return nil
		}
	case "violations":
		if len(result.Issues) > 0 {
			return nil
		}
	default:
		return errors.New("estado esperado da análise inválido")
	}

	return errors.New("inventário de lint incompatível com o resultado da análise")
}

func newPage(result profile) reportPage {
	page := reportPage{Findings: codeQuality(result)}
	counts := make(map[string]int)
	paths := make(map[string]bool)

	for _, item := range page.Findings {
		counts[item.CheckName]++
		paths[item.Location.Path] = true

		if item.Severity == "major" {
			page.Major++
		} else {
			page.Minor++
		}
	}

	page.Files = len(paths)

	for _, name := range result.Linters {
		page.Linters = append(page.Linters, linterCount{Name: name, Count: counts[name]})
	}

	return page
}

func renderReport(output string, page reportPage) error {
	tmpl, err := template.New("lint").Funcs(reporting.ThemeFuncs()).Parse(reportTemplate)
	if err != nil {
		return fmt.Errorf("interpretar template de lint: %w", err)
	}

	return files.ReplaceAtomic(output, files.AtomicOptions{
		Pattern: ".lintreport-*.html", Label: "relatório HTML de lint",
	}, func(w io.Writer) error {
		return tmpl.Execute(w, page)
	})
}

func writeCodeQuality(output string, findings []finding) error {
	return files.ReplaceAtomic(output, files.AtomicOptions{
		Pattern: ".lintreport-*.json", Label: "relatório Code Quality",
	}, func(w io.Writer) error {
		return json.NewEncoder(w).Encode(findings)
	})
}
