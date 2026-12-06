package search

import (
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
)

func New() *cobra.Command {
	o := &Options{MaxResults: 1000}
	cmd := &cobra.Command{
		Use:   "search",
		Short: "Pesquisa texto ou regex em logs locais (inclusive .gz)",
		Example: "  dex logs search --path ./logs --query '31764866876'\n" +
			"  dex logs search -p ./logs -q 'timeout|failed' --regex --ignore-case",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return o.run(cmd)
		},
	}
	cmd.Flags().StringVarP(&o.Path, "path", "p", "", "Arquivo ou diretório local")
	cmd.Flags().StringVarP(&o.Query, "query", "q", "", "Texto ou expressão a localizar")
	cmd.Flags().BoolVar(&o.Regex, "regex", false, "Interpreta query como expressão regular RE2")
	cmd.Flags().BoolVarP(&o.IgnoreCase, "ignore-case", "i", false, "Ignora maiúsculas e minúsculas")
	cmd.Flags().IntVar(&o.MaxResults, "max-results", 1000, "Número máximo de resultados")
	kit.HelpFlag(cmd, "path", "SELECTION", "<path>")
	kit.HelpFlag(cmd, "query", "FILTERS", "<text>")
	kit.HelpFlag(cmd, "regex", "FILTERS", "")
	kit.HelpFlag(cmd, "ignore-case", "FILTERS", "")
	kit.HelpFlag(cmd, "max-results", "OUTPUT", "<count>")

	return cmd
}
