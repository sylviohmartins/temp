package path

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/output"
	"dex/internal/core/paths"
	"dex/internal/core/ui"
)

type locations struct {
	Orgs     string `json:"orgs"`
	Manifest string `json:"manifest,omitempty"`
	State    string `json:"state"`
	Data     string `json:"data"`
	Audit    string `json:"audit"`
}

// New shows the v5 catalog location without reading or creating inventory.
func New() *cobra.Command {
	return &cobra.Command{Use: "path", Short: "Mostra onde ficam inventários, estado e dados do Dex", Args: cobra.NoArgs, RunE: run}
}

func run(c *cobra.Command, _ []string) error {
	orgs, err := paths.OrgsDir()
	if err != nil {
		return err
	}

	state, err := paths.StateDir()
	if err != nil {
		return err
	}

	data, err := paths.DataDir()
	if err != nil {
		return err
	}

	result := locations{Orgs: orgs, State: state, Data: data, Audit: filepath.Join(state, "audit.log")}

	if explicit := os.Getenv("DEX_CONFIG"); explicit != "" {
		manifest, err := filepath.Abs(explicit)
		if err != nil {
			return err
		}

		if filepath.Base(manifest) != "index.yaml" {
			return fmt.Errorf("DEX_CONFIG exige index.yaml no formato v5: %s", explicit)
		}

		result.Manifest = manifest
	}

	if kit.JSONEnabled(c) {
		return kit.WriteJSON(c, result)
	}

	if err := ui.Header(c.OutOrStdout(), "Config · Path", "Localizações do catálogo v5 e estado da instalação."); err != nil {
		return err
	}

	printer := output.NewPrinter(c.OutOrStdout())

	printer.Printf("  Organizações %s\n", result.Orgs)

	if result.Manifest != "" {
		printer.Printf("  Manifesto    %s\n", result.Manifest)
	}

	printer.Printf("  State        %s\n  Data         %s\n  Audit        %s\n", result.State, result.Data, result.Audit)

	return printer.Err()
}
