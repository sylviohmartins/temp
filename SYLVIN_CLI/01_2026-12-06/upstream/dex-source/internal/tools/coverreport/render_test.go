package coverreport

import (
	"reflect"
	"testing"
)

func TestGapRowsPreserveFunctionOwnership(t *testing.T) {
	// Cenário: Identifica funções das lacunas sem alterar a ordem ou inventar associações

	a := Block{Range: SourceRange{Start: Position{Line: 2, Column: 1}, End: Position{Line: 2, Column: 4}}, Statements: 2}
	b := Block{Range: SourceRange{Start: Position{Line: 5, Column: 1}, End: Position{Line: 5, Column: 4}}, Statements: 0}
	c := Block{Range: SourceRange{Start: Position{Line: 9, Column: 1}, End: Position{Line: 9, Column: 4}}, Statements: 1}
	file := FileCoverage{
		Source: &SourceFile{},
		Gaps:   []Block{a, b, c},
		Functions: []FunctionCoverage{
			{Function: Function{Name: "Run", Receiver: "*First"}, Gaps: []Block{a}},
			{Function: Function{Name: "Run", Receiver: "Second"}, Gaps: []Block{c}},
		},
	}

	want := []gapRow{{Block: a, Owner: "(*First).Run()"}, {Block: b, Owner: "Sem função associada"}, {Block: c, Owner: "(Second).Run()"}}
	if got := gapRows(file); !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected gap rows: %+v", got)
	}

	if !reflect.DeepEqual(file.Gaps, []Block{a, b, c}) {
		t.Fatal("original gaps changed")
	}
}

func TestGapRowsWithoutSource(t *testing.T) {
	// Cenário: Preserva lacunas quando a função não pode ser identificada

	block := Block{Range: SourceRange{Start: Position{Line: 2, Column: 1}, End: Position{Line: 3, Column: 1}}, Statements: 3}

	got := gapRows(FileCoverage{Gaps: []Block{block}})
	if !reflect.DeepEqual(got, []gapRow{{Block: block, Owner: "Não disponível"}}) {
		t.Fatalf("unexpected rows: %+v", got)
	}

	if len(gapRows(FileCoverage{})) != 0 {
		t.Fatal("empty profile produced gap rows")
	}
}

func TestSourceLineCoverage(t *testing.T) {
	// Cenário: Prioriza lacunas nos marcadores laterais sem atribuir cobertura à linha inteira

	cases := []struct {
		name     string
		segments []sourceSegment
		want     string
	}{
		// Cenário: Mantém linha vazia sem marcador de cobertura
		{"empty", nil, "neutral"},
		// Cenário: Mantém trecho não instrumentado neutro
		{"neutral", []sourceSegment{{"// comment", "neutral"}}, "neutral"},
		// Cenário: Identifica linha com trecho executado
		{"covered", []sourceSegment{{"func", "neutral"}, {"return", "covered"}}, "covered"},
		// Cenário: Prioriza trecho não executado mesmo com cobertura na mesma linha
		{"partial", []sourceSegment{{"if", "covered"}, {"return", "uncovered"}}, "uncovered"},
		// Cenário: Indica lacuna quando blocos cobertos e não cobertos se sobrepõem
		{"mixed", []sourceSegment{{"return", "mixed"}}, "uncovered"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line := sourceLine{Number: 1, Segments: tc.segments}
			if got := line.Coverage(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSourceLinesPreserveExactCoverage(t *testing.T) {
	// Cenário: Destaca intervalos por bytes sem perder texto neutro, Unicode ou sobreposições

	file := FileCoverage{
		Source: &SourceFile{Content: []byte("aébc\nxy\n")},
		Blocks: []Block{
			{Range: SourceRange{Start: Position{Line: 1, Column: 2}, End: Position{Line: 1, Column: 5}}, Count: 1},
			{Range: SourceRange{Start: Position{Line: 1, Column: 4}, End: Position{Line: 2, Column: 2}}},
			{Range: SourceRange{Start: Position{Line: 2, Column: 2}, End: Position{Line: 2, Column: 2}}},
		},
	}
	got, err := sourceLines(file)

	want := []sourceLine{
		{Number: 1, Segments: []sourceSegment{{"a", "neutral"}, {"é", "covered"}, {"b", "mixed"}, {"c", "uncovered"}}},
		{Number: 2, Segments: []sourceSegment{{"x", "uncovered"}, {"y", "neutral"}}},
		{Number: 3},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestSourceLinesPreserveCRLF(t *testing.T) {
	// Cenário: Mantém linhas e tabulações sem adicionar caracteres visuais de quebra

	lines, err := sourceLines(FileCoverage{Source: &SourceFile{Content: []byte("\tline\r\n\r\nlast")}})

	want := []sourceLine{
		{Number: 1, Segments: []sourceSegment{{"\tline", "neutral"}}},
		{Number: 2},
		{Number: 3, Segments: []sourceSegment{{"last", "neutral"}}},
	}
	if err != nil || !reflect.DeepEqual(lines, want) {
		t.Fatalf("got %+v, %v; want %+v", lines, err, want)
	}
}

func TestSourceLinesRejectUnavailableOrInvalidSource(t *testing.T) {
	// Cenário: Recusa destaque quando o código ou as coordenadas não são confiáveis

	cases := []struct {
		name string
		file FileCoverage
	}{
		// Cenário: Recusa arquivo sem conteúdo disponível
		{"missing", FileCoverage{}},
		// Cenário: Recusa bloco que ultrapassa o fim do arquivo
		{"invalid range", FileCoverage{Source: &SourceFile{Content: []byte("a")}, Blocks: []Block{{Range: SourceRange{Start: Position{Line: 1, Column: 1}, End: Position{Line: 1, Column: 4}}}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if lines, err := sourceLines(tc.file); err == nil || lines != nil {
				t.Fatalf("unexpected source lines: %+v, %v", lines, err)
			}
		})
	}
}
