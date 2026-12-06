package list

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

type clientWithCloseFailure struct {
	*fakeClient
	cause error
}

type clientThatCancelsListing struct {
	*fakeClient
	cancel context.CancelFunc
	calls  int
}

func TestListQueryRejectsTimezoneBeforeAuth(t *testing.T) {
	// Cenário: LOG-LIST-053 — Recusa timezone inválido antes de autenticar
	// Dado um projeto com fuso horário não reconhecido
	// Quando a consulta preparar a origem remota
	// Então deve rejeitar a configuração sem abrir conexão

	source := testListSource()
	connected := false
	o := &Options{MaxResults: 10, Depth: 0, period: &contract.Period{
		From:  time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}}
	o.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		connected = true
		return fixture(), nil
	}
	chosen := inventory.Context{Project: "app", Environment: "development", Logs: &inventory.LogProfile{Format: "generic", Timezone: "Region/Invalid"}}

	_, err := o.querySources(context.Background(), chosen, []inventory.Source{source})
	if err == nil || !strings.Contains(err.Error(), "fuso horário do projeto inválido") || connected {
		t.Fatalf("timezone inválida deve falhar antes da primeira conexão: %v", err)
	}
}

func TestListQuerySecondRootFailureClosesConnection(t *testing.T) {
	// Cenário: LOG-LIST-054 — Fecha sessão quando a segunda raiz falha
	// Dado um servidor cuja segunda raiz de logs não existe
	// Quando a listagem percorrer os diretórios
	// Então deve informar a falha e encerrar a sessão

	client := fixture()
	source := testListSource()
	source.Paths = []string{"/var/log/app", "/var/log/inexistente"}
	o := &Options{MaxResults: 100, Depth: 0}
	o.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		return client, nil
	}

	_, err := o.querySources(context.Background(), inventory.Context{Project: "app", Environment: "development"}, []inventory.Source{source})
	if err == nil || !strings.Contains(err.Error(), "inexistente") || client.closed != 1 {
		t.Fatalf("falha de listagem de segunda raiz não pode deixar sessão aberta: %v / %+v", err, client)
	}
}

func TestListQueryCloseErrorPreventsSuccess(t *testing.T) {
	// Cenário: LOG-LIST-007 — Propaga erro ao encerrar sessão remota
	// Dado um cliente remoto cujo fechamento retorna erro
	// Quando a consulta de listagem for concluída
	// Então deve propagar a causa e informar o fechamento malsucedido
	// E deve tentar encerrar a sessão uma única vez

	cause := errors.New("servidor encerrou a sessão de controle com falha")
	client := &clientWithCloseFailure{fakeClient: fixture(), cause: cause}
	o := &Options{MaxResults: 20, Depth: 0}
	o.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		return client, nil
	}

	_, err := o.querySources(context.Background(), inventory.Context{Project: "app", Environment: "development"}, []inventory.Source{testListSource()})
	if !errors.Is(err, cause) || client.closed != 1 || !strings.Contains(err.Error(), "encerrar conexão") {
		t.Fatalf("falha no fechamento SFTP deve interromper consulta: %v / %+v", err, client)
	}
}

func TestListQuerySamplingErrorOmitsResults(t *testing.T) {
	// Cenário: LOG-LIST-055 — Não publica metadados após falha de inspeção temporal
	// Dado um log cuja amostragem remota falha ao abrir conteúdo
	// Quando o filtro temporal inspecionar a origem
	// Então deve propagar o erro, fechar a sessão e não devolver entradas

	source := testListSource()
	client := fixture()
	o := &Options{MaxResults: 20, Depth: 0, period: &contract.Period{
		From:  time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC),
	}}
	o.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		return client, nil
	}

	result, err := o.querySources(context.Background(), inventory.Context{Project: "app", Environment: "development"}, []inventory.Source{source})
	if err == nil || !strings.Contains(err.Error(), "falha ao abrir trecho remoto") ||
		client.closed != 1 || client.opened != 1 || len(result.Entries) != 0 {
		t.Fatalf("erro de leitura para filtro temporal não pode gerar inventário de sucesso: %+v / %v", result, err)
	}
}

func TestListQueryCancellationSkipsRemainingRoots(t *testing.T) {
	// Cenário: LOG-LIST-008 — Interrompe consulta de outras raízes após cancelamento
	// Dada uma origem com duas raízes e cancelamento na primeira
	// Quando a listagem remota for executada
	// Então deve propagar o cancelamento e encerrar a sessão
	// E não deve consultar a segunda raiz

	client := &clientThatCancelsListing{fakeClient: fixture()}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	client.cancel = cancel
	source := testListSource()
	source.Paths = []string{"/var/log/app", "/var/log/outra-aplicacao"}
	o := &Options{MaxResults: 20, Depth: 0}
	o.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		return client, nil
	}

	_, err := o.querySources(ctx, inventory.Context{Project: "app", Environment: "development"}, []inventory.Source{source})
	if !errors.Is(err, context.Canceled) || client.closed != 1 || client.calls != 1 {
		t.Fatalf("cancelamento durante primeira raiz deve impedir qualquer outra visita: %v / %+v", err, client)
	}
}

func TestListQueryRejectsInvalidRemoteSize(t *testing.T) {
	// Cenário: LOG-LIST-056 — Recusa tamanho remoto inválido sem resultado parcial
	// Dado um servidor que anuncia tamanho de arquivo inválido
	// Quando a listagem processar os metadados
	// Então deve encerrar a sessão sem publicar resultado inválido

	for _, scenario := range []struct {
		name  string
		sizes []int64
		want  string
	}{
		// Cenário: Recusa tamanho negativo sem publicar resultado parcial
		{"tamanho negativo", []int64{-1}, "tamanho inválido"},
		// Cenário: Recusa soma de tamanhos acima do limite sem resultado parcial
		{"estouro na soma dos arquivos", []int64{math.MaxInt64, 1}, "excede o limite"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			client := fixture()

			remoteEntries := make([]remote.Entry, len(scenario.sizes))
			for i, size := range scenario.sizes {
				name := "arquivo-" + string(rune('a'+i)) + ".log"
				remoteEntries[i] = remote.Entry{
					Name: name, Path: "/var/log/app/" + name, Size: size,
				}
			}

			client.listings["/var/log/app"] = remoteEntries
			o := &Options{MaxResults: 10, Depth: 0}
			o.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
				return client, nil
			}
			started, done := false, false
			o.onSummaryStart = func() { started = true }
			o.onSummaryDone = func() { done = true }

			got, err := o.querySources(context.Background(), inventory.Context{
				Name: "alpha/app/development", Project: "app", Environment: "development",
			}, []inventory.Source{testListSource()})
			if err == nil || !strings.Contains(err.Error(), scenario.want) ||
				got.Status != "" || len(got.Entries) != 0 ||
				client.closed != 1 || client.opened != 0 || !started || done {
				t.Fatalf("soma inválida deve falhar sem saída parcial: %+v / %v / fechado=%d", got, err, client.closed)
			}
		})
	}
}

func TestListQueryInvalidWASRegexClosesConnection(t *testing.T) {
	// Cenário: LOG-LIST-057 — Fecha conexão após detectar regex WAS inválida
	// Dado um perfil WebSphere com regex inválida
	// Quando a origem for validada após conexão
	// Então deve fechar a sessão sem apresentar arquivos

	source := testListSource()
	source.Kind = "ibm-was"
	client := fixture()

	var opened int

	options := &Options{MaxResults: 50, Depth: 1, Category: "all"}
	options.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		opened++
		return client, nil
	}
	selected := inventory.Context{
		Name: "equipe/app/development", Project: "app", Environment: "development",
		Logs: &inventory.LogProfile{
			Format: "was", AppPrefixes: []string{"app"}, JVMRegex: "[",
		},
	}

	result, err := options.querySources(context.Background(), selected, []inventory.Source{source})
	if err == nil || !strings.Contains(err.Error(), "perfil de logs") ||
		opened != 1 || client.closed != 1 || result.Status != "" ||
		len(result.Entries) != 0 {
		t.Fatalf("regex de inventário inválida deve fechar sessão sem apresentar arquivos: %+v / %v, conexões=%d, fechamento=%d",
			result, err, opened, client.closed)
	}
}

// A consulta por período não deve abrir uma conexão quando o fuso declarado
// no inventário é inválido; o erro precisa apontar diretamente o cadastro.
func TestListQueryRejectsTimezoneBeforeQueries(t *testing.T) {
	// Cenário: LOG-LIST-058 — Valida fuso do projeto antes de consultar origens
	// Dado um contexto de logs com timezone inexistente
	// Quando a consulta remota for preparada
	// Então deve rejeitar a origem sem prosseguir com a listagem

	period := contract.Period{}
	options := Options{MaxResults: 100, period: &period}
	selected := inventory.Context{
		Name: "equipe/app/development",
		Logs: &inventory.LogProfile{Timezone: "Regiao/Inexistente"},
	}

	_, err := options.querySources(context.Background(), selected, nil)
	if err == nil || !strings.Contains(err.Error(), "fuso horário do projeto inválido") {
		t.Fatalf("consulta não pode aceitar fuso inexistente: %v", err)
	}
}

// FTP/FTPS ainda não possui amostragem parcial validada: mesmo com período,
// a listagem deve preservar os candidatos por metadados sem abrir seus bytes.
// Descartar um arquivo pelo mtime poderia ocultar eventos do período solicitado.
func TestListQueryFTPSPeriodPreservesCandidatesWithoutOpen(t *testing.T) {
	// Cenário: LOG-LIST-059 — Filtra FTPS por metadados sem abrir conteúdo
	// Dado um servidor FTPS com arquivos potencialmente elegíveis
	// Quando uma listagem com filtro temporal for solicitada
	// Então deve preservar candidatos incertos sem ler conteúdo remoto e fechar a sessão

	client := fixture()
	period := &contract.Period{
		From:  time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC),
	}
	source := testListSource()
	source.Protocol = "ftps"
	opts := &Options{MaxResults: 20, Depth: 0, Category: "all", period: period}
	opts.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		return client, nil
	}
	selected := inventory.Context{
		Name: "equipe/app/development", Project: "app", Environment: "development",
	}

	result, err := opts.querySources(context.Background(), selected, []inventory.Source{source})
	if err != nil {
		t.Fatalf("listagem FTPS por metadados não deve exigir leitura parcial: %v", err)
	}

	if len(result.Entries) != 1 || result.Entries[0].Path != "/var/log/app/SystemOut.log" {
		t.Fatalf("o arquivo ainda deve ser candidato apesar do mtime anterior ao período: %+v", result.Entries)
	}

	if client.opened != 0 || client.closed != 1 {
		t.Fatalf("listagem FTPS deve apenas consultar metadados e fechar a sessão: leituras=%d, fechamentos=%d", client.opened, client.closed)
	}
}

func TestListQuerySortsSimilarNames(t *testing.T) {
	// Cenário: Ordena arquivos com nomes semelhantes de forma previsível
	entries := []Entry{
		{Server: "server-b", root: "/var/log", Path: "/var/log/b.log"},
		{Server: "server-a", root: "/var/log", Path: "/var/log/ERROR.log"},
		{Server: "server-a", root: "/var/log", Path: "/var/log/error.log"},
		{Server: "server-a", root: "/var/log", Path: "/var/log/a.log"},
		{Server: "server-a", root: "/opt/logs", Path: "/opt/logs/zzz.log"},
	}
	want := []string{
		"/opt/logs/zzz.log",
		"/var/log/a.log",
		"/var/log/ERROR.log",
		"/var/log/error.log",
		"/var/log/b.log",
	}

	for round := 0; round < 2; round++ {
		sorted := sortedEntries(entries)
		if len(sorted) != len(want) {
			t.Fatalf("listagem perdeu entradas na ordenação: %+v", sorted)
		}

		for i, item := range sorted {
			if item.Path != want[i] {
				t.Fatalf("a comparação deve usar servidor, raiz e nome sem perder desempate: índice=%d esperado=%s obtido=%s",
					i, want[i], item.Path)
			}
		}
	}

	if entries[0].Path != "/var/log/b.log" {
		t.Fatal("a ordenação não pode alterar o slice original compartilhado")
	}
}

func TestListQueryNoAddressUsesServerID(t *testing.T) {
	// Cenário: Identifica o servidor sem endereço na consulta
	entries := []Entry{
		{Server: "servidor-b", root: "/var/log", Path: "/var/log/erro-b.log"},
		{Server: "servidor-a", root: "/var/log", Path: "/var/log/erro-a.log"},
	}

	_, metadata, keys := groupedEntries(entries, nil)
	if len(keys) != 2 || keys[0].server != "servidor-a" || keys[1].server != "servidor-b" {
		t.Fatalf("grupos sem endereço devem continuar determinísticos: %+v", keys)
	}

	for _, key := range keys {
		if metadata[key].address != "" || len(key.server) == 0 {
			t.Fatalf("endereço não cadastrado não pode ser fabricado: %+v", metadata[key])
		}
	}
}

func TestListQuerySortsCaseVariantNames(t *testing.T) {
	// Cenário: Ordena nomes de arquivos com diferenças de maiúsculas
	entries := []Entry{
		{Server: "app", root: "/logs", Path: "/logs/FILE.log"},
		{Server: "APP", root: "/logs", Path: "/logs/file.log"},
		{Server: "app", root: "/LOGS", Path: "/LOGS/b.log"},
		{Server: "app", root: "/logs", Path: "/logs/file.log"},
		{Server: "app", root: "/logs", Path: "/logs/FILE.log"},
	}

	ordered := sortedEntries(entries)
	if len(ordered) != len(entries) {
		t.Fatalf("ordenação não pode perder entradas: %+v", ordered)
	}

	for i := 1; i < len(ordered); i++ {
		prior, current := ordered[i-1], ordered[i]
		if prior.Server == "app" && current.Server == "APP" {
			t.Fatalf("desempate por maiúsculas deve ser estável: %+v", ordered)
		}
	}

	if ordered[0].Server != "APP" || ordered[1].root != "/LOGS" ||
		ordered[2].Path != "/logs/FILE.log" || ordered[4].Path != "/logs/file.log" {
		t.Fatalf("ordem por servidor, raiz e caminho relativo deve ser previsível: %+v", ordered)
	}
}

func TestListQueryRedistributesUnusedBudget(t *testing.T) {
	// Cenário: Redistribui limite não utilizado sem excluir as origens restantes
	sources, clients := listRedistributionFixture()

	var connected []string

	o := &Options{Depth: 0, MaxResults: 5}
	o.connectRemote = func(_ context.Context, source inventory.Source, _ credentials.Vault, _ bool) (remote.Client, error) {
		connected = append(connected, source.Name)
		return clients[source.Name], nil
	}

	got, err := o.querySources(context.Background(), inventory.Context{Name: "equipe/app/development"}, sources)
	if err != nil || got.Status != "success" || !got.Truncated || got.Servers != 3 ||
		got.Files != 5 || len(got.Entries) != 5 || got.TotalBytes != 50 || len(got.checkedRoots) != 3 {
		t.Fatalf("limite global não redistribuído corretamente: %+v / %v", got, err)
	}

	if strings.Join(connected, ",") != "host-a,host-b,host-c" {
		t.Fatalf("todas as origens devem ser consultadas em ordem: %v", connected)
	}

	assertListRedistribution(t, got, clients)
}

func testListSource() inventory.Source {
	return inventory.Source{
		Name: "servidor-01", Address: "192.0.2.10", Protocol: "sftp", Paths: []string{"/var/log/app"},
		Access: &inventory.Access{Read: true}, Auth: &inventory.AuthProfile{Method: "ssh-agent"},
	}
}

func (c *clientWithCloseFailure) Close() error {
	if err := c.fakeClient.Close(); err != nil {
		return errors.Join(c.cause, err)
	}

	return c.cause
}

func (c *clientThatCancelsListing) List(ctx context.Context, path string) ([]remote.Entry, error) {
	c.calls++

	result, err := c.fakeClient.List(ctx, path)
	if c.calls == 1 {
		c.cancel()
	}

	return result, err
}

func listRedistributionFixture() ([]inventory.Source, map[string]*fakeClient) {
	sources := []inventory.Source{testListSource(), testListSource(), testListSource()}
	clients := map[string]*fakeClient{}

	for i := range sources {
		id := "host-" + string(rune('a'+i))
		sources[i].Name = id
		client := fixture()
		client.listings["/var/log/app"] = nil

		if i > 0 {
			for _, name := range []string{"a.log", "b.log", "c.log", "d.log"} {
				client.listings["/var/log/app"] = append(client.listings["/var/log/app"], remote.Entry{
					Name: name, Path: "/var/log/app/" + name, Size: 10,
				})
			}
		}

		clients[id] = client
	}

	return sources, clients
}

func assertListRedistribution(t *testing.T, got Result, clients map[string]*fakeClient) {
	t.Helper()

	counts := map[string]int{}
	for _, entry := range got.Entries {
		counts[entry.Server]++
	}

	if counts["host-a"] != 0 || counts["host-b"] != 3 || counts["host-c"] != 2 {
		t.Fatalf("distribuição inesperada: %v", counts)
	}

	for id, client := range clients {
		if client.closed != 1 || client.opened != 0 {
			t.Fatalf("sessão de %s deve ser encerrada sem ler conteúdo: %+v", id, client)
		}
	}
}
