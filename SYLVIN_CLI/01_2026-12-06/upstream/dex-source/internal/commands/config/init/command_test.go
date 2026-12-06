package init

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
	v5 "dex/internal/shared/inventory/v5"
)

// Quando a CLI não recebe DEX_ORGS_DIR e o ambiente não fornece HOME nem
// um XDG_CONFIG_HOME absoluto, não há destino seguro para criar inventários.
func TestInitRejectsUnresolvedConfigDir(t *testing.T) {
	// Cenário: CONFIG-INIT-001 — Recusa inicialização sem caminho de configuração resolvível
	// Dado um ambiente sem HOME e com diretório XDG relativo
	// Quando a inicialização da organização for executada
	// Então deve retornar erro de localização
	// E não deve anunciar que a estrutura foi criada

	t.Setenv("CI", "true")
	t.Setenv("HOME", "")
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "configuracao-relativa")

	cmd := New()

	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	cmd.SetArgs([]string{"empresa"})

	err := cmd.Execute()
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "home") {
		t.Fatalf("sem diretório XDG absoluto ou HOME, o init deve recusar a criação: %v / %s", err, output.String())
	}

	if strings.Contains(output.String(), "Estrutura criada") {
		t.Fatalf("erro ao resolver o diretório não pode anunciar sucesso: %s", output.String())
	}
}

func TestInitCommandOutput(t *testing.T) {
	// Cenário: Cria inventário válido e distingue apresentação textual de JSON

	for _, tc := range []struct {
		name string
		json bool
	}{
		// Cenário: Retorna somente JSON com os arquivos criados
		{"json", true},
		// Cenário: Apresenta sucesso em texto e detalhes de localização
		{"text", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CI", "true")
			t.Setenv("NO_COLOR", "1")
			base := filepath.Join(t.TempDir(), "orgs")
			t.Setenv("DEX_ORGS_DIR", base)

			out, err := executeInit(t, tc.json, "alfa", "--label", "Equipe Alfa")
			if err != nil {
				t.Fatal(err)
			}

			dir := filepath.Join(base, "alfa")

			inv, err := v5.Load(dir)
			if err != nil || inv.Manifest.Organization.ID != "alfa" || inv.Manifest.Organization.Label != "Equipe Alfa" {
				t.Fatalf("inventário inicial inválido: %+v / %v", inv, err)
			}

			assertInitOutput(t, out, dir, tc.json)

			assertInitRetry(t, dir, tc.json)
		})
	}
}

func TestInitCommandRejectsMissingOrganization(t *testing.T) {
	// Cenário: Recusa argumento ausente em CI sem inicializar catálogo
	t.Setenv("CI", "true")
	base := filepath.Join(t.TempDir(), "orgs")
	t.Setenv("DEX_ORGS_DIR", base)

	out, err := executeInit(t, true)
	if err == nil || !strings.Contains(err.Error(), "informe a organização") || len(out) != 0 {
		t.Fatalf("esperada rejeição sem JSON de sucesso: %s / %v", out, err)
	}

	if _, err := os.Stat(base); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("catálogo não pode ser criado: %v", err)
	}
}

func TestInitPreservesCreationWhenOutputFails(t *testing.T) {
	// Cenário: Distingue falha antes da criação de falha ao apresentar o resultado
	// Dado um destino de catálogo isolado e uma saída que pode falhar em cada etapa
	// Quando a organização for inicializada
	// Então deve propagar a falha de escrita
	// E deve preservar os arquivos já criados quando a falha ocorrer após a gravação
	// Subteste: "cabeçalho" — Não cria organização quando o cabeçalho falha
	// Subteste: "resultado" — Preserva organização criada quando o resultado não pode ser exibido
	// Subteste: "orientação" — Preserva organização criada quando a orientação final falha

	for _, tc := range []struct {
		name, fragment string
		created        bool
	}{
		{"cabeçalho", "Config · Init", false},
		{"resultado", "Estrutura criada", true},
		{"orientação", "Organize projetos", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CI", "true")
			t.Setenv("NO_COLOR", "1")
			base := filepath.Join(t.TempDir(), "orgs")
			t.Setenv("DEX_ORGS_DIR", base)

			cmd := New()
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{"alfa"})

			writer := &terminalfixture.RejectedOutput{Fragment: tc.fragment}
			cmd.SetOut(writer)
			cmd.SetErr(io.Discard)

			if err := cmd.Execute(); !errors.Is(err, io.ErrClosedPipe) || !writer.Failed {
				t.Fatalf("falha de escrita não propagada: %v", err)
			}

			_, err := os.Stat(filepath.Join(base, "alfa", "index.yaml"))
			if tc.created && err != nil || !tc.created && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("estado de criação inesperado: %v", err)
			}
		})
	}
}

func executeInit(t *testing.T, jsonOutput bool, args ...string) ([]byte, error) {
	t.Helper()

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("json", jsonOutput, "")
	root.PersistentFlags().Bool("verbose", true, "")
	root.PersistentFlags().Bool("no-input", true, "")
	root.AddCommand(New())

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"init"}, args...))
	err := root.Execute()

	return out.Bytes(), err
}

func assertInitOutput(t *testing.T, out []byte, dir string, jsonOutput bool) {
	t.Helper()

	if jsonOutput {
		var result config.InitResult
		if err := json.Unmarshal(out, &result); err != nil || result.Directory != dir || len(result.Files) != 4 {
			t.Fatalf("resultado JSON inválido: %s / %v", out, err)
		}

		for _, name := range result.Files {
			info, err := os.Stat(name)
			if err != nil || filepath.Dir(name) != dir || info.Mode().Perm() != 0600 {
				t.Fatalf("arquivo inicial inválido: %s / %v", name, err)
			}
		}
	} else if !bytes.Contains(out, []byte("Estrutura criada")) || !bytes.Contains(out, []byte(dir)) ||
		!bytes.Contains(out, []byte("Organize projetos")) || bytes.Contains(out, []byte("\x1b[")) {
		t.Fatalf("apresentação textual inesperada: %s", out)
	}
}

func assertInitRetry(t *testing.T, dir string, jsonOutput bool) {
	t.Helper()

	before, err := os.ReadFile(filepath.Join(dir, "index.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	retry, err := executeInit(t, jsonOutput, "alfa", "--label", "Outro nome")
	if !errors.Is(err, os.ErrExist) || bytes.Contains(retry, []byte("Estrutura criada")) || (jsonOutput && len(retry) != 0) {
		t.Fatalf("reinicialização deve falhar sem sucesso: %s / %v", retry, err)
	}

	after, err := os.ReadFile(filepath.Join(dir, "index.yaml"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("reinicialização modificou manifesto existente")
	}
}
