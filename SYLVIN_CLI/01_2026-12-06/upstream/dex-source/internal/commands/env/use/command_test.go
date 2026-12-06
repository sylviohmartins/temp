package use

import (
	"bytes"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"dex/internal/core/config"
	"dex/internal/core/paths"
)

// Um inventário válido não significa que o estado local pode ser publicado.
// Se a pasta de estado estiver bloqueada, o comando não pode afirmar a ativação.
func TestUseRejectsStateWriteFailure(t *testing.T) {
	// Cenário: ENV-USE-001 — Não confirma ativação quando a persistência falha
	// Dado um destino de estado bloqueado por arquivo de outra aplicação
	// Quando env use tentar gravar a nova seleção
	// Então deve retornar erro sem anunciar contexto ativo
	// E deve preservar o arquivo que impediu a gravação

	directory := t.TempDir()
	inventory := filepath.Join("..", "..", "..", "..", "testdata", "inventory", "v5", "valid", "ftp-nonproduction", "index.yaml")
	blocker := filepath.Join(directory, "estado-bloqueado")

	const original = "arquivo de outra aplicação"
	if err := os.WriteFile(blocker, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("DEX_CONFIG", inventory)
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("XDG_STATE_HOME", blocker)

	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("no-input", true, "")
	root.AddCommand(New())

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"use", "equipe/portal/staging"})

	err := root.Execute()
	if err == nil || strings.Contains(output.String(), "Contexto ativo") {
		t.Fatalf("falha de publicação do estado não pode parecer ativação concluída: %v / %s", err, output.String())
	}

	raw, readErr := os.ReadFile(blocker)
	if readErr != nil || string(raw) != original {
		t.Fatalf("arquivo que bloqueia o estado deve permanecer intacto: %q / %v", raw, readErr)
	}

	if _, statErr := os.Stat(filepath.Join(blocker, "dex", "context.json")); statErr == nil {
		t.Fatal("falha de publicação não pode criar contexto ativo")
	}
}

func TestUsePersistsSelectedContext(t *testing.T) {
	// Cenário: Ativa contexto declarado e mantém consistência entre saída e estado

	for _, tc := range []struct {
		name string
		json bool
	}{
		// Cenário: Confirma ativação em texto após persistência
		{"text", false},
		// Cenário: Retorna somente JSON com o contexto efetivamente ativado
		{"json", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prepareUseEnvironment(t)

			const (
				previous = "exemplo/portal/homologation-1"
				selected = "exemplo/integracao/homologation-1"
			)

			if err := config.SetActive(previous); err != nil {
				t.Fatal(err)
			}

			out, err := executeUse(t, tc.json, selected)
			if err != nil {
				t.Fatal(err)
			}

			active, err := config.Active()
			if err != nil || active != selected {
				t.Fatalf("contexto efetivamente persistido: %q / %v", active, err)
			}

			assertUseOutput(t, out, previous, selected, tc.json)

			assertPrivateContextFile(t)
		})
	}
}

func TestUsePreservesActiveContextOnRejection(t *testing.T) {
	// Cenário: Não substitui a seleção ativa quando a nova ativação é rejeitada

	for _, tc := range []struct {
		name           string
		args           []string
		missingCatalog bool
		want           string
	}{
		// Cenário: Exige argumento mesmo quando existe contexto ativo
		{"missing-argument", nil, false, "contexto obrigatório"},
		// Cenário: Recusa identificador sem as três partes obrigatórias
		{"malformed-context", []string{"exemplo/portal"}, false, "organização/projeto/ambiente"},
		// Cenário: Recusa contexto não declarado no inventário
		{"unknown-context", []string{"exemplo/portal/production"}, false, "não encontrado"},
		// Cenário: Preserva causa de leitura quando o manifesto deixa de existir
		{"missing-catalog", []string{"exemplo/integracao/homologation-1"}, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prepareUseEnvironment(t)

			const previous = "exemplo/portal/homologation-1"
			if err := config.SetActive(previous); err != nil {
				t.Fatal(err)
			}

			filename, err := paths.ContextFile()
			if err != nil {
				t.Fatal(err)
			}

			before, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}

			if tc.missingCatalog {
				t.Setenv("DEX_CONFIG", filepath.Join(t.TempDir(), "index.yaml"))
			}

			assertUseRejection(t, tc.missingCatalog, tc.want, tc.args)

			assertPreservedContext(t, filename, before, previous)
		})
	}
}

func TestUsePreservesSelectionWhenOutputFails(t *testing.T) {
	// Cenário: Mantém o contexto persistido quando a confirmação não pode ser exibida

	prepareUseEnvironment(t)

	cmd := New()
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"exemplo/portal/homologation-1"})

	writer := &terminalfixture.RejectedOutput{Fragment: "Contexto ativo"}
	cmd.SetOut(writer)
	cmd.SetErr(io.Discard)

	if err := cmd.Execute(); !errors.Is(err, io.ErrClosedPipe) || !writer.Failed {
		t.Fatalf("falha de apresentação não propagada: %v", err)
	}

	if active, err := config.Active(); err != nil || active != "exemplo/portal/homologation-1" {
		t.Fatalf("seleção persistida não preservada: %q / %v", active, err)
	}
}

func prepareUseEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("DEX_CONFIG", filepath.Join("..", "..", "..", "..", "testdata", "inventory", "v5", "valid", "websphere-shared-host", "index.yaml"))
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("XDG_STATE_HOME", t.TempDir())
}

func executeUse(t *testing.T, jsonOutput bool, args ...string) ([]byte, error) {
	t.Helper()

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("json", jsonOutput, "")
	root.PersistentFlags().Bool("no-input", true, "")
	root.AddCommand(New())

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"use"}, args...))
	err := root.Execute()

	return out.Bytes(), err
}

func assertUseOutput(t *testing.T, out []byte, previous, selected string, jsonOutput bool) {
	t.Helper()

	if jsonOutput {
		var result map[string]string
		if err := json.Unmarshal(out, &result); err != nil || len(result) != 1 || result["active"] != selected {
			t.Fatalf("JSON deve corresponder ao estado ativo: %s / %v", out, err)
		}
	} else if strings.Count(string(out), "Contexto ativo: "+selected) != 1 ||
		bytes.Contains(out, []byte(previous)) || bytes.Contains(out, []byte("\x1b[")) {
		t.Fatalf("confirmação textual inesperada: %s", out)
	}
}

func assertPreservedContext(t *testing.T, filename string, before []byte, previous string) {
	t.Helper()

	after, err := os.ReadFile(filename)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("estado ativo modificado após rejeição: %q / %v", after, err)
	}

	active, err := config.Active()
	if err != nil || active != previous {
		t.Fatalf("seleção anterior não preservada: %q / %v", active, err)
	}
}

func assertPrivateContextFile(t *testing.T) {
	t.Helper()

	filename, err := paths.ContextFile()
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(filename)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("estado ativo deve permanecer privado: %v / %v", info, err)
	}
}

func assertUseRejection(t *testing.T, missingCatalog bool, want string, args []string) {
	t.Helper()

	out, err := executeUse(t, true, args...)
	if err == nil || !strings.Contains(err.Error(), want) || len(out) != 0 {
		t.Fatalf("esperada rejeição sem confirmação: %s / %v", out, err)
	}

	if missingCatalog && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("causa de leitura não preservada: %v", err)
	}
}
