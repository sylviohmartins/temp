package shared

import (
	"fmt"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
)

type Selection struct {
	Project string
	Env     string
	Server  string
	Context string // resolved organization/project/environment, not a YAML field
}

type selectionPrompt func(title string, options []huh.Option[string], selected *string) error

func (s *Selection) Bind(cmd *cobra.Command, withServer bool) {
	cmd.Flags().StringVar(&s.Project, "project", "", "Projeto cadastrado")
	cmd.Flags().StringVar(&s.Env, "env", "", "Ambiente para consultar todos os servidores (opcional com --server)")
	kit.HelpFlag(cmd, "project", "SELECTION", "<name>")
	kit.HelpFlag(cmd, "env", "SELECTION", "<name>")

	if withServer {
		cmd.Flags().StringVar(&s.Server, "server", "", "IP ou ID do servidor; identifica automaticamente o ambiente")
		kit.HelpFlag(cmd, "server", "SELECTION", "<ip|id>")
	}
}

func showSelectionPrompt(title string, options []huh.Option[string], selected *string) error {
	if !kit.Interactive() {
		return fmt.Errorf("a seleção de %s exige um terminal interativo", title)
	}

	return selectionForm(title, options, selected).Run()
}

// selectionForm preserva a lista de opções para a interface acessível e a TUI.
func selectionForm(title string, options []huh.Option[string], selected *string) *huh.Form {
	return ui.NewForm(huh.NewGroup(
		huh.NewSelect[string]().Title(title).Options(options...).Value(selected),
	))
}
