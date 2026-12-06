package config

import (
	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	initcmd "dex/internal/commands/config/init"
	pathcmd "dex/internal/commands/config/path"
	validatecmd "dex/internal/commands/config/validate"
	"dex/internal/commands/kit"
)

func New() *cobra.Command {
	cmd := &cobra.Command{Use: "config", Short: "Gerencia a configuração local", GroupID: "settings"}
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		return kit.DispatchSelection(c, "Config · Selecionar ação",
			huh.NewOption("Mostrar caminhos da configuração", "path"),
			huh.NewOption("Validar inventário YAML v5 (offline)", "validate"),
			huh.NewOption("Inicializar configuração", "init"))
	}
	cmd.AddCommand(pathcmd.New(), initcmd.New(), validatecmd.New())

	return cmd
}
