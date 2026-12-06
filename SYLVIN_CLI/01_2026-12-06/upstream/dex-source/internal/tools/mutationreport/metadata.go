package mutationreport

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"dex/internal/core/files"
)

type Metadata struct {
	SchemaVersion int `json:"schema_version"`
	Scope         struct {
		Mode           string `json:"mode"`
		Reference      string `json:"reference"`
		ReferenceLabel string `json:"reference_label,omitempty"`
		Path           string `json:"path"`
		CandidateFiles int    `json:"candidate_files"`
	} `json:"scope"`
	Execution struct {
		State           string    `json:"state"`
		Suite           string    `json:"suite"`
		StartedAt       time.Time `json:"started_at"`
		DurationSeconds int       `json:"duration_seconds"`
		ExitCode        int       `json:"exit_code"`
	} `json:"execution"`
	Toolchain struct {
		Gremlins string `json:"gremlins"`
		Go       string `json:"go"`
	} `json:"toolchain"`
	SourceIdentity string `json:"source_identity"`
	ProfileDigest  string `json:"profile_digest"`
}

// readMetadata valida o vínculo entre os metadados e o escopo solicitado.
func readMetadata(name, scope string) (result *Metadata, retErr error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}

	defer func() { retErr = files.JoinClose(retErr, file) }()

	var m Metadata

	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&m); err != nil {
		return nil, fmt.Errorf("ler metadados: %w", err)
	}

	if decoder.Decode(new(any)) != io.EOF || m.SchemaVersion != 1 ||
		m.Scope.Mode != scope || m.Scope.CandidateFiles < 0 ||
		m.Execution.Suite != "unit" || m.Execution.StartedAt.IsZero() ||
		m.Execution.DurationSeconds < 0 || m.Execution.ExitCode != 0 {
		return nil, fmt.Errorf("metadados de mutação incompatíveis")
	}

	if err := validateMetadataState(m); err != nil {
		return nil, err
	}

	return &m, nil
}

func validDigest(value string) bool {
	data, err := hex.DecodeString(value)
	return err == nil && len(data) == sha256.Size
}

func readBoundProfile(name string, metadata *Metadata) (Profile, error) {
	if metadata == nil {
		return readProfile(name)
	}

	if metadata.Execution.State != "completed" {
		if name != "" {
			return Profile{}, fmt.Errorf("resultado inesperado para execução sem mutantes")
		}

		zero := 0.0

		return Profile{TestEfficacy: &zero, MutationsCoverage: &zero}, nil
	}

	data, err := os.ReadFile(name)
	if err != nil {
		return Profile{}, err
	}

	if fmt.Sprintf("%x", sha256.Sum256(data)) != metadata.ProfileDigest {
		return Profile{}, fmt.Errorf("JSON não corresponde aos metadados da execução")
	}

	return parseProfile(bytes.NewReader(data))
}

func durationLabel(seconds int) string {
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}

	if seconds < 3600 {
		return fmt.Sprintf("%dm %02ds", seconds/60, seconds%60)
	}

	return fmt.Sprintf("%dh %02dm %02ds", seconds/3600, seconds/60%60, seconds%60)
}

func validateMetadataState(m Metadata) error {
	switch m.Execution.State {
	case "completed":
		if !validDigest(m.ProfileDigest) || !validDigest(m.SourceIdentity) || m.Scope.CandidateFiles == 0 {
			return fmt.Errorf("identidade ou digest de resultado inválido")
		}
	case "no_candidates":
		if m.Scope.CandidateFiles != 0 || m.ProfileDigest != "" {
			return fmt.Errorf("metadados do escopo vazio inválidos")
		}
	case "no_mutants":
		if m.Scope.CandidateFiles == 0 || m.ProfileDigest != "" || !validDigest(m.SourceIdentity) {
			return fmt.Errorf("metadados da análise sem mutantes inválidos")
		}
	default:
		return fmt.Errorf("execução não concluída: %s", m.Execution.State)
	}

	return nil
}
