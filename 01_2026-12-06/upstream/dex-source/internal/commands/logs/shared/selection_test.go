package shared

import (
	"bytes"
	"strings"
	"testing"

	"charm.land/huh/v2"
)

func TestServerPromptPreservesSelectedServer(t *testing.T) {
	// Cenário: Preserva o servidor escolhido no formulário
	choices := []huh.Option[string]{
		huh.NewOption("Produção · 192.0.2.10", "192.0.2.10"),
		huh.NewOption("Homologação · 192.0.2.20", "192.0.2.20"),
	}

	var (
		selected string
		output   bytes.Buffer
	)

	form := selectionForm("Servidor", choices, &selected).
		WithAccessible(true).
		WithInput(strings.NewReader("2\n")).
		WithOutput(&output)
	if err := form.Run(); err != nil {
		t.Fatal(err)
	}

	if selected != "192.0.2.20" ||
		!strings.Contains(output.String(), "Servidor") ||
		!strings.Contains(output.String(), "192.0.2.10") {
		t.Fatalf("escolha acessível precisa preservar IP real do inventário: %s / %q", output.String(), selected)
	}
}

func TestProjectPromptPreservesIdentifier(t *testing.T) {
	// Cenário: Preserva o identificador do projeto selecionado
	var (
		project string
		output  bytes.Buffer
	)

	options := []huh.Option[string]{
		huh.NewOption("Aplicação principal", "gefor"),
		huh.NewOption("Integrações", "eaigefor"),
	}

	form := selectionForm("Projeto", options, &project).
		WithAccessible(true).
		WithInput(strings.NewReader("1\n")).
		WithOutput(&output)
	if err := form.Run(); err != nil {
		t.Fatal(err)
	}

	if project != "gefor" {
		t.Fatalf("projeto deve conservar o ID cadastrado: %q", project)
	}
}
