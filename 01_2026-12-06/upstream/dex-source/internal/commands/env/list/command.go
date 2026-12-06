package list

import (
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/config"
	"dex/internal/core/output"
	"dex/internal/core/ui"
)

func New() *cobra.Command {
	return &cobra.Command{Use: "list", Short: "Lista os contextos cadastrados", Args: cobra.NoArgs, RunE: run}
}

func run(c *cobra.Command, _ []string) error {
	contexts, err := config.ListContexts()
	if err != nil {
		return err
	}

	active, err := config.Active()
	if err != nil {
		return err
	}

	if kit.JSONEnabled(c) {
		return kit.WriteJSON(c, map[string]any{"active": active, "contexts": contexts})
	}

	if err := ui.Header(c.OutOrStdout(), "Env · List", "Contextos vinculados a projetos e ambientes."); err != nil {
		return err
	}

	if len(contexts) == 0 {
		if err := ui.Hint(c.OutOrStdout(), "Nenhum contexto configurado. Execute dex config init e edite contexts.yaml."); err != nil {
			return err
		}

		return nil
	}

	printer := output.NewPrinter(c.OutOrStdout())

	for _, ctx := range contexts {
		marker := " "
		if ctx.Name == active {
			marker = "*"
		}

		printer.Printf("  %s %-38s %-26s %d recurso(s) · %d vínculo(s)\n",
			marker, ctx.Name, ctx.Label, len(ctx.Resources), ctx.BindingCount())
	}

	return printer.Err()
}
