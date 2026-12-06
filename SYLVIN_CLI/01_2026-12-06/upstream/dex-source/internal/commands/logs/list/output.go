package list

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/output"
	"dex/internal/core/ui"
)

// connectionErrorHint devolve uma orientação curta sem contornar a segurança SSH.
func connectionErrorHint(err error, verbose bool) string {
	if err == nil {
		return ""
	}

	message := err.Error()
	// No modo detalhado, preservar o erro original para diagnosticar a etapa exata.
	if verbose {
		return message
	}

	lower := strings.ToLower(message)
	if hint := sshAuthenticationHint(lower); hint != "" {
		return hint
	}

	return connectionFailureHint(lower)
}

func sshAuthenticationHint(lower string) string {
	switch {
	case strings.Contains(lower, "knownhosts: key is unknown"):
		return "Chave SSH desconhecida; confirme a identidade do servidor antes de registrar em known_hosts"
	case strings.Contains(lower, "knownhosts: key mismatch"):
		return "Chave SSH alterada; confirme a identidade com a equipe responsável"
	case strings.Contains(lower, "desafio ssh interativo não suportado"),
		strings.Contains(lower, "pergunta ssh com eco habilitado"),
		strings.Contains(lower, "pergunta ssh diferente de senha"):
		return "O servidor solicitou uma interação SSH não suportada automaticamente; confira o método de acesso"
	case strings.Contains(lower, "unable to authenticate"), strings.Contains(lower, "permission denied ("),
		strings.Contains(lower, "no supported methods remain"):
		return "Autenticação SSH negada; confira usuário, senha e método de acesso"
	case strings.Contains(lower, "ssh_auth_sock is unset"):
		return "Agente SSH não configurado"
	case strings.Contains(lower, "known_hosts required"):
		return "Arquivo known_hosts ausente; valide a chave pública do servidor"
	default:
		return ""
	}
}

func connectionFailureHint(lower string) string {
	switch {
	case strings.Contains(lower, "connection refused"):
		return "Conexão recusada; confirme a porta e o serviço SSH"
	case strings.Contains(lower, "network is unreachable"), strings.Contains(lower, "no route to host"):
		return "Servidor inacessível; confira a rota da VPN até a rede de destino"
	case strings.Contains(lower, "i/o timeout"), strings.Contains(lower, "context deadline exceeded"),
		strings.Contains(lower, "connection timed out"):
		return "Conexão ou negociação SSH expirou; confira a VPN e a disponibilidade do servidor"
	case strings.Contains(lower, "connection reset by peer"), strings.Contains(lower, "broken pipe"),
		strings.HasSuffix(lower, ": eof"):
		return "Conexão encerrada durante a negociação SSH; confira a VPN e o serviço remoto"
	case strings.Contains(lower, "keyring"), strings.Contains(lower, "credencial") && strings.Contains(lower, "indisponível"):
		return "Não foi possível acessar a credencial no cofre do sistema"
	case strings.Contains(lower, "handshake"):
		return "Negociação SSH não concluída; execute com --verbose para identificar a causa"
	case strings.Contains(lower, "permission denied"):
		return "Acesso negado; confira as permissões do servidor"
	default:
		return "Falha de conexão não identificada; execute com --verbose para detalhes"
	}
}

func (o *Options) filterLabels() []string {
	var filters []string

	if o.period != nil {
		label := o.period.From.Local().Format("02/01/2006 15:04 -07:00") +
			" a " + o.period.Until.Local().Format("02/01/2006 15:04 -07:00")
		if o.Last != "" {
			label = "últimos " + o.Last + " · " + label
		}

		filters = append(filters, "período:"+label)
	}

	if strings.TrimSpace(o.Name) != "" {
		filters = append(filters, "nome:"+o.Name)
	}

	if o.Category != "" && o.Category != "all" {
		filters = append(filters, "categoria:"+o.Category)
	}

	return filters
}

func (o *Options) output(cmd *cobra.Command, result Result) error {
	// A ordenação vale também para JSON, CSV e Markdown, mantendo os caminhos completos.
	result.Entries = sortedEntries(result.Entries)
	if o.Format == "json" {
		return kit.WriteJSON(cmd, result)
	}

	if o.Format == "csv" || o.Format == "md" {
		return o.writeStructured(cmd.OutOrStdout(), result)
	}

	w := output.NewPrinter(cmd.OutOrStdout())
	if !result.RemoteChecked {
		return o.renderPreview(w, result)
	}

	if err := o.renderQueryResult(w, result); err != nil {
		return err
	}

	w.Println()
	w.Print("  ")

	if err := ui.Success(w, "Listagem concluída · "+countLabel(result.Files, "arquivo", "arquivos")+", "+
		countLabel(result.Directories, "pasta", "pastas")+" · "+bytesLabel(result.TotalBytes)); err != nil {
		return err
	}

	if result.Truncated {
		if err := ui.Warning(w, "Limite de resultados atingido", "Use --max-results para aumentar o limite", false); err != nil {
			return err
		}
	}

	return w.Err()
}

func (o *Options) writeStructured(destination io.Writer, result Result) error {
	rows := make([]output.Row, 0, len(result.Entries))
	for _, entry := range result.Entries {
		rows = append(rows, output.Row{
			"server": entry.Server, "protocol": entry.Protocol, "path": entry.Path,
			"type": entry.Type, "bytes": strconv.FormatInt(entry.Bytes, 10),
			"modified": entry.Modified,
		})
	}

	return output.Write(destination, o.Format, []output.Column{
		{Key: "server", Title: "SERVIDOR"},
		{Key: "protocol", Title: "PROTOCOLO"},
		{Key: "path", Title: "CAMINHO"},
		{Key: "type", Title: "TIPO"},
		{Key: "bytes", Title: "BYTES"},
		{Key: "modified", Title: "MODIFICADO"},
	}, rows, ',')
}

func (o *Options) renderPreview(w *output.Printer, result Result) error {
	w.Println()

	for _, filter := range o.filterLabels() {
		label, value, ok := strings.Cut(filter, ":")
		if ok {
			w.Println("    " + ui.Muted(fmt.Sprintf("%-12s", label+":")) + limitText(strings.TrimSpace(value), 180))
		}
	}

	if len(o.filterLabels()) > 0 {
		w.Println("    " + ui.Muted("Filtros previstos; nenhum arquivo remoto foi consultado."))
		w.Println()
	}

	for _, entry := range result.Entries {
		server := entry.address
		if server == "" {
			server = entry.Server
		}

		w.Printf("    %s  %s\n", ui.Muted(server+" ·"), entry.Path)
	}

	w.Println()
	w.Print("  ")

	if err := ui.Success(w, "Prévia validada · "+countLabel(len(result.Entries), "fonte", "fontes")+", sem conexão remota"); err != nil {
		return err
	}

	if result.Truncated {
		if err := ui.Warning(w, "Limite de fontes atingido", "Use --max-results para aumentar o limite", false); err != nil {
			return err
		}
	}

	return w.Err()
}

func (o *Options) renderQueryResult(w *output.Printer, result Result) error {
	if result.multiServer {
		if err := renderGroupedServersTable(w, result.Entries, result.checkedRoots, o.filterLabels()...); err != nil {
			return err
		}
	} else if len(result.Entries) == 0 && len(result.checkedRoots) > 0 {
		if err := renderNoMatches(w, result.checkedRoots, o.filterLabels()...); err != nil {
			return err
		}
	} else {
		if err := renderTable(w, result.Entries, o.filterLabels()...); err != nil {
			return err
		}
	}

	return nil
}

// renderNoMatches preserva o contexto da consulta quando nenhum arquivo
// pertence ao projeto e aos filtros. Não cria entradas fictícias na tabela.
func renderNoMatches(destination io.Writer, roots []Entry, filters ...string) error {
	w := output.NewPrinter(destination)

	for _, root := range roots {
		w.Println()

		if root.environment != "" {
			w.Println("    " + ui.Muted(fmt.Sprintf("%-12s", "ambiente:")) + limitText(root.environment, 160))
		}

		server := root.Server
		if root.address != "" {
			server = root.address
		}

		if kind := serverKindLabel(root.kind); kind != "" {
			server += " · " + kind
		}

		w.Println("    " + ui.Muted(fmt.Sprintf("%-12s", "servidor:")) + limitText(server, 160))

		if root.root != "" {
			w.Println("    " + ui.Muted(fmt.Sprintf("%-12s", "diretório:")) + limitText(root.root, 1024))
		}

		for _, filter := range filters {
			label, value, ok := strings.Cut(filter, ":")
			if ok {
				w.Println("    " + ui.Muted(fmt.Sprintf("%-12s", label+":")) +
					limitText(strings.TrimSpace(value), 180))
			}
		}

		w.Println("\n    Nenhum arquivo deste projeto corresponde aos filtros.")
	}

	return w.Err()
}

// relativeEntryPath exibe somente o caminho abaixo da raiz realmente consultada.
