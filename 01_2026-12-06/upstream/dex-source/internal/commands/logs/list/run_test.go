package list

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

type fakeClient struct {
	listings map[string][]remote.Entry
	opened   int
	closed   int
}

func TestListReadsMetadataWithoutOpeningLogs(t *testing.T) {
	// Cenário: LOG-LIST-003 — Obtém metadados sem abrir conteúdo dos logs
	// Dada uma origem remota com arquivos e diretórios
	// Quando a consulta dos metadados for executada
	// Então deve retornar quantidades, tamanhos e contexto do inventário
	// E deve abrir uma conexão e encerrá-la sem ler o conteúdo dos arquivos

	fake := fixture()
	ligacoes := 0
	o := &Options{Depth: 1, MaxResults: 100, connectRemote: func(
		context.Context, inventory.Source, credentials.Vault, bool,
	) (remote.Client, error) {
		ligacoes++
		return fake, nil
	}}
	sources := []inventory.Source{{Name: "dev-01", Address: "192.0.2.29", Kind: "ibm-was", Protocol: "sftp", Paths: []string{"/var/log/app"}}}

	got, err := o.querySources(context.Background(), inventory.Context{Name: "exemplo/app/development", Organization: "exemplo", Project: "app", Environment: "development"}, sources)
	if err != nil {
		t.Fatal(err)
	}

	assertListedMetadata(t, got)

	if ligacoes != 1 || fake.opened != 0 || fake.closed != 1 {
		t.Fatalf("a listagem deve abrir somente a conexão: conexões=%d leitura=%d fechamentos=%d", ligacoes, fake.opened, fake.closed)
	}

	for _, entry := range got.Entries {
		if entry.environment != "development" || entry.address != "192.0.2.29" || entry.kind != "ibm-was" {
			t.Fatalf("a apresentação deve receber metadados do contexto e inventário: %+v", entry)
		}
	}
}

func TestListDryRunSkipsConnections(t *testing.T) {
	// Cenário: LOG-LIST-004 — Apresenta prévia sem consultar a rede
	// Dada uma origem remota selecionada para prévia
	// Quando a listagem dry-run for solicitada
	// Então deve produzir um resultado planejado com a fonte
	// E não deve chamar o conector remoto

	o := &Options{DryRun: true, MaxResults: 200, connectRemote: func(
		context.Context, inventory.Source, credentials.Vault, bool,
	) (remote.Client, error) {
		t.Fatal("prévia tentou acessar o servidor")
		return nil, nil
	}}

	got, err := o.querySources(context.Background(), inventory.Context{Name: "exemplo/app/development", Organization: "exemplo", Project: "app", Environment: "development"},
		[]inventory.Source{{Name: "dev-01", Protocol: "sftp", Paths: []string{"/var/log/app"}}})
	if err != nil {
		t.Fatal(err)
	}

	if got.Status != "planned" || got.RemoteChecked || len(got.Entries) != 1 ||
		got.Entries[0].Type != "fonte" {
		t.Fatalf("prévia deve apresentar somente fontes: %+v", got)
	}
}

func TestListRespectsGlobalLimit(t *testing.T) {
	// Cenário: LOG-LIST-005 — Trunca listagem ao atingir o limite global
	// Dada uma origem com mais entradas do que o limite permitido
	// Quando a listagem for executada com limite de uma entrada
	// Então deve retornar uma entrada e indicar truncamento
	// E não deve abrir conteúdo dos logs

	fake := fixture()
	o := &Options{MaxResults: 1, connectRemote: func(
		context.Context, inventory.Source, credentials.Vault, bool,
	) (remote.Client, error) {
		return fake, nil
	}}

	got, err := o.querySources(context.Background(), inventory.Context{Name: "exemplo/app/development", Organization: "exemplo", Project: "app", Environment: "development"},
		[]inventory.Source{{Name: "dev-01", Protocol: "sftp", Paths: []string{"/var/log/app"}}})
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Entries) != 1 || !got.Truncated || fake.opened != 0 {
		t.Fatalf("limite total não respeitado: %+v", got)
	}
}

func TestListPreservesCancellation(t *testing.T) {
	// Cenário: LOG-LIST-060 — Recusa listar quando contexto já está cancelado
	// Dado um contexto cancelado antes da conexão
	// Quando a listagem iniciar
	// Então deve devolver context.Canceled sem conectar ao servidor

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	o := &Options{MaxResults: 20, connectRemote: func(
		context.Context, inventory.Source, credentials.Vault, bool,
	) (remote.Client, error) {
		t.Fatal("não deve conectar após cancelamento")
		return nil, nil
	}}

	_, err := o.querySources(ctx, inventory.Context{Name: "exemplo/app/development", Organization: "exemplo", Project: "app", Environment: "development"},
		[]inventory.Source{{Name: "dev-01", Protocol: "sftp", Paths: []string{"/var/log/app"}}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("esperado cancelamento, recebido: %v", err)
	}
}

func TestListDryRunOmitsTableAndConnection(t *testing.T) {
	// Cenário: LOG-LIST-061 — Não apresenta resultados remotos na prévia offline
	// Dado um pedido dry-run com origem cadastrada
	// Quando o plano for exibido
	// Então deve mostrar a fonte sem tabela ou confirmação de conexão

	t.Setenv("NO_COLOR", "1")

	o := &Options{Format: "table", DryRun: true}

	var capturedOutput bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&capturedOutput)

	err := o.output(cmd, Result{
		Status: "planned", RemoteChecked: false, Servers: 1,
		Entries: []Entry{{Server: "dev-29", Path: "/var/log/app", Type: "fonte"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	if !strings.Contains(got, "/var/log/app") || !strings.Contains(got, "sem conexão remota") {
		t.Fatalf("a prévia deve exibir somente a fonte e o estado offline: %s", got)
	}

	for _, extraFragment := range []string{"┌", "│", "MODIFICADO", "arquivos remotos consultados"} {
		if strings.Contains(got, extraFragment) {
			t.Errorf("a prévia não deve conter %q: %s", extraFragment, got)
		}
	}
}

func TestListGuidesUnknownSSHHostKey(t *testing.T) {
	// Cenário: LOG-LIST-062 — Orienta confiança SSH sem recomendar bypass
	// Dado um erro de chave SSH desconhecida
	// Quando a listagem apresentar a orientação
	// Então deve mencionar known_hosts sem recomendar desativar a validação

	errorValue := errors.New("ssh: handshake failed: knownhosts: key is unknown")

	message := connectionErrorHint(errorValue, false)
	if !strings.Contains(message, "Chave SSH desconhecida") ||
		!strings.Contains(message, "known_hosts") {
		t.Fatalf("a orientação deve preservar a verificação de segurança: %q", message)
	}

	if strings.Contains(strings.ToLower(message), "desative") ||
		strings.Contains(message, "StrictHostKeyChecking=no") {
		t.Fatalf("a orientação não pode recomendar ignorar a identidade do servidor: %q", message)
	}
}

func TestListExecutesRemoteStagesInOrder(t *testing.T) {
	// Cenário: LOG-LIST-063 — Executa etapas remotas na sequência de consulta
	// Dado uma origem remota que responde às operações de listagem
	// Quando os metadados forem consultados
	// Então deve anunciar etapas na ordem e evitar leitura de conteúdo

	fake := fixture()

	var stageOrder []string

	o := &Options{MaxResults: 50, Depth: 0}
	o.onServerStart = func(name string) { stageOrder = append(stageOrder, "conectando:"+name) }
	o.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		stageOrder = append(stageOrder, "autenticando")
		return fake, nil
	}
	o.onServerConnected = func(name string) { stageOrder = append(stageOrder, "conectado:"+name) }
	o.onServer = func(name string, _ int, _ int, _ time.Duration) {
		stageOrder = append(stageOrder, "listado:"+name)
	}
	o.onSummaryStart = func() { stageOrder = append(stageOrder, "conferindo-tamanhos") }
	o.onSummaryDone = func() { stageOrder = append(stageOrder, "tamanhos-conferidos") }

	result, err := o.querySources(context.Background(), inventory.Context{Name: "exemplo/app/development", Organization: "exemplo", Project: "app", Environment: "development"},
		[]inventory.Source{{Name: "dev-01", Protocol: "sftp", Paths: []string{"/var/log/app"}}})
	if err != nil {
		t.Fatal(err)
	}

	expected := []string{
		"conectando:dev-01",
		"autenticando",
		"conectado:dev-01",
		"listado:dev-01",
		"conferindo-tamanhos",
		"tamanhos-conferidos",
	}
	if len(stageOrder) != len(expected) {
		t.Fatalf("etapas inesperadas: %v", stageOrder)
	}

	for i, stage := range expected {
		if stageOrder[i] != stage {
			t.Errorf("etapa %d: esperada %q, recebida %q", i, stage, stageOrder[i])
		}
	}

	if result.Files != 1 || result.Directories != 1 || result.TotalBytes != 4096 {
		t.Fatalf("a conferência deve usar somente metadados de arquivos: %+v", result)
	}
}

func TestListDryRunOmitsRemoteStages(t *testing.T) {
	// Cenário: LOG-LIST-064 — Não inicia etapas remotas no modo dry-run
	// Dado uma prévia offline com callbacks de conexão e transferência
	// Quando o comando apresentar o plano
	// Então não deve disparar callbacks de operações remotas

	o := &Options{DryRun: true, DemoProgress: true, MaxResults: 10}
	o.onServerStart = func(string) { t.Fatal("prévia tentou conectar") }
	o.onServerConnected = func(string) { t.Fatal("prévia declarou conexão") }
	o.onServer = func(string, int, int, time.Duration) { t.Fatal("prévia declarou listagem") }
	o.onSummaryStart = func() { t.Fatal("prévia tentou conferir tamanhos remotos") }

	o.onSummaryDone = func() { t.Fatal("prévia declarou tamanhos remotos") }
	if _, err := o.querySources(context.Background(), inventory.Context{Name: "exemplo/app/development", Organization: "exemplo", Project: "app", Environment: "development"},
		[]inventory.Source{{Name: "dev-01", Paths: []string{"/var/log/app"}}}); err != nil {
		t.Fatal(err)
	}
}

func TestListGroupsByQueriedRoot(t *testing.T) {
	// Cenário: LOG-LIST-065 — Apresenta raiz sem modificar caminhos operacionais
	// Dado um resultado de log com caminho absoluto de origem
	// Quando a tabela for agrupada por raiz consultada
	// Então deve preservar o caminho absoluto utilizado na coleta

	fake := fixture()
	o := &Options{MaxResults: 100, Depth: 1, connectRemote: func(
		context.Context, inventory.Source, credentials.Vault, bool,
	) (remote.Client, error) {
		return fake, nil
	}}

	result, err := o.querySources(context.Background(), inventory.Context{Name: "exemplo/app/development", Organization: "exemplo", Project: "app", Environment: "development"},
		[]inventory.Source{{Name: "dev-01", Protocol: "sftp", Paths: []string{"/var/log/app"}}})
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range result.Entries {
		if entry.root != "/var/log/app" {
			t.Errorf("a fonte original deve ser mantida para a apresentação: %+v", entry)
		}

		if !strings.HasPrefix(entry.Path, "/var/log/app/") {
			t.Errorf("o caminho de coleta precisa continuar absoluto: %s", entry.Path)
		}
	}
}

func TestListQueriesAllServersDespiteGlobalLimit(t *testing.T) {
	// Cenário: LOG-LIST-066 — Distribui orçamento mantendo todas as fontes
	// Dado dois servidores de logs e um limite global de resultados
	// Quando a consulta executar as listagens
	// Então deve consultar e fechar ambos os servidores preservando grupos distintos

	sources := []inventory.Source{
		{Name: "dev-a", Address: "192.0.2.10", Protocol: "sftp", Paths: []string{"/logs/a"}},
		{Name: "dev-b", Address: "192.0.2.20", Protocol: "sftp", Paths: []string{"/logs/b"}},
	}
	clients := map[string]*fakeClient{}

	for _, source := range sources {
		var files []remote.Entry

		for n := 1; n <= 5; n++ {
			name := fmt.Sprintf("arquivo-%d.log", n)
			files = append(files, remote.Entry{
				Name: name, Path: source.Paths[0] + "/" + name,
				Size: 100,
			})
		}

		clients[source.Name] = &fakeClient{
			listings: map[string][]remote.Entry{source.Paths[0]: files},
		}
	}

	var connected []string

	o := &Options{Depth: 0, MaxResults: 4}
	o.connectRemote = func(_ context.Context, source inventory.Source,
		_ credentials.Vault, _ bool) (remote.Client, error) {
		connected = append(connected, source.Name)
		return clients[source.Name], nil
	}

	result, err := o.querySources(context.Background(), inventory.Context{
		Name: "cliente/projeto/development", Project: "projeto", Environment: "development",
	}, sources)
	if err != nil {
		t.Fatal(err)
	}

	if !result.multiServer || !result.Truncated ||
		result.Servers != 2 || len(result.checkedRoots) != 2 ||
		len(result.Entries) != 4 || len(connected) != 2 {
		t.Fatalf("ambos os servidores devem ser consultados com limite global: %+v, conexões: %v",
			result, connected)
	}

	if result.checkedRoots[0].address != "192.0.2.10" ||
		result.checkedRoots[1].address != "192.0.2.20" {
		t.Fatalf("os grupos consultados devem preservar o IP: %+v", result.checkedRoots)
	}

	assertGlobalListDistribution(t, result)

	if clients["dev-a"].closed != 1 || clients["dev-b"].closed != 1 {
		t.Fatal("ambas as conexões devem ser fechadas")
	}
}

func TestListRejectsInsufficientGlobalLimit(t *testing.T) {
	// Cenário: LOG-LIST-067 — Exige limite suficiente antes de conectar aos servidores
	// Dado um número máximo de resultados inferior ao de origens
	// Quando a listagem validar o pedido
	// Então deve recusar a operação antes de conectar

	o := &Options{MaxResults: 1, connectRemote: func(
		context.Context, inventory.Source, credentials.Vault, bool,
	) (remote.Client, error) {
		t.Fatal("limite inválido não deve abrir conexões")
		return nil, nil
	}}

	_, err := o.querySources(context.Background(), inventory.Context{Project: "app"},
		[]inventory.Source{{Name: "dev-a"}, {Name: "dev-b"}})
	if err == nil || !strings.Contains(err.Error(), "--max-results") {
		t.Fatalf("limite inferior à quantidade de servidores deve falhar: %v", err)
	}
}

func TestListRejectsUnauthorizedBeforeConnection(t *testing.T) {
	// Cenário: LOG-LIST-068 — Recusa origem não autorizada antes de conectar
	// Dado um inventário com restrições de leitura, autenticação ou adapter indisponível
	// Quando a listagem validar as origens
	// Então deve interromper sem estabelecer conexão remota

	for _, tc := range []struct{ name, file, from, to, expected string }{
		// Cenário: Recusa origem sem autorização para listar logs
		{"read permission revoked", "logs.yaml", "actions: [list, get, search]", "actions: [get, search]", "nenhuma origem"},
		// Cenário: Recusa conexão sem autenticação declarada
		{"undeclared authentication", "connections.yaml", "auth: {", "credential: {", "schema"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prepareListInventory(t)

			changeUnauthorizedListInventory(t, tc.file, tc.from, tc.to)

			options, _, calls := listSourcesFixture(t)

			_, err := runRealisticList(t, options)
			if err == nil || !strings.Contains(err.Error(), tc.expected) || len(*calls) != 0 {
				t.Fatalf("inventário sem autorização não deve conectar: %v / %v", err, *calls)
			}
		})
	}

	t.Run("missing provider adapter", func(t *testing.T) {
		// Cenário: Recusa plataforma sem adapter compilado antes de conectar
		prepareListInventory(t)
		t.Setenv("DEX_CONFIG", filepath.Join("..", "..", "..", "..", "testdata", "inventory", "v5", "valid", "platform-openshift", "index.yaml"))
		options, _, calls := listSourcesFixture(t)
		options.Selection.Project = "api"
		options.Selection.Env = "production"

		_, err := runRealisticList(t, options)
		if err == nil || !strings.Contains(err.Error(), "adapter") || len(*calls) != 0 {
			t.Fatalf("OpenShift sem adapter compilado deve ser recusado: %v / %v", err, *calls)
		}
	})
}

func TestListDryRunSkipsVaultAndNetwork(t *testing.T) {
	// Cenário: LOG-LIST-069 — Não acessa cofre nem rede durante dry-run
	// Dado um inventário de origens com credenciais protegidas
	// Quando a prévia offline for executada
	// Então deve produzir planejamento sem consultar credenciais ou conexões

	prepareListInventory(t)
	options, _, calls := listSourcesFixture(t)
	options.DryRun = true

	out, err := runRealisticList(t, options)
	if err != nil {
		t.Fatal(err)
	}

	var result Result
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatal(err)
	}

	if result.Status != "planned" || result.RemoteChecked || len(*calls) != 0 || result.Files != 0 {
		t.Fatalf("dry-run v5 não deve consultar fontes: %+v / %v", result, *calls)
	}
}

func TestListOnlyQueriesAuthorizedPath(t *testing.T) {
	// Cenário: LOG-LIST-006 — Consulta somente o servidor correspondente ao caminho
	// Dado um inventário com fontes em raízes diferentes
	// Quando a listagem usar o caminho autorizado de apenas uma fonte
	// Então deve consultar somente o servidor correspondente
	// E não deve conectar ao servidor excluído pelo filtro

	prepareListInventory(t)
	options, clients, calls := listSourcesFixture(t)
	options.Path = "/var/log/b"

	out, err := runRealisticList(t, options)
	if err != nil {
		t.Fatal(err)
	}

	var result Result
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatal(err)
	}

	if result.Servers != 1 || result.Files != 1 || len(*calls) != 1 || (*calls)[0] != "dev-b" ||
		clients["dev-a"].opened != 0 || clients["dev-a"].closed != 0 || clients["dev-b"].closed != 1 {
		t.Fatalf("filtro deve excluir servidor fora da raiz autorizada: %+v / %v", result, *calls)
	}
}

func TestListNoMatchesReturnsEmptyResult(t *testing.T) {
	// Cenário: LOG-LIST-070 — Mantém resultado vazio após consulta remota válida
	// Dado uma origem remota sem arquivos correspondentes
	// Quando a listagem terminar
	// Então deve declarar ausência de entradas sem inventar arquivos e fechar a sessão

	prepareListInventory(t)
	options, clients, _ := listSourcesFixture(t)
	options.Name = "arquivo-que-nao-existe\\.log"

	out, err := runRealisticList(t, options)
	if err != nil {
		t.Fatal(err)
	}

	var result Result
	if err := json.Unmarshal([]byte(out), &result); err != nil ||
		result.Status != "success" || result.Files != 0 || result.TotalBytes != 0 ||
		len(result.Entries) != 0 || !result.RemoteChecked {
		t.Fatalf("ausência de correspondências deve ser sucesso sem arquivos fictícios: %+v / %v", result, err)
	}

	for _, client := range clients {
		if client.closed != 1 {
			t.Fatalf("sessões remotas devem ser fechadas: %+v", client)
		}
	}
}

func TestListConnectionFailurePreventsSuccess(t *testing.T) {
	// Cenário: LOG-LIST-071 — Não informa sucesso após falha de handshake remoto
	// Dado um conector que retorna falha de handshake
	// Quando a listagem tentar acessar o servidor
	// Então deve propagar o erro e não produzir status de sucesso

	prepareListInventory(t)
	options, _, _ := listSourcesFixture(t)

	var attempted int

	options.connectRemote = func(_ context.Context, source inventory.Source, _ credentials.Vault, _ bool) (remote.Client, error) {
		attempted++
		return nil, errors.New("servidor recusou conexão no handshake")
	}

	out, err := runRealisticList(t, options)
	if err == nil || !strings.Contains(err.Error(), "handshake") || attempted != 1 ||
		strings.Contains(out, "\"status\": \"success\"") {
		t.Fatalf("falha na conexão deve ser propagada sem resumo de sucesso: %v / %s", err, out)
	}
}

func TestListRejectsIncompatibleCategory(t *testing.T) {
	// Cenário: LOG-LIST-072 — Rejeita categoria WAS sem perfil autorizado
	// Dado uma fonte cuja categoria de logs exige perfil WebSphere ausente
	// Quando as opções forem validadas
	// Então deve recusar a categoria antes de conectar

	prepareListInventory(t)
	options, _, calls := listSourcesFixture(t)
	options.Category = "jvm"

	_, err := runRealisticList(t, options)
	if err == nil || !strings.Contains(err.Error(), "perfil WAS") || len(*calls) != 0 {
		t.Fatalf("categoria JVM sem perfil WAS deve ser recusada antes de conexão: %v", err)
	}
}

func TestListRejectsRegexBeforeInventory(t *testing.T) {
	// Cenário: LOG-LIST-073 — Valida regex antes de ler inventário
	// Dado um filtro de nome com expressão regular inválida
	// Quando a consulta for iniciada
	// Então deve recusar a expressão antes de acessar origens ou inventário

	prepareListInventory(t)
	options, _, calls := listSourcesFixture(t)
	options.Name = "["
	filename := filepath.Join(t.TempDir(), "inventario-ausente.yaml")
	t.Setenv("DEX_CONFIG", filename)

	_, err := runRealisticList(t, options)
	if err == nil || !strings.Contains(err.Error(), "expressão regular inválida") || len(*calls) != 0 {
		t.Fatalf("regex inválida deve falhar antes de ler inventário: %v", err)
	}
}

func TestListRejectsMissingRootsBeforeConnection(t *testing.T) {
	// Cenário: LOG-LIST-074 — Exige raízes autorizadas para listagem
	// Dado um servidor sem diretórios de logs declarados
	// Quando a listagem preparar a origem
	// Então deve rejeitar a configuração antes de conectar

	options := &Options{}

	_, err := options.checkPaths([]inventory.Source{{Name: "dev-a", Paths: nil}})
	if err == nil || !strings.Contains(err.Error(), "não possui caminhos") {
		t.Fatalf("origem sem raiz não pode ser consultada: %v", err)
	}
}

func TestListRejectsProjectTimezoneBeforeAuth(t *testing.T) {
	// Cenário: LOG-LIST-075 — Recusa timezone de projeto inválido sem autenticar
	// Dado uma origem com fuso horário de projeto inválido
	// Quando a consulta preparar o período
	// Então deve recusar a operação sem autenticação nem sucesso

	consulted := false
	opts := &Options{MaxResults: 10, Depth: 0, Format: "table"}
	opts.period = &contract.Period{
		From:  time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}
	selected := inventory.Context{
		Name: "alpha/app/development", Project: "app", Environment: "development",
		Logs: &inventory.LogProfile{Timezone: "Zona/inexistente"},
	}
	sources := []inventory.Source{{Name: "app", Address: "192.0.2.10", Paths: []string{"/logs"}}}
	opts.onServerStart = func(string) { consulted = true }

	result, err := opts.querySources(context.Background(), selected, sources)
	if err == nil || !strings.Contains(err.Error(), "fuso horário do projeto inválido") ||
		consulted || result.Status != "" {
		t.Fatalf("fuso inválido não pode iniciar listagem nem declarar sucesso: %+v / %v", result, err)
	}
}

func TestListDemoRejectsStructuredOutputBeforeInventory(t *testing.T) {
	// Cenário: LOG-LIST-076 — Impede progresso demonstrativo em saída estruturada
	// Dado um pedido de demonstração de progresso com saída diferente de table
	// Quando o comando validar as opções
	// Então deve rejeitar a combinação antes de consultar inventário

	opts := &Options{Format: "json", DryRun: true, DemoProgress: true, MaxResults: 10, Depth: 0}
	if err := opts.validate(); err == nil || !strings.Contains(err.Error(), "--demo-progress exige saída table") {
		t.Fatalf("demonstração com saída estruturada não deve poluir JSON: %v", err)
	}
}

func TestListRendersTableSizesAndBorders(t *testing.T) {
	// Cenário: Renderiza tamanhos e bordas corretamente na tabela
	var capturedOutput bytes.Buffer
	if err := renderTable(&capturedOutput, []Entry{
		{Server: "dev-01", root: "/var/log/app", Type: "arquivo", Path: "/var/log/app/SystemOut.log",
			Bytes: 2048, Modified: "2026-11-20T12:00:00Z"},
		{Server: "dev-01", root: "/var/log/app", Type: "diretório", Path: "/var/log/app/cluster"},
	}); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	for _, fragment := range []string{"┌", "└", "SystemOut.log", "2.0 KiB", "cluster/", "MODIFICADO", "servidor:", "diretório:  /var/log/app"} {
		if !strings.Contains(got, fragment) {
			t.Errorf("tabela não contém %q:\n%s", fragment, got)
		}
	}
}

func TestListAnnouncesConnectionBeforeQuery(t *testing.T) {
	// Cenário: Anuncia a conexão antes de consultar os logs
	fake := fixture()

	var eventOrder []string

	o := &Options{MaxResults: 200, Depth: 0}
	o.onServerStart = func(name string) { eventOrder = append(eventOrder, "conectando:"+name) }
	o.onServer = func(name string, _ int, _ int, _ time.Duration) { eventOrder = append(eventOrder, "concluído:"+name) }
	o.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		eventOrder = append(eventOrder, "abriu-conexão")
		return fake, nil
	}

	_, err := o.querySources(context.Background(), inventory.Context{Name: "exemplo/app/development", Organization: "exemplo", Project: "app", Environment: "development"},
		[]inventory.Source{{Name: "dev-01", Protocol: "sftp", Paths: []string{"/var/log/app"}}})
	if err != nil {
		t.Fatal(err)
	}

	expectedStages := []string{"conectando:dev-01", "abriu-conexão", "concluído:dev-01"}
	if len(eventOrder) != len(expectedStages) {
		t.Fatalf("etapas inesperadas: %v", eventOrder)
	}

	for i, stage := range expectedStages {
		if eventOrder[i] != stage {
			t.Errorf("etapa %d: esperada %q, recebida %q", i, stage, eventOrder[i])
		}
	}
}

func TestListValidatesLimitsBeforeConnection(t *testing.T) {
	// Cenário: Valida limites de listagem antes de conectar
	for _, o := range []*Options{
		{Format: "table", Depth: -1, MaxResults: 200},
		{Format: "table", Depth: 4, MaxResults: 200},
		{Format: "table", Depth: 0, MaxResults: 0},
		{Format: "table", Depth: 0, MaxResults: 2001},
	} {
		if err := o.validate(); err == nil {
			t.Errorf("opções inválidas aceitas: %+v", o)
		}
	}
}

func TestListVerboseShowsErrorDetails(t *testing.T) {
	// Cenário: Mostra detalhes do erro no modo verboso
	errorValue := errors.New("falha simulada de conexão")
	normalMessage := connectionErrorHint(errorValue, false)
	verboseMessage := connectionErrorHint(errorValue, true)

	if strings.Contains(normalMessage, "simulada") {
		t.Fatalf("modo normal deve evitar detalhes excessivos: %q", normalMessage)
	}

	if verboseMessage != errorValue.Error() {
		t.Fatalf("verbose deve permitir diagnóstico detalhado: %q", verboseMessage)
	}
}

func TestListRejectsInvalidSizes(t *testing.T) {
	for _, testEntry := range []struct {
		name    string
		entries []Entry
	}{
		// Cenário: Recusa metadados com tamanho negativo
		{"negative size", []Entry{{Type: "arquivo", Path: "/var/log/a", Bytes: -1}}},
		// Cenário: Recusa soma de tamanhos que excede o limite
		{"size overflow", []Entry{
			{Type: "arquivo", Bytes: 1<<63 - 1},
			{Type: "arquivo", Bytes: 1},
		}},
	} {
		t.Run(testEntry.name, func(t *testing.T) {
			result := Result{Entries: testEntry.entries}
			if err := summarizeEntries(&result); err == nil {
				t.Fatal("deve rejeitar metadados inválidos")
			}
		})
	}
}

func TestListDemoRequiresOfflinePreview(t *testing.T) {
	cases := []struct {
		name       string
		options    Options
		errorValue bool
	}{
		// Cenário: Recusa demonstração sem prévia offline
		{"without dry-run", Options{Format: "table", MaxResults: 100, DemoProgress: true}, true},
		// Cenário: Recusa demonstração na saída estruturada
		{"structured output", Options{Format: "json", MaxResults: 100, DryRun: true, DemoProgress: true}, true},
		// Cenário: Aceita demonstração em tabela com prévia offline
		{"valid demo", Options{Format: "table", MaxResults: 100, DryRun: true, DemoProgress: true}, false},
		// Cenário: Aceita prévia convencional sem demonstração
		{"standard preview", Options{Format: "table", MaxResults: 100, DryRun: true}, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.options.validate()
			if (err != nil) != testCase.errorValue {
				t.Fatalf("validação inesperada: erro=%v, esperado=%v", err, testCase.errorValue)
			}
		})
	}
}

func TestListRecordsDemoMode(t *testing.T) {
	// Cenário: Registra o modo de demonstração na execução
	cmd := New()

	flag := cmd.Flags().Lookup("demo-progress")
	if flag == nil || flag.DefValue != "false" {
		t.Fatalf("--demo-progress deve ser opcional e desativado por padrão")
	}
}

func TestListExplainsConnectionErrors(t *testing.T) {
	cases := []struct {
		name       string
		errorValue string
		expected   string
	}{
		// Cenário: Orienta sobre ausência de rota da VPN
		{"VPN route", "SSH connection failed: dial tcp: connect: no route to host", "rota da VPN"},
		// Cenário: Identifica recusa da conexão TCP
		{"blocked port", "SSH connection failed: connect: connection refused", "Conexão recusada"},
		// Cenário: Identifica prazo de conexão expirado
		{"connection timeout", "SSH connection failed: dial tcp: i/o timeout", "expirou"},
		// Cenário: Identifica conexão encerrada durante negociação
		{"connection reset", "SSH handshake failed: read tcp: connection reset by peer", "Conexão encerrada"},
		// Cenário: Explica ausência de algoritmo SSH compatível
		{"algorithm negotiation", "SSH handshake failed: ssh: no common algorithm", "Negociação SSH"},
		// Cenário: Explica autenticação SSH negada
		{"authentication", "ssh: unable to authenticate, attempted methods [none password keyboard-interactive]", "Autenticação SSH negada"},
		// Cenário: Explica desafio SSH interativo não suportado
		{"interactive challenge", "ssh: handshake failed: desafio SSH interativo não suportado (2 perguntas, 2 indicadores de eco)", "interação SSH não suportada"},
		// Cenário: Orienta sobre indisponibilidade do cofre do sistema
		{"credential vault", "SSH credential unavailable: keyring unavailable", "cofre do sistema"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			message := connectionErrorHint(errors.New(testCase.errorValue), false)
			if !strings.Contains(message, testCase.expected) {
				t.Fatalf("diagnóstico incorreto: %q, esperado %q", message, testCase.expected)
			}

			if verboseMessage := connectionErrorHint(errors.New(testCase.errorValue), true); verboseMessage != testCase.errorValue {
				t.Fatalf("verbose deve preservar a causa: %q", verboseMessage)
			}
		})
	}
}

func TestListMessagesDistinguishFilesAndFolders(t *testing.T) {
	// Cenário: Diferencia arquivos e diretórios nas mensagens da listagem
	cases := []struct {
		total, files int
		want         string
	}{
		{0, 0, "Nenhum arquivo encontrado em 192.0.2.29"},
		{1, 1, "1 arquivo encontrado em 192.0.2.29"},
		{2, 2, "2 arquivos encontrados em 192.0.2.29"},
		{1, 0, "1 entrada listada em 192.0.2.29"},
		{47, 43, "47 entradas listadas em 192.0.2.29"},
	}
	for _, tc := range cases {
		if got := serverResultLabel(tc.total, tc.files, "192.0.2.29"); got != tc.want {
			t.Errorf("contagem (%d/%d): %q, esperado %q", tc.total, tc.files, got, tc.want)
		}
	}
}

func TestListSingleServerContextShowsIP(t *testing.T) {
	// Cenário: Exibe o IP no contexto de um único servidor
	selected := inventory.Context{Project: "gefor", Environment: "development"}

	one := []inventory.Source{{Name: "dev-29", Address: "192.0.2.29"}}
	if got := listContext(selected, one, ""); got != "gefor / development · 192.0.2.29" {
		t.Fatalf("contexto incorreto: %q", got)
	}

	multiple := append(one, inventory.Source{Name: "dev-30", Address: "192.0.2.30"})
	if got := listContext(selected, multiple, ""); got != "gefor / development" {
		t.Fatalf("contexto multi-servidor incorreto: %q", got)
	}
}

func TestListJSONFlagOverridesTable(t *testing.T) {
	// Cenário: Prioriza a saída JSON global sem misturar progresso textual
	prepareListInventory(t)
	o, clients, calls := listSourcesFixture(t)
	o.Format = "table"
	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("no-input", true, "")
	root.PersistentFlags().Bool("verbose", false, "")
	root.AddCommand(&cobra.Command{Use: "list", RunE: func(c *cobra.Command, _ []string) error { return o.run(c) }})

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"--json", "list"})

	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	var result Result
	if err := json.Unmarshal(output.Bytes(), &result); err != nil || result.Status != "success" ||
		!result.RemoteChecked || result.Files != 3 || result.TotalBytes != 220 || result.Servers != 2 {
		t.Fatalf("resultado JSON inconsistente: %s / %v", output.String(), err)
	}

	if len(*calls) != 2 || clients["dev-a"].closed != 1 || clients["dev-b"].closed != 1 {
		t.Fatal("consulta deve encerrar ambas as sessões")
	}
}

func TestListDemoShowsOfflinePlan(t *testing.T) {
	// Cenário: Identifica demonstração offline sem consultar servidores
	prepareListInventory(t)
	o, _, calls := listSourcesFixture(t)
	o.Format, o.DryRun, o.DemoProgress = "table", true, true

	out, err := runRealisticList(t, o)
	if err != nil || len(*calls) != 0 || !strings.Contains(out, "demonstração") ||
		!strings.Contains(out, "sem conexão remota") || strings.Contains(out, "Conectado ao servidor") {
		t.Fatalf("demonstração deve apresentar somente o plano offline: %s / %v", out, err)
	}
}

func TestListProgressUsesSourceIDWithoutAddress(t *testing.T) {
	// Cenário: Preserva identidade da origem no progresso quando não há endereço
	selected, sources := interactiveSelectionSources()
	sources[0].Address = ""
	id := sources[0].Name
	sources[0].Paths = []string{"/var/log/app"}
	client := fixture()
	o := &Options{Format: "table", Depth: 0, MaxResults: 100}
	o.Selection.Project, o.Selection.Env = selected.Project, selected.Environment
	o.resolveSelection = func(*cobra.Command) (inventory.Context, []inventory.Source, error) {
		return selected, sources, nil
	}
	o.interactiveSelection = func() bool { return false }
	o.connectRemote = func(_ context.Context, source inventory.Source, _ credentials.Vault, _ bool) (remote.Client, error) {
		if source.Name != id {
			t.Fatalf("identidade alterada: %s", source.Name)
		}

		return client, nil
	}

	t.Setenv("NO_COLOR", "1")

	out, err := runRealisticList(t, o)
	if err != nil || client.closed != 1 || client.opened != 0 {
		t.Fatalf("consulta de metadados deve concluir: %s / %v", out, err)
	}

	for _, want := range []string{"Conectado ao servidor " + id, "3 entradas listadas em " + id} {
		if !strings.Contains(out, want) {
			t.Fatalf("identidade ausente no progresso (%q): %s", want, out)
		}
	}
}

func (f *fakeClient) List(ctx context.Context, path string) ([]remote.Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	entries, ok := f.listings[path]
	if !ok {
		return nil, errors.New("pasta inexistente na simulação")
	}

	return entries, nil
}
func (f *fakeClient) Open(context.Context, string, int64) (io.ReadCloser, error) {
	f.opened++
	return nil, errors.New("a listagem nunca deve abrir conteúdo")
}
func (f *fakeClient) Close() error { f.closed++; return nil }

func fixture() *fakeClient {
	return &fakeClient{listings: map[string][]remote.Entry{
		"/var/log/app": {
			{Name: "SystemOut.log", Path: "/var/log/app/SystemOut.log", Size: 4096, Modified: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)},
			{Name: "cluster", Path: "/var/log/app/cluster", Directory: true},
			{Name: "link", Path: "/var/log/app/link", Link: true, Directory: true},
		},
		"/var/log/app/cluster": {
			{Name: "messages.log.gz", Path: "/var/log/app/cluster/messages.log.gz", Size: 2048},
		},
	}}
}

func assertListedMetadata(t *testing.T, got Result) {
	t.Helper()

	if got.Status != "success" || !got.RemoteChecked || got.Files != 2 || got.Directories != 1 ||
		got.TotalBytes != 6144 || len(got.Entries) != 4 || got.Truncated {
		t.Fatalf("metadados inesperados: %+v", got)
	}
}

func assertGlobalListDistribution(t *testing.T, result Result) {
	t.Helper()

	var first, second int

	for _, entry := range result.Entries {
		switch entry.Server {
		case "dev-a":
			first++
		case "dev-b":
			second++
		}
	}

	if first != 2 || second != 2 {
		t.Fatalf("o limite deve distribuir entradas entre os servidores: %d / %d", first, second)
	}
}

func changeUnauthorizedListInventory(t *testing.T, name, from, to string) {
	t.Helper()

	dir := filepath.Dir(os.Getenv("DEX_CONFIG"))
	file := filepath.Join(dir, name)

	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	modified := strings.Replace(string(data), from, to, 1)
	if modified == string(data) {
		t.Fatalf("fixture não alterada: %s", name)
	}

	if err := os.WriteFile(file, []byte(modified), 0600); err != nil {
		t.Fatal(err)
	}
}
