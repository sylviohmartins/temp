package kit

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestAutomationSelectionShowsHelpWithoutExecution(t *testing.T) {
	// Cenário: KIT-RUNTIME-001 — Não executa ação durante navegação automatizada
	// Dado um processo CI com um comando que possui executor
	// Quando a seleção interativa for requisitada
	// Então deve exibir a ajuda sem chamar o executor
	// E não deve habilitar interação

	t.Setenv("CI", "true")
	root := commandWithGlobalOptions(t)

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)

	called := false

	root.AddCommand(&cobra.Command{
		Use:   "acoes",
		Short: "Operações disponíveis",
		RunE: func(*cobra.Command, []string) error {
			called = true
			return nil
		},
	})

	if err := DispatchSelection(root, "Escolha uma ação"); err != nil {
		t.Fatalf("execução não interativa deve exibir ajuda: %v", err)
	}

	if called {
		t.Fatal("a apresentação de ajuda não pode disparar uma ação")
	}

	if !strings.Contains(out.String(), "dex") {
		t.Fatalf("saída deve informar os comandos disponíveis: %q", out.String())
	}

	if Interactive() {
		t.Fatal("ambiente de CI não deve solicitar entrada interativa")
	}
}

func TestGlobalFlagsControlNonInteractiveExecution(t *testing.T) {
	// Cenário: Respeita as opções globais JSON e sem interação
	root := commandWithGlobalOptions(t)
	if JSONEnabled(root) || NoInput(root) {
		t.Fatal("opções globais não devem ser ativadas por padrão")
	}

	if err := root.PersistentFlags().Set("json", "true"); err != nil {
		t.Fatal(err)
	}

	if err := root.PersistentFlags().Set("no-input", "true"); err != nil {
		t.Fatal(err)
	}

	if !JSONEnabled(root) || !NoInput(root) {
		t.Fatal("as opções globais devem ser respeitadas pelos comandos")
	}
}

func TestOptionalGlobalFlagsPreserveDefaults(t *testing.T) {
	// Cenário: Preserva valores padrão de comandos isolados sem opções globais

	root := &cobra.Command{Use: "dex"}
	if JSONEnabled(root) || NoInput(root) || Verbose(root) || ContextSelection(root) != "" {
		t.Fatal("opções ausentes devem manter o padrão")
	}

	root.PersistentFlags().Bool("verbose", true, "")
	root.PersistentFlags().String("context", "org/projeto/dev", "")

	child := &cobra.Command{Use: "child"}
	root.AddCommand(child)

	if !Verbose(child) || ContextSelection(child) != "org/projeto/dev" {
		t.Fatal("opções globais devem ser herdadas")
	}
}

func commandWithGlobalOptions(t *testing.T) *cobra.Command {
	t.Helper()

	cmd := &cobra.Command{Use: "dex", Short: "Ferramenta de engenharia de software"}
	cmd.PersistentFlags().String("context", "", "Contexto selecionado")
	cmd.PersistentFlags().Bool("no-input", false, "Executa sem interação")
	cmd.PersistentFlags().Bool("json", false, "Saída estruturada")

	return cmd
}
