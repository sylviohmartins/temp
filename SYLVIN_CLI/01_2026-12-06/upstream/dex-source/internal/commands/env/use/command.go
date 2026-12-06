package use

import (
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/config"
	"dex/internal/core/ui"
)

func New() *cobra.Command {
	return &cobra.Command{Use: "use [name]", Short: "Seleciona um contexto para os próximos comandos", Args: cobra.MaximumNArgs(1), RunE: func(c *cobra.Command, args []string) error {
		name, err := resolveUseName(args, !kit.NoInput(c) && !kit.JSONEnabled(c) && kit.Interactive(),
			config.ListContexts, promptContext)
		if err != nil {
			return err
		}

		if _, err := config.Resolve(name); err != nil {
			return err
		}

		if err := config.SetActive(name); err != nil {
			return err
		}

		if kit.JSONEnabled(c) {
			return kit.WriteJSON(c, map[string]string{"active": name})
		}

		if err := ui.Success(c.OutOrStdout(), "Contexto ativo: "+name); err != nil {
			return err
		}

		return nil
	}}
}
