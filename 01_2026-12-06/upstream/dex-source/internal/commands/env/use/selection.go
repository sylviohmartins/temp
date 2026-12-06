package use

import (
	"errors"

	"charm.land/huh/v2"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
	v5 "dex/internal/shared/inventory/v5"
)

// chooseContext preserves the interactive terminal behavior while selecting
// strictly from declared organization/project/environment associations.
func chooseContext(contexts []v5.ContextView, ask func([]huh.Option[string], *string) error) (string, error) {
	options := make([]huh.Option[string], 0, len(contexts))
	for _, ctx := range contexts {
		label := ctx.Name
		if ctx.Label != "" {
			label = ctx.Label + " · " + ctx.Name
		}

		options = append(options, huh.NewOption(label, ctx.Name))
	}

	if len(options) == 0 {
		return "", errors.New("nenhum contexto configurado; execute 'dex config init'")
	}

	var selected string
	if err := ask(options, &selected); err != nil {
		return "", err
	}

	return selected, nil
}

func promptContext(options []huh.Option[string], selected *string) error {
	if !kit.Interactive() {
		return errors.New("a seleção de contexto exige um terminal interativo")
	}

	return contextSelectionForm(options, selected).Run()
}

func contextSelectionForm(options []huh.Option[string], selected *string) *huh.Form {
	return ui.NewForm(huh.NewGroup(
		huh.NewSelect[string]().Title("Qual contexto deseja ativar?").Options(options...).Value(selected),
	))
}

// resolveUseName avoids loading the inventory and opening a prompt when the
// operator supplies a context or when execution is not interactive.
func resolveUseName(
	args []string,
	interactive bool,
	load func() ([]v5.ContextView, error),
	ask func([]huh.Option[string], *string) error,
) (string, error) {
	if len(args) == 1 {
		return args[0], nil
	}

	if !interactive {
		return "", errors.New("contexto obrigatório: dex env use <organização/projeto/ambiente>")
	}

	contexts, err := load()
	if err != nil {
		return "", err
	}

	return chooseContext(contexts, ask)
}
