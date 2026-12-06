package list

import (
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
)

func New() *cobra.Command {
	o := &Options{Depth: 1, MaxResults: 200}
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Lista arquivos e metadados dos servidores",
		Long:  "Lista logs remotos e seus metadados sem baixar os arquivos completos. Para servidores WAS, separa logs de aplicação, JVM, FFDC e nodeagent por projeto. Com --last/--since, inspeciona até 64 KiB por log SFTP para reconhecer o período dos eventos; datas desconhecidas não excluem arquivos. Use --dry-run para consultar apenas as fontes configuradas.",
		Example: "dex logs list --project app --server 192.0.2.10\n" +
			"dex logs list --project app --env development --max-results 100\n" +
			"dex logs list --project app --env development --dry-run --no-input",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return o.run(cmd)
		},
	}
	o.Selection.Bind(cmd, true)
	cmd.Flags().StringVar(&o.Path, "path", "", "Lista apenas um caminho permitido pelo inventário")
	cmd.Flags().StringVar(&o.Category, "category", "all", "Fonte WAS: all, app, jvm, ffdc ou nodeagent")
	cmd.Flags().StringVar(&o.Name, "name", "", "Filtra nomes de arquivos por expressão regular (RE2)")
	cmd.Flags().StringVar(&o.Last, "last", "", "Eventos registrados no período: 30m, 1h, 7d")
	cmd.Flags().StringVar(&o.Since, "since", "", "Eventos desde a data RFC3339, com fuso")
	cmd.Flags().StringVar(&o.Until, "until", "", "Eventos até a data RFC3339, com fuso")
	cmd.Flags().IntVar(&o.Depth, "depth", 1, "Níveis de subdiretórios (padrão: 1)")
	cmd.Flags().IntVar(&o.MaxResults, "max-results", 200, "Limite total de entradas (1 a 2000)")
	cmd.Flags().StringVar(&o.Format, "format", "table", "Formato: table, json, csv, md")
	cmd.Flags().BoolVar(&o.DryRun, "dry-run", false, "Mostra somente as fontes, sem conexões remotas")
	cmd.Flags().BoolVar(&o.DemoProgress, "demo-progress", false, "Demonstra os spinners das verificações locais com --dry-run")
	cmd.Flags().BoolVar(&o.AllowInsecure, "allow-insecure", false, "Autoriza FTP sem TLS fora de produção, se permitido no inventário")
	kit.HelpFlag(cmd, "path", "FILTERS", "<caminho>")
	kit.HelpFlag(cmd, "category", "FILTERS", "<fonte>")
	kit.HelpFlag(cmd, "name", "FILTERS", "<regex>")
	kit.HelpFlag(cmd, "last", "FILTERS", "<período>")
	kit.HelpFlag(cmd, "since", "FILTERS", "<data>")
	kit.HelpFlag(cmd, "until", "FILTERS", "<data>")
	kit.HelpFlag(cmd, "depth", "FILTERS", "<níveis>")
	kit.HelpFlag(cmd, "max-results", "OUTPUT", "<quantidade>")
	kit.HelpFlag(cmd, "format", "OUTPUT", "<formato>")
	kit.HelpFlag(cmd, "dry-run", "OPTIONS", "")
	kit.HelpFlag(cmd, "demo-progress", "OPTIONS", "")
	kit.HelpFlag(cmd, "allow-insecure", "OPTIONS", "")

	return cmd
}
