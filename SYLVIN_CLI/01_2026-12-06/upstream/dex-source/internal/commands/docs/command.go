package docs

import (
	"github.com/spf13/cobra"

	"dex/internal/commands/docs/generate"
)

func New() *cobra.Command {
	cmd := &cobra.Command{Use: "docs", Short: "Gera documentação a partir dos contratos do CLI", GroupID: "settings"}
	cmd.AddCommand(generate.New())

	return cmd
}
