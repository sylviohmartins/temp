package coverreport

import (
	"fmt"
	"path"
	"sort"
	"time"

	"dex/internal/tools/reporting"
)

type Scope string

type Report struct {
	Scope       Scope
	Mode        string
	GeneratedAt time.Time
	Metrics     Metrics
	Unassigned  Metrics
	Unavailable Metrics
	Groups      []Group
	Warnings    []string
}

type Group struct {
	Responsibility reporting.Responsibility
	Metrics        Metrics
	Packages       []PackageCoverage
}

type PackageCoverage struct {
	Path    string
	Metrics Metrics
	Files   []FileCoverage
}

type FileCoverage struct {
	Path           string
	Metrics        Metrics
	Blocks         []Block
	Gaps           []Block
	Source         *SourceFile
	SourceIssue    string
	Functions      []FunctionCoverage
	Unassigned     Metrics
	UnassignedGaps []Block
}

type FunctionCoverage struct {
	Function Function
	Metrics  Metrics
	Gaps     []Block
}

const (
	ScopeUnit        Scope = "unit"
	ScopeIntegration Scope = "integration"
	ScopeCombined    Scope = "combined"
)

// buildReport aggregates the normalized profile without discarding blocks that
// cannot be associated with a named function or with available source code.
func buildReport(root, module string, profile Profile, scope Scope) (Report, error) {
	switch scope {
	case ScopeUnit, ScopeIntegration, ScopeCombined:
	default:
		return Report{}, fmt.Errorf("invalid coverage scope: %q", scope)
	}

	view := Report{Scope: scope, Mode: profile.Mode, GeneratedAt: time.Now()}
	groups := make(map[reporting.Responsibility]map[string][]FileCoverage)

	if err := collectReportFiles(root, module, profile, &view, groups); err != nil {
		return Report{}, err
	}

	for key, packages := range groups {
		group, err := buildGroup(key, packages)
		if err != nil {
			return Report{}, err
		}

		view.Groups = append(view.Groups, group)

		view.Metrics, err = mergeMetrics(view.Metrics, group.Metrics)
		if err != nil {
			return Report{}, err
		}
	}

	sortReportGroups(view.Groups)
	sort.Strings(view.Warnings)

	return view, nil
}

func buildGroup(key reporting.Responsibility, packages map[string][]FileCoverage) (Group, error) {
	group := Group{Responsibility: key}

	for name, files := range packages {
		pkg := PackageCoverage{Path: name, Files: files}
		sort.Slice(pkg.Files, func(i, j int) bool {
			return pkg.Files[i].Path < pkg.Files[j].Path
		})

		for _, file := range pkg.Files {
			var err error

			pkg.Metrics, err = mergeMetrics(pkg.Metrics, file.Metrics)
			if err != nil {
				return Group{}, err
			}
		}

		var err error

		group.Metrics, err = mergeMetrics(group.Metrics, pkg.Metrics)
		if err != nil {
			return Group{}, err
		}

		group.Packages = append(group.Packages, pkg)
	}

	sort.Slice(group.Packages, func(i, j int) bool {
		return group.Packages[i].Path < group.Packages[j].Path
	})

	return group, nil
}

func buildFileCoverage(root, module string, entry FileProfile) (FileCoverage, error) {
	file := FileCoverage{Path: entry.Path, Blocks: entry.Blocks, Gaps: uncoveredBlocks(entry.Blocks)}

	source, err := sourceForCoverage(root, module, entry)
	if err != nil {
		file.SourceIssue = err.Error()
		// Sem fonte confiável, mantém a cobertura integral do perfil.
		file.Metrics, err = calculateMetrics(entry.Blocks)
		if err != nil {
			return FileCoverage{}, err
		}

		return file, nil
	}

	file.Source = &source
	functionBlocks := make([][]Block, len(source.Functions))

	var unassigned []Block

	for _, block := range entry.Blocks {
		owner := functionForBlock(source.Functions, block)
		if owner < 0 {
			unassigned = append(unassigned, block)
			continue
		}

		functionBlocks[owner] = append(functionBlocks[owner], block)
	}

	// Cada bloco pertence a uma única partição. O total do arquivo resulta
	// da soma verificada dessas partições, sem recalcular os blocos originais.
	totals := make([]Metrics, 0, len(source.Functions)+1)
	for i, function := range source.Functions {
		metrics, err := calculateMetrics(functionBlocks[i])
		if err != nil {
			return FileCoverage{}, err
		}

		file.Functions = append(file.Functions, FunctionCoverage{
			Function: function, Metrics: metrics, Gaps: uncoveredBlocks(functionBlocks[i]),
		})
		totals = append(totals, metrics)
	}

	file.Unassigned, err = calculateMetrics(unassigned)
	if err != nil {
		return FileCoverage{}, err
	}

	file.UnassignedGaps = uncoveredBlocks(unassigned)

	file.Metrics, err = mergeMetrics(append(totals, file.Unassigned)...)
	if err != nil {
		return FileCoverage{}, err
	}

	return file, nil
}

// sourceForCoverage aceita somente código cujos intervalos físicos sejam
// compatíveis com todos os blocos do perfil.
func sourceForCoverage(root, module string, entry FileProfile) (SourceFile, error) {
	source, err := loadSource(root, module, entry.Path)
	if err != nil {
		return SourceFile{}, err
	}

	index := reporting.NewSourceIndex(source.Content)
	for _, block := range entry.Blocks {
		if _, _, err := index.Offsets(block.Range); err != nil {
			return SourceFile{}, fmt.Errorf("coverage range %d.%d-%d.%d is incompatible with source: %v",
				block.Range.Start.Line, block.Range.Start.Column, block.Range.End.Line, block.Range.End.Column, err)
		}
	}

	return source, nil
}

func collectReportFiles(root, module string, profile Profile, view *Report, groups map[reporting.Responsibility]map[string][]FileCoverage) error {
	for _, entry := range profile.Files {
		file, err := buildFileCoverage(root, module, entry)
		if err != nil {
			return fmt.Errorf("%s: %w", entry.Path, err)
		}

		pkg := path.Dir(entry.Path)

		key := reporting.ClassifyPackage(module, pkg)
		if groups[key] == nil {
			groups[key] = make(map[string][]FileCoverage)
		}

		groups[key][pkg] = append(groups[key][pkg], file)
		if file.SourceIssue != "" {
			view.Warnings = append(view.Warnings, entry.Path+": "+file.SourceIssue)
			view.Unavailable, err = mergeMetrics(view.Unavailable, file.Metrics)
		} else {
			view.Unassigned, err = mergeMetrics(view.Unassigned, file.Unassigned)
		}

		if err != nil {
			return err
		}
	}

	return nil
}

func sortReportGroups(groups []Group) {
	sort.Slice(groups, func(i, j int) bool {
		a, b := groups[i].Responsibility, groups[j].Responsibility
		if a.Namespace != b.Namespace {
			return a.Namespace < b.Namespace
		}

		if a.Command != b.Command {
			return a.Command < b.Command
		}

		return a.Capability < b.Capability
	})
}
