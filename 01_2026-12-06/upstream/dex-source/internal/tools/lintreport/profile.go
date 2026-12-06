package lintreport

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"dex/internal/tools/reporting"
)

type position struct {
	Filename string
	Line     int
	Column   int
}

type issue struct {
	FromLinter  string
	Text        string
	Severity    string
	SourceLines []string
	Pos         position
}

type profile struct {
	Issues  []issue
	Linters []string
}

type nativeProfile struct {
	Issues json.RawMessage
	Report *struct {
		Linters []struct {
			Name    string
			Enabled bool
		}
	}
}

// decodeProfile lê o inventário nativo sem reescrever o JSON original.
// Uma análise inválida não pode ser convertida em um relatório vazio de sucesso.
func decodeProfile(reader io.Reader) (profile, error) {
	var native nativeProfile

	decoder := json.NewDecoder(reader)
	if err := decoder.Decode(&native); err != nil {
		return profile{}, fmt.Errorf("interpretar JSON de lint: %w", err)
	}

	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return profile{}, errors.New("JSON de lint contém dados adicionais")
	}

	if len(native.Issues) == 0 || native.Report == nil || len(native.Report.Linters) == 0 {
		return profile{}, errors.New("JSON de lint não contém inventário e configuração da análise")
	}

	var result profile
	if err := json.Unmarshal(native.Issues, &result.Issues); err != nil {
		return profile{}, fmt.Errorf("interpretar ocorrências de lint: %w", err)
	}

	if result.Issues == nil {
		return profile{}, errors.New("inventário de lint não contém uma lista de ocorrências")
	}

	for _, linter := range native.Report.Linters {
		if linter.Enabled {
			result.Linters = append(result.Linters, linter.Name)
		}
	}

	if len(result.Linters) == 0 {
		return profile{}, errors.New("análise de lint não informa linters ativos")
	}

	slices.Sort(result.Linters)

	for i := range result.Issues {
		if err := validateIssue(&result.Issues[i]); err != nil {
			return profile{}, fmt.Errorf("ocorrência %d: %w", i+1, err)
		}
	}

	return result, nil
}

func validateIssue(item *issue) error {
	item.Pos.Filename = strings.TrimPrefix(item.Pos.Filename, "./")
	if !reporting.PortableSourcePath(item.Pos.Filename) || item.Pos.Line < 1 || item.Pos.Column < 0 {
		return errors.New("localização de lint inválida")
	}

	if strings.TrimSpace(item.Text) == "" {
		return errors.New("descrição de lint ausente")
	}

	if _, ok := issueSeverity(*item); !ok {
		return fmt.Errorf("diagnóstico fora da política de qualidade: %q", item.FromLinter)
	}

	return nil
}
