package shared

import (
	"bytes"
	"strings"
	"testing"

	"charm.land/huh/v2"
)

func TestLogFormsRequireInteractiveTerminal(t *testing.T) {
	// Cenário: LOG-PROMPT-001 — Não escolhe parâmetros de logs sem terminal interativo
	// Dado um processo CI sem terminal interativo
	// Quando os formulários de período e projeto forem chamados
	// Então devem falhar sem preencher valores implícitos

	t.Setenv("CI", "true")

	var period string
	if err := PromptPeriod(&period); err == nil || period != "" {
		t.Fatalf("período não pode ser selecionado implicitamente: %q / %v", period, err)
	}

	var selected string

	err := showSelectionPrompt("Projeto", []huh.Option[string]{
		huh.NewOption("app", "app"),
	}, &selected)
	if err == nil || selected != "" {
		t.Fatalf("projeto não pode ser selecionado automaticamente: %q / %v", selected, err)
	}
}

func TestPeriodPromptOffersValidOptions(t *testing.T) {
	// Subteste: "30m" — Seleciona período dos últimos 30 minutos
	// Subteste: "1h" — Seleciona período da última hora
	// Subteste: "1d" — Seleciona período do último dia
	// Subteste: "7d" — Seleciona período dos últimos sete dias
	for _, tc := range []struct{ input, want string }{
		{"1\n", "30m"},
		{"2\n", "1h"},
		{"3\n", "1d"},
		{"4\n", "7d"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			var (
				selected string
				output   bytes.Buffer
			)

			form := periodForm(&selected).
				WithAccessible(true).
				WithInput(strings.NewReader(tc.input)).
				WithOutput(&output)
			if err := form.Run(); err != nil {
				t.Fatalf("operador precisa conseguir selecionar o período: %v", err)
			}

			if selected != tc.want || !strings.Contains(output.String(), "Período dos logs") {
				t.Fatalf("formulário deve usar a opção efetivamente selecionada: %q / %s", selected, output.String())
			}
		})
	}
}
