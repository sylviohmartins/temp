package validate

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
)

func TestValidateUsesV5Inventory(t *testing.T) {
	// Cenário: CONFIG-VALIDATE-001 — Valida o inventário v5 e devolve resumo JSON
	// Dado um inventário v5 válido selecionado por configuração
	// Quando config validate for executado em modo JSON
	// Então deve retornar dados estruturados de versão 5
	// E deve contabilizar apenas as entidades presentes no inventário

	root := filepath.Join("..", "..", "..", "..", "testdata", "inventory", "v5", "valid", "repo-only")

	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("DEX_CONFIG", filepath.Join(root, "index.yaml"))
	t.Setenv("DEX_ORGS_DIR", "")

	var out bytes.Buffer

	command := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	command.PersistentFlags().Bool("json", false, "")
	command.PersistentFlags().Bool("verbose", false, "")
	command.AddCommand(New())
	command.SetOut(&out)
	command.SetErr(&out)
	command.SetArgs([]string{"validate", "--json"})

	if err := command.Execute(); err != nil {
		t.Fatalf("validação CLI v5 falhou: %v", err)
	}

	var payload summary
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &payload); err != nil {
		t.Fatalf("saída JSON inválida: %s (%v)", out.String(), err)
	}

	if payload.Version != 5 || payload.Organizations != 1 || payload.Projects != 1 ||
		payload.Resources != 1 || payload.Connections != 1 || payload.Contexts != 0 {
		t.Fatalf("validação CLI retornou dados incorretos: %+v", payload)
	}
}

func TestValidateRejectsLegacyYAML(t *testing.T) {
	// Cenário: CONFIG-VALIDATE-002 — Rejeita inventário antigo sem compatibilidade implícita
	// Dado um manifesto com version 4
	// Quando config validate for executado
	// Então deve rejeitar a versão não suportada
	// E deve informar erro de versão ou schema

	dir := t.TempDir()

	file := filepath.Join(dir, "index.yaml")
	if err := os.WriteFile(file, []byte("version: 4\norganization: {id: legado, label: Legado}\nincludes: []\n"), 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DEX_CONFIG", file)
	t.Setenv("DEX_CLIENTS_DIR", "")

	var out bytes.Buffer

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("verbose", false, "")
	root.AddCommand(New())
	root.SetOut(&out)
	root.SetArgs([]string{"validate"})

	if err := root.Execute(); err == nil {
		t.Fatal("config validate não pode aceitar version 4")
	} else if !strings.Contains(err.Error(), "schema") && !strings.Contains(err.Error(), "version") {
		t.Fatalf("erro inesperado para v4: %v", err)
	}
}

func TestValidateTextOutput(t *testing.T) {
	// Cenário: Apresenta resumo coerente com JSON e alerta FTP apenas quando necessário

	for _, tc := range []struct {
		name, fixture string
		ftp, verbose  bool
	}{
		// Cenário: Omite alerta de FTP quando não há conexão insegura
		{"secure", "repo-only", false, false},
		// Cenário: Exibe alerta e orientação de segurança uma única vez
		{"ftp", "ftp-nonproduction", true, false},
		// Cenário: Exibe detalhes adicionais mantendo a orientação de segurança
		{"ftp-verbose", "ftp-nonproduction", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NO_COLOR", "1")
			t.Setenv("DEX_CLIENTS_DIR", "")
			t.Setenv("DEX_ORGS_DIR", "")
			t.Setenv("DEX_CONFIG", filepath.Join("..", "..", "..", "..", "testdata", "inventory", "v5", "valid", tc.fixture, "index.yaml"))

			run := func(jsonOutput bool) string {
				t.Helper()

				root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
				root.PersistentFlags().Bool("json", jsonOutput, "")
				root.PersistentFlags().Bool("verbose", tc.verbose, "")
				root.AddCommand(New())

				var out bytes.Buffer
				root.SetOut(&out)
				root.SetErr(&out)
				root.SetArgs([]string{"validate"})

				if err := root.Execute(); err != nil {
					t.Fatal(err)
				}

				return out.String()
			}

			var stats summary
			if err := json.Unmarshal([]byte(run(true)), &stats); err != nil || stats.Organizations != 1 || stats.Resources != 1 || (stats.FTPInsecure > 0) != tc.ftp {
				t.Fatalf("resumo JSON inesperado: %+v / %v", stats, err)
			}

			assertValidateText(t, run(false), tc.ftp, tc.verbose)
		})
	}
}

func TestValidatePropagatesUnavailableOutput(t *testing.T) {
	// Cenário: Não retorna sucesso quando não consegue apresentar a validação
	// Dado um inventário válido com alerta de FTP
	// Quando qualquer etapa da apresentação falhar
	// Então deve preservar a causa de escrita sem continuar a emitir mensagens
	// Subteste: "Config_·_Validate" — Propaga falha no cabeçalho da validação
	// Subteste: "Inventário_válido" — Não declara validação bem-sucedida quando o resultado falha
	// Subteste: "FTP_sem_TLS" — Propaga falha ao apresentar alerta de FTP sem TLS
	// Subteste: "FTP_exige_allow_insecure" — Propaga falha ao apresentar orientação de acesso inseguro

	t.Setenv("NO_COLOR", "1")
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CONFIG", filepath.Join("..", "..", "..", "..", "testdata", "inventory", "v5", "valid", "ftp-nonproduction", "index.yaml"))

	for _, fragment := range []string{"Config · Validate", "Inventário válido", "FTP sem TLS", "FTP exige allow_insecure"} {
		t.Run(fragment, func(t *testing.T) {
			cmd := New()
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{})

			writer := &terminalfixture.RejectedOutput{Fragment: fragment}
			cmd.SetOut(writer)
			cmd.SetErr(io.Discard)

			if err := cmd.Execute(); !errors.Is(err, io.ErrClosedPipe) || !writer.Failed {
				t.Fatalf("falha não preservada em %q: %v", fragment, err)
			}

			if writer.AfterFailure != 0 {
				t.Fatalf("apresentação continuou após falha: %d", writer.AfterFailure)
			}
		})
	}
}

func assertValidateText(t *testing.T, got string, ftp, verbose bool) {
	t.Helper()

	for _, want := range []string{"Config · Validate", "Inventário válido", "1 recursos"} {
		if strings.Count(got, want) != 1 {
			t.Fatalf("informação deve aparecer exatamente uma vez (%q): %s", want, got)
		}
	}

	if strings.Contains(got, "FTP sem TLS") != ftp || strings.Contains(got, "allow_insecure") != ftp ||
		strings.Contains(got, "Formato v5") != verbose || strings.Contains(got, "\x1b[") {
		t.Fatalf("saída textual incompatível com inventário ou modo: %s", got)
	}
}
