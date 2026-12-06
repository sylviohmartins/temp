package config

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestConfigNamespaceWithoutInput(t *testing.T) {
	// Cenário: Apresenta ações disponíveis sem formulário ou acesso ao inventário
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")

	for _, tc := range []struct {
		name string
		json bool
	}{
		// Cenário: Exibe ajuda com os três subcomandos disponíveis
		{"help", false},
		// Cenário: Exige subcomando quando a saída é estruturada
		{"json", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
			root.PersistentFlags().Bool("json", tc.json, "")
			root.PersistentFlags().Bool("no-input", true, "")

			cmd := New()

			root.AddGroup(&cobra.Group{ID: "settings", Title: "Configuração"})
			root.AddCommand(cmd)

			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetArgs([]string{"config"})

			err := root.Execute()
			assertNamespaceOutput(t, cmd, out, err, tc.json)
		})
	}
}

func assertNamespaceOutput(t *testing.T, cmd *cobra.Command, out bytes.Buffer, err error, jsonOutput bool) {
	t.Helper()

	if jsonOutput {
		if err == nil || !strings.Contains(err.Error(), "informe um subcomando") || out.Len() != 0 {
			t.Fatalf("modo JSON exige ação explícita: %q / %v", out.String(), err)
		}

		return
	}

	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"init", "path", "validate"} {
		child, _, err := cmd.Find([]string{name})
		if err != nil || child == cmd || child.Name() != name || child.RunE == nil || !strings.Contains(out.String(), name) {
			t.Fatalf("ação %q não disponível: %s / %v", name, out.String(), err)
		}
	}
}
