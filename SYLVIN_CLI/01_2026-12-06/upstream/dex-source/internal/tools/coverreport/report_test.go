package coverreport

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBuildReportGroupsCoverage(t *testing.T) {
	// Cenário: Consolida arquivos e pacotes por responsabilidade sem duplicar instruções.
	// Dado um perfil com pacotes aninhados e arquivos em ordem não alfabética
	// Quando o relatório for construído
	// Então as métricas devem corresponder à soma dos blocos de cada nível
	// E os agrupamentos devem possuir ordem determinística

	root := t.TempDir()
	content := "package example\nfunc Run() { println(1) }\n"
	files := []struct {
		path       string
		statements int64
		count      int64
	}{
		{"internal/providers/sshfs/remote.go", 3, 1},
		{"internal/core/files/z.go", 2, 0},
		{"internal/core/files/transfer/run.go", 4, 1},
		{"internal/core/files/a.go", 1, 1},
	}
	profile := Profile{Mode: "set"}

	for _, fixture := range files {
		writeSourceFixture(t, root, fixture.path, content)
		profile.Files = append(profile.Files, FileProfile{
			Path:   "dex/" + fixture.path,
			Blocks: []Block{{Range: SourceRange{Start: Position{Line: 2, Column: 12}, End: Position{Line: 2, Column: 26}}, Statements: fixture.statements, Count: fixture.count}},
		})
	}

	report, err := buildReport(root, "dex", profile, ScopeCombined)
	if err != nil {
		t.Fatal(err)
	}

	if report.Scope != ScopeCombined || report.Mode != "set" || report.GeneratedAt.IsZero() ||
		report.Metrics != (Metrics{10, 8, 4, 3}) || len(report.Warnings) != 0 || len(report.Groups) != 2 {
		t.Fatalf("unexpected report: %+v", report)
	}

	assertCoverageGroups(t, report)
}

func TestBuildFileCoveragePreservesUnassignedBlocks(t *testing.T) {
	// Cenário: Separa blocos de inicializadores globais sem perder sua cobertura no arquivo.

	root := t.TempDir()
	content := "package example\nvar value = func() int { return 1 }()\nfunc Run() { println(value) }\nfunc Empty() {}\n"
	writeSourceFixture(t, root, "file.go", content)

	entry := FileProfile{Path: "dex/file.go", Blocks: []Block{
		{Range: SourceRange{Start: Position{Line: 2, Column: 24}, End: Position{Line: 2, Column: 35}}, Statements: 1, Count: 0},
		{Range: SourceRange{Start: Position{Line: 3, Column: 12}, End: Position{Line: 3, Column: 30}}, Statements: 2, Count: 1},
		{Range: SourceRange{Start: Position{Line: 4, Column: 14}, End: Position{Line: 4, Column: 15}}, Statements: 0, Count: 0},
	}}

	file, err := buildFileCoverage(root, "dex", entry)
	if err != nil {
		t.Fatal(err)
	}

	if file.Source == nil || file.SourceIssue != "" || file.Metrics != (Metrics{3, 2, 3, 1}) ||
		file.Unassigned != (Metrics{1, 0, 1, 0}) || len(file.Functions) != 2 ||
		len(file.Gaps) != 2 || len(file.UnassignedGaps) != 1 {
		t.Fatalf("unexpected file: %+v", file)
	}

	if file.Functions[0].Metrics != (Metrics{2, 2, 1, 1}) ||
		file.Functions[1].Metrics.State() != CoverageNotInstrumented ||
		file.Functions[1].Metrics.UncoveredBlocks() != 1 {
		t.Fatalf("unexpected functions: %+v", file.Functions)
	}

	sum, err := mergeMetrics(file.Unassigned, file.Functions[0].Metrics, file.Functions[1].Metrics)
	if err != nil || sum != file.Metrics {
		t.Fatalf("function partition lost blocks: %+v, %v", sum, err)
	}
}

func TestBuildReportKeepsMetricsWithoutSource(t *testing.T) {
	// Cenário: Preserva métricas e lacunas quando o detalhamento do código não é confiável.

	root := t.TempDir()
	writeSourceFixture(t, root, "valid.go", "package example\nfunc Run() {}\n")
	writeSourceFixture(t, root, "stale.go", "package example\nfunc Run() {}\n")
	writeSourceFixture(t, root, "broken.go", "package example\nfunc Broken(")

	valid := Block{Range: SourceRange{Start: Position{Line: 2, Column: 12}, End: Position{Line: 2, Column: 13}}, Statements: 1, Count: 1}
	stale := Block{Range: SourceRange{Start: Position{Line: 90, Column: 1}, End: Position{Line: 90, Column: 2}}, Statements: 3}
	profile := Profile{Mode: "set", Files: []FileProfile{
		{Path: "dex/stale.go", Blocks: []Block{stale}},
		{Path: "dex/valid.go", Blocks: []Block{valid}},
		{Path: "dex/missing.go", Blocks: []Block{stale}},
		{Path: "dex/broken.go", Blocks: []Block{stale}},
		{Path: "other/external.go", Blocks: []Block{stale}},
	}}

	report, err := buildReport(root, "dex", profile, ScopeUnit)
	if err != nil {
		t.Fatal(err)
	}

	if report.Metrics != (Metrics{13, 1, 5, 1}) || report.Unavailable != (Metrics{12, 0, 4, 0}) ||
		report.Unassigned != (Metrics{}) || len(report.Warnings) != 4 {
		t.Fatalf("unexpected report: %+v", report)
	}

	assertCoverageSourceAvailabilityByReport(t, report, stale)
}

func TestBuildReportScopeAndEmptyProfile(t *testing.T) {
	// Cenário: Preserva escopo e distingue perfil vazio de cobertura zero.
	// Subteste: "unit" — Aceita escopo unitário.
	// Subteste: "integration" — Aceita escopo de integração.
	// Subteste: "combined" — Aceita escopo consolidado.

	cases := []struct {
		scope Scope
	}{
		{ScopeUnit},
		{ScopeIntegration},
		{ScopeCombined},
	}
	for _, tc := range cases {
		t.Run(string(tc.scope), func(t *testing.T) {
			report, err := buildReport(t.TempDir(), "dex", Profile{Mode: "set"}, tc.scope)
			if err != nil || report.Scope != tc.scope || report.Metrics.State() != CoverageNotInstrumented ||
				len(report.Groups) != 0 || len(report.Warnings) != 0 {
				t.Fatalf("unexpected empty report: %+v, %v", report, err)
			}
		})
	}
}

func TestBuildReportRejectsInvalidScope(t *testing.T) {
	// Cenário: Recusa escopo não reconhecido sem produzir relatório.

	if _, err := buildReport(t.TempDir(), "dex", Profile{Mode: "set"}, "unknown"); err == nil {
		t.Fatal("invalid scope accepted")
	}
}

func TestBuildReportRejectsMetricOverflow(t *testing.T) {
	// Cenário: Recusa agregações que excedem a capacidade dos contadores.

	cases := []struct {
		name   string
		paths  []string
		blocks [][]Block
	}{
		// Cenário: Recusa estouro em um único arquivo.
		{"file", []string{"dex/a.go"}, [][]Block{{{Statements: math.MaxInt64}, {Statements: 1}}}},
		// Cenário: Recusa estouro na soma das métricas de arquivos indisponíveis.
		{"unavailable", []string{"dex/a.go", "dex/b.go"}, [][]Block{{{Statements: math.MaxInt64}}, {{Statements: 1}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			profile := Profile{Mode: "set"}
			for i, path := range tc.paths {
				profile.Files = append(profile.Files, FileProfile{Path: path, Blocks: tc.blocks[i]})
			}

			if _, err := buildReport(t.TempDir(), "dex", profile, ScopeUnit); err == nil {
				t.Fatal("overflow accepted")
			}
		})
	}
}

func TestBuildFileCoverageMatchesGoTool(t *testing.T) {
	// Cenário: Confirma a paridade por função e preserva instruções fora de funções nomeadas.
	// Dado um perfil oficial com uma função nomeada e um inicializador global
	// Quando o relatório e o Go calcularem a cobertura
	// Então o percentual da função deve ser igual ao do Go
	// E o total do perfil deve incluir o bloco sem função associada

	root := t.TempDir()
	content := "package example\nvar value = func() int { return 1 }()\nfunc Run() { println(value) }\n"
	writeSourceFixture(t, root, "file.go", content)

	profileText := "mode: set\ndex/file.go:2.24,2.35 1 0\ndex/file.go:3.12,3.30 2 1\n"

	profile, err := parseProfile(strings.NewReader(profileText))
	if err != nil {
		t.Fatal(err)
	}

	report, err := buildReport(root, "dex", profile, ScopeCombined)
	if err != nil || len(report.Warnings) != 0 || len(report.Groups) != 1 {
		t.Fatalf("unexpected report: %+v, %v", report, err)
	}

	file := report.Groups[0].Packages[0].Files[0]
	if len(file.Functions) != 1 || report.Unassigned != (Metrics{1, 0, 1, 0}) {
		t.Fatalf("unexpected function partition: %+v", file)
	}

	assertGoToolFunctionCoverage(t, root, profileText, file)

	global, ok := report.Metrics.Percentage()
	if !ok || math.Abs(global-200.0/3) > 0.000001 {
		t.Fatalf("profile total must include global initializer: %v", global)
	}
}

func TestBuildReportRejectsAggregateOverflow(t *testing.T) {
	// Cenário: Recusa soma acima da capacidade dos contadores em cada nível da hierarquia
	for _, tc := range []struct {
		name  string
		paths []string
		want  string
	}{
		// Cenário: Recusa estouro entre arquivos do mesmo pacote
		{"package", []string{"internal/core/files/a.go", "internal/core/files/b.go"}, "coverage metrics overflow"},
		// Cenário: Recusa estouro entre pacotes da mesma responsabilidade
		{"group", []string{"internal/core/files/a.go", "internal/core/files/transfer/b.go"}, "coverage metrics overflow"},
		// Cenário: Recusa estouro entre responsabilidades diferentes
		{"global", []string{"internal/core/files/a.go", "internal/providers/sshfs/b.go"}, "coverage metrics overflow"},
		// Cenário: Recusa soma de inicializadores sem função acima do limite
		{"unassigned", []string{"internal/core/files/a.go", "internal/providers/sshfs/b.go"}, "coverage metrics overflow"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, profile := aggregateOverflowFixture(t, tc.name, tc.paths)

			got, err := buildReport(root, "dex", profile, ScopeCombined)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !reflect.DeepEqual(got, Report{}) {
				t.Fatalf("agregação inválida não pode produzir relatório parcial: %+v / %v", got, err)
			}
		})
	}
}

func TestBuildReportOrdersResponsibilities(t *testing.T) {
	// Cenário: Ordena responsabilidades por namespace, comando e capacidade
	root := t.TempDir()
	paths := []string{
		"internal/commands/logs/list/service/run.go",
		"internal/commands/logs/get/service/run.go",
		"internal/commands/logs/get/run.go",
		"internal/commands/env/list/run.go",
	}
	profile := Profile{Mode: "set"}

	for _, path := range paths {
		writeSourceFixture(t, root, path, "package example\nfunc Run() { println(1) }\n")
		profile.Files = append(profile.Files, FileProfile{Path: "dex/" + path,
			Blocks: []Block{{Range: SourceRange{Start: Position{Line: 2, Column: 12}, End: Position{Line: 2, Column: 26}}, Statements: 1, Count: 1}}})
	}

	report, err := buildReport(root, "dex", profile, ScopeUnit)
	if err != nil || len(report.Warnings) != 0 || report.Metrics != (Metrics{4, 4, 4, 4}) {
		t.Fatalf("relatório inconsistente: %+v / %v", report, err)
	}

	var got []string

	for _, group := range report.Groups {
		key := group.Responsibility
		got = append(got, key.Namespace+"/"+key.Command+"/"+key.Capability)
	}

	want := []string{"env/list/command", "logs/get/command", "logs/get/service", "logs/list/service"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ordem incorreta: %v / %v", got, want)
	}
}

func TestBuildFileCoverageRejectsPartitionOverflow(t *testing.T) {
	// Cenário: Recusa estouro em cada partição ou na soma do arquivo sem publicar métricas parciais

	const content = "package example\nvar a = 1\nvar b = 2\nfunc Run() { println(1); println(2) }\nfunc Other() { println(3) }\n"

	root := t.TempDir()
	writeSourceFixture(t, root, "file.go", content)

	firstGlobal := SourceRange{Start: Position{Line: 2, Column: 9}, End: Position{Line: 2, Column: 10}}
	secondGlobal := SourceRange{Start: Position{Line: 3, Column: 9}, End: Position{Line: 3, Column: 10}}
	firstFunction := SourceRange{Start: Position{Line: 4, Column: 14}, End: Position{Line: 4, Column: 24}}
	sameFunction := SourceRange{Start: Position{Line: 4, Column: 26}, End: Position{Line: 4, Column: 36}}

	otherFunction := SourceRange{Start: Position{Line: 5, Column: 16}, End: Position{Line: 5, Column: 26}}
	for _, tc := range []struct {
		name          string
		first, second SourceRange
	}{
		// Cenário: Recusa soma de blocos de uma mesma função acima do limite
		{"function", firstFunction, sameFunction},
		// Cenário: Recusa soma de inicializadores globais acima do limite
		{"unassigned", firstGlobal, secondGlobal},
		// Cenário: Recusa total de funções distintas acima do limite
		{"distinct-functions", firstFunction, otherFunction},
		// Cenário: Recusa total de função e inicializador acima do limite
		{"mixed", firstGlobal, firstFunction},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := FileProfile{Path: "dex/file.go", Blocks: []Block{
				{Range: tc.first, Statements: math.MaxInt64 - 1, Count: 1},
				{Range: tc.second, Statements: 1, Count: 0},
			}}
			// Primeiro confirma que ambos os intervalos são válidos e que
			// exatamente o limite representável continua sendo aceito.
			valid, err := buildFileCoverage(root, "dex", entry)
			if err != nil || valid.Source == nil || valid.SourceIssue != "" ||
				valid.Metrics != (Metrics{math.MaxInt64, math.MaxInt64 - 1, 2, 1}) {
				t.Fatalf("valid partition boundary: %+v / %v", valid, err)
			}

			entry.Blocks[0].Statements++

			got, err := buildFileCoverage(root, "dex", entry)
			if !reflect.DeepEqual(got, FileCoverage{}) || err == nil ||
				!strings.Contains(err.Error(), "coverage metrics overflow") {
				t.Fatalf("overflow must not publish a partial file: %+v / %v", got, err)
			}
		})
	}
}

func TestBuildFileCoveragePreservesMaximumPartition(t *testing.T) {
	// Cenário: Preserva contadores exatos no limite de int64 entre funções e inicializadores

	root := t.TempDir()
	writeSourceFixture(t, root, "file.go", "package example\nvar value = func() int { return 1 }()\nfunc Run() { println(value) }\nfunc Empty() {}\n")

	entry := FileProfile{Path: "dex/file.go", Blocks: []Block{
		{Range: SourceRange{Start: Position{Line: 2, Column: 24}, End: Position{Line: 2, Column: 35}}, Statements: math.MaxInt64 - 2, Count: 1},
		{Range: SourceRange{Start: Position{Line: 3, Column: 12}, End: Position{Line: 3, Column: 30}}, Statements: 2, Count: 0},
		{Range: SourceRange{Start: Position{Line: 4, Column: 14}, End: Position{Line: 4, Column: 15}}, Statements: 0, Count: 1},
	}}

	file, err := buildFileCoverage(root, "dex", entry)
	if err != nil || file.Source == nil || file.SourceIssue != "" ||
		file.Metrics != (Metrics{math.MaxInt64, math.MaxInt64 - 2, 3, 2}) ||
		file.Unassigned != (Metrics{math.MaxInt64 - 2, math.MaxInt64 - 2, 1, 1}) ||
		len(file.Functions) != 2 || len(file.Gaps) != 1 || len(file.UnassignedGaps) != 0 {
		t.Fatalf("maximum file partition must preserve exact totals: %+v / %v", file, err)
	}

	assertMaximumFunctionPartition(t, file)

	sum, err := mergeMetrics(file.Unassigned, file.Functions[0].Metrics, file.Functions[1].Metrics)
	if err != nil || sum != file.Metrics {
		t.Fatalf("partition must equal the original metrics: %+v / %v", sum, err)
	}
}

func TestBuildReportAcceptsMaximumStatementTotal(t *testing.T) {
	// Cenário: Preserva o total máximo representável sem arredondar os contadores
	root := t.TempDir()
	writeSourceFixture(t, root, "a.go", "package example\nfunc Run() { println(1) }\n")

	profile := Profile{Mode: "set", Files: []FileProfile{
		{Path: "dex/a.go", Blocks: []Block{{Range: SourceRange{Start: Position{Line: 2, Column: 12}, End: Position{Line: 2, Column: 26}}, Statements: math.MaxInt64 - 1, Count: 1}}},
		{Path: "dex/missing.go", Blocks: []Block{{Range: SourceRange{Start: Position{Line: 2, Column: 1}, End: Position{Line: 2, Column: 2}}, Statements: 1}}},
	}}

	report, err := buildReport(root, "dex", profile, ScopeCombined)
	if err != nil || report.Metrics != (Metrics{math.MaxInt64, math.MaxInt64 - 1, 2, 1}) ||
		report.Metrics.UncoveredStatements() != 1 || report.Metrics.State() != CoveragePartial ||
		report.Unavailable != (Metrics{1, 0, 1, 0}) || len(report.Warnings) != 1 {
		t.Fatalf("total máximo deve permanecer exato: %+v / %v", report, err)
	}
}

func assertCoverageGroups(t *testing.T, report Report) {
	t.Helper()

	core, providers := report.Groups[0], report.Groups[1]
	if core.Responsibility.Namespace != "core" || core.Responsibility.Command != "files" ||
		core.Metrics != (Metrics{7, 5, 3, 2}) || len(core.Packages) != 2 ||
		providers.Responsibility.Namespace != "providers" || providers.Metrics != (Metrics{3, 3, 1, 1}) {
		t.Fatalf("unexpected group metrics: %+v", report.Groups)
	}

	first, second := core.Packages[0], core.Packages[1]
	if first.Path != "dex/internal/core/files" || second.Path != "dex/internal/core/files/transfer" ||
		first.Metrics != (Metrics{3, 1, 2, 1}) || second.Metrics != (Metrics{4, 4, 1, 1}) ||
		len(first.Files) != 2 || !strings.HasSuffix(first.Files[0].Path, "/a.go") ||
		!strings.HasSuffix(first.Files[1].Path, "/z.go") {
		t.Fatalf("unexpected packages: %+v", core.Packages)
	}
}

func assertCoverageSourceAvailabilityByReport(t *testing.T, report Report, stale Block) {
	t.Helper()

	for _, group := range report.Groups {
		for _, pkg := range group.Packages {
			for _, file := range pkg.Files {
				assertCoverageSourceAvailability(t, file, stale)
			}
		}
	}
}

func assertCoverageSourceAvailability(t *testing.T, file FileCoverage, stale Block) {
	t.Helper()

	if file.Path == "dex/valid.go" {
		if file.Source == nil || len(file.Functions) != 1 {
			t.Fatalf("valid source lost: %+v", file)
		}

		return
	}

	if file.Source != nil || file.SourceIssue == "" || len(file.Functions) != 0 ||
		!reflect.DeepEqual(file.Gaps, []Block{stale}) {
		t.Fatalf("unreliable source rendered or metrics lost: %+v", file)
	}
}

func assertGoToolFunctionCoverage(t *testing.T, root, profileText string, file FileCoverage) {
	t.Helper()

	// The official tool accepts an absolute source path without a module lookup.
	nativeProfile := filepath.Join(root, "coverage.out")

	nativeText := strings.ReplaceAll(profileText, "dex/file.go", filepath.ToSlash(filepath.Join(root, "file.go")))
	if err := os.WriteFile(nativeProfile, []byte(nativeText), 0600); err != nil {
		t.Fatal(err)
	}

	output, err := exec.Command("go", "tool", "cover", "-func="+nativeProfile).CombinedOutput()
	if err != nil {
		t.Fatalf("go tool cover: %v\n%s", err, output)
	}

	functionPercent, ok := file.Functions[0].Metrics.Percentage()

	fields := strings.Fields(string(output))
	if !ok || len(fields) != 6 || fields[1] != "Run" || fields[2] != fmt.Sprintf("%.1f%%", functionPercent) ||
		fields[5] != "100.0%" {
		t.Fatalf("unexpected native report: %s; function: %v", output, functionPercent)
	}
}

func aggregateOverflowFixture(t *testing.T, name string, paths []string) (string, Profile) {
	t.Helper()

	root := t.TempDir()
	content := "package example\nfunc Run() { println(1) }\n"
	span := SourceRange{Start: Position{Line: 2, Column: 12}, End: Position{Line: 2, Column: 26}}

	if name == "unassigned" {
		content = "package example\nvar value = func() int { return 1 }()\n"
		span = SourceRange{Start: Position{Line: 2, Column: 24}, End: Position{Line: 2, Column: 35}}
	}

	profile := Profile{Mode: "set"}

	for i, path := range paths {
		writeSourceFixture(t, root, path, content)

		statements := int64(1)
		if i == 0 {
			statements = math.MaxInt64
		}

		profile.Files = append(profile.Files, FileProfile{Path: "dex/" + path, Blocks: []Block{{Range: span, Statements: statements, Count: 1}}})

		file, err := buildFileCoverage(root, "dex", profile.Files[i])
		if err != nil || file.Source == nil || file.SourceIssue != "" || file.Metrics.Statements != statements {
			t.Fatalf("arquivo individual deve ser válido: %+v / %v", file, err)
		}
	}

	return root, profile
}

func assertMaximumFunctionPartition(t *testing.T, file FileCoverage) {
	t.Helper()

	if file.Functions[0].Metrics != (Metrics{2, 0, 1, 0}) ||
		file.Functions[1].Metrics != (Metrics{0, 0, 1, 1}) ||
		file.Functions[0].Function.Name != "Run" || file.Functions[1].Function.Name != "Empty" ||
		!reflect.DeepEqual(file.Gaps, file.Functions[0].Gaps) || len(file.Functions[1].Gaps) != 0 {
		t.Fatalf("function metrics or gaps were altered: %+v", file.Functions)
	}
}
