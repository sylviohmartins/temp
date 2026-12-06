package init

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestOrgPromptRequiresTTY(t *testing.T) {
	// Cenário: CONFIG-PROMPT-001 — Recusa formulário de organização sem terminal interativo
	// Dado um processo em modo CI sem entrada interativa
	// Quando o identificador de organização for solicitado
	// Então deve retornar erro sem criar um valor implícito

	t.Setenv("CI", "true")

	name := ""

	err := promptOrganizationName(&name)
	if err == nil || name != "" {
		t.Fatalf("o formulário não deve inventar organização sem entrada interativa: %q / %v", name, err)
	}
}

func TestInitSkipsPromptForExplicitOrg(t *testing.T) {
	// Cenário: CONFIG-INIT-002 — Dispensa formulário quando o identificador é explícito
	// Dado um identificador de organização fornecido como argumento
	// Quando o nome da organização for resolvido
	// Então deve preservar o identificador informado
	// E não deve abrir formulário interativo

	prompted := false

	name, err := resolveOrganizationName([]string{"equipe-platform"}, false, func(*string) error {
		prompted = true
		return nil
	})
	if err != nil || name != "equipe-platform" || prompted {
		t.Fatalf("execução com argumento explícito não pode pedir entrada: %q / %v / %t", name, err, prompted)
	}
}

func TestInitRequiresOrgInCI(t *testing.T) {
	// Cenário: CONFIG-INIT-003 — Exige identificador em execução não interativa
	// Dado um comando de inicialização sem identificador em modo não interativo
	// Quando o nome for resolvido
	// Então deve retornar erro informando o argumento obrigatório
	// E não deve solicitar entrada por formulário

	prompted := false

	_, err := resolveOrganizationName(nil, false, func(*string) error {
		prompted = true
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "informe a organização") || prompted {
		t.Fatalf("CI e --no-input devem recusar argumentos incompletos sem TTY: %v / %t", err, prompted)
	}
}

func TestInitPreservesCancellation(t *testing.T) {
	// Cenário: CONFIG-INIT-004 — Propaga cancelamento sem aproveitar entrada incompleta
	// Dado um formulário que altera parcialmente o identificador e retorna cancelamento
	// Quando o nome da organização for resolvido
	// Então deve preservar a causa de cancelamento
	// E não deve aceitar o valor incompleto

	cause := errors.New("usuário interrompeu inicialização")

	name, err := resolveOrganizationName(nil, true, func(value *string) error {
		*value = "valor-incompleto"
		return cause
	})
	if !errors.Is(err, cause) || name != "" {
		t.Fatalf("cancelamento não pode continuar com valor incompleto: %q / %v", name, err)
	}
}

func TestOrgPromptPreservesSelection(t *testing.T) {
	// Cenário: Preserva o identificador informado no formulário interativo
	var (
		name   string
		output bytes.Buffer
	)

	form := organizationNameForm(&name).
		WithAccessible(true).
		WithInput(strings.NewReader("equipe-platform\n")).
		WithOutput(&output)
	if err := form.Run(); err != nil {
		t.Fatal(err)
	}

	if name != "equipe-platform" || !strings.Contains(output.String(), "Identificador da organização") {
		t.Fatalf("identificador escolhido deve ser preservado antes de criar arquivos: %q / %s", name, output.String())
	}
}

func TestInitUsesSelectedOrg(t *testing.T) {
	// Cenário: Retorna o identificador informado no formulário
	calls := 0

	name, err := resolveOrganizationName(nil, true, func(value *string) error {
		calls++
		*value = "time-operacoes"

		return nil
	})
	if err != nil || calls != 1 || name != "time-operacoes" {
		t.Fatalf("formulário deve retornar o nome digitado uma vez: %q / %v / %d", name, err, calls)
	}
}

func TestInitKeepsEmptySelection(t *testing.T) {
	// Cenário: Mantém o identificador vazio quando o formulário não informa valor
	name, err := resolveOrganizationName(nil, true, func(*string) error { return nil })
	if err != nil || name != "" {
		t.Fatalf("formulário sem valor precisa manter validação pelo domínio: %q / %v", name, err)
	}
}
