package mutationreport

import (
	"math"
	"strings"
	"testing"
)

func TestBuildReportCountsAllStatuses(t *testing.T) {
	// Cenário: Consolida os seis status sem confundir pendências com eficácia
	// Dado um resultado com todos os status suportados
	// Quando o relatório for consolidado
	// Então deve preservar os percentuais oficiais e contabilizar todas as ocorrências
	profile, err := parseProfile(strings.NewReader(sampleProfile))
	if err != nil {
		t.Fatal(err)
	}

	report := buildReport(profile)

	want := Metrics{Killed: 1, Lived: 1, NotCovered: 1, TimedOut: 1, NotViable: 1, Skipped: 1}
	if report.Metrics != want || report.Metrics.Total() != 6 || report.Metrics.Pending() != 4 ||
		report.Files[0].Metrics != want || len(report.Warnings) != 0 {
		t.Fatalf("agregação divergente: %+v", report)
	}

	if report.Files[0].Responsibility.Namespace != "logs" ||
		report.Files[0].Responsibility.Command != "get" || report.Module != "dex" ||
		report.ElapsedTime != 1.25 || *report.TestEfficacy != 50 ||
		math.Abs(*report.MutationsCoverage-66.66666666666666) > 1e-8 {
		t.Fatalf("metadados divergentes: %+v", report)
	}
}

func TestMetricsPercentages(t *testing.T) {
	// Cenário: Respeita os denominadores do Gremlins e sinaliza ausência de dados
	for _, tc := range []struct {
		name                     string
		m                        Metrics
		efficacy, coverage       float64
		hasEfficacy, hasCoverage bool
	}{
		// Cenário: Calcula eficácia e cobertura integrais
		{"all killed", Metrics{Killed: 10}, 100, 100, true, true},
		// Cenário: Calcula eficácia com sobreviventes
		{"survivors", Metrics{Killed: 8, Lived: 2}, 80, 100, true, true},
		// Cenário: Calcula cobertura com mutantes não cobertos
		{"uncovered", Metrics{Killed: 8, NotCovered: 2}, 100, 80, true, true},
		// Cenário: Omite eficácia sem mutantes exercitados
		{"only uncovered", Metrics{NotCovered: 10}, 0, 0, false, true},
		// Cenário: Calcula eficácia zero com sobreviventes
		{"only survivors", Metrics{Lived: 3}, 0, 100, true, true},
		// Cenário: Omite percentuais com apenas ignorados
		{"only skipped", Metrics{Skipped: 3}, 0, 0, false, false},
		// Cenário: Omite percentuais sem registros
		{"empty", Metrics{}, 0, 0, false, false},
		// Cenário: Exclui timeouts e inviáveis dos denominadores
		{"timeouts excluded", Metrics{Killed: 2, Lived: 2, NotCovered: 1, TimedOut: 5, NotViable: 4}, 50, 80, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, okE := tc.m.Efficacy()

			c, okC := tc.m.Coverage()
			if e != tc.efficacy || c != tc.coverage || okE != tc.hasEfficacy || okC != tc.hasCoverage {
				t.Fatalf("percentuais divergentes: eficácia %v/%v, cobertura %v/%v", e, okE, c, okC)
			}
		})
	}
}

func TestBuildReportSortsAndPreservesDuplicates(t *testing.T) {
	// Cenário: Prioriza arquivos com pendências e preserva ocorrências repetidas
	zero := 0.0
	profile := Profile{Module: "dex", TestEfficacy: &zero, MutationsCoverage: &zero, Files: []FileProfile{
		{Path: "z.go", Mutations: []Mutation{{"B", NotCovered, 1, 1}}},
		{Path: "a.go", Mutations: []Mutation{{"A", Killed, 1, 1}}},
		{Path: "b.go", Mutations: []Mutation{{"B", Lived, 3, 2}, {"A", Lived, 3, 1}, {"C", Lived, 3, 1}, {"A", Lived, 2, 1}}},
		{Path: "c.go", Mutations: []Mutation{{"B", Lived, 1, 1}}},
		{Path: "b.go", Mutations: []Mutation{{"A", Killed, 3, 1}, {"A", NotCovered, 3, 1}}},
	}}
	report := buildReport(profile)

	want := []string{"b.go", "c.go", "z.go", "a.go"}
	if len(report.Files) != len(want) {
		t.Fatalf("arquivos divergentes: %+v", report.Files)
	}

	for i, file := range report.Files {
		if file.Path != want[i] {
			t.Fatalf("ordem dos arquivos divergente: %+v", report.Files)
		}
	}

	mutations := report.Files[0].Mutations
	if len(mutations) != 6 || mutations[0].Line != 2 ||
		mutations[1].Operator != "A" || mutations[2].Status != NotCovered ||
		mutations[3].Operator != "C" || mutations[4].Column != 2 || mutations[5].Status != Killed {
		t.Fatalf("ordem dos mutantes divergente: %+v", mutations)
	}

	if !strings.Contains(strings.Join(report.Warnings, "\n"), "registro repetido") ||
		!strings.Contains(strings.Join(report.Warnings, "\n"), "mutants_total") {
		t.Fatalf("diagnósticos ausentes: %v", report.Warnings)
	}

	if report.Files[0].Responsibility.Namespace != "cli" {
		t.Fatalf("arquivo raiz mal classificado: %+v", report.Files[0])
	}
}

func TestBuildReportWithoutApplicablePercentages(t *testing.T) {
	// Cenário: Não atribui eficácia ou cobertura quando o denominador é vazio
	zero := 0.0
	profile := Profile{Module: "dex", TestEfficacy: &zero, MutationsCoverage: &zero, Files: []FileProfile{
		{Path: "main.go", Mutations: []Mutation{{"A", Skipped, 1, 1}}},
	}}

	report := buildReport(profile)
	if report.TestEfficacy != nil || report.MutationsCoverage != nil || report.Metrics.Total() != 1 ||
		report.Metrics.Pending() != 0 || len(report.Warnings) != 0 {
		t.Fatalf("estado sem percentuais divergente: %+v", report)
	}
}

func TestBuildReportOrdersFilesWithEqualPendingCounts(t *testing.T) {
	// Cenário: Desempata arquivos equivalentes pelo caminho, sem depender da ordem do mapa.
	rate := 100.0
	profile := Profile{Module: "dex", TestEfficacy: &rate, MutationsCoverage: &rate, Files: []FileProfile{
		{Path: "z.go", Mutations: []Mutation{{"A", Killed, 1, 1}}},
		{Path: "a.go", Mutations: []Mutation{{"A", Killed, 1, 1}}},
	}}

	report := buildReport(profile)
	if len(report.Files) != 2 || report.Files[0].Path != "a.go" || report.Files[1].Path != "z.go" {
		t.Fatalf("desempate divergente: %+v", report.Files)
	}
}
