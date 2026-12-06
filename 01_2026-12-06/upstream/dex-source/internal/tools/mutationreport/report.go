package mutationreport

import (
	"fmt"
	"math"
	"path"
	"sort"

	"dex/internal/tools/reporting"
)

// Metrics contabiliza todos os registros, inclusive os excluídos dos percentuais.
type Metrics struct {
	Killed     int
	Lived      int
	NotCovered int
	TimedOut   int
	NotViable  int
	Skipped    int
}

type FileReport struct {
	Path           string
	Package        string
	Responsibility reporting.Responsibility
	Metrics        Metrics
	Mutations      []Mutation
	Source         *SourceFile
	SourceIssue    string
}

type Report struct {
	Module            string
	ElapsedTime       float64
	TestEfficacy      *float64
	MutationsCoverage *float64
	Metrics           Metrics
	Files             []FileReport
	Warnings          []string
}

func (m Metrics) Total() int {
	return m.Killed + m.Lived + m.NotCovered + m.TimedOut + m.NotViable + m.Skipped
}

func (m Metrics) Pending() int {
	return m.Lived + m.NotCovered + m.TimedOut + m.NotViable
}

// Efficacy e Coverage seguem os denominadores do Gremlins 0.6.0.
// Timeouts, inviáveis e ignorados não entram nos percentuais.
func (m Metrics) Efficacy() (float64, bool) {
	return percentage(m.Killed, m.Killed+m.Lived)
}

func (m Metrics) Coverage() (float64, bool) {
	return percentage(m.Killed+m.Lived, m.Killed+m.Lived+m.NotCovered)
}

func percentage(numerator, denominator int) (float64, bool) {
	if denominator == 0 {
		return 0, false
	}

	return 100 * float64(numerator) / float64(denominator), true
}

func (m *Metrics) add(status Status) {
	switch status {
	case Killed:
		m.Killed++
	case Lived:
		m.Lived++
	case NotCovered:
		m.NotCovered++
	case TimedOut:
		m.TimedOut++
	case NotViable:
		m.NotViable++
	case Skipped:
		m.Skipped++
	}
}

// buildReport consolida os registros sem depender da ordem original do JSON.
// A entrada é um perfil previamente validado por parseProfile.
func buildReport(profile Profile) Report {
	report := Report{
		Module: profile.Module, ElapsedTime: profile.ElapsedTime,
		TestEfficacy: profile.TestEfficacy, MutationsCoverage: profile.MutationsCoverage,
	}

	files := make(map[string]*FileReport)
	for _, entry := range profile.Files {
		file := files[entry.Path]
		if file == nil {
			pkg := path.Join(profile.Module, path.Dir(entry.Path))
			file = &FileReport{
				Path: entry.Path, Package: pkg,
				Responsibility: reporting.ClassifyPackage(profile.Module, pkg),
			}
			files[entry.Path] = file
		}

		for _, mutation := range entry.Mutations {
			file.Mutations = append(file.Mutations, mutation)
			file.Metrics.add(mutation.Status)
			report.Metrics.add(mutation.Status)
		}
	}

	for _, file := range files {
		finalizeMutationFile(file, &report)

		report.Files = append(report.Files, *file)
	}

	sortMutationFiles(report.Files)
	report.checkIndicators(profile)
	sort.Strings(report.Warnings)

	return report
}

func pending(status Status) bool {
	return status == Lived || status == NotCovered || status == TimedOut || status == NotViable
}

// checkIndicators diferencia o total particular do Gremlins do total de registros.
func (r *Report) checkIndicators(profile Profile) {
	m := r.Metrics
	for _, item := range []struct {
		name           string
		reported, want int
	}{
		{"mutants_total", profile.MutantsTotal, m.Killed + m.Lived + m.NotViable},
		{"mutants_killed", profile.MutantsKilled, m.Killed},
		{"mutants_lived", profile.MutantsLived, m.Lived},
		{"mutants_not_viable", profile.MutantsNotViable, m.NotViable},
		{"mutants_not_covered", profile.MutantsNotCovered, m.NotCovered},
	} {
		if item.reported != item.want {
			r.Warnings = append(r.Warnings, fmt.Sprintf(
				"%s: informado %d, registros %d", item.name, item.reported, item.want))
		}
	}

	efficacy, defined := m.Efficacy()
	if !defined {
		r.TestEfficacy = nil
	}

	coverage, defined := m.Coverage()
	if !defined {
		r.MutationsCoverage = nil
	}

	for _, item := range []struct {
		name     string
		reported *float64
		want     float64
	}{
		{"test_efficacy", profile.TestEfficacy, efficacy},
		{"mutations_coverage", profile.MutationsCoverage, coverage},
	} {
		if math.Abs(*item.reported-item.want) > 1e-8 {
			r.Warnings = append(r.Warnings, fmt.Sprintf(
				"%s: informado %.8f%%, registros %.8f%%", item.name, *item.reported, item.want))
		}
	}
}

func finalizeMutationFile(file *FileReport, report *Report) {
	sort.SliceStable(file.Mutations, func(i, j int) bool {
		a, b := file.Mutations[i], file.Mutations[j]
		if pending(a.Status) != pending(b.Status) {
			return pending(a.Status)
		}

		if a.Line != b.Line {
			return a.Line < b.Line
		}

		if a.Column != b.Column {
			return a.Column < b.Column
		}

		if a.Operator != b.Operator {
			return a.Operator < b.Operator
		}

		return a.Status < b.Status
	})
	// A identidade não inclui status: duas respostas para o mesmo mutante
	// merecem diagnóstico, mas não devem ser descartadas silenciosamente.
	type location struct {
		line, column int
		operator     string
	}

	seen := make(map[location]bool)

	for _, mutation := range file.Mutations {
		key := location{mutation.Line, mutation.Column, mutation.Operator}
		if seen[key] {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"%s:%d:%d: registro repetido de %s", file.Path, key.line, key.column, key.operator))
		}

		seen[key] = true
	}
}

func sortMutationFiles(files []FileReport) {
	sort.Slice(files, func(i, j int) bool {
		a, b := files[i], files[j]
		if a.Metrics.Pending() != b.Metrics.Pending() {
			return a.Metrics.Pending() > b.Metrics.Pending()
		}

		if a.Metrics.Lived != b.Metrics.Lived {
			return a.Metrics.Lived > b.Metrics.Lived
		}

		return a.Path < b.Path
	})
}
