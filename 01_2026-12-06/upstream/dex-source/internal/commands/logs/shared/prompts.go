package shared

import (
	"errors"

	"charm.land/huh/v2"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
)

func PromptPeriod(target *string) error {
	if !kit.Interactive() {
		return errors.New("a seleção de período exige um terminal interativo")
	}

	return periodForm(target).Run()
}

// periodForm descreve o contrato visual, inclusive para validação acessível.
func periodForm(target *string) *huh.Form {
	return ui.NewForm(huh.NewGroup(
		huh.NewSelect[string]().Title("Período dos logs").Options(
			huh.NewOption("Últimos 30 minutos", "30m"),
			huh.NewOption("Última hora", "1h"),
			huh.NewOption("Último dia", "1d"),
			huh.NewOption("Últimos 7 dias", "7d"),
		).Value(target),
	))
}
