package set

import (
	"errors"

	"charm.land/huh/v2"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
)

func promptPassword() (string, string, error) {
	if !kit.Interactive() {
		return "", "", errors.New("para proteger a senha, é necessário um terminal interativo")
	}

	var secret, confirm string

	err := passwordForm(&secret, &confirm).Run()

	return secret, confirm, err
}

func passwordForm(secret, confirm *string) *huh.Form {
	return ui.NewForm(huh.NewGroup(
		huh.NewInput().Title("Senha de acesso").EchoMode(huh.EchoModePassword).Value(secret),
		huh.NewInput().Title("Confirme a senha").EchoMode(huh.EchoModePassword).Value(confirm),
	))
}
