package remove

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

type removalVaultFixture struct {
	values map[string]string
	err    error
	calls  int
}

func TestRemoveOnlySelectedCredential(t *testing.T) {
	// Cenário: CRED-REMOVE-001 — Remove somente a referência autorizada
	// Dado um cofre com credenciais de referências diferentes
	// Quando credentials remove receber confirmação explícita
	// Então deve excluir somente a referência escolhida
	// E deve preservar as demais sem revelar segredos no JSON

	const ref, secret = "equipe/staging/servidor", "senha-somente-para-teste"

	vault := &removalVaultFixture{values: map[string]string{
		ref:                    secret,
		"equipe/prod/servidor": "outra-senha",
	}}

	output, err := removeCredentialForTest(t, vault, ref, "--yes", "--json", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	var response struct {
		Ref     string `json:"ref"`
		Removed bool   `json:"removed"`
	}
	if err := json.Unmarshal([]byte(output), &response); err != nil {
		t.Fatal(err)
	}

	if response.Ref != ref || !response.Removed ||
		vault.calls != 1 || vault.values[ref] != "" ||
		vault.values["equipe/prod/servidor"] != "outra-senha" ||
		strings.Contains(output, secret) {
		t.Fatalf("remoção deve preservar outras credenciais e ocultar segredos: %v / %q", vault.values, output)
	}
}

func TestRemoveRequiresApprovalWithoutTTY(t *testing.T) {
	// Cenário: CRED-REMOVE-002 — Exige aprovação explícita para remoção sem terminal
	// Dado um modo não interativo sem confirmação yes
	// Quando a exclusão da credencial for solicitada
	// Então deve exigir aprovação explícita
	// E não deve apagar o segredo nem chamar o cofre para removê-lo

	vault := &removalVaultFixture{values: map[string]string{"equipe/dev/user": "senha"}}

	_, err := removeCredentialForTest(t, vault, "equipe/dev/user", "--no-input")
	if err == nil || !strings.Contains(err.Error(), "--yes") ||
		vault.calls != 0 || vault.values["equipe/dev/user"] != "senha" {
		t.Fatalf("sem autorização, o segredo deve permanecer no cofre: %v", err)
	}
}

func TestRemoveReportsVaultFailure(t *testing.T) {
	// Cenário: CRED-REMOVE-003 — Mantém credencial após falha de exclusão no cofre
	// Dado um cofre indisponível que ainda mantém a referência
	// Quando credentials remove tentar a exclusão autorizada
	// Então deve propagar o erro do cofre
	// E não deve alterar a credencial nem declarar remoção

	vault := &removalVaultFixture{values: map[string]string{"equipe/dev/user": "senha"}, err: keyring.ErrUnavailable}

	output, err := removeCredentialForTest(t, vault, "equipe/dev/user", "--yes", "--json")
	if !errors.Is(err, keyring.ErrUnavailable) || strings.Contains(output, "removed") ||
		vault.values["equipe/dev/user"] != "senha" {
		t.Fatalf("erro de infraestrutura deve preservar o segredo: %v / %q", err, output)
	}
}

func TestRemoveReportsMissingCredential(t *testing.T) {
	// Cenário: CRED-REMOVE-004 — Não simula exclusão de credencial ausente
	// Dado um cofre sem a referência solicitada
	// Quando credentials remove executar a operação confirmada
	// Então deve retornar ErrNotFound
	// E não deve publicar removed como resultado

	vault := &removalVaultFixture{values: map[string]string{}}

	output, err := removeCredentialForTest(t, vault, "equipe/dev/user", "--yes", "--json")
	if !errors.Is(err, keyring.ErrNotFound) || strings.Contains(output, "removed") {
		t.Fatalf("remoção de segredo inexistente não pode alegar sucesso: %v / %q", err, output)
	}
}

func TestRemoveOutputHidesSecret(t *testing.T) {
	// Cenário: CRED-REMOVE-006 — Confirma remoção em texto sem revelar segredo
	// Dado um cofre com uma credencial conhecida
	// Quando credentials remove for confirmado em texto
	// Então deve informar a referência removida
	// E não deve exibir a senha armazenada

	vault := &removalVaultFixture{values: map[string]string{"equipe/dev/user": "senha-interna"}}

	output, err := removeCredentialForTest(t, vault, "equipe/dev/user", "--yes")
	if err != nil || !strings.Contains(output, "Referência removida do cofre: equipe/dev/user") ||
		strings.Contains(output, "senha-interna") {
		t.Fatalf("saída textual deve relatar exclusão sem expor o segredo: %v / %q", err, output)
	}
}

func TestRemoveValidatesRefBeforeVault(t *testing.T) {
	// Cenário: CRED-REMOVE-005 — Recusa referência inválida antes da exclusão
	// Dado um identificador de credencial com travessia de caminho
	// Quando credentials remove for executado
	// Então deve rejeitar a referência
	// E não deve chamar a operação de remoção do cofre

	vault := &removalVaultFixture{}

	_, err := removeCredentialForTest(t, vault, "../invalida", "--yes")
	if err == nil || vault.calls != 0 {
		t.Fatalf("referência inválida não pode chegar ao cofre: %v", err)
	}
}

func TestRemovePreservesDeletionWhenOutputFails(t *testing.T) {
	// Cenário: Mantém remoção confirmada mesmo quando não pode exibir o resultado

	const ref = "equipe/dev/user"

	vault := &removalVaultFixture{values: map[string]string{ref: "senha-ficticia", "equipe/dev/other": "outra"}}
	cmd := newWithStore(vault)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{ref, "--yes"})

	writer := &terminalfixture.RejectedOutput{Fragment: "Referência removida"}
	cmd.SetOut(writer)
	cmd.SetErr(io.Discard)

	if err := cmd.Execute(); !errors.Is(err, io.ErrClosedPipe) || !writer.Failed {
		t.Fatalf("falha de saída não propagada: %v", err)
	}

	if _, exists := vault.values[ref]; exists || vault.calls != 1 || vault.values["equipe/dev/other"] != "outra" {
		t.Fatal("remoção confirmada não foi preservada ou atingiu outra referência")
	}
}

func (v *removalVaultFixture) Delete(ctx context.Context, ref string) error {
	v.calls++

	if err := ctx.Err(); err != nil {
		return err
	}

	if v.err != nil {
		return v.err
	}

	if _, exists := v.values[ref]; !exists {
		return keyring.ErrNotFound
	}

	delete(v.values, ref)

	return nil
}

func removeCredentialForTest(t *testing.T, vault *removalVaultFixture, args ...string) (string, error) {
	t.Helper()
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("no-input", false, "")
	root.AddCommand(newWithStore(vault))

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"remove"}, args...))
	err := root.Execute()

	return out.String(), err
}
