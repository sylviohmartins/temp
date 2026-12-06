// Package mutationreport prepara os resultados do Gremlins para relatatórios offline.
package mutationreport

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"dex/internal/tools/reporting"

	"dex/internal/core/files"
)

type Status string

type Mutation struct {
	Operator string `json:"type"`
	Status   Status `json:"status"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
}

type FileProfile struct {
	Path      string     `json:"file_name"`
	Mutations []Mutation `json:"mutations"`
}

// Profile preserva os indicadores e contadores originais do Gremlins 0.6.
type Profile struct {
	Module            string         `json:"go_module"`
	TestEfficacy      *float64       `json:"test_efficacy"`
	MutationsCoverage *float64       `json:"mutations_coverage"`
	MutantsTotal      int            `json:"mutants_total"`
	MutantsKilled     int            `json:"mutants_killed"`
	MutantsLived      int            `json:"mutants_lived"`
	MutantsNotViable  int            `json:"mutants_not_viable"`
	MutantsNotCovered int            `json:"mutants_not_covered"`
	ElapsedTime       float64        `json:"elapsed_time"`
	MutatorStatistics map[string]int `json:"mutator_statistics"`
	Files             []FileProfile  `json:"files"`
}

const (
	Killed     Status = "KILLED"
	Lived      Status = "LIVED"
	NotCovered Status = "NOT COVERED"
	TimedOut   Status = "TIMED OUT"
	NotViable  Status = "NOT VIABLE"
	Skipped    Status = "SKIPPED"
)

// readProfile carrega o JSON sem consultar os arquivos de código-fonte.
func readProfile(path string) (result Profile, retErr error) {
	file, err := os.Open(path)
	if err != nil {
		return Profile{}, fmt.Errorf("abrir resultado de mutação: %w", err)
	}

	defer func() { retErr = files.JoinClose(retErr, file) }()

	return parseProfile(file)
}

func parseProfile(reader io.Reader) (Profile, error) {
	var profile Profile

	decoder := json.NewDecoder(reader)
	if err := decoder.Decode(&profile); err != nil {
		return Profile{}, fmt.Errorf("ler JSON do Gremlins: %w", err)
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		return Profile{}, fmt.Errorf("o JSON do Gremlins contém dados adicionais")
	}

	if err := validateProfileIndicators(profile); err != nil {
		return Profile{}, err
	}

	for i := range profile.Files {
		file := &profile.Files[i]

		if err := validateFileProfile(file); err != nil {
			return Profile{}, err
		}
	}

	return profile, nil
}

func validateMutation(m Mutation) error {
	if strings.TrimSpace(m.Operator) == "" || m.Line < 1 || m.Column < 1 {
		return fmt.Errorf("operador ou posição inválida")
	}

	switch m.Status {
	case Killed, Lived, NotCovered, TimedOut, NotViable, Skipped:
		return nil
	default:
		return fmt.Errorf("status de mutação inválido: %q", m.Status)
	}
}

func validateProfileIndicators(profile Profile) error {
	if strings.TrimSpace(profile.Module) == "" || profile.Files == nil {
		return fmt.Errorf("módulo ou lista de arquivos ausente")
	}

	for _, value := range []*float64{profile.TestEfficacy, profile.MutationsCoverage} {
		if value == nil || *value < 0 || *value > 100 {
			return fmt.Errorf("percentual ausente ou inválido")
		}
	}

	if err := validateProfileCounters(profile); err != nil {
		return err
	}

	for operator, count := range profile.MutatorStatistics {
		if strings.TrimSpace(operator) == "" || count < 0 {
			return fmt.Errorf("estatística de operador inválida: %q", operator)
		}
	}

	return nil
}

func validateProfileCounters(profile Profile) error {
	if profile.ElapsedTime < 0 || profile.MutantsTotal < 0 || profile.MutantsKilled < 0 ||
		profile.MutantsLived < 0 || profile.MutantsNotViable < 0 || profile.MutantsNotCovered < 0 {
		return fmt.Errorf("duração ou contador negativo")
	}

	return nil
}

func validateFileProfile(file *FileProfile) error {
	file.Path = strings.TrimPrefix(file.Path, "./")
	if !reporting.PortableSourcePath(file.Path) || !strings.HasSuffix(file.Path, ".go") {
		return fmt.Errorf("caminho de fonte inválido: %q", file.Path)
	}

	if file.Mutations == nil {
		return fmt.Errorf("%s: lista de mutantes ausente", file.Path)
	}

	for _, mutation := range file.Mutations {
		if err := validateMutation(mutation); err != nil {
			return fmt.Errorf("%s:%d:%d: %w", file.Path, mutation.Line, mutation.Column, err)
		}
	}

	return nil
}
