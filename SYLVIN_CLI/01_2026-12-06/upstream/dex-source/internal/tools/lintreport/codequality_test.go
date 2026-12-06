package lintreport

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestCodeQualityPreservesRepeatedOccurrences(t *testing.T) {
	// Cenário: Preserva cada diagnóstico repetido sem colisão de fingerprint.

	input := profile{Issues: []issue{
		fixtureIssue("errcheck", "a.go", 10, 2, "f()"),
		fixtureIssue("errcheck", "a.go", 20, 2, "f()"),
		fixtureIssue("errcheck", "a.go", 20, 2, "f()"),
		fixtureIssue("errcheck", "a.go", 30, 2, "g()"),
		fixtureIssue("errcheck", "b.go", 10, 2, "f()"),
		fixtureIssue("wsl_v5", "a.go", 10, 2, "f()"),
	}}

	result := codeQuality(input)
	if len(result) != len(input.Issues) {
		t.Fatalf("ocorrências perdidas: %d / %d", len(result), len(input.Issues))
	}

	seen := make(map[string]bool)
	for _, item := range result {
		if seen[item.Fingerprint] || len(item.Fingerprint) != 64 {
			t.Fatalf("fingerprint inválido ou repetido: %s", item.Fingerprint)
		}

		seen[item.Fingerprint] = true
	}

	if result[0].CheckName != "errcheck" || result[0].Severity != "major" || result[0].Location.Path != "a.go" || result[0].Location.Lines.Begin != 10 {
		t.Fatalf("registro Code Quality incorreto: %+v", result[0])
	}
}

func TestCodeQualityIsStableAcrossLineShiftsAndInputOrder(t *testing.T) {
	// Cenário: Preserva identidades após deslocamento de linhas e reordenação

	first := fixtureIssue("errcheck", "a.go", 10, 3, " f()")
	second := fixtureIssue("errcheck", "a.go", 20, 3, "f()")

	before := codeQuality(profile{Issues: []issue{first, second}})
	first.Pos.Line += 100
	second.Pos.Line += 100
	first.SourceLines = []string{"\t f()  "}

	after := codeQuality(profile{Issues: []issue{second, first}})
	for i := range before {
		if before[i].Fingerprint != after[i].Fingerprint || after[i].Location.Lines.Begin-before[i].Location.Lines.Begin != 100 {
			t.Fatalf("identidade instável: %+v / %+v", before[i], after[i])
		}
	}
}

func TestCodeQualityEmptyArray(t *testing.T) {
	// Cenário: Representa análise sem violações como lista JSON vazia

	raw, err := json.Marshal(codeQuality(profile{}))
	if err != nil || string(raw) != "[]" {
		t.Fatalf("inventário vazio deve ser uma lista JSON: %s / %v", raw, err)
	}
}

func TestIssueSeverity(t *testing.T) {
	// Cenário: Classifica diagnósticos pelo impacto na qualidade

	for _, scenario := range []struct {
		linter, message, severity string
		valid                     bool
	}{
		{"decorder", "order", "minor", true},
		{"funcorder", "order", "minor", true},
		{"wsl_v5", "spacing", "minor", true},
		{"staticcheck", "S1000: simplify", "minor", true},
		{"staticcheck", "ST1000: comment", "minor", true},
		{"staticcheck", "QF1001: simplify", "minor", true},
		{"staticcheck", "SA1000: invalid", "major", true},
		{"errcheck", "unchecked error", "major", true},
		{"nolintlint", "suppression", "major", true},
		{"dupl", "duplicate", "major", true},
		{"gocognit", "complexity", "major", true},
		{"cyclop", "complexity", "major", true},
		{"typecheck", "undefined", "", false},
	} {
		severity, valid := issueSeverity(issue{FromLinter: scenario.linter, Text: scenario.message})
		if severity != scenario.severity || valid != scenario.valid {
			t.Errorf("%s: %q/%v; esperado %q/%v", scenario.linter, severity, valid, scenario.severity, scenario.valid)
		}
	}
}

func TestCodeQualityIgnoresNativeSeverity(t *testing.T) {
	// Cenário: Aplica a política de severidade em vez da classificação nativa

	item := fixtureIssue("wsl_v5", "a.go", 1, 1, "f()")

	before := codeQuality(profile{Issues: []issue{item}})
	item.Severity = "critical"

	if after := codeQuality(profile{Issues: []issue{item}}); !reflect.DeepEqual(before, after) {
		t.Fatalf("severidade nativa alterou política: %+v / %+v", before, after)
	}
}

func fixtureIssue(linter, path string, line, column int, source string) issue {
	return issue{
		FromLinter: linter, Text: "diagnóstico repetido",
		SourceLines: []string{source}, Pos: position{Filename: path, Line: line, Column: column},
	}
}
