package kit

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"
)

func TestAccessibleNavigationRunsSelectedSubcommand(t *testing.T) {
	// Cenário: KIT-MENU-001 — Executa somente a opção confirmada no menu acessível
	// Dado um namespace com duas ações distintas e um seletor acessível
	// Quando a opção de listagem for confirmada
	// Então deve executar apenas a ação selecionada
	// E deve manter a opção de coleta sem execução

	t.Setenv("CI", "true")
	root := commandWithGlobalOptions(t)
	namespace := &cobra.Command{Use: "logs", Short: "Operações de logs"}
	root.AddCommand(namespace)

	selected := 0

	namespace.AddCommand(
		&cobra.Command{Use: "list", RunE: func(*cobra.Command, []string) error { selected++; return nil }},
		&cobra.Command{Use: "get", RunE: func(*cobra.Command, []string) error {
			t.Fatal("coleta não foi selecionada, logo não pode ser iniciada")
			return nil
		}},
	)

	var transcript bytes.Buffer

	err := dispatchSelectionWith(namespace, "Qual operação?", true,
		func(title string, options []huh.Option[string], choice *string) error {
			return selectionForm(title, options, choice).
				WithAccessible(true).
				WithInput(strings.NewReader("1\n")).
				WithOutput(&transcript).
				Run()
		},
		huh.NewOption("Listar logs", "list"),
		huh.NewOption("Coletar logs", "get"),
	)
	if err != nil || selected != 1 || !strings.Contains(transcript.String(), "Qual operação?") {
		t.Fatalf("menu deve executar só a seleção autorizada: %v / execuções=%d / formulário=%s", err, selected, transcript.String())
	}
}

func TestCanceledNavigationSkipsCommands(t *testing.T) {
	// Cenário: KIT-MENU-002 — Não executa ação após cancelamento ou lista vazia
	// Dado um menu cancelado ou sem ações disponíveis
	// Quando a seleção de comando for solicitada
	// Então deve retornar a causa correspondente
	// E não deve executar nenhum comando

	root := commandWithGlobalOptions(t)
	called := 0

	root.AddCommand(&cobra.Command{Use: "logs", RunE: func(*cobra.Command, []string) error {
		called++
		return nil
	}})

	reason := errors.New("navegação cancelada")

	cases := []struct {
		name    string
		options []huh.Option[string]
		ask     func(string, []huh.Option[string], *string) error
		want    error
	}{
		// Cenário: Informa ausência de ações sem abrir formulário
		{"sem comandos para escolher", nil, func(string, []huh.Option[string], *string) error {
			t.Fatal("formulário vazio não pode ser apresentado")
			return nil
		}, nil},
		// Cenário: Preserva cancelamento do operador sem executar comando
		{"operador cancelou", []huh.Option[string]{huh.NewOption("Consultar logs", "logs")},
			func(string, []huh.Option[string], *string) error { return reason }, reason},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := dispatchSelectionWith(root, "Operação", true, tc.ask, tc.options...)
			if err == nil || called != 0 {
				t.Fatalf("sem escolha válida não pode executar comando: %v / %d", err, called)
			}

			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("cancelamento deve preservar a causa original: %v", err)
			}

			if tc.want == nil && !strings.Contains(err.Error(), "nenhuma ação disponível") {
				t.Fatalf("menu vazio precisa orientar o operador: %v", err)
			}
		})
	}
}

func TestNonInteractiveNavigationShowsHelp(t *testing.T) {
	// Cenário: KIT-MENU-003 — Exibe ajuda sem invocar seleção em no-input
	// Dado um namespace em modo no-input com seletor disponibilizado
	// Quando a navegação for solicitada
	// Então deve exibir ajuda informativa
	// E não deve chamar o formulário

	root := commandWithGlobalOptions(t)
	if err := root.PersistentFlags().Set("no-input", "true"); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	root.SetOut(&output)

	asked := false

	err := dispatchSelectionWith(root, "Operação", true,
		func(string, []huh.Option[string], *string) error {
			asked = true
			return nil
		}, huh.NewOption("Logs", "logs"))
	if err != nil || asked || !strings.Contains(output.String(), root.Short) {
		t.Fatalf("--no-input deve apresentar ajuda sem perguntar: %v / perguntou=%t / %s", err, asked, output.String())
	}
}

func TestJSONNamespaceMenuRequiresSubcommand(t *testing.T) {
	// Cenário: KIT-MENU-004 — Exige subcomando explícito em modo JSON
	// Dado um namespace com saída JSON e sem subcomando selecionado
	// Quando o menu de ações for solicitado
	// Então deve retornar erro de subcomando obrigatório
	// E não deve perguntar nem imprimir resposta textual

	root := &cobra.Command{Use: "dex"}
	root.PersistentFlags().Bool("json", true, "")
	root.PersistentFlags().Bool("no-input", false, "")

	command := &cobra.Command{Use: "logs"}
	root.AddCommand(command)

	var output bytes.Buffer
	root.SetOut(&output)

	asked := 0

	err := dispatchSelectionWith(command, "Escolher", true,
		func(_ string, _ []huh.Option[string], _ *string) error {
			asked++
			return nil
		}, huh.NewOption("Consultar", "list"))
	if err == nil || !strings.Contains(err.Error(), "subcomando") || asked != 0 || output.Len() != 0 {
		t.Fatalf("--json exige comando explícito sem formulário nem texto: erro=%v, perguntas=%d, saída=%q", err, asked, output.String())
	}
}

func TestNonInteractiveMenuShowsHelp(t *testing.T) {
	// Cenário: KIT-MENU-005 — Mantém ajuda no modo no-input sem JSON
	// Dado um namespace em no-input com saída textual
	// Quando a seleção de ação for solicitada
	// Então deve mostrar a ajuda sem abrir menu interativo

	root := &cobra.Command{Use: "dex"}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("no-input", true, "")

	command := &cobra.Command{Use: "logs", Short: "Consulta arquivos"}
	root.AddCommand(command)

	var output bytes.Buffer
	root.SetOut(&output)

	if err := dispatchSelectionWith(command, "Escolher", true, nil); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(output.String(), "Consulta arquivos") {
		t.Fatalf("--no-input sem --json continua usando ajuda: %q", output.String())
	}
}

func TestNamespaceMenuRunsOnlySelectedCommand(t *testing.T) {
	// Cenário: KIT-MENU-006 — Despacha somente o subcomando selecionado
	// Dado um namespace com ações get, list e search
	// Quando a ação get for selecionada
	// Então deve executar exatamente a ação escolhida

	root := &cobra.Command{Use: "dex"}
	namespace := &cobra.Command{Use: "logs"}
	root.AddCommand(namespace)

	checked := 0

	for _, name := range []string{"get", "list", "search"} {
		value := name
		namespace.AddCommand(&cobra.Command{Use: name, RunE: func(*cobra.Command, []string) error {
			if value != "get" {
				t.Fatalf("menu executou comando inesperado: %s", value)
			}

			checked++

			return nil
		}})
	}

	if err := dispatchSelectedCommand(namespace, "get"); err != nil || checked != 1 {
		t.Fatalf("menu deve executar exatamente o subcomando escolhido: %v / %d", err, checked)
	}
}

func TestNamespaceMenuPropagatesCommandError(t *testing.T) {
	// Cenário: KIT-MENU-007 — Propaga erro da ação escolhida sem executar alternativa
	// Dado um subcomando cuja execução falha por acesso remoto
	// Quando a ação for despachada
	// Então deve preservar a causa do erro

	root := &cobra.Command{Use: "dex"}
	namespace := &cobra.Command{Use: "logs"}
	root.AddCommand(namespace)

	cause := errors.New("servidor SFTP não autorizado")

	namespace.AddCommand(&cobra.Command{Use: "get", RunE: func(*cobra.Command, []string) error { return cause }})

	if err := dispatchSelectedCommand(namespace, "get"); !errors.Is(err, cause) {
		t.Fatalf("falha da operação deve ser preservada: %v", err)
	}
}

func TestNamespaceMenuPropagatesCancellation(t *testing.T) {
	// Cenário: KIT-MENU-008 — Propaga contexto cancelado para ação selecionada
	// Dado um namespace com contexto previamente cancelado
	// Quando o subcomando for executado
	// Então deve receber o contexto herdado
	// E deve propagar context.Canceled

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	namespace := &cobra.Command{Use: "logs"}
	namespace.SetContext(ctx)

	invoked := false

	namespace.AddCommand(&cobra.Command{Use: "search", RunE: func(cmd *cobra.Command, _ []string) error {
		invoked = true

		if cmd.Context() != ctx {
			t.Fatalf("subcomando não herdou contexto: %v", cmd.Context())
		}

		return cmd.Context().Err()
	}})

	err := dispatchSelectedCommand(namespace, "search")
	if !invoked || !errors.Is(err, context.Canceled) {
		t.Fatalf("menu deve preservar cancelamento até a operação: executado=%t erro=%v", invoked, err)
	}
}

// Uma opção que deixou de existir no namespace não pode executar outra
// operação nem encerrar silenciosamente com sucesso ou exibir ajuda como fallback.
func TestNamespaceMenuRejectsRemovedAction(t *testing.T) {
	// Cenário: KIT-MENU-009 — Recusa opção removida sem executar outra ação
	// Dado um namespace que não contém a opção anteriormente selecionada
	// Quando essa opção for despachada
	// Então deve devolver erro de ação desconhecida
	// E não deve executar outra ação nem tratar o erro como pedido de ajuda

	root := &cobra.Command{Use: "dex"}
	namespace := &cobra.Command{Use: "logs"}
	root.AddCommand(namespace)

	executed := 0

	namespace.AddCommand(&cobra.Command{Use: "list", RunE: func(*cobra.Command, []string) error {
		executed++
		return nil
	}})

	var output bytes.Buffer
	root.SetOut(&output)

	err := dispatchSelectedCommand(namespace, "get")
	if err == nil || !strings.Contains(err.Error(), "opção de menu desconhecida") || executed != 0 {
		t.Fatalf("ação removida deve falhar sem executar outro comando: %v / execuções=%d", err, executed)
	}

	if help := output.String(); help != "" {
		t.Fatalf("ação removida não pode ser tratada como ajuda solicitada: %q", help)
	}
}

func TestEmptyMenuRejectsInteractiveSelection(t *testing.T) {
	// Cenário: KIT-MENU-010 — Recusa abrir menu interativo vazio
	// Dado um namespace sem opções de ação em terminal
	// Quando a seleção interativa for solicitada
	// Então deve devolver erro de ausência de ações disponíveis

	t.Setenv("CI", "")
	t.Setenv("TERM", "xterm-256color")

	device, err := os.Open(os.DevNull)
	if err != nil {
		t.Skipf("dispositivo de caracteres indisponível: %v", err)
	}

	t.Cleanup(func() {
		if err := device.Close(); err != nil {
			t.Error(err)
		}
	})

	before := os.Stdin
	os.Stdin = device

	t.Cleanup(func() { os.Stdin = before })

	root := &cobra.Command{Use: "dex"}
	root.PersistentFlags().Bool("no-input", false, "")

	command := &cobra.Command{Use: "operacoes"}
	root.AddCommand(command)

	if !Interactive() {
		t.Skip("ambiente sem suporte a entrada de terminal")
	}

	err = DispatchSelection(command, "Ação")
	if err == nil || !strings.Contains(err.Error(), "nenhuma ação disponível") {
		t.Fatalf("não deve abrir menu sem ações configuradas: %v", err)
	}
}

func TestCIMenuShowsHelpWithoutPrompt(t *testing.T) {
	// Cenário: KIT-MENU-011 — Exibe ajuda em CI sem solicitar entrada
	// Dado um ambiente CI com interação desativada
	// Quando o dispatcher de seleção for executado
	// Então deve apresentar a ajuda da operação
	// E não deve abrir formulário

	t.Setenv("CI", "true")

	root := &cobra.Command{Use: "dex"}
	root.PersistentFlags().Bool("no-input", true, "")

	command := &cobra.Command{Use: "operacoes", Short: "Operações disponíveis"}
	root.AddCommand(command)

	var output bytes.Buffer
	root.SetOut(&output)

	if err := DispatchSelection(command, "Ação"); err != nil {
		t.Fatalf("automação sem pergunta deve exibir ajuda: %v", err)
	}

	if strings.TrimSpace(output.String()) != "Operações disponíveis" {
		t.Fatalf("ajuda de operação deve ser exibida sem abrir formulário: %q", output.String())
	}
}

func TestNamespaceMenuShowsSubcommandHelp(t *testing.T) {
	// Cenário: Mostra ajuda ao escolher subcomando sem executor
	root := &cobra.Command{Use: "dex"}
	namespace := &cobra.Command{Use: "logs"}
	root.AddCommand(namespace)
	namespace.AddCommand(&cobra.Command{Use: "tutorial", Short: "Como investigar logs"})

	var out bytes.Buffer
	root.SetOut(&out)

	if err := dispatchSelectedCommand(namespace, "tutorial"); err != nil || !strings.Contains(out.String(), "Como investigar logs") {
		t.Fatalf("comando sem RunE deve apresentar ajuda, não executar código: %v / %s", err, out.String())
	}
}

// Um item do menu sem executor representa uma consulta de ajuda, não uma
// operação. A navegação precisa apresentar a orientação sem causar panic.
func TestNamespaceMenuShowsHelpWithoutExecutor(t *testing.T) {
	// Cenário: Orienta o operador sem executar ação ausente
	root := &cobra.Command{Use: "dex"}
	namespace := &cobra.Command{Use: "logs"}
	action := &cobra.Command{Use: "referencia", Short: "Consulta as opções de logs"}

	root.AddCommand(namespace)
	namespace.AddCommand(action)

	var output bytes.Buffer
	root.SetOut(&output)

	if err := dispatchSelectedCommand(namespace, "referencia"); err != nil {
		t.Fatalf("ação sem executor deve exibir a ajuda: %v", err)
	}

	if !strings.Contains(output.String(), "Consulta as opções de logs") {
		t.Fatalf("ajuda deve orientar o operador: %s", output.String())
	}

	if action.Context() == nil {
		t.Fatal("o item selecionado deve receber contexto mesmo sem executor")
	}
}

func TestNamespaceMenuSuppliesDefaultContext(t *testing.T) {
	// Cenário: Fornece contexto válido ao subcomando selecionado
	namespace := &cobra.Command{Use: "logs"}
	namespace.AddCommand(&cobra.Command{Use: "search", RunE: func(cmd *cobra.Command, _ []string) error {
		if cmd.Context() == nil {
			t.Fatal("subcomando selecionado não pode receber contexto nil")
		}

		return nil
	}})

	if err := dispatchSelectedCommand(namespace, "search"); err != nil {
		t.Fatal(err)
	}
}

func TestLogsCommandRejectsInvalidFormat(t *testing.T) {
	// Cenário: Recusa formatos de saída não suportados
	for _, format := range []string{"xml", "yaml", "html", "shell"} {
		if err := ValidateFormat(format); err == nil {
			t.Fatalf("formato %q não está no contrato da CLI", format)
		}
	}
}
