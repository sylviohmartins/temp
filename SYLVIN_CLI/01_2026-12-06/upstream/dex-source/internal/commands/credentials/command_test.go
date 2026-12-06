package credentials

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestCredentialsHelpDoesNotOpenVault(t *testing.T) {
	// Cenário: Exibe comandos de credenciais sem acessar o cofre
	t.Setenv("CI", "true")

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.AddGroup(&cobra.Group{ID: "settings", Title: "CONFIGURAÇÃO"})
	root.AddCommand(New())

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"credentials"})

	if err := root.Execute(); err != nil {
		t.Fatalf("consultar namespace não deve depender de credenciais ou D-Bus: %v", err)
	}

	for _, verb := range []string{"set", "status", "remove"} {
		if !strings.Contains(output.String(), verb) {
			t.Fatalf("ajuda deve apresentar comando %q: %q", verb, output.String())
		}
	}
}
