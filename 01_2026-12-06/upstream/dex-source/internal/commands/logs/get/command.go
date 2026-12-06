package get

import (
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
)

func New() *cobra.Command {
	o := &Options{Mode: "events", Archive: "raw", Format: "table", Depth: 1, MaxFiles: 200, MaxFileSize: "512mb", MaxSize: "1gb"}
	cmd := &cobra.Command{
		Use:   "get",
		Short: "Coleta arquivos ou eventos dos logs",
		Long:  "Coleta logs remotos em fluxo, preservando a origem. O modo events filtra eventos pelo horário registrado; files transfere os arquivos completos que podem conter o período. --archive raw gera arquivos individuais; --archive zip produz um único pacote compactado, sem staging de logs. --dry-run consulta somente o inventário.",
		Example: "dex logs get --project app --server 192.0.2.10 --last 1h --output ./coletas\n" +
			"dex logs get --project app --env development --last 7d --search ERROR --output ./coletas\n" +
			"dex logs get --project app --env development --last 1d --mode files --output ./coletas\n" +
			"dex logs get --project app --env development --last 1h --archive zip --output ./coletas\n" +
			"dex logs get --project app --env development --last 1h --dry-run --no-input",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return o.run(cmd) },
	}
	o.Selection.Bind(cmd, true)
	cmd.Flags().StringVar(&o.Last, "last", "", "Intervalo relativo: 30m, 1h, 1d ou 7d")
	cmd.Flags().StringVar(&o.Since, "since", "", "Início em RFC3339 com fuso")
	cmd.Flags().StringVar(&o.Until, "until", "", "Fim em RFC3339 com fuso")
	cmd.Flags().StringVar(&o.Category, "category", "all", "Categoria WAS: all, app, jvm, ffdc ou nodeagent")
	cmd.Flags().StringVar(&o.Name, "name", "", "Filtra o nome do arquivo por regex RE2")
	cmd.Flags().StringVar(&o.Search, "search", "", "Termo literal no conteúdo do evento (sem distinguir caixa)")
	cmd.Flags().StringVar(&o.Level, "level", "", "Nível do evento: error, warn, info, debug ou trace")
	cmd.Flags().StringVar(&o.Mode, "mode", "events", "Conteúdo coletado: events (eventos filtrados) ou files (arquivos completos)")
	cmd.Flags().StringVar(&o.Archive, "archive", "raw", "Formato de publicação: raw (arquivos individuais) ou zip (pacote compactado)")
	cmd.Flags().StringVar(&o.Output, "output", "", "Pasta local ou IP:/pasta SFTP (padrão: diretório temporário privado)")
	cmd.Flags().StringVar(&o.To, "to", "", "Servidor de destino (reservado; envio remoto ainda indisponível)")
	cmd.Flags().StringVar(&o.Format, "format", "table", "Saída: table, json, csv ou md")
	cmd.Flags().IntVar(&o.Depth, "depth", 1, "Níveis de subpastas para descoberta (0 a 3)")
	cmd.Flags().IntVar(&o.MaxFiles, "max-files", 200, "Limite de arquivos candidatos (1 a 2000)")
	cmd.Flags().StringVar(&o.MaxFileSize, "max-file-size", "512mb", "Tamanho máximo por arquivo (base 1024): 100mb ou 1gib")
	cmd.Flags().StringVar(&o.MaxSize, "max-size", "1gb", "Volume máximo gravado (base 1024): 500kib, 50mib ou 1gib")
	cmd.Flags().BoolVar(&o.DryRun, "dry-run", false, "Prévia offline sem conexão ou gravação")
	cmd.Flags().BoolVar(&o.AllowInsecure, "allow-insecure", false, "Autoriza FTP sem TLS fora de produção, se permitido no inventário")

	annotateGetHelp(cmd)

	return cmd
}

func annotateGetHelp(cmd *cobra.Command) {
	for _, flag := range []struct {
		name, placeholder string
	}{
		{"last", "<duration>"},
		{"since", "<datetime>"},
		{"until", "<datetime>"},
		{"category", "<fonte>"},
		{"name", "<regex>"},
		{"search", "<text>"},
		{"level", "<nível>"},
		{"mode", "<modo>"},
		{"depth", "<número>"},
		{"max-files", "<número>"},
		{"max-file-size", "<tamanho>"},
		{"max-size", "<tamanho>"},
	} {
		kit.HelpFlag(cmd, flag.name, "FILTERS", flag.placeholder)
	}

	for _, flag := range []struct {
		name, placeholder string
	}{
		{"output", "<caminho>"},
		{"to", "<valor>"},
		{"format", "<valor>"},
		{"archive", "<raw|zip>"},
	} {
		kit.HelpFlag(cmd, flag.name, "OUTPUT", flag.placeholder)
	}

	for _, flag := range []string{"dry-run", "allow-insecure"} {
		kit.HelpFlag(cmd, flag, "OPTIONS", "")
	}
}
