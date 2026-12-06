package mutationreport

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMetadataBindsResult(t *testing.T) {
	// Cenário: vincula os metadados ao JSON original e ao escopo da análise.
	root := t.TempDir()
	profile := filepath.Join(root, "gremlins.json")
	metadata := filepath.Join(root, "metadata.json")
	output := filepath.Join(root, "mutation.html")

	if err := os.WriteFile(profile, []byte(sampleProfile), 0600); err != nil {
		t.Fatal(err)
	}

	m := Metadata{SchemaVersion: 1, SourceIdentity: strings.Repeat("a", 64), ProfileDigest: fmt.Sprintf("%x", sha256.Sum256([]byte(sampleProfile)))}
	m.Scope.Mode, m.Scope.CandidateFiles = "full", 1
	m.Execution.State, m.Execution.Suite = "completed", "unit"
	m.Execution.StartedAt = time.Unix(100, 0).UTC()
	m.Execution.DurationSeconds = 815
	m.Toolchain.Gremlins = "v0.6.0"
	saveMetadata(t, metadata, m)

	if err := Generate(Options{Profile: profile, Output: output, Scope: "full", Metadata: metadata}); err != nil {
		t.Fatal(err)
	}

	html := readHTML(t, output)
	for _, want := range []string{"Suíte: Unitário", "Duração da análise: 13m 35s", "Gremlins v0.6.0"} {
		if !strings.Contains(html, want) {
			t.Fatalf("metadado ausente: %q", want)
		}
	}

	if _, err := readMetadata(metadata, "path"); err == nil {
		t.Fatal("escopo divergente aceito")
	}

	if err := os.WriteFile(profile, []byte(sampleProfile+" "), 0600); err != nil {
		t.Fatal(err)
	}

	if err := Generate(Options{Profile: profile, Output: output, Scope: "full", Metadata: metadata}); err == nil {
		t.Fatal("digest divergente aceito")
	}

	if readHTML(t, output) != html {
		t.Fatal("HTML válido substituído")
	}
}

func TestMetadataEmptyAndIncompleteExecutions(t *testing.T) {
	// Cenário: não cria resultados artificiais para análises vazias ou incompletas.
	root := t.TempDir()
	name := filepath.Join(root, "metadata.json")
	output := filepath.Join(root, "mutation.html")
	m := Metadata{SchemaVersion: 1}
	m.Scope.Mode = "changed"
	m.Execution.Suite = "unit"
	m.Execution.StartedAt = time.Unix(100, 0).UTC()
	m.Execution.State = "no_candidates"
	saveMetadata(t, name, m)

	if err := Generate(Options{Metadata: name, Scope: "changed", Output: output}); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(readHTML(t, output), "Nenhum arquivo elegível") {
		t.Fatal("estado vazio ausente")
	}

	if _, err := readBoundProfile("unexpected.json", &m); err == nil {
		t.Fatal("JSON inesperado aceito")
	}

	m.Scope.CandidateFiles = 1
	m.SourceIdentity = strings.Repeat("b", 64)
	m.Execution.State = "no_mutants"
	saveMetadata(t, name, m)

	if err := Generate(Options{Metadata: name, Scope: "changed", Output: output}); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(readHTML(t, output), "Nenhum mutante registrado") {
		t.Fatal("estado sem mutantes ausente")
	}

	for _, state := range []string{"running", "failed", "interrupted"} {
		m.Execution.State = state
		saveMetadata(t, name, m)

		if _, err := readMetadata(name, "changed"); err == nil {
			t.Fatalf("execução incompleta aceita: %s", state)
		}
	}
}

func TestMetadataScopeIsVisibleWithoutTechnicalFooter(t *testing.T) {
	// Cenário: Identifica o escopo no cabeçalho sem repetir os detalhes da execução.
	root := t.TempDir()
	name := filepath.Join(root, "metadata.json")
	output := filepath.Join(root, "mutation.html")
	m := Metadata{SchemaVersion: 1}
	m.Execution.Suite = "unit"
	m.Execution.StartedAt = time.Unix(100, 0).UTC()

	m.Execution.State = "no_candidates"
	for _, tc := range []struct{ mode, path, ref, label, want string }{
		{"full", "", "", "", "Completo"},
		{"changed", "", "abc123", "main", "Incremental · main"},
		{"changed", "", "abc123", "", "Incremental · abc123"},
		{"path", "internal/core/size", "", "", "internal/core/size"},
	} {
		m.Scope.Mode, m.Scope.Path, m.Scope.Reference, m.Scope.ReferenceLabel = tc.mode, tc.path, tc.ref, tc.label
		saveMetadata(t, name, m)

		if err := Generate(Options{Metadata: name, Scope: tc.mode, Output: output}); err != nil {
			t.Fatal(err)
		}

		html := readHTML(t, output)
		if !strings.Contains(html, "Escopo: "+tc.want+"</span>") || strings.Contains(html, "Detalhes da execução") || strings.Contains(html, "<footer>") {
			t.Fatalf("cabeçalho ou rodapé divergente: %s", tc.want)
		}
	}
}

func TestDurationLabel(t *testing.T) {
	// Cenário: apresenta durações em formato compacto.
	for seconds, want := range map[int]string{0: "0s", 59: "59s", 60: "1m 00s", 815: "13m 35s", 3661: "1h 01m 01s"} {
		if got := durationLabel(seconds); got != want {
			t.Fatalf("duração %d: %q", seconds, got)
		}
	}
}

func TestMetadataRejectsMalformedAndInconsistentStates(t *testing.T) {
	// Cenário: Recusa metadados ausentes, malformados ou incompatíveis com o estado.
	root := t.TempDir()

	name := filepath.Join(root, "metadata.json")
	if _, err := readMetadata(name, "full"); err == nil {
		t.Fatal("arquivo ausente aceito")
	}

	if err := os.WriteFile(name, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := readMetadata(name, "full"); err == nil || !strings.Contains(err.Error(), "ler metadados") {
		t.Fatalf("JSON inválido: %v", err)
	}

	m := Metadata{SchemaVersion: 1}
	m.Scope.Mode = "full"
	m.Execution.Suite = "unit"
	m.Execution.StartedAt = time.Unix(100, 0).UTC()
	m.Execution.State = "completed"
	saveMetadata(t, name, m)

	if _, err := readMetadata(name, "full"); err == nil || !strings.Contains(err.Error(), "identidade ou digest") {
		t.Fatalf("digest ausente: %v", err)
	}

	m.Scope.CandidateFiles = 1
	m.Execution.State = "no_candidates"
	saveMetadata(t, name, m)

	if _, err := readMetadata(name, "full"); err == nil || !strings.Contains(err.Error(), "escopo vazio") {
		t.Fatalf("escopo vazio incoerente: %v", err)
	}

	m.Execution.State = "no_mutants"
	saveMetadata(t, name, m)

	if _, err := readMetadata(name, "full"); err == nil || !strings.Contains(err.Error(), "análise sem mutantes") {
		t.Fatalf("análise sem identidade: %v", err)
	}

	m.Execution.State = "completed"
	if _, err := readBoundProfile(filepath.Join(root, "missing.json"), &m); err == nil {
		t.Fatal("resultado ausente aceito")
	}
}

func saveMetadata(t *testing.T, name string, m Metadata) {
	t.Helper()

	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
}
