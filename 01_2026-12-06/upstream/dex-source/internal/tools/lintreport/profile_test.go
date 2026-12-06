package lintreport

import (
	"strings"
	"testing"
)

func TestDecodeProfile(t *testing.T) {
	// Cenário: Preserva diagnósticos nativos e identifica os linters ativos.

	input := `{"Issues":[{"FromLinter":"cyclop","Text":"complexity","Severity":"","SourceLines":["func f() {"],"Pos":{"Filename":"./internal/a.go","Line":3,"Column":1},"Extra":true}],"Report":{"Linters":[{"Name":"typecheck","Enabled":true},{"Name":"cyclop","Enabled":true},{"Name":"dupl"}]}}`

	result, err := decodeProfile(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Issues) != 1 || len(result.Linters) != 2 || result.Linters[0] != "cyclop" || result.Linters[1] != "typecheck" {
		t.Fatalf("inventário incorreto: %+v", result)
	}

	item := result.Issues[0]
	if item.Pos.Filename != "internal/a.go" || item.Pos.Line != 3 || item.Text != "complexity" || item.FromLinter != "cyclop" {
		t.Fatalf("diagnóstico incorreto: %+v", item)
	}
}

func TestDecodeProfileAcceptsEmptyInventory(t *testing.T) {
	// Cenário: Aceita inventário válido sem ocorrências

	input := `{"Issues":[],"Report":{"Linters":[{"Name":"cyclop","Enabled":true}]}}`

	result, err := decodeProfile(strings.NewReader(input))
	if err != nil || result.Issues == nil || len(result.Issues) != 0 {
		t.Fatalf("inventário vazio válido: %+v / %v", result, err)
	}
}

func TestDecodeProfileRejectsIncompleteInventory(t *testing.T) {
	// Cenário: Recusa inventário incompleto ou inválido

	for _, input := range []string{
		"{",
		`{"Issues":[]} {}`,
		`{}`,
		`{"Issues":[],"Report":{"Linters":[]}}`,
		`{"Issues":{},"Report":{"Linters":[{"Name":"cyclop","Enabled":true}]}}`,
		`{"Issues":null,"Report":{"Linters":[{"Name":"cyclop","Enabled":true}]}}`,
		`{"Issues":[],"Report":{"Linters":[{"Name":"cyclop"}]}}`,
	} {
		if _, err := decodeProfile(strings.NewReader(input)); err == nil {
			t.Errorf("inventário inválido aceito: %s", input)
		}
	}
}

func TestValidateIssueRejectsInvalidDiagnostics(t *testing.T) {
	// Cenário: Recusa diagnósticos sem localização ou regra válida

	for _, item := range []issue{
		{FromLinter: "cyclop", Text: "complexity", Pos: position{Filename: "../a.go", Line: 1}},
		{FromLinter: "cyclop", Text: "complexity", Pos: position{Filename: "/a.go", Line: 1}},
		{FromLinter: "cyclop", Text: "complexity", Pos: position{Filename: "a.go"}},
		{FromLinter: "cyclop", Text: "complexity", Pos: position{Filename: "a.go", Line: 1, Column: -1}},
		{FromLinter: "cyclop", Text: " ", Pos: position{Filename: "a.go", Line: 1}},
		{FromLinter: "typecheck", Text: "undefined", Pos: position{Filename: "a.go", Line: 1}},
	} {
		if err := validateIssue(&item); err == nil {
			t.Errorf("diagnóstico inválido aceito: %+v", item)
		}
	}
}

func TestDecodeProfileRejectsInvalidDiagnostic(t *testing.T) {
	// Cenário: Não confunde falha de análise com resultado de lint

	input := `{"Issues":[{"FromLinter":"typecheck","Text":"undefined","Pos":{"Filename":"a.go","Line":1}}],"Report":{"Linters":[{"Name":"typecheck","Enabled":true}]}}`
	if _, err := decodeProfile(strings.NewReader(input)); err == nil {
		t.Fatal("falha de análise tratada como resultado de lint")
	}
}
