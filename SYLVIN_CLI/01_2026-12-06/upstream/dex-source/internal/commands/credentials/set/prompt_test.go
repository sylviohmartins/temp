package set

import (
	"bytes"
	"strings"
	"testing"
)

func TestSecretPromptRequiresTTY(t *testing.T) {
	// Cenário: CRED-PROMPT-003 — Recusa captura de senha sem terminal interativo
	// Dado um processo em modo CI sem terminal seguro
	// Quando o prompt de senha for solicitado
	// Então deve falhar sem devolver senha ou confirmação

	t.Setenv("CI", "true")

	secret, confirmation, err := promptPassword()
	if err == nil || secret != "" || confirmation != "" {
		t.Fatalf("senha não pode ser inventada, lida sem TTY nem confirmada por padrão: segredo-vazio=%t confirmacao-vazia=%t / %v",
			secret == "", confirmation == "", err)
	}
}

// Huh protege senhas em modo acessível exigindo um leitor com Fd/TTY.
// O campo retorna erro quando a entrada é somente um io.Reader, enquanto
// o formulário acessível da versão instalada pode não propagar esse erro.
// O comando público verifica interatividade e recusa valores vazios.
func TestAccessibleSecretFieldRequiresTTY(t *testing.T) {
	// Cenário: CRED-PROMPT-004 — Recusa leitura acessível de senha sem TTY
	// Dado um campo de senha com leitor comum em vez de terminal
	// Quando a entrada acessível for executada
	// Então deve retornar erro de terminal necessário
	// E não deve captar ou exibir o segredo

	var secret, confirmation string

	const value = "segredo-apenas-do-teste"

	var output bytes.Buffer

	form := passwordForm(&secret, &confirmation)

	field := form.GetFocusedField()
	if field == nil {
		t.Fatal("formulário deveria conter campo inicial de senha")
	}

	err := field.RunAccessible(&output, strings.NewReader(value+"\n"))
	if err == nil || !strings.Contains(err.Error(), "tty") {
		t.Fatalf("campo de senha deve rejeitar leitor sem TTY: %v", err)
	}

	if secret != "" || confirmation != "" || bytes.Contains(output.Bytes(), []byte(value)) {
		t.Fatal("campo de senha recusado não pode captar ou ecoar segredo")
	}
}

func TestSecretFormDoesNotEchoRejectedSecret(t *testing.T) {
	// Cenário: CRED-PROMPT-005 — Não exibe senha rejeitada pelo campo do formulário
	// Dado um formulário de senha acessível ligado a um leitor sem TTY
	// Quando o formulário tentar coletar os valores
	// Então os campos de senha devem permanecer vazios
	// E a saída não deve conter o segredo fornecido

	var secret, confirmation string

	const value = "segredo-apenas-do-teste"

	var output bytes.Buffer

	form := passwordForm(&secret, &confirmation).
		WithAccessible(true).
		WithInput(strings.NewReader(value + "\n" + value + "\n")).
		WithOutput(&output)
	// O formulário pode retornar nil mesmo quando um campo devolve erro.
	// A proteção aqui é não produzir nem persistir qualquer senha.
	_ = form.Run() //nolint:errcheck // O contrato do cenário é a ausência de captura e exposição, independentemente do retorno do formulário acessível.

	if secret != "" || confirmation != "" || bytes.Contains(output.Bytes(), []byte(value)) {
		t.Fatal("formulário sem TTY não pode captar ou ecoar segredo")
	}
}
