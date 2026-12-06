package mutationreport

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"dex/internal/core/files"
	"dex/internal/tools/reporting"
)

type Options struct {
	Root     string
	Profile  string
	Output   string
	Scope    string
	Metadata string
	// VerifiedSources só deve ser informado pela orquestração após validar a identidade.
	VerifiedSources bool
}

type statusRow struct {
	Status Status
	Label  string
	Class  string
	Count  int
}

type rankRow struct {
	Path  string
	Count int
}

type reportPage struct {
	Report
	Scope           string
	VerifiedSources bool
	Statuses        []statusRow
	Ranking         []rankRow
	Remaining       int
	Affected        int
	Metadata        *Metadata
	Duration        string
}

type snippetLine struct {
	Number                int
	Before, Marked, After string
	Selected              bool
}

type mutationDetail struct {
	Owner             string
	Issue             string
	Lines             []snippetLine
	Original, Mutated string
}

//go:embed report.html
var reportTemplate string

//go:embed explorer.js
var explorerScript string

// Generate publica um relatório autocontido sem executar testes de mutação.
func Generate(options Options) error {
	if options.Root == "" {
		options.Root = "."
	}

	if err := validateReportOptions(options); err != nil {
		return err
	}

	var err error

	var metadata *Metadata
	if options.Metadata != "" {
		metadata, err = readMetadata(options.Metadata, options.Scope)
		if err != nil {
			return err
		}
	}

	profile, err := readBoundProfile(options.Profile, metadata)
	if err != nil {
		return err
	}

	report := buildReport(profile)

	if metadata != nil && metadata.Execution.State != "completed" {
		options.VerifiedSources = false
	}

	if err := verifyReportModule(options, report); err != nil {
		return err
	}

	report.attachSources(options.Root, options.VerifiedSources)
	page := newPage(report, options.Scope, options.VerifiedSources)

	page.Metadata = metadata
	if metadata != nil {
		page.Duration = durationLabel(metadata.Execution.DurationSeconds)
	} else if report.ElapsedTime > 0 {
		page.Duration = durationLabel(int(report.ElapsedTime + 0.5))
	}

	return renderReport(options.Output, page)
}

func newPage(report Report, scope string, verified bool) reportPage {
	page := reportPage{Report: report, Scope: scope, VerifiedSources: verified}
	m := report.Metrics
	page.Statuses = []statusRow{
		{Killed, "Eliminados", "ok", m.Killed},
		{Lived, "Sobreviventes", "bad", m.Lived},
		{NotCovered, "Não cobertos", "warn", m.NotCovered},
		{TimedOut, "Tempo excedido", "warn", m.TimedOut},
		{NotViable, "Inviáveis", "warn", m.NotViable},
		{Skipped, "Ignorados", "neutral", m.Skipped},
	}

	for _, file := range report.Files {
		count := file.Metrics.Pending()
		if count == 0 {
			continue
		}

		page.Affected++
		if len(page.Ranking) < 5 {
			page.Ranking = append(page.Ranking, rankRow{file.Path, count})
		} else {
			page.Remaining += count
		}
	}

	return page
}

func renderReport(output string, page reportPage) error {
	tmpl, err := template.New("mutation").Funcs(reporting.ThemeFuncs()).Funcs(template.FuncMap{
		"reportNavigation": func() (template.HTML, error) { return reporting.Navigation(output, "mutation") },
		"number":           numberLabel,
		"quantity":         quantityLabel,
		"rate":             rateLabel,
		"scopeLabel":       scopeLabel,
		"operatorLabel":    operatorLabel,
		"statusLabel":      statusLabel,
		"statusClass":      statusClass,
		"guidance":         guidance,
		"pending":          pending,
		"basename":         path.Base,
		"detail":           detailFor,
		"sourceText":       func(source *SourceFile) string { return string(source.Content) },
		"explorerScript":   func() template.JS { return template.JS(explorerScript) },
	}).Parse(reportTemplate)
	if err != nil {
		return fmt.Errorf("interpretar template de mutação: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return err
	}

	return files.ReplaceAtomic(output, files.AtomicOptions{
		Pattern: ".mutationreport-*.html", Label: "relatório de mutação",
	}, func(w io.Writer) error {
		return tmpl.Execute(w, page)
	})
}

func numberLabel(value int) string {
	raw := strconv.Itoa(value)
	for i := len(raw) - 3; i > 0; i -= 3 {
		raw = raw[:i] + "." + raw[i:]
	}

	return raw
}

// quantityLabel mantém a concordância dos contadores em português.
func quantityLabel(value int, singular, plural string) string {
	if value == 1 {
		return numberLabel(value) + " " + singular
	}

	return numberLabel(value) + " " + plural
}

func rateLabel(value *float64) string {
	if value == nil {
		return "—"
	}

	return strings.ReplaceAll(fmt.Sprintf("%.2f%%", *value), ".", ",")
}

func scopeLabel(scope string) string {
	switch scope {
	case "full":
		return "Completo"
	case "changed":
		return "Incremental"
	default:
		return "Por caminho"
	}
}

func operatorLabel(operator string) string {
	switch operator {
	case "ARITHMETIC_BASE":
		return "Alteração de operação"
	case "CONDITIONALS_NEGATION":
		return "Negação de condição"
	case "CONDITIONALS_BOUNDARY":
		return "Alteração de limite"
	case "INCREMENT_DECREMENT":
		return "Incremento e decremento"
	case "INVERT_NEGATIVES":
		return "Inversão de sinal"
	default:
		return operator
	}
}

func statusLabel(status Status) string {
	switch status {
	case Killed:
		return "Eliminado"
	case Lived:
		return "Sobrevivente"
	case NotCovered:
		return "Não coberto"
	case TimedOut:
		return "Tempo excedido"
	case NotViable:
		return "Inviável"
	default:
		return "Ignorado"
	}
}

func statusClass(status Status) string {
	switch status {
	case Killed:
		return "ok"
	case Lived:
		return "bad"
	case NotCovered, TimedOut, NotViable:
		return "warn"
	default:
		return "neutral"
	}
}

func guidance(status Status) string {
	switch status {
	case Lived:
		return "Os testes não detectaram a alteração. Revise as asserções e o comportamento esperado."
	case NotCovered:
		return "Verifique se os testes exercitam essa expressão e considere possíveis limitações da instrumentação."
	case TimedOut:
		return "A execução excedeu o tempo permitido. Investigue bloqueios ou operações demoradas."
	case NotViable:
		return "A alteração não pôde ser executada validamente. Investigue a validade da mutação."
	case Skipped:
		return "O mutante não foi avaliado. Consulte o escopo e as exclusões."
	default:
		return "Os testes detectaram a alteração."
	}
}

// detailFor prepara apenas o trecho contextual e a linha alterada. O código
// completo é armazenado separadamente uma única vez por arquivo.
func detailFor(file FileReport, i int) mutationDetail {
	if file.Source == nil {
		return mutationDetail{}
	}

	source := file.Source
	ctx := source.Contexts[i]
	m := file.Mutations[i]

	detail := mutationDetail{Owner: ctx.Owner, Issue: ctx.Issue}
	if ctx.InClosure {
		if detail.Owner == "" {
			detail.Owner = "Função anônima"
		} else {
			detail.Owner += " — função anônima"
		}
	}

	if m.Line < 1 || m.Line > len(source.lineStarts) {
		return detail
	}

	// A coluna Go é medida em bytes, inclusive quando a linha contém Unicode.
	for n := max(1, m.Line-5); n <= min(len(source.lineStarts), m.Line+5); n++ {
		item := mutationSnippetLine(source, ctx, m, n, &detail)

		detail.Lines = append(detail.Lines, item)
	}

	return detail
}

func validateReportOptions(options Options) error {
	if (options.Profile == "" && options.Metadata == "") || options.Output == "" {
		return fmt.Errorf("resultado de mutação e destino são obrigatórios")
	}

	switch options.Scope {
	case "full", "changed", "path":
	default:
		return fmt.Errorf("escopo inválido: %q", options.Scope)
	}

	input, err := filepath.Abs(options.Profile)
	if err != nil {
		return err
	}

	output, err := filepath.Abs(options.Output)
	if err != nil {
		return err
	}

	if input == output {
		return fmt.Errorf("o destino não pode substituir o JSON de mutação")
	}

	return nil
}

func verifyReportModule(options Options, report Report) error {
	if options.VerifiedSources {
		module, err := reporting.ReadModule(options.Root)
		if err != nil {
			return err
		}

		if module != report.Module {
			return fmt.Errorf("módulo das fontes não corresponde ao resultado")
		}
	}

	return nil
}

func mutationSnippetLine(source *SourceFile, ctx MutationContext, m Mutation, n int, detail *mutationDetail) snippetLine {
	end := len(source.Content)
	if n < len(source.lineStarts) {
		end = source.lineStarts[n] - 1
	}

	line := strings.TrimSuffix(string(source.Content[source.lineStarts[n-1]:end]), "\r")

	item := snippetLine{Number: n, Before: line, Selected: n == m.Line}
	if n == m.Line && ctx.End > ctx.Start {
		start, end := m.Column-1, m.Column-1+ctx.End-ctx.Start
		if start >= 0 && end <= len(line) {
			item.Before, item.Marked, item.After = line[:start], line[start:end], line[end:]
			if ctx.Replacement != "" {
				detail.Original = line
				detail.Mutated = item.Before + ctx.Replacement + item.After
			}
		}
	}

	return item
}
