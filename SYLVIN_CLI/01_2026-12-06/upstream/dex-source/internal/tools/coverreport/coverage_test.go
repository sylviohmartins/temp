package coverreport

import (
	"math"
	"reflect"
	"testing"
)

func TestCoverageMetrics(t *testing.T) {
	// Cenário: Calcula cobertura de instruções sem confundir contadores de execução com quantidade de blocos.

	blocks := []Block{
		{Statements: 5, Count: 3},
		{Statements: 2},
		{Statements: 0},
		{Statements: 0, Count: 1},
	}
	got, err := calculateMetrics(blocks)

	want := Metrics{Statements: 7, CoveredStatements: 5, Blocks: 4, CoveredBlocks: 2}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}

	if got.UncoveredStatements() != 2 || got.UncoveredBlocks() != 2 {
		t.Fatalf("unexpected uncovered metrics: %+v", got)
	}

	percentage, ok := got.Percentage()
	if !ok || math.Abs(percentage-500.0/7) > 0.000001 {
		t.Fatalf("unexpected percentage: %v, %v", percentage, ok)
	}
}

func TestCoverageState(t *testing.T) {
	// Cenário: Distingue estados de cobertura conforme as instruções efetivamente medidas.

	cases := []struct {
		name       string
		metrics    Metrics
		state      CoverageState
		percentage float64
		defined    bool
	}{
		// Cenário: Reconhece cobertura completa.
		{"complete", Metrics{Statements: 4, CoveredStatements: 4, Blocks: 2, CoveredBlocks: 2}, CoverageComplete, 100, true},
		// Cenário: Reconhece cobertura parcial.
		{"partial", Metrics{Statements: 4, CoveredStatements: 1, Blocks: 2, CoveredBlocks: 1}, CoveragePartial, 25, true},
		// Cenário: Reconhece instruções totalmente não cobertas.
		{"zero", Metrics{Statements: 4, Blocks: 2}, CoverageZero, 0, true},
		// Cenário: Não inventa percentual para função sem instruções medidas.
		{"empty", Metrics{}, CoverageNotInstrumented, 0, false},
		// Cenário: Não inventa percentual para blocos com zero instruções.
		{"zero statements", Metrics{Blocks: 1}, CoverageNotInstrumented, 0, false},
		// Cenário: Mantém cobertura completa de instruções mesmo com bloco vazio não executado.
		{"complete with empty gap", Metrics{Statements: 4, CoveredStatements: 4, Blocks: 2, CoveredBlocks: 1}, CoverageComplete, 100, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			percentage, ok := tc.metrics.Percentage()
			if tc.metrics.State() != tc.state || percentage != tc.percentage || ok != tc.defined {
				t.Fatalf("unexpected state or percentage: %s, %v, %v", tc.metrics.State(), percentage, ok)
			}
		})
	}
}

func TestMergeMetricsWeightsStatements(t *testing.T) {
	// Cenário: Soma denominadores de filhos distintos em vez de calcular média de percentuais.

	got, err := mergeMetrics(
		Metrics{Statements: 188, CoveredStatements: 124, Blocks: 2, CoveredBlocks: 1},
		Metrics{Statements: 129, CoveredStatements: 94, Blocks: 3, CoveredBlocks: 2},
	)

	want := Metrics{Statements: 317, CoveredStatements: 218, Blocks: 5, CoveredBlocks: 3}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}

	percentage, ok := got.Percentage()
	if !ok || math.Abs(percentage-21800.0/317) > 0.000001 {
		t.Fatalf("unexpected weighted percentage: %v", percentage)
	}
}

func TestMergeMetricsRejectsInvalidCounters(t *testing.T) {
	// Cenário: Recusa contadores incoerentes ou somas que excedem o limite numérico.

	cases := []struct {
		name  string
		items []Metrics
	}{
		// Cenário: Recusa quantidade negativa de instruções.
		{"negative statements", []Metrics{{Statements: -1}}},
		// Cenário: Recusa quantidade negativa de instruções cobertas.
		{"negative covered statements", []Metrics{{CoveredStatements: -1}}},
		// Cenário: Recusa quantidade negativa de blocos.
		{"negative blocks", []Metrics{{Blocks: -1}}},
		// Cenário: Recusa quantidade negativa de blocos cobertos.
		{"negative covered blocks", []Metrics{{CoveredBlocks: -1}}},
		// Cenário: Recusa instruções cobertas acima do total.
		{"excess covered statements", []Metrics{{Statements: 1, CoveredStatements: 2}}},
		// Cenário: Recusa blocos cobertos acima do total.
		{"excess covered blocks", []Metrics{{Blocks: 1, CoveredBlocks: 2}}},
		// Cenário: Recusa estouro na soma das instruções.
		{"statement overflow", []Metrics{{Statements: math.MaxInt64}, {Statements: 1}}},
		// Cenário: Recusa estouro na soma dos blocos.
		{"block overflow", []Metrics{{Blocks: math.MaxInt64}, {Blocks: 1}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := mergeMetrics(tc.items...)
			if err == nil || got != (Metrics{}) {
				t.Fatalf("invalid metrics accepted: %+v, %v", got, err)
			}
		})
	}
}

func TestCalculateMetricsRejectsOverflow(t *testing.T) {
	// Cenário: Não retorna métricas parciais quando o perfil excede a capacidade do contador.

	got, err := calculateMetrics([]Block{{Statements: math.MaxInt64}, {Statements: 1}})
	if err == nil || got != (Metrics{}) {
		t.Fatalf("overflow accepted: %+v, %v", got, err)
	}
}

func TestUncoveredBlocks(t *testing.T) {
	// Cenário: Ordena lacunas pela posição sem descartar blocos vazios nem alterar os dados originais.

	first := Block{Range: SourceRange{Start: Position{Line: 2, Column: 1}, End: Position{Line: 2, Column: 3}}, Statements: 0}
	second := Block{Range: SourceRange{Start: Position{Line: 2, Column: 1}, End: Position{Line: 2, Column: 8}}, Statements: 2}
	third := Block{Range: SourceRange{Start: Position{Line: 3, Column: 1}, End: Position{Line: 3, Column: 5}}, Statements: 1}
	covered := Block{Range: SourceRange{Start: Position{Line: 1, Column: 1}, End: Position{Line: 1, Column: 3}}, Statements: 1, Count: 2}
	blocks := []Block{third, second, covered, first}

	got := uncoveredBlocks(blocks)
	if !reflect.DeepEqual(got, []Block{first, second, third}) ||
		!reflect.DeepEqual(blocks, []Block{third, second, covered, first}) {
		t.Fatalf("unexpected gaps or mutated input: %+v, %+v", got, blocks)
	}
}
