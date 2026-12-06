package use

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"charm.land/huh/v2"
	v5 "dex/internal/shared/inventory/v5"
)

func TestContextPickerPreservesID(t *testing.T) {
	// Cenário: ENV-USE-007 — Exibe rótulo amigável sem substituir ID do contexto
	// Dado um contexto com identificador técnico e rótulo amigável
	// Quando as opções de seleção forem construídas
	// Então deve apresentar o rótulo e preservar o identificador original

	contexts := []v5.ContextView{{Name: "equipe/app/staging", Label: "Homologação"}}

	_, err := chooseContext(contexts, func(options []huh.Option[string], selected *string) error {
		if len(options) != 1 || options[0].Value != "equipe/app/staging" ||
			!strings.Contains(options[0].Key, "Homologação") {
			t.Fatalf("nome amigável não pode substituir identidade: %+v", options)
		}

		*selected = options[0].Value

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestContextPickerSkipsEmptyCatalog(t *testing.T) {
	// Cenário: ENV-USE-006 — Não abre formulário quando o catálogo está vazio
	// Dado um catálogo sem contextos disponíveis
	// Quando a seleção interativa for solicitada
	// Então deve retornar erro de ausência de contextos
	// E não deve executar o formulário

	called := false

	_, err := chooseContext(nil, func([]huh.Option[string], *string) error {
		called = true
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "nenhum contexto") || called {
		t.Fatalf("inventário vazio não deve abrir formulário: %v / %t", err, called)
	}
}

func TestUseExplicitContextSkipsIO(t *testing.T) {
	// Cenário: ENV-USE-002 — Prioriza contexto explícito antes de I/O interativo
	// Dado um contexto informado como argumento
	// Quando o nome do contexto for resolvido
	// Então deve preservar a seleção explícita
	// E não deve carregar o inventário nem abrir formulário

	loaded, prompted := false, false

	name, err := resolveUseName([]string{"acme/app/production"}, false,
		func() ([]v5.ContextView, error) { loaded = true; return nil, nil },
		func([]huh.Option[string], *string) error { prompted = true; return nil })
	if err != nil || name != "acme/app/production" || loaded || prompted {
		t.Fatalf("argumento explícito deve vir antes de IO: %q / %v / load=%t / prompt=%t", name, err, loaded, prompted)
	}
}

func TestUseRequiresContextWithoutTTY(t *testing.T) {
	// Cenário: ENV-USE-003 — Recusa seleção incompleta em modo não interativo
	// Dado um pedido de ativação sem contexto e sem terminal interativo
	// Quando o nome do contexto for resolvido
	// Então deve retornar erro de argumento obrigatório
	// E não deve carregar inventário ou abrir formulário

	loaded, prompted := false, false

	_, err := resolveUseName(nil, false,
		func() ([]v5.ContextView, error) { loaded = true; return nil, nil },
		func([]huh.Option[string], *string) error { prompted = true; return nil })
	if err == nil || !strings.Contains(err.Error(), "contexto obrigatório") || loaded || prompted {
		t.Fatalf("não interativo não deve usar IO: %v / %t / %t", err, loaded, prompted)
	}
}

func TestUsePropagatesCatalogFailure(t *testing.T) {
	// Cenário: ENV-USE-004 — Propaga falha do catálogo antes do formulário
	// Dado um catálogo de contextos que retorna erro ao carregar
	// Quando a seleção interativa for iniciada
	// Então deve preservar a causa retornada pelo catálogo
	// E não deve abrir o formulário de seleção

	reason := errors.New("inventário de ambientes corrompido")
	prompted := false

	_, err := resolveUseName(nil, true,
		func() ([]v5.ContextView, error) { return nil, reason },
		func([]huh.Option[string], *string) error { prompted = true; return nil })
	if !errors.Is(err, reason) || prompted {
		t.Fatalf("falha de inventário deve impedir seleção: %v / %t", err, prompted)
	}
}

func TestUsePreservesPromptCancellation(t *testing.T) {
	// Cenário: ENV-USE-005 — Cancela seleção interativa sem escolher contexto
	// Dado um formulário de contexto que retorna cancelamento
	// Quando a seleção interativa for solicitada
	// Então deve preservar o erro de cancelamento
	// E não deve devolver um contexto selecionado

	reason := errors.New("operador cancelou a escolha")

	name, err := resolveUseName(nil, true,
		func() ([]v5.ContextView, error) { return contextViews("acme/app/development"), nil },
		func(_ []huh.Option[string], _ *string) error { return reason })
	if !errors.Is(err, reason) || name != "" {
		t.Fatalf("cancelamento não pode selecionar: %q / %v", name, err)
	}
}

func TestContextPromptRequiresTTY(t *testing.T) {
	// Cenário: ENV-USE-008 — Recusa ativação implícita sem terminal interativo
	// Dado um processo CI sem terminal e uma opção de contexto disponível
	// Quando a seleção interativa for solicitada
	// Então deve falhar sem escolher automaticamente o contexto

	t.Setenv("CI", "true")

	chosen := ""

	err := promptContext([]huh.Option[string]{huh.NewOption("alpha/app/development", "alpha/app/development")}, &chosen)
	if err == nil || chosen != "" {
		t.Fatalf("sem terminal não há autorização implícita: %q / %v", chosen, err)
	}
}

func TestContextPickerListsCatalogContexts(t *testing.T) {
	// Cenário: Oferece os contextos cadastrados e preserva a escolha
	contexts := contextViews("equipe/app/development", "equipe/app/production", "equipe/billing/staging")
	calls := 0

	got, err := chooseContext(contexts, func(options []huh.Option[string], selected *string) error {
		calls++

		if len(options) != 3 {
			t.Fatalf("formulário deve mostrar os três contextos declarados: %d", len(options))
		}

		*selected = "equipe/app/production"

		return nil
	})
	if err != nil || got != "equipe/app/production" || calls != 1 {
		t.Fatalf("escolha incorreta: %q / %v / %d", got, err, calls)
	}
}

func TestContextPickerPropagatesCancellation(t *testing.T) {
	// Cenário: Propaga o cancelamento da seleção de contexto
	cancelled := errors.New("seleção cancelada")

	_, err := chooseContext(contextViews("equipe/app/development"),
		func([]huh.Option[string], *string) error { return cancelled })
	if !errors.Is(err, cancelled) {
		t.Fatalf("cancelamento não propagado: %v", err)
	}
}

func TestUseSelectsCatalogContext(t *testing.T) {
	// Cenário: Preserva o contexto selecionado no catálogo
	calls := 0

	name, err := resolveUseName(nil, true,
		func() ([]v5.ContextView, error) {
			return contextViews("acme/app/development", "acme/app/production"), nil
		},
		func(opts []huh.Option[string], out *string) error {
			calls++

			if len(opts) != 2 {
				t.Fatalf("opções não correspondem a contextos: %d", len(opts))
			}

			*out = "acme/app/production"

			return nil
		})
	if err != nil || calls != 1 || name != "acme/app/production" {
		t.Fatalf("contexto escolhido não foi preservado: %q / %v / %d", name, err, calls)
	}
}

func TestUseAccessibleFormSelectsContext(t *testing.T) {
	// Cenário: Seleciona o contexto de homologação no formulário acessível
	var selected string

	choices := []huh.Option[string]{
		huh.NewOption("Produção", "acme/api/production"),
		huh.NewOption("Homologação", "acme/api/staging"),
	}

	var output bytes.Buffer

	form := contextSelectionForm(choices, &selected).
		WithAccessible(true).
		WithInput(strings.NewReader("2\n")).
		WithOutput(&output)
	if err := form.Run(); err != nil {
		t.Fatal(err)
	}

	if selected != "acme/api/staging" ||
		!strings.Contains(output.String(), "Qual contexto deseja ativar?") {
		t.Fatalf("formulário deve retornar o contexto escolhido: %q / %s", selected, output.String())
	}
}

func contextViews(names ...string) []v5.ContextView {
	result := make([]v5.ContextView, 0, len(names))
	for _, name := range names {
		result = append(result, v5.ContextView{Name: name})
	}

	return result
}
