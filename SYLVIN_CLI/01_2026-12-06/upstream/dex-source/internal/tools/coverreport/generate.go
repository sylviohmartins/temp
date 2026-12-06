package coverreport

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"dex/internal/core/files"
	"dex/internal/tools/reporting"
)

type Options struct {
	Root    string
	Profile string
	Output  string
	Scope   Scope
}

type gapRank struct {
	Path    string
	Missing int64
}

type reportPage struct {
	Report
	Title     string
	Module    string
	Execution string
	Ranking   []gapRank
}

//go:embed report.html
var reportTemplate string

//go:embed explorer.js
var explorerScript string

// Generate renders the normalized Go profile as a standalone offline report.
func Generate(options Options) error {
	if options.Root == "" {
		options.Root = "."
	}

	if options.Profile == "" || options.Output == "" {
		return fmt.Errorf("coverage profile and output are required")
	}

	module, err := reporting.ReadModule(options.Root)
	if err != nil {
		return fmt.Errorf("read module: %w", err)
	}

	profile, err := readProfile(options.Profile)
	if err != nil {
		return err
	}

	report, err := buildReport(options.Root, module, profile, options.Scope)
	if err != nil {
		return err
	}

	page := reportPage{
		Report: report, Title: "Dex CLI — Relatório de cobertura de código",
		Module: module, Execution: "Local", Ranking: rankGaps(report),
	}
	if value := os.Getenv("CI_PIPELINE_ID"); value != "" {
		page.Execution = "Pipeline GitLab " + value
	} else if value := os.Getenv("CI_JOB_ID"); value != "" {
		page.Execution = "Job GitLab " + value
	}

	if err := renderReport(options.Output, page); err != nil {
		return err
	}

	return nil
}

func renderReport(output string, page reportPage) error {
	tmpl, err := template.New("coverage").Funcs(reporting.ThemeFuncs()).Funcs(template.FuncMap{
		"reportNavigation": func() (template.HTML, error) { return reporting.Navigation(output, "coverage") },
		"percentage":       percentageLabel,
		"number":           numberLabel,
		"scopeLabel":       scopeLabel,
		"stateLabel":       stateLabel,
		"capabilityLabel":  reporting.CapabilityLabel,
		"basename":         path.Base,
		"relativePath":     relativePath,
		"packageCount":     packageCount,
		"share":            shareLabel,
		"functionName":     functionName,
		"gapRows":          gapRows,
		"sourceLines":      sourceLines,
		"explorerScript":   func() template.JS { return template.JS(explorerScript) },
	}).Parse(reportTemplate)
	if err != nil {
		return fmt.Errorf("parse coverage template: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return fmt.Errorf("prepare report directory: %w", err)
	}

	return files.ReplaceAtomic(output, files.AtomicOptions{
		Pattern: ".coverreport-*.html", Label: "coverage report",
	}, func(w io.Writer) error {
		if err := tmpl.Execute(w, page); err != nil {
			return fmt.Errorf("render coverage report: %w", err)
		}

		return nil
	})
}

func rankGaps(report Report) []gapRank {
	var ranks []gapRank

	for _, group := range report.Groups {
		for _, pkg := range group.Packages {
			if missing := pkg.Metrics.UncoveredStatements(); missing > 0 {
				ranks = append(ranks, gapRank{Path: pkg.Path, Missing: missing})
			}
		}
	}

	sort.Slice(ranks, func(i, j int) bool {
		if ranks[i].Missing != ranks[j].Missing {
			return ranks[i].Missing > ranks[j].Missing
		}

		return ranks[i].Path < ranks[j].Path
	})

	if len(ranks) <= 5 {
		return ranks
	}

	remaining := gapRank{Path: "Demais pacotes"}
	for _, rank := range ranks[5:] {
		remaining.Missing += rank.Missing
	}

	return append(ranks[:5], remaining)
}

func percentageLabel(metrics Metrics) string {
	value, defined := metrics.Percentage()
	if !defined {
		return "—"
	}

	return strings.ReplaceAll(fmt.Sprintf("%.1f%%", value), ".", ",")
}

func numberLabel(value int64) string {
	raw := strconv.FormatInt(value, 10)
	for i := len(raw) - 3; i > 0; i -= 3 {
		raw = raw[:i] + "." + raw[i:]
	}

	return raw
}

func scopeLabel(scope Scope) string {
	switch scope {
	case ScopeUnit:
		return "Unitário"
	case ScopeIntegration:
		return "Integração"
	case ScopeCombined:
		return "Unitário + integração"
	default:
		return string(scope)
	}
}

func stateLabel(state CoverageState) string {
	switch state {
	case CoverageComplete:
		return "Completa"
	case CoveragePartial:
		return "Parcial"
	case CoverageZero:
		return "Sem cobertura"
	default:
		return "Sem instruções medidas"
	}
}

// relativePath removes only the current module prefix from display labels.
func relativePath(module, value string) string {
	if module == "" {
		return value
	}

	return strings.TrimPrefix(value, module+"/")
}

func packageCount(count int) string {
	if count == 1 {
		return "1 pacote"
	}

	return numberLabel(int64(count)) + " pacotes"
}

func shareLabel(part, total int64) string {
	if total <= 0 {
		return "—"
	}

	return strings.ReplaceAll(fmt.Sprintf("%.1f%%", 100*float64(part)/float64(total)), ".", ",")
}

func functionName(function Function) string {
	if function.Receiver != "" {
		return "(" + function.Receiver + ")." + function.Name + "()"
	}

	return function.Name + "()"
}
