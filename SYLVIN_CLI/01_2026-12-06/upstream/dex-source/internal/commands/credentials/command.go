package credentials

import (
	"github.com/spf13/cobra"

	removecmd "dex/internal/commands/credentials/remove"
	setcmd "dex/internal/commands/credentials/set"
	statuscmd "dex/internal/commands/credentials/status"
)

func New() *cobra.Command {
	cmd := &cobra.Command{Use: "credentials", Short: "Guarda e verifica credenciais no cofre do Linux", GroupID: "settings"}
	cmd.RunE = func(c *cobra.Command, _ []string) error { return c.Help() }
	cmd.AddCommand(setcmd.New(), statuscmd.New(), removecmd.New())

	return cmd
}
