package host

import (
	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	"dex/internal/commands/host/inspect"
	"dex/internal/commands/kit"
)

// New registra as operações disponíveis do Host.
func New() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "host",
		Short: "Consulta máquinas e recursos",
		RunE: func(c *cobra.Command, _ []string) error {
			return kit.DispatchSelection(c, "Host · Selecionar ação",
				huh.NewOption("Inspecionar máquina local", "inspect"))
		},
	}

	cmd.AddCommand(inspect.New())

	return cmd
}
