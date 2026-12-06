package kit

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"dex/internal/core/output"
	"dex/internal/core/ui"
)

const ProductName = "Dex CLI"
const ProductTagline = "Developer Experience"

const helpGroup = "dex/help-group"
const helpValue = "dex/help-value"

// HelpFlag associa uma opção aos agrupamentos da ajuda, sem duplicar sua definição.
func HelpFlag(cmd *cobra.Command, name, group, placeholder string) {
	f := cmd.Flags().Lookup(name)
	if f == nil {
		panic("opção inexistente na ajuda: " + name)
	}

	if f.Annotations == nil {
		f.Annotations = make(map[string][]string)
	}

	f.Annotations[helpGroup] = []string{group}
	f.Annotations[helpValue] = []string{placeholder}
}

// RenderHelp utiliza a árvore Cobra como fonte única para comandos e opções.
// A largura das duas colunas é compartilhada por todas as seções.
func RenderHelp(cmd *cobra.Command) error {
	return RenderHelpTo(cmd.OutOrStdout(), cmd)
}

// RenderHelpTo reproduz a ajuda da CLI em um destino explícito,
// permitindo gerar a referência sem executar operações nem alterar a saída do comando.
func RenderHelpTo(w io.Writer, cmd *cobra.Command) error {
	printer := output.NewPrinter(w)
	printer.Print(RenderHelpText(cmd))

	return printer.Err()
}

// RenderHelpText compõe a mesma ajuda em memória para o terminal e a documentação.
func RenderHelpText(cmd *cobra.Command) string {
	w := &strings.Builder{}
	w.WriteString(ui.BrandHeaderText(ProductName, ProductTagline, cmd.Root().Version))

	if cmd.Parent() != nil {
		fmt.Fprintf(w, "  %s  %s\n\n", cmd.CommandPath(), ui.Muted(cmd.Short))
	}

	flags := helpFlags(cmd)

	width := helpWidth(cmd, flags)
	if cmd.HasAvailableSubCommands() {
		if len(cmd.Groups()) == 0 {
			printCommands(w, "COMANDOS", cmd.Commands(), "*", width)
		} else {
			for _, group := range cmd.Groups() {
				printCommands(w, strings.TrimSpace(group.Title), cmd.Commands(), group.ID, width)
			}

			printCommands(w, "OUTROS", cmd.Commands(), "", width)
		}
	} else {
		printSection(w, "USO")
		fmt.Fprintln(w, "  "+cmd.UseLine())
		fmt.Fprintln(w)
	}

	printHelpFlags(w, flags, width)

	if strings.TrimSpace(cmd.Example) != "" {
		printSection(w, "EXEMPLOS")

		for _, example := range strings.Split(strings.TrimSpace(cmd.Example), "\n") {
			fmt.Fprintln(w, "  "+strings.TrimSpace(example))
		}

		fmt.Fprintln(w)
	}

	if cmd.HasAvailableSubCommands() {
		fmt.Fprintf(w, "  %s <comando> --help para detalhes\n", cmd.CommandPath())
	}

	return w.String()
}

func printSection(w *strings.Builder, title string) {
	fmt.Fprintln(w, ui.Muted(title))
}

// helpWidth determina uma única coluna para comandos e opções do mesmo help.
func helpWidth(cmd *cobra.Command, flags map[string][]*pflag.Flag) int {
	width := 32
	for _, item := range cmd.Commands() {
		if item.IsAvailableCommand() && !item.Hidden && len(item.UseLine())+2 > width {
			width = len(item.UseLine()) + 2
		}
	}

	for _, group := range flags {
		for _, flag := range group {
			if n := len(flagLabel(flag)) + 2; n > width {
				width = n
			}
		}
	}

	return width
}

func printCommands(w *strings.Builder, title string, commands []*cobra.Command, group string, width int) {
	var rows []*cobra.Command

	for _, c := range commands {
		if !c.IsAvailableCommand() || c.Hidden {
			continue
		}

		if group == "*" || (group == "" && c.GroupID == "") || (group != "" && c.GroupID == group) {
			rows = append(rows, c)
		}
	}

	if len(rows) == 0 {
		return
	}

	printSection(w, title)

	for _, c := range rows {
		fmt.Fprintf(w, "  %-*s %s\n", width, c.UseLine(), ui.Muted(c.Short))
	}

	fmt.Fprintln(w)
}

func flagLabel(f *pflag.Flag) string {
	label := "--" + f.Name
	if f.Shorthand != "" {
		label += ", -" + f.Shorthand
	}

	if f.NoOptDefVal == "" {
		placeholder := "<valor>"
		if values := f.Annotations[helpValue]; len(values) > 0 {
			placeholder = values[0]
		}

		label += " " + placeholder
	}

	return label
}

func helpFlags(cmd *cobra.Command) map[string][]*pflag.Flag {
	flags := make(map[string][]*pflag.Flag)
	add := func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" || f.Deprecated != "" {
			return
		}

		group := "OPTIONS"
		if values := f.Annotations[helpGroup]; len(values) != 0 {
			group = values[0]
		}

		flags[group] = append(flags[group], f)
	}
	cmd.LocalNonPersistentFlags().VisitAll(add)
	cmd.InheritedFlags().VisitAll(add)

	if cmd.Parent() == nil {
		cmd.PersistentFlags().VisitAll(add)
	}

	return flags
}

func printHelpFlags(w *strings.Builder, flags map[string][]*pflag.Flag, width int) {
	groups := []struct{ id, title string }{
		{"SELECTION", "SELEÇÃO"},
		{"FILTERS", "FILTROS"},
		{"OUTPUT", "SAÍDA"},
		{"OPTIONS", "OPÇÕES"},
	}
	for _, group := range groups {
		if len(flags[group.id]) == 0 && group.id != "OPTIONS" {
			continue
		}

		printSection(w, group.title)

		for _, flag := range flags[group.id] {
			fmt.Fprintf(w, "  %-*s %s\n", width, flagLabel(flag), ui.Muted(flag.Usage))
		}

		if group.id == "OPTIONS" {
			fmt.Fprintf(w, "  %-*s %s\n", width, "--help", ui.Muted("Mostra a ajuda"))
		}

		fmt.Fprintln(w)
	}
}
