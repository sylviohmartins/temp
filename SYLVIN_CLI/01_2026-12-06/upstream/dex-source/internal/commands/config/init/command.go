package init

import (
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/config"
	"dex/internal/core/paths"
	"dex/internal/core/ui"
)

func New() *cobra.Command {
	var label string

	init := &cobra.Command{
		Use:     "init [org]",
		Short:   "Cria o manifesto e arquivos iniciais de uma organização",
		Args:    cobra.MaximumNArgs(1),
		Example: "  dex config init minha-org --label 'Minha organização'",
		RunE: func(c *cobra.Command, args []string) error {
			return run(c, args, label)
		},
	}
	init.Flags().StringVar(&label, "label", "", "Nome amigável da organização")

	return init
}

func run(c *cobra.Command, args []string, label string) error {
	name, err := resolveOrganizationName(args, kit.Interactive() && !kit.NoInput(c) && !kit.JSONEnabled(c), promptOrganizationName)
	if err != nil {
		return err
	}

	base, err := paths.OrgsDir()
	if err != nil {
		return err
	}

	if !kit.JSONEnabled(c) {
		if err := ui.Header(c.OutOrStdout(), "Config · Init", "Criando os arquivos da organização."); err != nil {
			return err
		}
	}

	result, err := config.InitOrganization(base, name, label)
	if err != nil {
		return err
	}

	if kit.JSONEnabled(c) {
		return kit.WriteJSON(c, result)
	}

	verbose := kit.Verbose(c)
	if err := ui.Step(c.OutOrStdout(), "Estrutura criada", result.Directory, verbose); err != nil {
		return err
	}

	if err := ui.Hint(c.OutOrStdout(), "Organize projetos, ambientes e contextos; adicione resources, connections e bindings apenas quando necessários."); err != nil {
		return err
	}

	return nil
}
