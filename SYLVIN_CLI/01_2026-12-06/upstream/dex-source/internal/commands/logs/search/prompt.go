package search

import (
	"errors"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
)

// promptMissing solicita entradas somente em terminal interativo e impede
// perguntas em execuções estruturadas ou automatizadas.
func (o *Options) promptMissing(cmd *cobra.Command) error {
	if o.Path == "" || o.Query == "" {
		if kit.NoInput(cmd) || kit.JSONEnabled(cmd) || !kit.Interactive() {
			return errors.New("informe --path e --query: dex logs search --path <caminho> --query <texto>")
		}

		if err := ui.NewForm(huh.NewGroup(
			huh.NewInput().Title("Arquivo ou diretório de logs").Value(&o.Path),
			huh.NewInput().Title("Texto ou expressão para pesquisar").Value(&o.Query),
		)).Run(); err != nil {
			return err
		}
	}

	return nil
}
