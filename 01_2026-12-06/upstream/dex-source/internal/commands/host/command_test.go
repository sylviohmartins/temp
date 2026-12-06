package host

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestHostHelpDoesNotRequireInventory(t *testing.T) {
	// Cenário: Apresenta ajuda do Host sem consultar inventário

	t.Setenv("NO_COLOR", "1")
	t.Setenv("DEX_CONFIG", t.TempDir()+"/invalid.yaml")

	root := &cobra.Command{Use: "dex"}
	root.PersistentFlags().Bool("no-input", true, "")
	root.PersistentFlags().Bool("json", false, "")
	root.AddCommand(New())

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"host"})

	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), "inspect") || strings.Contains(out.String(), "doctor") {
		t.Fatalf("ajuda incorreta: %s", out.String())
	}
}
