package kit

import (
	"context"
	"errors"
	"fmt"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	"dex/internal/core/ui"
)

func DispatchSelection(cmd *cobra.Command, title string, options ...huh.Option[string]) error {
	return dispatchSelectionWith(cmd, title, Interactive(), runSelectionForm, options...)
}

// dispatchSelectionWith separa a autorização interativa da escolha, permitindo
// testar navegação e cancelamento sem abrir o terminal durante o CI.
func dispatchSelectionWith(
	cmd *cobra.Command, title string, interactive bool,
	ask func(string, []huh.Option[string], *string) error,
	options ...huh.Option[string],
) error {
	if JSONEnabled(cmd) {
		return errors.New("informe um subcomando em modo --json; consulte --help")
	}

	if NoInput(cmd) || !interactive {
		return cmd.Help()
	}

	if len(options) == 0 {
		return errors.New("nenhuma ação disponível")
	}

	selection := ""
	if err := ask(title, options, &selection); err != nil {
		return err
	}

	return dispatchSelectedCommand(cmd, selection)
}

func runSelectionForm(title string, options []huh.Option[string], selection *string) error {
	return selectionForm(title, options, selection).Run()
}

func selectionForm(title string, options []huh.Option[string], selection *string) *huh.Form {
	return ui.NewForm(huh.NewGroup(huh.NewSelect[string]().Title(title).
		Options(options...).Value(selection)))
}

// dispatchSelectedCommand executa a opção escolhida pelo formulário interativo.
// A resolução independente permite verificar a navegação sem depender de TTY.
func dispatchSelectedCommand(cmd *cobra.Command, selection string) error {
	// Find retorna o namespace pai quando a opção não existe, sem erro.
	// Um menu precisa localizar exatamente um filho para não exibir ajuda
	// e sinalizar sucesso silencioso em caso de opções desatualizadas.
	var target *cobra.Command

	for _, child := range cmd.Commands() {
		if child.Name() == selection || child.HasAlias(selection) {
			target = child
			break
		}
	}

	if target == nil {
		return fmt.Errorf("opção de menu desconhecida: %q", selection)
	}

	// Um menu não passa pelo ExecuteC do Cobra. Herde o contexto para que
	// cancelamentos e tarefas auditadas tenham o mesmo contrato do CLI direto.
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	target.SetContext(ctx)

	if target.RunE != nil {
		return target.RunE(target, nil)
	}

	return target.Help()
}
