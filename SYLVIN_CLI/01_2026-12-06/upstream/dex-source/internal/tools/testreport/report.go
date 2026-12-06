package testreport

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"

	"dex/internal/tools/reporting"
)

type summary struct {
	Total      int
	Passed     int
	Failed     int
	Skipped    int
	Incomplete int
}

type reportCase struct {
	Name       string
	Function   string
	Package    string
	Suite      string
	Status     string
	Duration   string
	Identifier string
	Steps      []string
	Source     string
	Output     string
	Truncated  bool
	Fallback   bool
	Parent     string
}

type reportGroup struct {
	Namespace  string
	Command    string
	Capability string
	Cases      []reportCase
}

type reportIssue struct {
	Label  string
	Detail string
}

type reportView struct {
	Title       string
	Scope       string
	GeneratedAt string
	StartedAt   string
	Duration    string
	RunID       string
	Summary     summary
	Groups      []*reportGroup
	Issues      []reportIssue
	Warnings    []string
}

func buildReport(root string, runs []*testRun) reportView {
	view := newReportView()

	var first, last time.Time

	names := make([]string, 0, len(runs))
	groups := make(map[string]*reportGroup)
	sourceCache := make(map[string]map[string]scenario)
	seenID := make(map[string]string)

	module, moduleErr := readModule(root)
	if moduleErr != nil {
		view.Warnings = append(view.Warnings, fmt.Sprintf("BDD source unavailable: %v", moduleErr))
	}

	for _, run := range runs {
		names = append(names, run.Suite)
		view.Warnings = append(view.Warnings, run.Warnings...)
		first, last = extendReportSpan(run, first, last)

		for _, pkgName := range run.packageNames() {
			pkg := run.Packages[pkgName]
			metadata := reportPackageMetadata(root, module, pkgName, moduleErr, sourceCache, &view)
			group := reportPackageGroup(module, pkgName, run.Suite, groups)
			failedChildren := appendPackageCases(&view, group, run, pkgName, pkg, metadata, seenID)
			appendPackageIssues(&view, run.Suite, pkgName, pkg, failedChildren)
		}
	}

	if !first.IsZero() && !last.IsZero() {
		view.StartedAt = first.Format("2006-01-02 15:04:05 MST")
		view.Duration = fmt.Sprintf("%.2f s (observed event span)", last.Sub(first).Seconds())
	}

	view.Scope = strings.Join(names, " + ")
	finalizeReportGroups(&view, groups)

	return view
}

func classifyPackage(module, name, suite string) (string, string, string) {
	if module != "" && name == module+"/tests/integration" && suite == "integration" {
		return "integration", "terminal", "PTY"
	}

	responsibility := reporting.ClassifyPackage(module, name)

	return responsibility.Namespace, responsibility.Command, responsibility.Capability
}

func friendlyName(name string) string {
	if index := strings.LastIndex(name, "/"); index >= 0 {
		return strings.ReplaceAll(name[index+1:], "_", " ")
	}

	name = strings.TrimPrefix(name, "Test")

	var (
		builder  strings.Builder
		previous rune
	)
	for _, char := range name {
		if builder.Len() > 0 && unicode.IsUpper(char) && (unicode.IsLower(previous) || unicode.IsDigit(previous)) {
			builder.WriteByte(' ')
		}

		builder.WriteRune(char)
		previous = char
	}

	return builder.String()
}

func newReportView() reportView {
	view := reportView{
		Title:       "Dex CLI — Relatório de execução de testes",
		GeneratedAt: time.Now().Format("2006-01-02 15:04:05 MST"),
		StartedAt:   "Unavailable",
		Duration:    "Unavailable",
		RunID:       "Local execution",
	}
	if value := os.Getenv("CI_PIPELINE_ID"); value != "" {
		view.RunID = "GitLab pipeline " + value
	} else if value := os.Getenv("CI_JOB_ID"); value != "" {
		view.RunID = "GitLab job " + value
	}

	return view
}

func extendReportSpan(run *testRun, first, last time.Time) (time.Time, time.Time) {
	if run.HasTime {
		if first.IsZero() || run.First.Before(first) {
			first = run.First
		}

		if last.IsZero() || run.Last.After(last) {
			last = run.Last
		}
	}

	return first, last
}

func reportPackageMetadata(root, module, pkgName string, moduleErr error, sourceCache map[string]map[string]scenario, view *reportView) map[string]scenario {
	metadata := sourceCache[pkgName]
	if metadata == nil {
		if moduleErr == nil {
			var notices []string

			metadata, notices = loadScenarios(root, module, pkgName)
			view.Warnings = append(view.Warnings, notices...)
		} else {
			metadata = make(map[string]scenario)
		}

		sourceCache[pkgName] = metadata
	}

	return metadata
}

func reportPackageGroup(module, pkgName, suite string, groups map[string]*reportGroup) *reportGroup {
	namespace, command, capability := classifyPackage(module, pkgName, suite)
	groupKey := namespace + "/" + command + "/" + capability

	group := groups[groupKey]
	if group == nil {
		group = &reportGroup{Namespace: namespace, Command: command, Capability: capability}
		groups[groupKey] = group
	}

	return group
}

func sortedTestNames(pkg *packageRun) []string {
	fullNames := make([]string, 0, len(pkg.Tests))
	for name := range pkg.Tests {
		fullNames = append(fullNames, name)
	}

	sort.Strings(fullNames)

	return fullNames
}

func appendPackageCases(view *reportView, group *reportGroup, run *testRun, pkgName string, pkg *packageRun, metadata map[string]scenario, seenID map[string]string) bool {
	failedChildren := false

	for _, name := range sortedTestNames(pkg) {
		node := pkg.Tests[name]
		if len(node.Children) != 0 {
			appendParentIssues(view, run.Suite, pkgName, name, node)
			continue
		}

		status := countLeafScenario(&view.Summary, node)
		if status == "fail" {
			failedChildren = true
		}

		data, idOwner := leafScenarioMetadata(metadata, name)
		registerScenarioID(view, seenID, pkgName, idOwner, data.ID)
		group.Cases = append(group.Cases, newReportCase(run.Suite, pkgName, name, status, node, data))
	}

	return failedChildren
}

func appendParentIssues(view *reportView, suite, pkgName, name string, node *testNode) {
	if node.Status == "fail" {
		view.Issues = append(view.Issues, reportIssue{
			Label:  suite + " · " + pkgName + "/" + name,
			Detail: "Parent test failed; its result is shown separately from leaf scenario counts.\n" + node.Output.Text,
		})
	} else if node.Observed && node.Status == "" {
		// Segmentos implícitos de nomes com barras não são testes observados.
		view.Issues = append(view.Issues, reportIssue{
			Label:  suite + " · " + pkgName + "/" + name + " (incompleto)",
			Detail: "Teste principal observado sem resultado terminal; os resultados dos subtestes permanecem disponíveis.\n" + node.Output.Text,
		})
	}
}

func countLeafScenario(totals *summary, node *testNode) string {
	status := node.Status
	if status == "" {
		status = "incomplete"
	}

	switch status {
	case "pass":
		totals.Passed++
	case "fail":
		totals.Failed++
	case "skip":
		totals.Skipped++
	default:
		totals.Incomplete++
	}

	totals.Total++

	return status
}

func leafScenarioMetadata(metadata map[string]scenario, name string) (scenario, string) {
	data := metadata[name]

	idOwner := name
	if data.ID == "" && strings.Contains(name, "/") {
		// Um cenário BDD na função principal também descreve suas variações parametrizadas.
		for parent := name; strings.Contains(parent, "/"); {
			parent = parent[:strings.LastIndex(parent, "/")]
			if shared, exists := metadata[parent]; exists && shared.ID != "" {
				// Uma variação pode ter título próprio e ainda compartilhar o ID BDD do pai.
				title, source := data.Title, data.Source
				data = shared

				data.Title = title
				if source != "" {
					data.Source = source
				}

				idOwner = parent

				break
			}
		}
	}

	return data, idOwner
}

func registerScenarioID(view *reportView, seenID map[string]string, pkgName, idOwner, id string) {
	if id != "" {
		key := pkgName + "/" + idOwner
		if previous, exists := seenID[id]; exists && previous != key {
			view.Warnings = append(view.Warnings, fmt.Sprintf("Duplicate scenario ID %s: %s and %s", id, previous, key))
		} else {
			seenID[id] = key
		}
	}
}

func newReportCase(suite, pkgName, name, status string, node *testNode, data scenario) reportCase {
	nameDisplay := friendlyName(name)
	if data.Title != "" {
		nameDisplay = data.Title
	}

	function := strings.SplitN(name, "/", 2)[0]

	var duration string
	if node.Timed {
		duration = fmt.Sprintf("%.3f s", node.Elapsed)
	} else {
		duration = "Unavailable"
	}

	return reportCase{
		Name: nameDisplay, Function: name, Package: pkgName, Suite: suite,
		Status: status, Duration: duration, Identifier: data.ID, Steps: data.Steps,
		Source: data.Source, Output: node.Output.Text, Truncated: node.Output.Truncated,
		Fallback: data.Title == "", Parent: function,
	}
}

func appendPackageIssues(view *reportView, suite, pkgName string, pkg *packageRun, failedChildren bool) {
	if pkg.Status == "" {
		view.Issues = append(view.Issues, reportIssue{
			Label:  suite + " · " + pkgName + " (incompleto)",
			Detail: "Pacote observado sem resultado terminal; a execução não foi confirmada como concluída.\n" + pkg.Output.Text,
		})
	}

	if pkg.Status == "fail" && !failedChildren {
		view.Issues = append(view.Issues, reportIssue{
			Label:  suite + " · " + pkgName + " (package failure)",
			Detail: "Go reported a package failure without a failing leaf test.\n" + pkg.Output.Text,
		})
	}

	if pkg.Status == "fail" && failedChildren && pkg.Output.Truncated {
		view.Warnings = append(view.Warnings, pkgName+": package output was truncated")
	}
}

func finalizeReportGroups(view *reportView, groups map[string]*reportGroup) {
	for _, group := range groups {
		if len(group.Cases) == 0 {
			continue
		}

		sort.Slice(group.Cases, func(i, j int) bool {
			a, b := group.Cases[i], group.Cases[j]
			if a.Suite != b.Suite {
				return a.Suite < b.Suite
			}

			if a.Package != b.Package {
				return a.Package < b.Package
			}

			return a.Function < b.Function
		})
		view.Groups = append(view.Groups, group)
	}

	sort.Slice(view.Groups, func(i, j int) bool {
		a, b := view.Groups[i], view.Groups[j]
		return a.Namespace+"/"+a.Command+"/"+a.Capability < b.Namespace+"/"+b.Command+"/"+b.Capability
	})
}
