package env

import (
	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	listcmd "dex/internal/commands/env/list"
	showcmd "dex/internal/commands/env/show"
	usecmd "dex/internal/commands/env/use"
	"dex/internal/commands/kit"
)

func New() *cobra.Command {
	cmd := &cobra.Command{Use: "env", Short: "Seleciona ambientes e contextos", GroupID: "workspace"}
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		return kit.DispatchSelection(c, "Env · Selecionar ação",
			huh.NewOption("Listar contextos", "list"),
			huh.NewOption("Selecionar contexto ativo", "use"),
			huh.NewOption("Exibir contexto atual", "show"))
	}
	cmd.AddCommand(listcmd.New(), showcmd.New(), usecmd.New())

	return cmd
}
