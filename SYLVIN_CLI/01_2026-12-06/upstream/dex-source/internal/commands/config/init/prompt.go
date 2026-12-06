package init

import (
	"errors"
	"fmt"

	"charm.land/huh/v2"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
)

// resolveOrganizationName separa a escolha do identificador da renderização
// do formulário, preservando a exigência de --no-input e saídas estruturadas.
func resolveOrganizationName(args []string, interactive bool, ask func(*string) error) (string, error) {
	name := ""
	if len(args) == 1 {
		name = args[0]
	}

	if name != "" {
		return name, nil
	}

	if !interactive {
		return "", fmt.Errorf("informe a organização: dex config init <org>")
	}

	if err := ask(&name); err != nil {
		return "", err
	}

	return name, nil
}

func promptOrganizationName(name *string) error {
	if !kit.Interactive() {
		return errors.New("a seleção de organização exige um terminal interativo")
	}

	return organizationNameForm(name).Run()
}

func organizationNameForm(name *string) *huh.Form {
	return ui.NewForm(huh.NewGroup(
		huh.NewInput().Title("Identificador da organização").Value(name),
	))
}
