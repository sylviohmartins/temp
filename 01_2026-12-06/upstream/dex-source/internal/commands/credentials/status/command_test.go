package status

import (
	"bytes"
	"context"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"dex/internal/providers/keyring"
)

type credentialStatusVaultFixture struct {
	values map[string]string
	err    error
	calls  int
}

func TestStatusJSONHidesSecret(t *testing.T) {
	// Cenário: CRED-STATUS-001 — Informa existência de credencial sem expor valor
	// Dado um cofre contendo uma referência com senha conhecida
	// Quando credentials status consultar a referência em JSON
	// Então deve retornar stored true e o identificador correspondente
	// E não deve incluir o segredo na resposta

	const ref, secret = "equipe/staging/servico", "senha-privada-de-testes"

	vault := &credentialStatusVaultFixture{values: map[string]string{ref: secret}}

	output, err := queryCredentialForTest(t, vault, ref, "--json")
	if err != nil {
		t.Fatal(err)
	}

	var result struct {
		Ref    string `json:"ref"`
		Stored bool   `json:"stored"`
	}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatal(err)
	}

	if result.Ref != ref || !result.Stored || strings.Contains(output, secret) || vault.calls != 1 {
		t.Fatalf("consulta deve informar existência sem expor o segredo: %s", output)
	}
}

func TestStatusReportsMissingCredential(t *testing.T) {
	// Cenário: CRED-STATUS-002 — Distingue ausência de credencial de erro de consulta
	// Dado um cofre sem a referência solicitada
	// Quando credentials status for consultado em texto ou JSON
	// Então deve comunicar ausência sem erro
	// E no JSON deve retornar stored false

	vault := &credentialStatusVaultFixture{}

	for _, jsonMode := range []bool{false, true} {
		args := []string{"equipe/staging/ausente"}
		if jsonMode {
			args = append(args, "--json")
		}

		output, err := queryCredentialForTest(t, vault, args...)
		if err != nil {
			t.Fatal(err)
		}

		if jsonMode {
			var result struct {
				Stored bool `json:"stored"`
			}
			if err := json.Unmarshal([]byte(output), &result); err != nil || result.Stored {
				t.Fatalf("credencial ausente deve retornar stored=false: %q / %v", output, err)
			}
		} else if !strings.Contains(output, "Credencial não encontrada") {
			t.Fatalf("ausência deve ser comunicada no terminal: %s", output)
		}
	}
}

func TestStatusTerminalHidesSecret(t *testing.T) {
	// Cenário: CRED-STATUS-005 — Exibe disponibilidade da credencial sem revelar valor
	// Dado um cofre que contém senha de uma referência conhecida
	// Quando credentials status for executado em texto
	// Então deve mostrar a referência disponível
	// E não deve apresentar o valor da senha

	vault := &credentialStatusVaultFixture{values: map[string]string{"equipe/prod/user": "senha-ficticia"}}

	output, err := queryCredentialForTest(t, vault, "equipe/prod/user")
	if err != nil || !strings.Contains(output, "Credencial disponível: equipe/prod/user") ||
		strings.Contains(output, "senha-ficticia") {
		t.Fatalf("valor secreto nunca pode aparecer na saída: %v / %q", err, output)
	}
}

func TestStatusPropagatesVaultFailure(t *testing.T) {
	// Cenário: CRED-STATUS-003 — Propaga indisponibilidade sem informar estado falso
	// Dado um cofre que retorna ErrUnavailable
	// Quando credentials status consultar uma credencial
	// Então deve propagar indisponibilidade
	// E não deve produzir resposta stored como se a consulta tivesse terminado

	vault := &credentialStatusVaultFixture{err: keyring.ErrUnavailable}

	output, err := queryCredentialForTest(t, vault, "equipe/dev/user", "--json")
	if !errors.Is(err, keyring.ErrUnavailable) || strings.Contains(output, "stored") {
		t.Fatalf("falha de cofre não pode ser traduzida para credencial ausente: %v / %q", err, output)
	}
}

func TestStatusValidatesRefBeforeVault(t *testing.T) {
	// Cenário: CRED-STATUS-004 — Recusa referência inválida antes de consultar cofre
	// Dado um identificador de credencial com travessia de caminho
	// Quando credentials status for executado
	// Então deve rejeitar a referência
	// E não deve consultar o cofre

	vault := &credentialStatusVaultFixture{}

	_, err := queryCredentialForTest(t, vault, "../segredo", "--json")
	if err == nil || vault.calls != 0 {
		t.Fatalf("referência inválida não deve consultar cofre: %v", err)
	}
}

func TestStatusPropagatesOutputFailureWithoutRetry(t *testing.T) {
	// Cenário: Não repete a consulta nem declara sucesso após falha de apresentação
	// Subteste: "Credentials_·_Status" — Não repete consulta quando o cabeçalho falha
	// Subteste: "Credencial_disponível" — Propaga falha ao apresentar credencial disponível sem repetir consulta
	// Subteste: "Credencial_não_encontrada" — Propaga falha ao apresentar credencial ausente sem repetir consulta

	for _, tc := range []struct {
		fragment string
		present  bool
	}{
		{"Credentials · Status", true},
		{"Credencial disponível", true},
		{"Credencial não encontrada", false},
	} {
		t.Run(tc.fragment, func(t *testing.T) {
			const ref = "equipe/dev/user"

			vault := &credentialStatusVaultFixture{values: map[string]string{}}
			if tc.present {
				vault.values[ref] = "senha-ficticia"
			}

			cmd := newWithStore(vault)
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{ref})

			writer := &terminalfixture.RejectedOutput{Fragment: tc.fragment}
			cmd.SetOut(writer)
			cmd.SetErr(io.Discard)

			if err := cmd.Execute(); !errors.Is(err, io.ErrClosedPipe) || !writer.Failed || writer.AfterFailure != 0 || vault.calls != 1 {
				t.Fatalf("falha não preservada ou consulta repetida: %v / %d", err, vault.calls)
			}
		})
	}
}

func (v *credentialStatusVaultFixture) Get(ctx context.Context, ref string) (string, error) {
	v.calls++

	if err := ctx.Err(); err != nil {
		return "", err
	}

	if v.err != nil {
		return "", v.err
	}

	if value, ok := v.values[ref]; ok {
		return value, nil
	}

	return "", keyring.ErrNotFound
}

func queryCredentialForTest(t *testing.T, v *credentialStatusVaultFixture, flags ...string) (string, error) {
	t.Helper()
	t.Setenv("NO_COLOR", "1")

	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("no-input", false, "")
	root.AddCommand(newWithStore(v))

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs(append([]string{"status"}, flags...))
	err := root.Execute()

	return output.String(), err
}
