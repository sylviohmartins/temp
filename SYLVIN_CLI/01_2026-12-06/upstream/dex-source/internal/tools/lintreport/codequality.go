package lintreport

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
)

type finding struct {
	Description string          `json:"description"`
	CheckName   string          `json:"check_name"`
	Fingerprint string          `json:"fingerprint"`
	Severity    string          `json:"severity"`
	Location    findingLocation `json:"location"`
	Column      int             `json:"-"`
}

type findingLocation struct {
	Path  string       `json:"path"`
	Lines findingLines `json:"lines"`
}

type findingLines struct {
	Begin int `json:"begin"`
}

type keyedIssue struct {
	issue
	key string
}

// codeQuality preserva cada ocorrência, mesmo quando o linter, a mensagem
// e o trecho de código coincidem. A posição ordena ocorrências equivalentes,
// mas não integra o hash, evitando mudanças por deslocamentos de linha.
func codeQuality(result profile) []finding {
	entries := make([]keyedIssue, 0, len(result.Issues))
	for _, item := range result.Issues {
		entries = append(entries, keyedIssue{item, issueKey(item)})
	}

	slices.SortFunc(entries, compareIssues)

	occurrences := make(map[string]int)
	findings := make([]finding, 0, len(entries))

	for _, entry := range entries {
		occurrences[entry.key]++

		hash := sha256.Sum256([]byte(entry.key + "#" + strconv.Itoa(occurrences[entry.key])))
		severity, _ := issueSeverity(entry.issue)

		findings = append(findings, finding{
			Description: entry.Text,
			CheckName:   entry.FromLinter,
			Fingerprint: hex.EncodeToString(hash[:]),
			Severity:    severity,
			Location:    findingLocation{Path: entry.Pos.Filename, Lines: findingLines{Begin: entry.Pos.Line}},
			Column:      entry.Pos.Column,
		})
	}

	return findings
}

func issueKey(item issue) string {
	key := []byte("dex-lint-v1")
	for _, field := range []string{item.Pos.Filename, item.FromLinter, item.Text} {
		key = strconv.AppendQuote(key, field)
	}

	for _, line := range item.SourceLines {
		key = strconv.AppendQuote(key, strings.TrimSpace(line))
	}

	return string(key)
}

func compareIssues(a, b keyedIssue) int {
	return cmp.Or(strings.Compare(a.Pos.Filename, b.Pos.Filename),
		cmp.Compare(a.Pos.Line, b.Pos.Line),
		cmp.Compare(a.Pos.Column, b.Pos.Column),
		strings.Compare(a.key, b.key))
}

// issueSeverity classifica as regras por impacto de qualidade, não por risco
// de segurança. O diagnóstico typecheck indica falha da análise e não um lint.
func issueSeverity(item issue) (string, bool) {
	switch item.FromLinter {
	case "decorder", "funcorder", "wsl_v5":
		return "minor", true
	case "staticcheck":
		if strings.HasPrefix(item.Text, "S1") || strings.HasPrefix(item.Text, "ST") || strings.HasPrefix(item.Text, "QF") {
			return "minor", true
		}

		return "major", true
	case "errcheck", "nolintlint", "dupl", "gocognit", "cyclop":
		return "major", true
	default:
		return "", false
	}
}
