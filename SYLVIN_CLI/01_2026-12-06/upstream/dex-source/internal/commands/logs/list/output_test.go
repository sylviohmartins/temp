package list

import (
	"bytes"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

type unavailableDestinationWriter struct{ reason error }

func TestListJSONPreservesAbsolutePaths(t *testing.T) {
	// Cenário: LOG-LIST-009 — Preserva caminhos absolutos e ordenação no JSON
	// Dadas entradas remotas com caminhos absolutos fora de ordem
	// Quando a saída JSON for renderizada
	// Então deve preservar os caminhos completos em ordem alfabética
	// E não deve expor campos de organização internos ao formato

	t.Setenv("NO_COLOR", "1")

	root := "/var/log/app"
	result := Result{Status: "success", RemoteChecked: true, Entries: []Entry{
		{Server: "dev-01", root: root, Path: root + "/z.log", Type: "arquivo", Bytes: 2},
		{Server: "dev-01", root: root, Path: root + "/a.log", Type: "arquivo", Bytes: 1},
	}}

	var capturedOutput bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&capturedOutput)

	if err := (&Options{Format: "json"}).output(cmd, result); err != nil {
		t.Fatal(err)
	}

	text := capturedOutput.String()
	if strings.Contains(text, "\"root\"") || strings.Contains(text, "\"relative_path\"") {
		t.Fatalf("o formato JSON não deve mudar de contrato: %s", text)
	}

	if !strings.Contains(text, root+"/a.log") || !strings.Contains(text, root+"/z.log") ||
		strings.Index(text, root+"/a.log") > strings.Index(text, root+"/z.log") {
		t.Fatalf("JSON deve manter os caminhos completos em ordem alfabética: %s", text)
	}
}

func TestListRejectsFalseRelativePaths(t *testing.T) {
	// Cenário: LOG-LIST-025 — Não relativiza caminho fora da raiz
	// Dado um arquivo remoto que não pertence à raiz consultada
	// Quando seu caminho for formatado para exibição
	// Então deve preservar o caminho original sem criar relativo fictício

	entry := Entry{root: "/var/log/app", Path: "/var/log/application/erro.log"}
	if got := relativeEntryPath(entry); got != entry.Path {
		t.Fatalf("caminho fora da raiz não pode ser convertido em relativo: %q", got)
	}
}

func TestListStructuredOutputOmitsInternalMetadata(t *testing.T) {
	// Cenário: LOG-LIST-026 — Não publica metadados internos na saída estruturada
	// Dado um registro com dados públicos e campos internos de inventário
	// Quando a listagem for renderizada em formato estruturado
	// Então deve preservar os dados de arquivo e omitir os metadados internos

	t.Setenv("NO_COLOR", "1")

	for _, formato := range []string{
		// Cenário: Omite metadados internos na saída JSON
		"json",
		// Cenário: Omite metadados internos na saída CSV
		"csv",
		// Cenário: Omite metadados internos na saída Markdown
		"md",
	} {
		t.Run(formato, func(t *testing.T) {
			var capturedOutput bytes.Buffer

			cmd := &cobra.Command{}
			cmd.SetOut(&capturedOutput)

			result := Result{Status: "success", RemoteChecked: true, Entries: []Entry{{
				Server: "dev-29", Path: "/var/log/app/SystemOut.log",
				Bytes: 1500, Type: "arquivo",
				environment: "development", address: "10.200.240.29",
				kind: "ibm-was", root: "/var/log/app",
			}}}
			if err := (&Options{Format: formato}).output(cmd, result); err != nil {
				t.Fatal(err)
			}

			renderedText := capturedOutput.String()
			if !strings.Contains(renderedText, "/var/log/app/SystemOut.log") ||
				!strings.Contains(renderedText, "1500") {
				t.Fatalf("os dados originais devem ser mantidos: %s", renderedText)
			}

			for _, internal := range []string{"10.200.240.29", "ibm-was", "development"} {
				if strings.Contains(renderedText, internal) {
					t.Errorf("o contrato externo não deve receber o campo interno %q: %s", internal, renderedText)
				}
			}
		})
	}
}

func TestListNoMatchesShowsFiltersWithoutTable(t *testing.T) {
	// Cenário: LOG-LIST-027 — Não inventa tabela quando filtros não encontram arquivos
	// Dado uma consulta sem correspondências
	// Quando o terminal apresentar os resultados
	// Então deve mostrar os filtros e a ausência de arquivos sem tabela fictícia

	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer
	if err := renderTable(&capturedOutput, nil, "nome:SystemErr", "categoria:ffdc"); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	if !strings.Contains(got, "nome:") || !strings.Contains(got, "categoria:") ||
		!strings.Contains(got, "Nenhum arquivo ou diretório corresponde") {
		t.Fatalf("resultado vazio não apresenta o filtro: %s", got)
	}

	if strings.Contains(got, "ARQUIVO / CAMINHO") {
		t.Fatalf("resultado vazio não pode criar tabela fictícia: %s", got)
	}
}

func TestListPreviewShowsIPWithoutConnection(t *testing.T) {
	// Cenário: LOG-LIST-028 — Exibe contexto da prévia sem simular conexão
	// Dado uma prévia com host e caminho autorizados
	// Quando o plano for renderizado
	// Então deve mostrar IP e raiz sem anunciar conexão nem expor ID interno

	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&capturedOutput)

	o := &Options{Format: "table", DryRun: true}

	result := Result{Status: "planned", Entries: []Entry{{
		Server: "dev-29", address: "192.0.2.29", Path: "/srv/logs", Type: "fonte",
	}}}
	if err := o.output(cmd, result); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	if !strings.Contains(got, "192.0.2.29") || !strings.Contains(got, "/srv/logs") {
		t.Fatalf("prévia não apresenta IP e caminho autorizado: %s", got)
	}

	if strings.Contains(got, "dev-29") || strings.Contains(got, "Conectado ao servidor") {
		t.Fatalf("prévia mostrou ID interno ou conexão inexistente: %s", got)
	}
}

func TestListPropagatesStructuredWriteFailure(t *testing.T) {
	// Cenário: LOG-LIST-029 — Propaga falha ao publicar saída estruturada
	// Dado um destino de saída que falha ao receber dados
	// Quando a listagem for publicada
	// Então deve preservar o erro de escrita sem informar sucesso

	reason := errors.New("canal de saída encerrado pelo consumidor")

	for _, format := range []string{
		// Cenário: Propaga erro de escrita na saída JSON
		"json",
		// Cenário: Propaga erro de escrita na saída CSV
		"csv",
		// Cenário: Propaga erro de escrita na saída Markdown
		"md",
	} {
		t.Run(format, func(t *testing.T) {
			cmd := &cobra.Command{Use: "list"}
			cmd.SetOut(unavailableDestinationWriter{reason: reason})

			result := Result{RemoteChecked: true, Entries: []Entry{
				{Server: "host-01", Protocol: "sftp", Path: "/logs/SystemOut.log", Type: "arquivo", Bytes: 1024},
			}}

			err := (&Options{Format: format}).output(cmd, result)
			if !errors.Is(err, reason) {
				t.Fatalf("falha de publicação não pode ser apresentada como sucesso: %v", err)
			}
		})
	}
}

func TestListTruncatedPreviewReportsOffline(t *testing.T) {
	// Cenário: LOG-LIST-030 — Informa limite atingido sem simular consulta remota
	// Dado uma prévia com mais fontes que o limite autorizado
	// Quando o resultado offline for exibido
	// Então deve informar truncamento sem declarar conexão ou listagem concluída

	t.Setenv("NO_COLOR", "1")

	var out bytes.Buffer

	cmd := &cobra.Command{Use: "list"}
	cmd.SetOut(&out)

	result := Result{Truncated: true, RemoteChecked: false,
		Entries: []Entry{{Server: "host-01", Path: "/logs", Type: "fonte"}},
	}
	if err := (&Options{Format: "table", DryRun: true}).output(cmd, result); err != nil {
		t.Fatal(err)
	}

	for _, expected := range []string{"host-01", "/logs", "sem conexão remota", "Limite de fontes atingido"} {
		if !strings.Contains(out.String(), expected) {
			t.Fatalf("prévia deve informar %q sem alegar acesso remoto: %q", expected, out.String())
		}
	}

	if strings.Contains(out.String(), "Listagem concluída") {
		t.Fatalf("prévia não pode ser apresentada como consulta remota concluída: %q", out.String())
	}
}

func TestListJSONWriterErrorIsNotHidden(t *testing.T) {
	// Cenário: LOG-LIST-031 — Preserva erro quando saída JSON está indisponível
	// Dado um escritor JSON que falha durante publicação
	// Quando a listagem tentar emitir o resultado
	// Então deve propagar a causa em vez de ocultá-la

	reason := io.ErrClosedPipe
	cmd := &cobra.Command{Use: "list"}
	cmd.SetOut(unavailableDestinationWriter{reason: reason})

	err := (&Options{Format: "json"}).output(cmd, Result{RemoteChecked: true})
	if !errors.Is(err, reason) {
		t.Fatalf("consumidor encerrado deve receber erro de escrita: %v", err)
	}
}

func TestListGroupedRootsIncludeEmptyServers(t *testing.T) {
	// Cenário: LOG-LIST-032 — Preserva servidores vazios ao separar raízes
	// Dado servidores com diferentes raízes e ausência parcial de arquivos
	// Quando a tabela agrupada for construída
	// Então deve manter cada servidor na raiz consultada sem inventar ocorrências

	t.Setenv("NO_COLOR", "1")

	var output bytes.Buffer

	checked := []Entry{
		{Server: "app-a", address: "192.0.2.10", environment: "production", root: "/opt/app-a"},
		{Server: "app-b", address: "192.0.2.20", environment: "production", root: "/var/log/app-b"},
	}

	entries := []Entry{{
		Server: "app-a", address: "192.0.2.10", environment: "production", root: "/opt/app-a",
		Path: "/opt/app-a/erro.log", Type: "arquivo", Bytes: 1024,
	}}
	if err := renderGroupedServersTable(&output, entries, checked, "nome:erro"); err != nil {
		t.Fatal(err)
	}

	result := output.String()
	if strings.Count(result, "ARQUIVO / CAMINHO") != 2 ||
		strings.Count(result, "diretório:") != 2 ||
		strings.Count(result, "Nenhum arquivo corresponde aos filtros") != 1 ||
		strings.Count(result, "192.0.2.10") != 1 ||
		strings.Count(result, "192.0.2.20") != 1 {
		t.Fatalf("múltiplas raízes não podem misturar servidores nem inventar correspondências: %s", result)
	}
}

func TestListMissingRootDoesNotInventContext(t *testing.T) {
	// Cenário: LOG-LIST-033 — Não atribui servidor fictício à consulta vazia
	// Dado um resultado sem raiz de logs consultada
	// Quando a listagem for renderizada
	// Então deve informar ausência de resultados sem criar contexto de servidor

	t.Setenv("NO_COLOR", "1")

	var output bytes.Buffer
	if err := renderGroupedServersTable(&output, nil, nil, "nome:inexistente"); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(output.String(), "Nenhum arquivo ou diretório corresponde") ||
		strings.Contains(output.String(), "servidor:") {
		t.Fatalf("consulta sem fonte não deve atribuir servidor fictício: %s", output.String())
	}
}

func TestListPathsOutsideRootStayAbsolute(t *testing.T) {
	// Cenário: LOG-LIST-034 — Não relativiza caminhos de outra raiz
	// Dado caminhos com prefixos semelhantes e raízes distintas
	// Quando os nomes forem exibidos em relação à raiz
	// Então deve relativizar apenas caminhos efetivamente pertencentes à origem

	for _, entry := range []Entry{
		{root: "/var/log/app", Path: "/var/log/app"},
		{root: "/", Path: "/var/log/app/SystemOut.log"},
		{root: "/var/log/app", Path: "/var/log/app-archive/SystemOut.log"},
		{root: "", Path: "/var/log/app/SystemOut.log"},
	} {
		got := relativeEntryPath(entry)
		if entry.root == "/var/log/app" && entry.Path == "/var/log/app" && got != "." {
			t.Fatalf("arquivo igual à raiz deve ser apresentado como ponto: %q", got)
		}

		if entry.root == "/" && got != "var/log/app/SystemOut.log" {
			t.Fatalf("raiz / deve converter caminho em relativo sem perder pastas: %q", got)
		}

		if strings.Contains(entry.Path, "app-archive") && got != entry.Path {
			t.Fatalf("prefixo de raiz parcial não pode ser tratado como raiz exata: %q", got)
		}

		if entry.root == "" && got != entry.Path {
			t.Fatalf("raiz desconhecida não deve fabricar caminho relativo: %q", got)
		}
	}
}

func TestListSanitizesInventoryValues(t *testing.T) {
	// Cenário: LOG-LIST-010 — Remove sequências ANSI de nomes exibidos
	// Dado um nome de arquivo com sequência ANSI de cor
	// Quando a tabela da listagem for renderizada
	// Então não deve emitir o controle ANSI no terminal
	// E deve preservar o texto legível do nome

	t.Setenv("NO_COLOR", "1")

	const malicious = "SystemOut\x1b[31m.log"

	var output bytes.Buffer
	if err := renderTable(&output, []Entry{{
		Server: "dev-a", address: "192.0.2.10", root: "/logs",
		Path: "/logs/" + malicious, Type: "arquivo", Bytes: 2048,
	}}); err != nil {
		t.Fatal(err)
	}

	rendered := output.String()
	if strings.Contains(rendered, "\x1b[31m") ||
		!strings.Contains(rendered, "SystemOut[31m.log") {
		t.Fatalf("texto de servidor não pode injetar controle ANSI na saída: %q", rendered)
	}
}

func TestListLimitedPreviewDoesNotSimulateQuery(t *testing.T) {
	// Cenário: LOG-LIST-035 — Sinaliza limite da prévia sem apresentar arquivos remotos
	// Dado uma prévia offline limitada a parte das fontes
	// Quando o resultado do planejamento for exibido
	// Então deve avisar sobre o limite sem simular conexão ou tabela de arquivos

	t.Setenv("NO_COLOR", "1")

	o := &Options{Format: "table", DryRun: true, MaxResults: 1}

	var output bytes.Buffer

	command := &cobra.Command{Use: "list"}
	command.SetOut(&output)

	result := Result{
		Status: "planned", RemoteChecked: false, Servers: 2, Truncated: true,
		Entries: []Entry{{Server: "dev-a", Path: "/logs", Type: "fonte"}},
	}
	if err := o.output(command, result); err != nil {
		t.Fatal(err)
	}

	rendered := output.String()
	if !strings.Contains(rendered, "Limite de fontes atingido") ||
		!strings.Contains(rendered, "sem conexão remota") ||
		strings.Contains(rendered, "ARQUIVO / CAMINHO") {
		t.Fatalf("dry-run truncado deve avisar sem apresentar resultados remotos: %s", rendered)
	}
}

func TestListPreviewShowsSourcesAndFiltersOffline(t *testing.T) {
	// Cenário: LOG-LIST-036 — Apresenta fontes e filtros sem indicar consulta realizada
	// Dado uma prévia com fontes, filtros e limites declarados
	// Quando o terminal exibir o plano
	// Então deve informar o contexto sem declarar operações remotas concluídas

	t.Setenv("NO_COLOR", "1")

	var output bytes.Buffer

	cmd := &cobra.Command{Use: "list"}
	cmd.SetOut(&output)

	options := &Options{Format: "table", Name: "ERROR", Path: "/var/log/app"}

	result := Result{
		RemoteChecked: false, Truncated: true,
		Entries: []Entry{
			{Server: "app-01", address: "192.0.2.10", Path: "/var/log/app/SystemOut.log"},
			{Server: "app-02", Path: "/var/log/app/SystemErr.log"},
		},
	}
	if err := options.output(cmd, result); err != nil {
		t.Fatal(err)
	}

	got := output.String()
	for _, want := range []string{
		"ERROR", "/var/log/app", "192.0.2.10", "app-02",
		"SystemOut.log", "SystemErr.log", "sem conexão remota", "Limite de fontes atingido",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("prévia deve mostrar fontes, filtros e limite sem fingir conexão (%q): %s", want, got)
		}
	}

	if strings.Contains(got, "Conectado ao servidor") || strings.Contains(got, "Listagem concluída") {
		t.Fatalf("prévia não pode declarar consultas remotas: %s", got)
	}
}

func TestListTablePreservesLinkAndDirectoryTypes(t *testing.T) {
	// Cenário: LOG-LIST-037 — Não inventa tamanho para links e diretórios
	// Dado uma raiz com links, diretórios e arquivos regulares
	// Quando a tabela agrupada for renderizada
	// Então deve preservar os tipos sem inventar tamanho, filtro ou caminho relativo

	t.Setenv("NO_COLOR", "1")

	const root = "/var/log/app"

	roots := []Entry{{Server: "servidor-a", root: root, environment: "production", address: "192.0.2.10", kind: "ibm-was"}}
	entries := []Entry{
		{Server: "servidor-a", root: root, Path: root + "/jvm", Type: "diretório"},
		{Server: "servidor-a", root: root, Path: root + "/arquivo-atual.log", Type: "link"},
		{Server: "servidor-a", root: root, Path: root + "/SystemOut.log", Type: "arquivo", Bytes: 4096},
	}

	var output bytes.Buffer
	if err := renderGroupedRoot(&output, entries, roots, "nome:SystemOut", "sem-filtro"); err != nil {
		t.Fatal(err)
	}

	got := output.String()
	for _, expected := range []string{
		"production", "192.0.2.10", "WAS", "jvm/", "arquivo-atual.log ↗",
		"SystemOut.log", "4.0 KiB", "nome:", "SystemOut",
	} {
		if !strings.Contains(got, expected) {
			t.Fatalf("tabela agrupada perdeu metadado %q: %s", expected, got)
		}
	}

	if strings.Contains(got, root+"/jvm") || strings.Contains(got, "sem-filtro") ||
		strings.Count(got, "4.0 KiB") != 1 {
		t.Fatalf("apresentação não pode inventar caminho relativo, filtro ou tamanho: %s", got)
	}
}

func TestListSSHErrorKeepsHostVerification(t *testing.T) {
	// Cenário: LOG-LIST-038 — Orienta erro SSH sem sugerir desativar verificação de host
	// Dado um erro reconhecido de identidade ou conexão SSH
	// Quando a orientação de listagem for montada
	// Então deve explicar a causa sem recomendar ignorar a verificação do servidor

	for _, tc := range []struct{ name, cause, want string }{
		// Cenário: Orienta sobre chave SSH desconhecida sem desativar verificação
		{"unknown SSH host key", "knownhosts: key is unknown", "Chave SSH desconhecida"},
		// Cenário: Orienta sobre mudança da identidade SSH do servidor
		{"identidade alterada", "knownhosts: key mismatch", "Chave SSH alterada"},
		// Cenário: Explica desafio interativo SSH não suportado
		{"MFA exigido", "desafio SSH interativo não suportado", "interação SSH"},
		// Cenário: Explica recusa de pergunta SSH com eco habilitado
		{"pedido de senha com eco", "pergunta SSH com eco habilitado", "interação SSH"},
		// Cenário: Explica recusa de desafio SSH diferente de senha
		{"non-password challenge", "pergunta SSH diferente de senha", "interação SSH"},
		// Cenário: Identifica falha na autenticação SSH
		{"user authentication failed", "unable to authenticate", "Autenticação SSH negada"},
		// Cenário: Identifica autenticação por chave pública negada
		{"authentication method denied", "permission denied (publickey)", "Autenticação SSH negada"},
		// Cenário: Identifica esgotamento dos métodos de autenticação SSH
		{"authentication methods exhausted", "no supported methods remain", "Autenticação SSH negada"},
		// Cenário: Orienta sobre agente SSH não configurado
		{"sem agente", "SSH_AUTH_SOCK is unset", "Agente SSH não configurado"},
		// Cenário: Orienta sobre ausência de known_hosts
		{"known_hosts inexistente", "known_hosts required", "known_hosts ausente"},
		// Cenário: Identifica conexão recusada pelo servidor
		{"porta recusada", "dial tcp: connection refused", "Conexão recusada"},
		// Cenário: Identifica rede inacessível
		{"rota de rede ausente", "network is unreachable", "Servidor inacessível"},
		// Cenário: Identifica ausência de rota para o servidor
		{"sem rota", "no route to host", "Servidor inacessível"},
		// Cenário: Identifica expiração do prazo de resposta
		{"sem resposta", "i/o timeout", "expirou"},
		// Cenário: Identifica prazo do contexto excedido
		{"prazo excedido", "context deadline exceeded", "expirou"},
		// Cenário: Identifica expiração do prazo de conexão
		{"connection timeout", "connection timed out", "expirou"},
		// Cenário: Identifica conexão encerrada pelo servidor
		{"connection closed", "connection reset by peer", "Conexão encerrada"},
		// Cenário: Identifica interrupção do canal de conexão
		{"pipe quebrado", "broken pipe", "Conexão encerrada"},
		// Cenário: Identifica conexão encerrada durante negociação SSH
		{"handshake EOF", "SSH client handshake: EOF", "Conexão encerrada"},
		// Cenário: Orienta sobre acesso negado ao cofre do sistema
		{"cofre rejeitado", "keyring denied", "cofre do sistema"},
		// Cenário: Orienta sobre credencial indisponível no cofre
		{"cofre sem acesso", "credencial indisponível", "cofre do sistema"},
		// Cenário: Identifica negociação SSH não concluída
		{"handshake incompleto", "handshake failed", "Negociação SSH não concluída"},
		// Cenário: Identifica acesso negado ao diretório
		{"directory access denied", "permission denied", "Acesso negado"},
		// Cenário: Informa falha cuja causa não foi classificada
		{"unclassified failure", "read-only filesystem", "não identificada"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := connectionErrorHint(errors.New(tc.cause), false)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("erro %q deveria orientar %q, mas apresentou %q", tc.cause, tc.want, got)
			}

			if strings.Contains(strings.ToLower(got), "strict-host-key-checking=no") ||
				strings.Contains(strings.ToLower(got), "insecure") {
				t.Fatalf("diagnóstico nunca deve recomendar bypass de identidade SSH: %s", got)
			}
		})
	}
}

func TestListShowsRootOnceWithRelativePaths(t *testing.T) {
	// Cenário: Exibe a raiz uma vez e usa caminhos relativos nos itens
	t.Setenv("NO_COLOR", "1")

	const root = "/opt/IBM/WebSphere/AppServer/profiles/AppSrv01/logs"

	var capturedOutput bytes.Buffer
	if err := renderTable(&capturedOutput, []Entry{
		{Server: "dev-29", root: root, Path: root + "/Srv02No01CNH/SystemOut.log", Type: "arquivo", Bytes: 2048},
		{Server: "dev-29", root: root, Path: root + "/ffdc", Type: "diretório"},
		{Server: "dev-29", root: root, Path: root + "/app", Type: "diretório"},
		{Server: "dev-29", root: root, Path: root + "/Srv02No01CNH", Type: "diretório"},
	}); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	if strings.Count(got, root) != 1 {
		t.Fatalf("o diretório raiz deve aparecer apenas no cabeçalho: %s", got)
	}

	if !strings.Contains(got, "servidor:") || !strings.Contains(got, "diretório:") {
		t.Fatalf("faltam os campos acima da tabela: %s", got)
	}

	for _, name := range []string{"app/", "ffdc/", "Srv02No01CNH/", "Srv02No01CNH/SystemOut.log"} {
		if !strings.Contains(got, name) {
			t.Errorf("caminho relativo ausente: %s", name)
		}
	}

	if strings.Contains(got, root+"/Srv02No01CNH/SystemOut.log") {
		t.Fatalf("a tabela não pode repetir o caminho absoluto do arquivo: %s", got)
	}
}

func TestListSortsNamesAcrossFilesAndFolders(t *testing.T) {
	// Cenário: Ordena nomes entre arquivos e diretórios
	t.Setenv("NO_COLOR", "1")

	root := "/var/log"
	entries := []Entry{
		{Server: "dev-01", root: root, Path: root + "/Zeta.log", Type: "arquivo"},
		{Server: "dev-01", root: root, Path: root + "/srv/zz.log", Type: "arquivo"},
		{Server: "dev-01", root: root, Path: root + "/ffdc", Type: "diretório"},
		{Server: "dev-01", root: root, Path: root + "/app", Type: "diretório"},
		{Server: "dev-01", root: root, Path: root + "/srv", Type: "diretório"},
		{Server: "dev-01", root: root, Path: root + "/srv/AA.log", Type: "arquivo"},
	}

	var capturedOutput bytes.Buffer
	if err := renderTable(&capturedOutput, entries); err != nil {
		t.Fatal(err)
	}

	text := capturedOutput.String()
	names := []string{"app/", "ffdc/", "srv/", "srv/AA.log", "srv/zz.log", "Zeta.log"}
	last := -1

	for _, name := range names {
		pos := strings.Index(text, name)
		if pos <= last {
			t.Errorf("ordem alfabética incorreta para %q: %s", name, text)
		}

		last = pos
	}
}

func TestListSeparatesMultipleRootsAndServers(t *testing.T) {
	// Cenário: Separa diferentes raízes e servidores na listagem
	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer
	if err := renderTable(&capturedOutput, []Entry{
		{Server: "dev-b", root: "/srv/logs", Path: "/srv/logs/erro.log", Type: "arquivo"},
		{Server: "dev-a", root: "/opt/logs", Path: "/opt/logs/segundo.log", Type: "arquivo"},
		{Server: "dev-a", root: "/var/log", Path: "/var/log/primeiro.log", Type: "arquivo"},
	}); err != nil {
		t.Fatal(err)
	}

	text := capturedOutput.String()
	if strings.Count(text, "servidor:") != 3 || strings.Count(text, "diretório:") != 3 {
		t.Fatalf("cada combinação de servidor e raiz deve receber contexto próprio: %s", text)
	}

	if strings.Index(text, "/opt/logs") >= strings.Index(text, "/var/log") ||
		strings.Index(text, "/var/log") >= strings.Index(text, "/srv/logs") {
		t.Fatalf("os grupos devem estar ordenados por servidor e raiz: %s", text)
	}
}

func TestListCSVMarkdownPreserveAbsolutePaths(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	for _, formato := range []string{
		// Cenário: Preserva caminhos absolutos e ordem alfabética no CSV
		"csv",
		// Cenário: Preserva caminhos absolutos e ordem alfabética no Markdown
		"md",
	} {
		t.Run(formato, func(t *testing.T) {
			const root = "/var/log/app"

			result := Result{Status: "success", RemoteChecked: true, Entries: []Entry{
				{Server: "dev-01", root: root, Path: root + "/z.log", Type: "arquivo", Bytes: 2},
				{Server: "dev-01", root: root, Path: root + "/a.log", Type: "arquivo", Bytes: 1},
			}}

			var capturedOutput bytes.Buffer

			cmd := &cobra.Command{}
			cmd.SetOut(&capturedOutput)

			if err := (&Options{Format: formato}).output(cmd, result); err != nil {
				t.Fatal(err)
			}

			got := capturedOutput.String()
			if !strings.Contains(got, root+"/a.log") || !strings.Contains(got, root+"/z.log") {
				t.Fatalf("os caminhos completos devem permanecer nos formatos estruturados: %s", got)
			}

			if strings.Index(got, root+"/a.log") >= strings.Index(got, root+"/z.log") {
				t.Fatalf("os arquivos devem estar ordenados alfabeticamente: %s", got)
			}
		})
	}
}

func TestListShowsEnvironmentServerAndIP(t *testing.T) {
	// Cenário: Exibe ambiente, servidor e IP no contexto da listagem
	t.Setenv("NO_COLOR", "1")

	const rootPath = "/var/log/app"

	var capturedOutput bytes.Buffer
	if err := renderTable(&capturedOutput, []Entry{
		{
			Server: "dev-29", environment: "development",
			address: "10.200.240.29", kind: "ibm-was",
			root: rootPath, Path: rootPath + "/SystemOut.log",
			Type: "arquivo", Bytes: 1500,
		},
	}); err != nil {
		t.Fatal(err)
	}

	renderedText := capturedOutput.String()
	labels := []string{
		"ambiente:   development",
		"servidor:   10.200.240.29 · WAS",
		"diretório:  /var/log/app",
	}
	previous := -1

	for _, label := range labels {
		pos := strings.Index(renderedText, label)
		if pos <= previous {
			t.Errorf("campo ausente ou fora de ordem %q:\n%s", label, renderedText)
		}

		previous = pos
	}

	if strings.Count(renderedText, "10.200.240.29") != 1 {
		t.Fatalf("IP deve aparecer apenas no cabeçalho, não em cada entrada: %s", renderedText)
	}

	if strings.Contains(renderedText, "dev-29") {
		t.Fatalf("o identificador interno do servidor não deve aparecer na tabela: %s", renderedText)
	}

	if !strings.Contains(renderedText, "1.5 KiB") {
		t.Fatalf("tamanho do arquivo deveria usar unidades legíveis: %s", renderedText)
	}
}

func TestListFormatsServerTypesWithoutDefaults(t *testing.T) {
	// Cenário: Exibe tipos de servidor sem inventar valores padrão
	for _, testCase := range []struct {
		kind, expected string
	}{
		{"ibm-was", "WAS"},
		{"ibm-ihs", "IHS"},
		{"was", "WAS"},
		{"ihs", "IHS"},
		{"linux", "Linux"},
		{"", ""},
	} {
		if actual := serverKindLabel(testCase.kind); actual != testCase.expected {
			t.Errorf("tipo %q: esperado %q, obtido %q", testCase.kind, testCase.expected, actual)
		}
	}
}

func TestListFormatsBinarySizes(t *testing.T) {
	// Cenário: Formata tamanhos dos arquivos em unidades binárias
	for _, testCase := range []struct {
		bytes    int64
		expected string
	}{
		{0, "0 B"},
		{32, "32 B"},
		{1000, "1000 B"},
		{1024, "1.0 KiB"},
		{1536, "1.5 KiB"},
		{1 << 20, "1.0 MiB"},
		{5 << 20, "5.0 MiB"},
		{1 << 30, "1.0 GiB"},
		{5 << 30, "5.0 GiB"},
		{1 << 40, "1.0 TiB"},
	} {
		if got := bytesLabel(testCase.bytes); got != testCase.expected {
			t.Errorf("%d bytes: esperado %q, obtido %q", testCase.bytes, testCase.expected, got)
		}
	}
}

// O cabeçalho deve identificar os filtros realmente utilizados na seleção.
func TestListShowsFiltersBeforeTable(t *testing.T) {
	// Cenário: Apresenta filtros ativos antes da tabela de resultados
	t.Setenv("NO_COLOR", "1")

	o := &Options{
		Format: "table", MaxResults: 200,
		Name: "SystemErr", Category: "jvm",
		Since: "2026-11-18T00:00:00-03:00",
		Until: "2026-11-20T23:59:59-03:00",
	}
	if err := o.validate(); err != nil {
		t.Fatal(err)
	}

	var capturedOutput bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&capturedOutput)

	err := o.output(cmd, Result{
		Status: "success", RemoteChecked: true, Files: 1, Entries: []Entry{{
			Server: "dev-29", address: "192.0.2.29", kind: "ibm-was",
			environment: "development", root: "/var/log/app",
			Path: "/var/log/app/SystemErr.log", Type: "arquivo", Bytes: 1400,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	for _, label := range []string{"período:", "nome:", "categoria:", "18/11/2026", "SystemErr", "jvm"} {
		if !strings.Contains(got, label) {
			t.Errorf("metadado %q ausente: %s", label, got)
		}
	}

	if strings.Index(got, "categoria:") > strings.Index(got, "ARQUIVO / CAMINHO") {
		t.Fatalf("filtros devem aparecer antes da tabela: %s", got)
	}
}

func TestListEmptyProjectShowsContext(t *testing.T) {
	// Cenário: Apresenta o contexto quando o projeto não tem resultados
	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&capturedOutput)

	o := &Options{Format: "table", Category: "ffdc"}

	result := Result{
		RemoteChecked: true, Servers: 1, Entries: nil,
		checkedRoots: []Entry{{
			Server: "dev-29", address: "192.0.2.29", kind: "ibm-was",
			environment: "development", root: "/opt/logs",
		}},
	}
	if err := o.output(cmd, result); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	for _, field := range []string{
		"ambiente:", "development", "servidor:", "192.0.2.29 · WAS",
		"diretório:", "/opt/logs", "categoria:", "ffdc",
		"Nenhum arquivo deste projeto corresponde aos filtros",
	} {
		if !strings.Contains(got, field) {
			t.Errorf("informação %q ausente na saída vazia: %s", field, got)
		}
	}

	if strings.Contains(got, "ARQUIVO / CAMINHO") {
		t.Fatalf("não deve haver tabela fictícia sem arquivos: %s", got)
	}
}

func TestListTruncationWarnsWithoutMutation(t *testing.T) {
	// Cenário: Avisa sobre resultados truncados sem alterar os dados
	t.Setenv("NO_COLOR", "1")

	var out bytes.Buffer

	cmd := &cobra.Command{Use: "list"}
	cmd.SetOut(&out)

	result := Result{RemoteChecked: true, Truncated: true, Servers: 1, Files: 1, TotalBytes: 1024,
		Entries: []Entry{{Server: "host-01", Path: "/logs/SystemOut.log", Type: "arquivo",
			root: "/logs", Bytes: 1024}},
	}
	if err := (&Options{Format: "table"}).output(cmd, result); err != nil {
		t.Fatal(err)
	}

	for _, expected := range []string{"SystemOut.log", "1.0 KiB", "Limite de resultados atingido"} {
		if !strings.Contains(out.String(), expected) {
			t.Fatalf("listagem remota limitada deve informar %q: %q", expected, out.String())
		}
	}
}

func TestListGroupedTablesIncludeEmptyServers(t *testing.T) {
	// Cenário: Mantém servidores sem arquivos nas tabelas agrupadas
	t.Setenv("NO_COLOR", "1")

	const root = "/var/log"

	roots := []Entry{
		{Server: "servidor-vazio", root: root},
		{Server: "servidor-cheio", root: root, address: "192.0.2.10"},
	}

	var output bytes.Buffer
	if err := renderGroupedRoot(&output, []Entry{{
		Server: "servidor-cheio", root: root, Path: root + "/erro.log", Type: "arquivo", Bytes: 1024,
	}}, roots); err != nil {
		t.Fatal(err)
	}

	got := output.String()
	if !strings.Contains(got, "servidor-vazio") ||
		!strings.Contains(got, "Nenhum arquivo corresponde aos filtros") ||
		!strings.Contains(got, "192.0.2.10") ||
		!strings.Contains(got, "1.0 KiB") {
		t.Fatalf("agrupamento deve distinguir fonte consultada sem resultado de fonte com arquivo: %s", got)
	}
}

func TestListVerboseRetainsConnectionCause(t *testing.T) {
	// Cenário: Preserva causa da falha de conexão no modo verboso
	const cause = "dial tcp 127.0.0.1:22: permission denied"
	if got := connectionErrorHint(errors.New(cause), true); got != cause {
		t.Fatalf("modo verbose deve preservar erro técnico original: %q", got)
	}

	if got := connectionErrorHint(nil, false); got != "" {
		t.Fatalf("erro ausente não deve produzir aviso falso: %q", got)
	}
}

func TestListTableShowsPeriodAndNameFilters(t *testing.T) {
	// Cenário: Apresenta filtros de período e nome na tabela
	o := &Options{
		Last: "7d", Name: "error",
		Format: "table", MaxResults: 200,
	}
	if err := o.validate(); err != nil {
		t.Fatal(err)
	}

	lines := strings.Join(o.filterLabels(), " ")
	if !strings.Contains(lines, "período:") || !strings.Contains(lines, "nome:error") {
		t.Fatalf("a tabela deve mostrar os filtros aplicados: %s", lines)
	}
}

func TestListPropagatesTextWriteFailure(t *testing.T) {
	// Cenário: Propaga falha de escrita nos modos textuais de listagem
	// Dado um destino indisponível para a saída humana
	// Quando a prévia, a tabela ou o agrupamento forem apresentados
	// Então deve preservar a causa e não declarar sucesso

	reason := io.ErrClosedPipe
	cmd := &cobra.Command{Use: "list"}
	cmd.SetOut(unavailableDestinationWriter{reason: reason})

	entry := Entry{Server: "app", Path: "/logs/app.log", root: "/logs", Type: "arquivo"}
	for _, result := range []Result{
		{RemoteChecked: false, Entries: []Entry{entry}},
		{RemoteChecked: true, Entries: []Entry{entry}},
		{RemoteChecked: true, checkedRoots: []Entry{entry}},
		{RemoteChecked: true, multiServer: true, Entries: []Entry{entry}},
		{RemoteChecked: true},
	} {
		if err := (&Options{Format: "table"}).output(cmd, result); !errors.Is(err, reason) {
			t.Fatalf("erro de escrita não preservado: %v", err)
		}
	}
}

func TestListPreservesPresentationFailuresAfterQuery(t *testing.T) {
	// Cenário: Propaga falhas em alertas e tabelas sem apresentar conclusão falsa
	// Subteste: "Limite_de_fontes_atingido" — Propaga falha ao apresentar limite de fontes da prévia
	// Subteste: "Listagem_concluída" — Propaga falha ao apresentar conclusão da listagem
	// Subteste: "Limite_de_resultados_atingido" — Propaga falha ao apresentar limite de resultados
	// Subteste: "/var/log/a" — Propaga falha na tabela de raízes agrupadas

	for _, tc := range []struct {
		fragment string
		result   Result
	}{
		{"Limite de fontes atingido", Result{Truncated: true}},
		{"Listagem concluída", Result{RemoteChecked: true}},
		{"Limite de resultados atingido", Result{RemoteChecked: true, Truncated: true}},
		{"/var/log/a", Result{RemoteChecked: true, multiServer: true, checkedRoots: []Entry{{Server: "a", root: "/var/log/a"}, {Server: "b", root: "/var/log/b"}}}},
	} {
		t.Run(tc.fragment, func(t *testing.T) {
			cmd := &cobra.Command{Use: "list"}
			writer := &terminalfixture.RejectedOutput{Fragment: tc.fragment}
			cmd.SetOut(writer)

			if err := (&Options{Format: "table"}).output(cmd, tc.result); !errors.Is(err, io.ErrClosedPipe) || !writer.Failed {
				t.Fatalf("falha de apresentação não preservada: %v", err)
			}
		})
	}
}

func (w unavailableDestinationWriter) Write([]byte) (int, error) {
	return 0, w.reason
}
