package show

import (
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/config"
	"dex/internal/core/output"
	"dex/internal/core/ui"
)

func New() *cobra.Command {
	return &cobra.Command{Use: "show [name]", Short: "Exibe os detalhes do contexto ativo ou informado", Args: cobra.MaximumNArgs(1), RunE: func(c *cobra.Command, args []string) error {
		name := kit.ContextSelection(c)
		if len(args) == 1 {
			name = args[0]
		}

		ctx, err := config.Resolve(name)
		if err != nil {
			return err
		}

		if kit.JSONEnabled(c) {
			return kit.WriteJSON(c, ctx)
		}

		if err := ui.Header(c.OutOrStdout(), "Env · Show", ctx.Name); err != nil {
			return err
		}

		printer := output.NewPrinter(c.OutOrStdout())
		printer.Printf("  Ambiente    %s (%s)\n  Projeto     %s\n  Vínculos    %d\n",
			ctx.Environment, ctx.Tier, ctx.Project, ctx.BindingCount())

		for _, resource := range ctx.Resources {
			printer.Printf("  Recurso     %s\n", resource)
		}

		return printer.Err()
	}}
}
