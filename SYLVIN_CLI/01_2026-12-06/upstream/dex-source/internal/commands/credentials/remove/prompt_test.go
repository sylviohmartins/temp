package remove

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"
)

func TestRemovePromptOnlyAffectsSelectedCredential(t *testing.T) {
	// Cenário: CRED-PROMPT-001 — Confirma ou cancela exclusão sem afetar outras credenciais
	// Dado um formulário de remoção no terminal e credenciais independentes
	// Quando o operador confirmar ou cancelar a referência selecionada
	// Então deve excluir somente após confirmação ou preservar o segredo no cancelamento
	// E não deve modificar outras referências nem exibir senhas

	const ref = "equipe/staging/servidor"

	for _, tc := range []struct {
		name, input string
		approved    bool
	}{
		// Cenário: Exclui somente a credencial escolhida após confirmação
		{"explicit confirmation", "y\n", true},
		// Cenário: Preserva as credenciais quando a exclusão é cancelada
		{"explicit cancellation", "n\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CI", "")
			t.Setenv("TERM", "xterm")
			t.Setenv("NO_COLOR", "1")

			device, err := os.Open(os.DevNull)
			if err != nil {
				t.Skipf("dispositivo de caracteres indisponível: %v", err)
			}

			defer func() {
				if err := device.Close(); err != nil {
					t.Error(err)
				}
			}()

			original := os.Stdin
			os.Stdin = device

			t.Cleanup(func() { os.Stdin = original })

			store := &removalVaultFixture{values: map[string]string{
				ref:                    "senha-que-nao-deve-ser-exibida",
				"equipe/prod/servidor": "segredo-de-outra-equipe",
			}}

			var (
				promptOutput bytes.Buffer
				output       bytes.Buffer
			)

			called := 0
			formFactory := func(value string, confirmed *bool) *huh.Form {
				called++

				if value != ref {
					t.Fatalf("confirmação deve mencionar apenas a credencial solicitada: %q", value)
				}

				return confirmationForm(value, confirmed).
					WithAccessible(true).
					WithInput(strings.NewReader(tc.input)).
					WithOutput(&promptOutput)
			}
			root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
			root.PersistentFlags().Bool("no-input", false, "")
			root.PersistentFlags().Bool("json", false, "")
			root.AddCommand(newWithStoreAndConfirmation(store, formFactory))
			root.SetOut(&output)
			root.SetErr(&output)
			root.SetArgs([]string{"remove", ref})

			err = root.Execute()
			assertRemovalDecision(t, store, ref, tc.approved, err)

			assertRemovalIsolation(t, store, called, output.String()+promptOutput.String())
		})
	}
}

// Um terminal pode encerrar a entrada durante a confirmação (EOF). A falta
// de resposta não pode ser interpretada como permissão para apagar segredos.
func TestRemovePromptPreservesCredentialOnEOF(t *testing.T) {
	// Cenário: CRED-PROMPT-002 — Preserva credencial quando a confirmação é interrompida
	// Dado um terminal que encerra a leitura durante a confirmação
	// Quando a exclusão da referência for solicitada
	// Então deve falhar sem executar a remoção
	// E deve preservar a credencial sem mostrar seu valor

	t.Setenv("CI", "")
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "1")

	device, err := os.Open(os.DevNull)
	if err != nil {
		t.Skipf("dispositivo de caracteres indisponível: %v", err)
	}

	defer func() {
		if err := device.Close(); err != nil {
			t.Error(err)
		}
	}()

	original := os.Stdin
	os.Stdin = device

	t.Cleanup(func() { os.Stdin = original })

	const ref = "equipe/staging/servidor"

	store := &removalVaultFixture{values: map[string]string{ref: "segredo-preservado"}}

	var output bytes.Buffer

	build := func(value string, confirmed *bool) *huh.Form {
		if value != ref {
			t.Fatalf("somente a credencial informada pode ser confirmada: %s", value)
		}

		return confirmationForm(value, confirmed).
			WithAccessible(true).
			WithInput(strings.NewReader("")).
			WithOutput(&output)
	}
	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("no-input", false, "")
	root.PersistentFlags().Bool("json", false, "")
	root.AddCommand(newWithStoreAndConfirmation(store, build))
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"remove", ref})

	err = root.Execute()
	if err == nil || store.calls != 0 || store.values[ref] != "segredo-preservado" {
		t.Fatalf("entrada interrompida deve propagar erro e manter o segredo: %v / chamadas=%d", err, store.calls)
	}

	if strings.Contains(output.String(), "segredo-preservado") {
		t.Fatal("a credencial não pode aparecer no formulário ou na saída do comando")
	}
}

func assertRemovalDecision(t *testing.T, store *removalVaultFixture, ref string, approved bool, err error) {
	t.Helper()

	if approved {
		if err != nil || store.calls != 1 {
			t.Fatalf("aprovação deve remover exatamente uma referência: %v / %d", err, store.calls)
		}

		if _, exists := store.values[ref]; exists {
			t.Fatal("credencial confirmada permaneceu no cofre")
		}
	} else {
		if err == nil || !strings.Contains(err.Error(), "operação cancelada") ||
			store.calls != 0 || store.values[ref] == "" {
			t.Fatalf("cancelamento deve preservar a credencial: %v / %d", err, store.calls)
		}
	}
}

func assertRemovalIsolation(t *testing.T, store *removalVaultFixture, called int, output string) {
	t.Helper()

	if called != 1 {
		t.Fatalf("a decisão deve ser solicitada somente uma vez: %d", called)
	}

	if store.values["equipe/prod/servidor"] != "segredo-de-outra-equipe" ||
		strings.Contains(output, "senha-que-nao-deve-ser-exibida") ||
		strings.Contains(output, "segredo-de-outra-equipe") {
		t.Fatal("outras credenciais não podem ser alteradas nem exibidas")
	}
}
