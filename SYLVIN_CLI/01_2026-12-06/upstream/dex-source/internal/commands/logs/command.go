package logs

import (
	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	getcmd "dex/internal/commands/logs/get"
	listcmd "dex/internal/commands/logs/list"
	searchcmd "dex/internal/commands/logs/search"
)

// New registra o namespace público de logs; os adaptadores de protocolo permanecem internos.
func New() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "logs",
		Short:   "Consultar, coletar e analisar logs de aplicações",
		GroupID: "ops",
		RunE: func(c *cobra.Command, _ []string) error {
			return kit.DispatchSelection(c, "Logs · O que deseja fazer?",
				huh.NewOption("Coletar logs dos servidores", "get"),
				huh.NewOption("Lista arquivos e metadados dos servidores", "list"),
				huh.NewOption("Pesquisar logs locais", "search"),
			)
		},
	}
	cmd.AddCommand(getcmd.New(), listcmd.New(), searchcmd.New())

	return cmd
}
