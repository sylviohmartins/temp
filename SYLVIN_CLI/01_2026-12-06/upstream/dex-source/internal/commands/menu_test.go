package commands

import (
	"bytes"
	"context"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"dex/internal/commands/logs/shared/testdata/testfixture"
	"github.com/spf13/cobra"
)

func TestMenuAccessibleSelectsNamespace(t *testing.T) {
	// Cenário: CLI-MENU-001 — Executa somente namespace escolhido no menu acessível
	// Dado um menu principal com namespaces e seletor acessível
	// Quando o operador selecionar logs
	// Então deve executar apenas a ação selecionada e apresentar o cabeçalho

	t.Setenv("CI", "true")

	root := &cobra.Command{Use: "dex", Version: "0.0.1"}
	root.Flags().Bool("no-input", false, "")

	calls := 0

	root.AddCommand(&cobra.Command{
		Use: "logs", Short: "Operações com logs",
		RunE: func(*cobra.Command, []string) error { calls++; return nil },
	})

	var displayed, formOutput bytes.Buffer
	root.SetOut(&displayed)

	err := runRootAction(root, nil, true, func(selected *string) error {
		return rootActionForm(selected).
			WithAccessible(true).
			WithInput(strings.NewReader("1\n")).
			WithOutput(&formOutput).
			Run()
	})
	if err != nil || calls != 1 || !strings.Contains(formOutput.String(), "Logs") ||
		!strings.Contains(displayed.String(), "Dex") {
		t.Fatalf("seleção acessível deve executar somente o namespace escolhido: %v / execuções=%d / cabeçalho=%q / formulário=%q",
			err, calls, displayed.String(), formOutput.String())
	}
}

func TestMenuCancellationSkipsExecution(t *testing.T) {
	// Cenário: CLI-MENU-002 — Não executa comando quando menu é cancelado
	// Dado um menu cuja seleção retorna cancelamento
	// Quando o operador desistir da escolha
	// Então deve preservar a causa sem executar qualquer namespace

	root := &cobra.Command{Use: "dex"}
	root.Flags().Bool("no-input", false, "")

	calls := 0

	root.AddCommand(&cobra.Command{
		Use: "logs", RunE: func(*cobra.Command, []string) error { calls++; return nil },
	})

	var output bytes.Buffer
	root.SetOut(&output)

	cause := errors.New("operador cancelou o menu principal")

	err := runRootAction(root, nil, true, func(*string) error { return cause })
	if !errors.Is(err, cause) || calls != 0 {
		t.Fatalf("cancelamento não pode executar ação padrão: %v / execuções=%d", err, calls)
	}
}

func TestMenuNoInputShowsHelp(t *testing.T) {
	// Cenário: CLI-MENU-003 — Exibe ajuda sem abrir formulário em no-input
	// Dado um comando-raiz em modo no-input
	// Quando a navegação principal for solicitada
	// Então deve apresentar a ajuda sem construir formulário

	root := &cobra.Command{Use: "dex", Short: "Ferramentas de engenharia"}
	root.Flags().Bool("no-input", true, "")

	var output bytes.Buffer
	root.SetOut(&output)

	prompted := false

	err := runRootAction(root, nil, true, func(*string) error {
		prompted = true
		return nil
	})
	if err != nil || prompted || !strings.Contains(output.String(), "Ferramentas de engenharia") {
		t.Fatalf("--no-input deve mostrar ajuda sem abrir formulário: %v / %t / %s", err, prompted, output.String())
	}
}

// A execução por menu precisa transportar o mesmo contexto que o Cobra
// entrega a comandos invocados diretamente pela linha de comando.
func TestMenuPropagatesCancellation(t *testing.T) {
	// Cenário: CLI-MENU-004 — Propaga contexto cancelado ao namespace escolhido
	// Dado um comando-raiz com contexto já cancelado
	// Quando um namespace for despachado
	// Então deve receber o mesmo contexto e retornar context.Canceled

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	root := &cobra.Command{Use: "dex"}
	root.SetContext(ctx)

	var received context.Context

	logs := &cobra.Command{Use: "logs", RunE: func(cmd *cobra.Command, _ []string) error {
		received = cmd.Context()
		return received.Err()
	}}
	root.AddCommand(logs)

	err := dispatchRootAction(root, "logs")
	if !errors.Is(err, context.Canceled) || received != ctx {
		t.Fatalf("namespace selecionado deve herdar cancelamento: contexto=%v erro=%v", received, err)
	}
}

func TestMenuProvidesNonNilContext(t *testing.T) {
	// Cenário: CLI-MENU-005 — Fornece contexto válido sem configuração explícita
	// Dado um comando-raiz sem contexto atribuído pelo chamador
	// Quando o namespace escolhido for executado
	// Então deve receber um contexto não nulo

	root := &cobra.Command{Use: "dex"}
	logs := &cobra.Command{Use: "logs", RunE: func(cmd *cobra.Command, _ []string) error {
		if cmd.Context() == nil {
			t.Fatal("menu não pode executar namespace com contexto nil")
		}

		return nil
	}}
	root.AddCommand(logs)

	if err := dispatchRootAction(root, "logs"); err != nil {
		t.Fatal(err)
	}
}

func TestMenuDispatchesSelectedNamespace(t *testing.T) {
	// Cenário: CLI-MENU-006 — Encaminha seleção apenas ao namespace correspondente
	// Dado um menu com logs, host, env, credentials e config
	// Quando cada namespace for selecionado
	// Então deve despachar exatamente a ação escolhida

	for _, namespace := range []string{
		// Cenário: Encaminha seleção somente ao namespace logs
		"logs",
		// Cenário: Encaminha seleção somente ao namespace host
		"host",
		// Cenário: Encaminha seleção somente ao namespace env
		"env",
		// Cenário: Encaminha seleção somente ao namespace credentials
		"credentials",
		// Cenário: Encaminha seleção somente ao namespace config
		"config",
	} {
		t.Run(namespace, func(t *testing.T) {
			root := &cobra.Command{Use: "dex"}
			count := 0

			for _, name := range []string{"logs", "host", "env", "credentials", "config"} {
				selected := name
				root.AddCommand(&cobra.Command{Use: name, RunE: func(_ *cobra.Command, _ []string) error {
					if selected != namespace {
						t.Fatalf("menu encaminhou a ação %s em vez de %s", selected, namespace)
					}

					count++

					return nil
				}})
			}

			if err := dispatchRootAction(root, namespace); err != nil || count != 1 {
				t.Fatalf("deve executar exatamente a ação selecionada: %s / %v / %d", namespace, err, count)
			}
		})
	}
}

func TestMenuPropagatesCommandError(t *testing.T) {
	// Cenário: CLI-MENU-007 — Preserva falha de ação sem executar alternativa
	// Dado um namespace cuja execução retorna erro original
	// Quando o menu despachar a ação
	// Então deve preservar a causa e não executar outros comandos

	root := &cobra.Command{Use: "dex"}
	original := errors.New("falha de autorização do namespace")
	otherCalls := 0

	root.AddCommand(&cobra.Command{Use: "logs", RunE: func(*cobra.Command, []string) error { return original }})
	root.AddCommand(&cobra.Command{Use: "env", RunE: func(*cobra.Command, []string) error { otherCalls++; return nil }})

	err := dispatchRootAction(root, "logs")
	if !errors.Is(err, original) || otherCalls != 0 {
		t.Fatalf("erro real do namespace não pode ser mascarado nem redirecionado: %v", err)
	}
}

func TestMenuShowsHelpForNonRunnableNamespace(t *testing.T) {
	// Cenário: CLI-MENU-008 — Exibe ajuda de namespace sem função executável
	// Dado um namespace que não possui RunE
	// Quando for escolhido pelo menu
	// Então deve exibir a ajuda sem simular uma operação

	root := &cobra.Command{Use: "dex"}
	child := &cobra.Command{Use: "config", Short: "Operações de configuração"}
	root.AddCommand(child)

	var out bytes.Buffer
	root.SetOut(&out)

	if err := dispatchRootAction(root, "config"); err != nil || !strings.Contains(out.String(), "Operações de configuração") {
		t.Fatalf("namespace sem RunE precisa apresentar sua ajuda: %v / %q", err, out.String())
	}
}

func TestMenuRejectsUnknownSelection(t *testing.T) {
	// Cenário: CLI-MENU-009 — Recusa seleção desconhecida sem executar comandos
	// Dado um menu sem a ação solicitada
	// Quando o dispatcher receber a opção desconhecida
	// Então deve retornar erro sem executar outra operação

	root := &cobra.Command{Use: "dex"}
	calls := 0

	root.AddCommand(&cobra.Command{Use: "logs", RunE: func(*cobra.Command, []string) error { calls++; return nil }})

	err := dispatchRootAction(root, "desconhecido")
	if err != nil || calls != 0 {
		t.Fatalf("ação inválida não deve executar operações: %v / %d", err, calls)
	}
}

func TestMenuNonInteractiveShowsHelp(t *testing.T) {
	// Cenário: CLI-MENU-010 — Não altera estado ao exibir ajuda em no-input
	// Dado uma CLI sem subcomando no modo não interativo
	// Quando o comando-raiz for executado
	// Então deve apresentar ajuda sem modificar o estado

	prepareConfigExecution(t, "")

	out, err := executeDexConfig(t, "--no-input")
	if err != nil || !bytes.Contains(out, []byte("COMANDOS PRINCIPAIS")) {
		t.Fatalf("CLI sem ação não deve pedir entrada nem executar comandos: %v / %s", err, out)
	}
}

func TestLogsListSelectsIPOrEnvironment(t *testing.T) {
	// Cenário: CLI-MENU-011 — Seleciona servidor por IP ou ambiente sem rede
	// Dado um inventário v5 com dois servidores para o mesmo contexto
	// Quando a prévia de logs list selecionar endereço ou ambiente
	// Então deve respeitar a seleção e não consultar servidores

	directory := t.TempDir()
	inventory := testfixture.Write(t, "example", "gefor", "development",
		testfixture.Server{ID: "dev-a", Host: "192.0.2.10", Roots: []string{"/var/log/app"}},
		testfixture.Server{ID: "dev-b", Host: "192.0.2.20", Roots: []string{"/opt/logs"}},
	)
	t.Setenv("DEX_CONFIG", inventory)
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("XDG_STATE_HOME", directory)

	for _, test := range []struct {
		name string
		args []string
		want int
	}{
		// Cenário: Seleciona somente o servidor pelo IP sem consultar a rede
		{
			name: "server selected by IP",
			args: []string{"logs", "list", "--project", "gefor", "--server", "192.0.2.10",
				"--dry-run", "--no-input", "--json"},
			want: 1,
		},
		// Cenário: Seleciona todos os servidores do ambiente sem consultar a rede
		{
			name: "all environment servers",
			args: []string{"logs", "list", "--project", "gefor", "--env", "development",
				"--dry-run", "--no-input", "--json"},
			want: 2,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := NewRoot("test", "", "")

			var stdout bytes.Buffer
			root.SetOut(&stdout)
			root.SetErr(&stdout)
			root.SetArgs(test.args)

			if err := root.Execute(); err != nil {
				t.Fatalf("prévia não pode exigir rede ou senha: %v\n%s", err, stdout.String())
			}

			var result struct {
				Servers       int  `json:"servers"`
				RemoteChecked bool `json:"remote_checked"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
				t.Fatalf("a saída de prévia deve ser JSON válido: %v\n%s", err, stdout.String())
			}

			if result.Servers != test.want {
				t.Fatalf("servidores: esperado %d, recebido %d", test.want, result.Servers)
			}

			if result.RemoteChecked {
				t.Fatal("a prévia não pode consultar os servidores")
			}
		})
	}
}

func TestMenuDoesNotPromptWhenHeaderFails(t *testing.T) {
	// Cenário: Não solicita ação quando a identificação do menu não pode ser exibida

	root := &cobra.Command{Use: "dex"}
	root.SetOut(&terminalfixture.RejectedOutput{Fragment: "Dex CLI"})

	prompted := false

	err := runRootAction(root, nil, true, func(*string) error {
		prompted = true
		return nil
	})
	if !errors.Is(err, io.ErrClosedPipe) || prompted {
		t.Fatalf("menu não deve abrir formulário após falha: %v / %t", err, prompted)
	}
}
