package remove

import (
	"charm.land/huh/v2"

	"dex/internal/core/ui"
)

type confirmationBuilder func(string, *bool) *huh.Form

// O formulário é construído separadamente para verificar a confirmação por
// entrada acessível, sem exigir TTY real nem acessar o cofre do operador.
func confirmationForm(ref string, confirmed *bool) *huh.Form {
	return ui.NewForm(huh.NewGroup(
		huh.NewConfirm().Title("Remover a credencial " + ref + "?").Value(confirmed),
	))
}
