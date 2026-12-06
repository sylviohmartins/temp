package kit

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestHelpFlagRejectsUnregisteredOption(t *testing.T) {
	// Cenário: KIT-HELP-001 — Recusa ajuda para opção não registrada
	// Dado um comando sem a flag que o código tenta documentar
	// Quando o metadado dessa flag for acrescentado
	// Então deve sinalizar o erro de integração de ajuda

	command := &cobra.Command{Use: "list"}

	defer func() {
		recovered := recover()
		if recovered == nil || !strings.Contains(fmt.Sprint(recovered), "opção inexistente") {
			t.Fatalf("erro de integração na definição da ajuda não pode passar silenciosamente: %v", recovered)
		}
	}()

	HelpFlag(command, "flag-que-nao-existe", "FILTERS", "<valor>")
}

func TestHelpRendersOptionShorthand(t *testing.T) {
	// Cenário: Exibe o nome longo e o atalho da opção antes do valor esperado
	t.Setenv("NO_COLOR", "1")

	cmd := &cobra.Command{Use: "dex"}
	cmd.Flags().StringP("output", "o", "", "Destino da coleta")
	HelpFlag(cmd, "output", "OUTPUT", "<caminho>")

	var output bytes.Buffer
	if err := RenderHelpTo(&output, cmd); err != nil {
		t.Fatal(err)
	}

	line := strings.TrimSpace(lineContaining(t, output.String(), "Destino da coleta"))
	if !strings.HasPrefix(line, "--output, -o <caminho> ") {
		t.Fatalf("ajuda deve preservar nome, atalho e valor da opção: %s", line)
	}
}

func TestHelpExpandsLongOptionColumn(t *testing.T) {
	// Cenário: Exibe opções extensas sem truncar a ajuda
	t.Setenv("NO_COLOR", "1")

	command := &cobra.Command{Use: "dex", Short: "CLI"}

	const name = "maximo-de-arquivos-de-producao-por-execucao"
	command.Flags().Int(name, 100, "Limite configurado de arquivos por consulta")
	HelpFlag(command, name, "OUTPUT", "<quantidade>")

	var output bytes.Buffer
	if err := RenderHelpTo(&output, command); err != nil {
		t.Fatal(err)
	}

	got := output.String()
	if !strings.Contains(got, "--"+name+" <quantidade>") ||
		!strings.Contains(got, "Limite configurado de arquivos por consulta") {
		t.Fatalf("help deve mostrar assinatura e descrição sem truncar: %s", got)
	}
}

func TestHelpRendersExamples(t *testing.T) {
	// Cenário: Apresenta exemplos na ordem declarada sem espaços excedentes
	t.Setenv("NO_COLOR", "1")

	root := &cobra.Command{Use: "dex", Version: "1.2.3"}
	cmd := &cobra.Command{
		Use:   "inspect [host]",
		Short: "Inspeciona um host",
		Run:   func(*cobra.Command, []string) { t.Fatal("renderizar ajuda não pode executar operação") },
	}
	root.AddCommand(cmd)

	for _, tc := range []struct {
		name, examples, want string
	}{
		// Cenário: Exibe múltiplos exemplos após as opções
		{"multiple", "\n  dex inspect\n    dex inspect host-01  \n", "EXEMPLOS\n  dex inspect\n  dex inspect host-01\n\n"},
		// Cenário: Omite seção de exemplos sem conteúdo
		{"blank", " \n \t", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd.Example = tc.examples

			var original, output bytes.Buffer
			cmd.SetOut(&original)

			if err := RenderHelpTo(&output, cmd); err != nil {
				t.Fatal(err)
			}

			got := output.String()
			if original.Len() != 0 {
				t.Fatalf("ajuda deve utilizar apenas o destino explícito: %s", original.String())
			}

			assertHelpExamples(t, got, tc.want)
		})
	}
}

func TestHelpAlignsLongCommandsAndOptions(t *testing.T) {
	// Cenário: Alinha descrições de comandos e opções em uma coluna compartilhada
	t.Setenv("NO_COLOR", "1")

	root := &cobra.Command{Use: "dex"}
	root.AddGroup(&cobra.Group{ID: "operations", Title: "  OPERAÇÕES  "})

	run := func(*cobra.Command, []string) { t.Fatal("ajuda não pode executar subcomandos") }
	long := &cobra.Command{
		Use:     "inspect-remote-infrastructure [organization/project/environment]",
		Short:   "Inspeciona infraestrutura remota",
		GroupID: "operations",
		Run:     run,
	}
	short := &cobra.Command{Use: "list", Short: "Lista recursos", GroupID: "operations", Run: run}
	other := &cobra.Command{Use: "version", Short: "Exibe versão", Run: run}
	hidden := &cobra.Command{Use: strings.Repeat("hidden-", 30), Short: "Comando oculto", Hidden: true, Run: run}
	root.AddCommand(long, short, other, hidden)
	root.PersistentFlags().Bool("verbose", false, "Detalha operações")

	var output bytes.Buffer
	if err := RenderHelpTo(&output, root); err != nil {
		t.Fatal(err)
	}

	got := output.String()

	operations, others, options := strings.Index(got, "OPERAÇÕES\n"), strings.Index(got, "OUTROS\n"), strings.Index(got, "OPÇÕES\n")
	if operations < 0 || others <= operations || options <= others || strings.Contains(got, "Comando oculto") {
		t.Fatalf("agrupamento ou visibilidade incorretos: %s", got)
	}

	column := strings.Index(lineContaining(t, got, long.Short), long.Short)
	if column != len(long.UseLine())+5 {
		t.Fatalf("coluna deve acomodar o comando mais extenso: %d / %s", column, got)
	}

	for _, description := range []string{short.Short, other.Short, "Detalha operações", "Mostra a ajuda"} {
		line := lineContaining(t, got, description)
		if strings.Index(line, description) != column {
			t.Fatalf("descrição desalinhada %q: %s", description, line)
		}
	}
}

func TestHelpListsUngroupedCommands(t *testing.T) {
	// Cenário: Apresenta subcomandos de namespace pequeno em seção única
	t.Setenv("NO_COLOR", "1")

	root := &cobra.Command{Use: "dex", Version: "1.2.3"}
	namespace := &cobra.Command{Use: "inspect", Short: "Inspeciona recursos"}
	root.AddCommand(namespace)

	run := func(*cobra.Command, []string) { t.Fatal("ajuda não pode executar operações") }
	namespace.AddCommand(
		&cobra.Command{Use: "list", Short: "Lista recursos", Run: run},
		&cobra.Command{Use: "show", Short: "Exibe recurso", Run: run},
		&cobra.Command{Use: "hidden", Short: "Ação oculta", Hidden: true, Run: run},
	)

	var out bytes.Buffer
	namespace.SetOut(&out)

	if err := RenderHelp(namespace); err != nil {
		t.Fatal(err)
	}

	got := out.String()
	for _, want := range []string{"COMANDOS", "dex inspect list", "dex inspect show", "dex inspect <comando> --help para detalhes"} {
		if strings.Count(got, want) != 1 {
			t.Fatalf("informação %q deve aparecer exatamente uma vez: %s", want, got)
		}
	}

	if strings.Contains(got, "OUTROS") || strings.Contains(got, "Ação oculta") {
		t.Fatalf("namespace sem grupos não deve exibir seções redundantes ou ações ocultas: %s", got)
	}

	if strings.Index(lineContaining(t, got, "Lista recursos"), "Lista recursos") !=
		strings.Index(lineContaining(t, got, "Exibe recurso"), "Exibe recurso") {
		t.Fatalf("descrições devem compartilhar coluna: %s", got)
	}
}

func lineContaining(t *testing.T, output, fragment string) string {
	t.Helper()

	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, fragment) {
			return line
		}
	}

	t.Fatalf("linha contendo %q ausente: %s", fragment, output)

	return ""
}

func assertHelpExamples(t *testing.T, got, examples string) {
	t.Helper()

	for _, want := range []string{"Dex CLI", "Developer Experience", "1.2.3", "dex inspect", "USO", "OPÇÕES", "--help"} {
		if !strings.Contains(got, want) {
			t.Fatalf("informação %q ausente: %s", want, got)
		}
	}

	if examples == "" {
		if strings.Contains(got, "EXEMPLOS") {
			t.Fatalf("seção vazia não deve aparecer: %s", got)
		}

		return
	}

	if strings.Count(got, examples) != 1 || strings.Index(got, examples) < strings.Index(got, "OPÇÕES") {
		t.Fatalf("exemplos devem aparecer uma vez, após as opções: %s", got)
	}
}
