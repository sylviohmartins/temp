package generate

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"dex/internal/commands/kit"
)

var ansiCode = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// generateReference gera as páginas a partir dos próprios metadados Cobra.
// Não utiliza textos de referência fornecidos em inglês pela biblioteca.
func generateReference(root *cobra.Command, output string) error {
	var walk func(*cobra.Command) error

	walk = func(cmd *cobra.Command) error {
		if cmd.Hidden || (cmd != root && !cmd.IsAvailableCommand()) {
			return nil
		}

		path := filepath.Join(output, referenceFile(cmd))
		if err := os.WriteFile(path, []byte(renderReference(cmd)), 0644); err != nil {
			return fmt.Errorf("não foi possível gerar %s: %w", path, err)
		}

		for _, child := range cmd.Commands() {
			if err := walk(child); err != nil {
				return err
			}
		}

		return nil
	}

	return walk(root)
}

func referenceFile(cmd *cobra.Command) string {
	return strings.ReplaceAll(cmd.CommandPath(), " ", "_") + ".md"
}

// renderReference utiliza o mesmo contrato Cobra da ajuda, sem copiar flags manualmente.
func renderReference(cmd *cobra.Command) string {
	var out strings.Builder
	fmt.Fprintf(&out, "# %s\n\n", cmd.CommandPath())

	if cmd.Short != "" {
		fmt.Fprintf(&out, "%s\n\n", cmd.Short)
	}

	if strings.TrimSpace(cmd.Long) != "" {
		fmt.Fprintf(&out, "## Descrição\n\n%s\n\n", strings.TrimSpace(cmd.Long))
	}

	if cmd.HasAvailableSubCommands() {
		writeNamespaceReference(&out, cmd)

		return out.String()
	}

	fmt.Fprintf(&out, "## Uso\n\n```text\n%s\n```\n\n", cmd.UseLine())

	if strings.TrimSpace(cmd.Example) != "" {
		fmt.Fprintf(&out, "## Exemplos\n\n```bash\n%s\n```\n\n", strings.TrimSpace(cmd.Example))
	}

	writeReferenceOptions(&out, cmd)

	// Os comandos com filhos disponíveis são renderizados acima e retornam.
	// Neste ponto só cabe navegar para o comando pai; repetir filhos aqui
	// produziria links redundantes ou inacessíveis.
	if parent := cmd.Parent(); parent != nil {
		fmt.Fprintln(&out, "## Veja também")
		fmt.Fprintln(&out)
		fmt.Fprintf(&out, "- [%s](%s) — %s\n", parent.CommandPath(), referenceFile(parent), parent.Short)
		fmt.Fprintln(&out)
	}

	return out.String()
}

// renderHelpText captura a ajuda do próprio renderizador do terminal e remove ANSI.
// Não executa comandos, acessa a rede nem altera seus destinos de saída.
func renderHelpText(cmd *cobra.Command) string {
	return strings.TrimSpace(ansiCode.ReplaceAllString(kit.RenderHelpText(cmd), ""))
}

func writeOptions(w *strings.Builder, heading string, flags []*pflag.Flag, withHelp bool) {
	if len(flags) == 0 && !withHelp {
		return
	}

	fmt.Fprintln(w, heading)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Opção | Descrição |")
	fmt.Fprintln(w, "| --- | --- |")

	for _, flag := range flags {
		label := "--" + flag.Name
		if flag.Shorthand != "" {
			label += ", -" + flag.Shorthand
		}

		description := strings.ReplaceAll(flag.Usage, "|", "\\|")
		if flag.DefValue != "" && flag.DefValue != "false" && flag.DefValue != "0" && !strings.Contains(description, "(padrão:") {
			description += " (padrão: " + flag.DefValue + ")"
		}

		fmt.Fprintf(w, "| `%s` | %s |\n", label, description)
	}

	if withHelp {
		fmt.Fprintln(w, "| `--help` | Mostra a ajuda |")
	}

	fmt.Fprintln(w)
}

func writeNamespaceReference(out *strings.Builder, cmd *cobra.Command) {
	fmt.Fprintf(out, "## Ajuda no terminal\n\nEsta é a saída de `%s --help`, sem cores.\n\n```text\n%s\n```\n\n", cmd.CommandPath(), renderHelpText(cmd))
	fmt.Fprintln(out, "## Comandos")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "| Comando | Finalidade |")
	fmt.Fprintln(out, "| --- | --- |")

	for _, child := range cmd.Commands() {
		if child.Hidden || !child.IsAvailableCommand() {
			continue
		}

		fmt.Fprintf(out, "| [`%s`](%s) | %s |\n", child.CommandPath(), referenceFile(child), strings.ReplaceAll(child.Short, "|", "\\|"))
	}

	fmt.Fprintln(out)

	if parent := cmd.Parent(); parent != nil {
		fmt.Fprintf(out, "[Voltar para `%s`](%s).\n", parent.CommandPath(), referenceFile(parent))
	}
}

func writeReferenceOptions(out *strings.Builder, cmd *cobra.Command) {
	local := make([]*pflag.Flag, 0)
	seen := make(map[string]bool)
	add := func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" || f.Deprecated != "" || seen[f.Name] {
			return
		}

		seen[f.Name] = true
		local = append(local, f)
	}
	cmd.LocalNonPersistentFlags().VisitAll(add)

	if cmd.Parent() == nil {
		cmd.PersistentFlags().VisitAll(add)
	}

	writeOptions(out, "## Opções", local, true)

	if cmd.Parent() != nil {
		var inherited []*pflag.Flag

		cmd.InheritedFlags().VisitAll(func(f *pflag.Flag) {
			if !f.Hidden && f.Name != "help" && f.Deprecated == "" {
				inherited = append(inherited, f)
			}
		})
		writeOptions(out, "## Opções herdadas", inherited, false)
	}
}
