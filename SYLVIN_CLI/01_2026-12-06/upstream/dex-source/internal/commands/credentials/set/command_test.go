package set

import (
	"bytes"
	"context"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

type credentialSetupVaultFixture struct {
	values map[string]string
	err    error
	calls  int
}

func TestSetStoresConfirmedSecret(t *testing.T) {
	// Cenário: CRED-SET-001 — Armazena senha confirmada sem mostrá-la
	// Dado um formulário que devolve senha e confirmação iguais
	// Quando credentials set executar a gravação
	// Então deve armazenar a senha uma única vez e confirmar a referência
	// E não deve exibir o segredo na saída

	const ref, secret = "equipe/staging/servidor", "segredo-de-integracao-local"

	vault := &credentialSetupVaultFixture{}
	asked := 0

	out, err := setCredentialForTest(t, vault, true, func() (string, string, error) {
		asked++
		return secret, secret, nil
	}, ref)
	if err != nil {
		t.Fatal(err)
	}

	if asked != 1 || vault.calls != 1 || vault.values[ref] != secret ||
		!strings.Contains(out, "Credencial armazenada: "+ref) || strings.Contains(out, secret) {
		t.Fatalf("a senha só pode ser guardada após confirmação, sem eco no terminal: %q", out)
	}
}

func TestSetRejectsUnconfirmedSecret(t *testing.T) {
	// Cenário: CRED-SET-002 — Recusa senhas vazias ou não confirmadas
	// Dado um formulário com senha vazia ou confirmação divergente
	// Quando a gravação for solicitada
	// Então deve rejeitar cada entrada sem chamar o cofre
	// E não deve expor a senha recebida

	for _, scenario := range []struct{ name, secret, confirm string }{
		// Cenário: Recusa o cadastro de senha vazia
		{"vazia", "", ""},
		// Cenário: Recusa senha diferente da confirmação
		{"unconfirmed password", "senha-a", "senha-b"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			vault := &credentialSetupVaultFixture{}

			out, err := setCredentialForTest(t, vault, true,
				func() (string, string, error) { return scenario.secret, scenario.confirm, nil },
				"equipe/staging/servidor")
			if err == nil || !strings.Contains(err.Error(), "nada foi gravado") ||
				vault.calls != 0 || scenario.secret != "" && strings.Contains(out, scenario.secret) {
				t.Fatalf("senha sem confirmação não pode chegar ao cofre: %v / %q", err, out)
			}
		})
	}
}

func TestSetRequiresTTY(t *testing.T) {
	// Cenário: CRED-SET-003 — Exige terminal seguro para cadastrar credenciais
	// Dado um modo de execução sem terminal, com no-input ou com saída JSON
	// Quando credentials set tentar solicitar uma senha
	// Então deve retornar erro de terminal interativo obrigatório
	// E não deve abrir o formulário nem gravar no cofre

	for _, scenario := range []struct {
		name     string
		flags    []string
		terminal bool
	}{
		// Cenário: Exige terminal interativo para cadastrar credenciais
		{"CI sem terminal", nil, false},
		// Cenário: Impede solicitar senhas no modo sem interação
		{"no input", []string{"--no-input"}, true},
		// Cenário: Impede solicitar senhas no modo JSON
		{"saida JSON", []string{"--json"}, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			vault := &credentialSetupVaultFixture{}
			asked := false

			args := append([]string{"equipe/staging/servidor"}, scenario.flags...)

			out, err := setCredentialForTest(t, vault, scenario.terminal, func() (string, string, error) {
				asked = true
				return "secreto", "secreto", nil
			}, args...)
			if err == nil || !strings.Contains(err.Error(), "terminal interativo") ||
				asked || vault.calls != 0 || strings.Contains(out, "secreto") {
				t.Fatalf("senha não pode ser coletada por CLI sem interação segura: %v / %q", err, out)
			}
		})
	}
}

func TestSetValidatesRefBeforePrompt(t *testing.T) {
	// Cenário: CRED-SET-004 — Rejeita referência inválida antes de pedir senha
	// Dado um nome de referência com travessia de caminho
	// Quando credentials set for solicitado
	// Então deve recusar a referência
	// E não deve solicitar segredo nem acessar o cofre

	vault := &credentialSetupVaultFixture{}
	asked := false

	_, err := setCredentialForTest(t, vault, true, func() (string, string, error) {
		asked = true
		return "senha", "senha", nil
	}, "../segredo")
	if err == nil || asked || vault.calls != 0 {
		t.Fatalf("referência inválida deve ser rejeitada antes da senha: %v", err)
	}
}

func TestSetPreservesCancellation(t *testing.T) {
	// Cenário: CRED-SET-005 — Preserva cancelamento antes de armazenar segredo
	// Dado um formulário de senha que retorna erro de cancelamento
	// Quando credentials set for executado
	// Então deve propagar a causa e não chamar o cofre
	// E não deve anunciar armazenamento

	vault := &credentialSetupVaultFixture{}
	original := errors.New("formulário cancelado pelo operador")

	out, err := setCredentialForTest(t, vault, true,
		func() (string, string, error) { return "", "", original },
		"equipe/staging/servidor")
	if !errors.Is(err, original) || vault.calls != 0 || strings.Contains(out, "Credencial armazenada") {
		t.Fatalf("formulário cancelado não pode registrar sucesso: %v / %q", err, out)
	}
}

func TestSetReportsVaultFailureWithoutLeak(t *testing.T) {
	// Cenário: CRED-SET-006 — Propaga falha do cofre sem anunciar sucesso
	// Dado um formulário confirmado e um cofre indisponível
	// Quando credentials set tentar armazenar a senha
	// Então deve preservar o erro retornado pelo cofre
	// E não deve anunciar sucesso nem revelar a senha

	original := errors.New("cofre indisponível")
	vault := &credentialSetupVaultFixture{err: original}

	out, err := setCredentialForTest(t, vault, true,
		func() (string, string, error) { return "senha-restrita", "senha-restrita", nil },
		"equipe/staging/servidor")
	if !errors.Is(err, original) || vault.calls != 1 ||
		strings.Contains(out, "Credencial armazenada") || strings.Contains(out, "senha-restrita") {
		t.Fatalf("erro de cofre não pode alegar gravação ou revelar senha: %v / %q", err, out)
	}
}

func TestSetPreservesVaultEffectsWhenOutputFails(t *testing.T) {
	// Cenário: Protege o segredo e distingue falhas de saída antes e após a gravação
	// Subteste: "Credentials_·_Set" — Não solicita nem grava segredo quando o cabeçalho falha
	// Subteste: "Credencial_armazenada" — Preserva gravação já realizada quando a confirmação falha

	for _, tc := range []struct {
		fragment string
		calls    int
	}{
		{"Credentials · Set", 0},
		{"Credencial armazenada", 1},
	} {
		t.Run(tc.fragment, func(t *testing.T) {
			const ref, secret = "equipe/dev/user", "senha-ficticia"

			vault := &credentialSetupVaultFixture{}
			prompts := 0
			cmd := newWithDependencies(vault, func() bool { return true }, func() (string, string, error) {
				prompts++
				return secret, secret, nil
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{ref})

			writer := &terminalfixture.RejectedOutput{Fragment: tc.fragment}
			cmd.SetOut(writer)
			cmd.SetErr(io.Discard)

			if err := cmd.Execute(); !errors.Is(err, io.ErrClosedPipe) || !writer.Failed {
				t.Fatalf("falha de saída não propagada: %v", err)
			}

			if vault.calls != tc.calls || prompts != tc.calls || (vault.values[ref] == secret) != (tc.calls == 1) {
				t.Fatalf("efeito inesperado no cofre: chamadas=%d prompts=%d", vault.calls, prompts)
			}
		})
	}
}

func (v *credentialSetupVaultFixture) Set(ctx context.Context, ref, value string) error {
	v.calls++

	if err := ctx.Err(); err != nil {
		return err
	}

	if v.err != nil {
		return v.err
	}

	if v.values == nil {
		v.values = make(map[string]string)
	}

	v.values[ref] = value

	return nil
}

func setCredentialForTest(t *testing.T, v *credentialSetupVaultFixture, interactive bool,
	prompt secretPrompt, args ...string) (string, error) {
	t.Helper()
	t.Setenv("NO_COLOR", "1")

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("no-input", false, "")
	root.PersistentFlags().Bool("json", false, "")
	root.AddCommand(newWithDependencies(v, func() bool { return interactive }, prompt))

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"set"}, args...))
	err := root.Execute()

	return out.String(), err
}
