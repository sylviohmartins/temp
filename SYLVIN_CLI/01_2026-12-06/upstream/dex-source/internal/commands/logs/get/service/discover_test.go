package service

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/collect"
	"dex/internal/commands/logs/shared/contract"
	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

func TestDiscoverRejectsAggregateSizeOverflow(t *testing.T) {
	// Cenário: LOG-GET-091 — Recusa overflow na soma de arquivos candidatos
	// Dado um conjunto de arquivos remotos cuja soma excede o inteiro suportado
	// Quando a descoberta calcular o volume total
	// Então deve rejeitar o lote sem adicionar candidato não verificado

	cfg, _ := getFixture()
	src := cfg.Contexts[0].Sources[0]
	first := remote.Entry{Name: "primeiro.log", Path: "/logs/primeiro.log", Size: math.MaxInt64 - 5}
	second := remote.Entry{Name: "segundo.log", Path: "/logs/segundo.log", Size: 10}
	// O limite de lote v5 recusa esses valores antes da conexão. O teste
	// unitário verifica separadamente o overflow defensivo da soma.
	c := &collection{req: Request{MaxFileBytes: math.MaxInt64}}

	err := c.appendCandidates(src, "/logs", []remote.Entry{first, second})
	if err == nil || !strings.Contains(err.Error(), "volume de origem excede limite numérico") ||
		c.plan.SourceBytes != first.Size || len(c.files) != 1 {
		t.Fatalf("a soma não pode estourar nem registrar candidato não verificado: %v / %+v", err, c.plan)
	}
}

func TestDiscoverWASFiltersCategoryAndName(t *testing.T) {
	// Cenário: LOG-GET-092 — Seleciona apenas categoria e nome configurados do WAS
	// Dado um perfil WebSphere com categoria e arquivos específicos
	// Quando a descoberta construir o plano
	// Então deve selecionar somente o log correspondente antes da aprovação

	cfg, source := getFixture()
	cfg.Contexts[0].Sources[0].Kind = "ibm-was"
	cfg.Projects[0].Logs = &inventory.LogProfile{
		Format: "was", Timezone: "America/Sao_Paulo", AppPrefixes: []string{"app"}, JVMRegex: "^Cluster_[A-Z]$",
	}
	content := []byte("2026-11-19T10:00:00Z ERROR aplicacao indisponível\n")
	source.list["/logs"] = []remote.Entry{
		{Name: "app", Path: "/logs/app", Directory: true},
		{Name: "Cluster_A", Path: "/logs/Cluster_A", Directory: true},
		{Name: "outros", Path: "/logs/outros", Directory: true},
	}
	source.list["/logs/app"] = []remote.Entry{
		{Name: "app-errors.log", Path: "/logs/app/app-errors.log", Size: int64(len(content))},
	}
	source.list["/logs/Cluster_A"] = []remote.Entry{
		{Name: "SystemOut.log", Path: "/logs/Cluster_A/SystemOut.log", Size: int64(len(content))},
		{Name: "SystemErr.log", Path: "/logs/Cluster_A/SystemErr.log", Size: int64(len(content))},
	}
	source.files["/logs/Cluster_A/SystemOut.log"] = content
	source.files["/logs/Cluster_A/SystemErr.log"] = content
	source.files["/logs/app/app-errors.log"] = content
	req := requestFixture(t.TempDir())
	req.Category = "jvm"
	req.Name = "^SystemOut\\.log$"
	expectedRefusal := errors.New("plano avaliado antes da transferência")
	planReached := false
	service := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return source, nil
		},
	}

	_, err := service.Collect(context.Background(), req, func(plan CollectionPlan) error {
		planReached = true

		if plan.Files != 1 || plan.Servers != 1 || plan.SourceBytes != int64(len(content)) {
			t.Fatalf("perfil JVM deve escolher somente SystemOut.log do cluster: %+v", plan)
		}

		return expectedRefusal
	})
	if !errors.Is(err, expectedRefusal) || !planReached {
		t.Fatalf("WAS deve filtrar categoria e nome antes da autorização: %v", err)
	}
}

func TestDiscoverWASRejectsMissingPrefixes(t *testing.T) {
	// Cenário: LOG-GET-093 — Recusa perfil WAS sem prefixos válidos
	// Dado uma origem WebSphere com perfil incompleto
	// Quando a descoberta iniciar a seleção de logs
	// Então deve rejeitar a configuração sem abrir arquivos

	cfg, source := getFixture()
	cfg.Contexts[0].Sources[0].Kind = "ibm-was"
	cfg.Projects[0].Logs = &inventory.LogProfile{Format: "was", JVMRegex: "^Cluster"}
	service := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return source, nil
		},
	}
	req := requestFixture(t.TempDir())

	_, err := service.Collect(context.Background(), req, nil)
	if err == nil || !strings.Contains(err.Error(), "perfil de logs WAS incompleto") || source.opens != 0 {
		t.Fatalf("perfil WAS sem prefixos não pode inspecionar nem publicar logs: %v", err)
	}
}

// Cada raiz de logs compartilha o mesmo limite global: encontrar exatamente
// o limite na primeira raiz não autoriza procurar mais arquivos na segunda.
func TestDiscoverHonorsGlobalLimitAcrossRoots(t *testing.T) {
	// Cenário: LOG-GET-094 — Não contorna limite global na segunda raiz
	// Dado um conjunto de raízes cujo primeiro grupo esgota max-files
	// Quando a descoberta prosseguir para a segunda raiz
	// Então deve recusar novos arquivos sem autorização ou publicação

	cfg, client := getFixture()
	src := &cfg.Contexts[0].Sources[0]
	src.Protocol = "ftps"
	src.Auth = &inventory.AuthProfile{Method: "password", User: "operador", Ref: "equipe/ftps"}
	src.Paths = []string{"/logs/app", "/logs/sistema"}
	client.list = map[string][]remote.Entry{
		"/logs/app":     {{Name: "app.log", Path: "/logs/app/app.log", Size: 10}},
		"/logs/sistema": {{Name: "sistema.log", Path: "/logs/sistema/sistema.log", Size: 12}},
	}
	output := t.TempDir()
	req := requestFixture(output)
	req.MaxFiles = 1
	connected := 0
	approved := false
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			connected++
			return client, nil
		},
	}

	_, err := service.Collect(context.Background(), req, func(CollectionPlan) error {
		approved = true
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "limite de 1 arquivos atingido") {
		t.Fatalf("raiz seguinte deve ser recusada quando não há orçamento de arquivos: %v", err)
	}

	if connected != 1 || approved || client.opens != 0 {
		t.Fatalf("limite esgotado não pode autorizar leitura nem publicação: conexões=%d, aprovação=%t, leituras=%d", connected, approved, client.opens)
	}

	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 0 {
		t.Fatalf("nenhum arquivo parcial deve permanecer após limite excedido: %v / %v", entries, err)
	}
}

func TestDiscoverNameFilterTraversesSubdirectories(t *testing.T) {
	// Cenário: LOG-GET-095 — Descobre arquivos por nome sem publicar antes da aprovação
	// Dado uma árvore remota com arquivos, links e subpastas
	// Quando a descoberta aplicar o filtro por nome
	// Então deve selecionar somente entradas válidas e solicitar aprovação antes de publicar

	cfg, source := getFixture()
	original := source.files["/logs/app.log"]
	source.files["/logs/jvm/SystemOut.log"] = append([]byte(nil), original...)
	source.files["/logs/jvm/SystemErr.log"] = append([]byte(nil), original...)
	source.list["/logs"] = []remote.Entry{
		{Name: "jvm", Path: "/logs/jvm", Directory: true},
		{Name: "app.log", Path: "/logs/app.log", Size: int64(len(original))},
		{Name: "atalho", Path: "/logs/atalho", Directory: true, Link: true},
	}
	source.list["/logs/jvm"] = []remote.Entry{
		{Name: "SystemOut.log", Path: "/logs/jvm/SystemOut.log", Size: int64(len(original))},
		{Name: "SystemErr.log", Path: "/logs/jvm/SystemErr.log", Size: int64(len(original))},
	}
	connected := 0
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			connected++
			return source, nil
		},
	}
	output := t.TempDir()
	request := requestFixture(output)
	request.Name = "System(Out|Err)\\.log$"

	const stopped = "plano verificado sem autorização de cópia"

	planCalled := false

	_, err := service.Collect(context.Background(), request, func(plan CollectionPlan) error {
		planCalled = true

		if plan.Files != 2 || plan.SourceBytes != 2*int64(len(original)) || plan.Servers != 1 {
			t.Fatalf("a descoberta deve filtrar pelo nome, descartar links e visitar pastas: %+v", plan)
		}

		return errors.New(stopped)
	})
	if err == nil || !strings.Contains(err.Error(), stopped) || !planCalled || connected != 1 {
		t.Fatalf("a aprovação deve ser solicitada após descoberta completa: %v", err)
	}

	files, err := os.ReadDir(output)
	if err != nil || len(files) != 0 {
		t.Fatalf("pré-aprovação não pode criar arquivos no destino: %v / %+v", err, files)
	}

	if _, ok := source.list["/logs/atalho"]; ok {
		t.Fatal("o teste não deve preparar destinos simbólicos como se fossem diretórios reais")
	}
}

func TestDiscoverRejectsExcessFilesBeforeTransfer(t *testing.T) {
	// Cenário: LOG-GET-096 — Recusa excesso de arquivos antes da autorização
	// Dado uma descoberta com mais candidatos que max-files
	// Quando o serviço validar o lote
	// Então deve rejeitar o limite sem iniciar transferência

	cfg, source := getFixture()
	payload := append([]byte(nil), source.files["/logs/app.log"]...)
	source.files["/logs/second.log"] = payload
	source.list["/logs"] = append(source.list["/logs"], remote.Entry{
		Name: "second.log", Path: "/logs/second.log", Size: int64(len(payload)),
	})
	request := requestFixture(t.TempDir())
	request.MaxFiles = 1
	authorized := false
	service := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return source, nil
		},
	}

	_, err := service.Collect(context.Background(), request, func(CollectionPlan) error {
		authorized = true
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "mais arquivos que --max-files") || authorized {
		t.Fatalf("limite deve ser verificado na descoberta, antes da autorização: %v", err)
	}
}

func TestDiscoverRejectsOversizedFile(t *testing.T) {
	// Cenário: LOG-GET-097 — Recusa arquivo acima do limite individual antes de publicar
	// Dado um candidato remoto maior que max-file-size
	// Quando a descoberta verificar metadados
	// Então deve rejeitar o arquivo antes da aprovação

	cfg, source := getFixture()
	request := requestFixture(t.TempDir())
	request.MaxFileBytes = 20 // arquivo real do fixture é maior que este limite
	service := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return source, nil
		},
	}

	_, err := service.Collect(context.Background(), request, func(CollectionPlan) error {
		t.Fatal("não deve pedir aprovação para arquivo acima do limite")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "--max-file-size") {
		t.Fatalf("arquivo grande deve ser recusado antes da transferência: %v", err)
	}
}

func TestDiscoverRejectsUnknownFileSize(t *testing.T) {
	// Cenário: LOG-GET-098 — Não assume tamanho desconhecido como zero
	// Dado um arquivo cujo tamanho remoto não está disponível
	// Quando a descoberta avaliar o candidato
	// Então deve rejeitar metadados sem tamanho confiável

	cfg, source := getFixture()
	entry := source.list["/logs"][0]
	entry.Size = -1
	source.list["/logs"] = []remote.Entry{entry}
	service := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return source, nil
		},
	}

	_, err := service.Collect(context.Background(), requestFixture(t.TempDir()), nil)
	if err == nil || !strings.Contains(err.Error(), "tamanho desconhecido") {
		t.Fatalf("tamanho remoto desconhecido não pode ser assumido como zero: %v", err)
	}
}

func TestDiscoverRejectsExcessTotalBytes(t *testing.T) {
	// Cenário: LOG-GET-099 — Respeita limite total de bytes no modo files
	// Dado um conjunto de arquivos cuja soma ultrapassa max-size
	// Quando a descoberta calcular o volume
	// Então deve bloquear o lote antes da transferência

	cfg, source := getFixture()
	req := requestFixture(t.TempDir())
	req.Mode = "files"
	req.Search = ""
	req.MaxTotalBytes = 10
	service := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return source, nil
		},
	}

	_, err := service.Collect(context.Background(), req, func(CollectionPlan) error {
		t.Fatal("volume acima do limite não pode ser aprovado")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "--max-size") {
		t.Fatalf("descoberta deve contabilizar volume antes de reservar espaço: %v", err)
	}
}

func TestDiscoverConnectionFailureSkipsApproval(t *testing.T) {
	// Cenário: LOG-GET-100 — Não declara plano pronto após falha de conexão
	// Dado um servidor remoto que falha ao estabelecer conexão
	// Quando a descoberta tentar consultar a origem
	// Então deve propagar a causa sem solicitar aprovação

	cfg, _ := getFixture()
	underlying := errors.New("servidor remoto indisponível")
	service := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return nil, underlying
		},
	}
	approved := false

	_, err := service.Collect(context.Background(), requestFixture(t.TempDir()), func(CollectionPlan) error {
		approved = true
		return nil
	})
	if !errors.Is(err, underlying) || approved || !strings.Contains(err.Error(), "conexão") {
		t.Fatalf("falha de rede não pode gerar plano de transferência: %v", err)
	}
}

func TestDiscoverListingFailureSkipsOpen(t *testing.T) {
	// Cenário: LOG-GET-101 — Não abre log quando a listagem da origem falha
	// Dado um diretório remoto cujo LIST retorna erro
	// Quando a descoberta buscar candidatos
	// Então deve preservar o erro sem abrir conteúdo do log

	cfg, source := getFixture()
	delete(source.list, "/logs")

	service := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return source, nil
		},
	}

	_, err := service.Collect(context.Background(), requestFixture(t.TempDir()), nil)
	if err == nil || !strings.Contains(err.Error(), "diretório ausente") || source.opens != 0 {
		t.Fatalf("listagem falha deve impedir transferência: %v", err)
	}
}

func TestDiscoverRejectsReadDeniedBeforeConnection(t *testing.T) {
	// Cenário: LOG-GET-102 — Recusa origem sem leitura antes da conexão
	// Dado um perfil remoto com permissão de leitura negada
	// Quando a descoberta preparar a fonte
	// Então deve recusar a origem sem estabelecer sessão

	cfg, _ := getFixture()
	cfg.Contexts[0].Sources[0].Access = &inventory.Access{Read: false, Write: true}
	called := false
	service := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			called = true
			return nil, nil
		},
	}

	_, err := service.Collect(context.Background(), requestFixture(t.TempDir()), nil)
	if err == nil || !strings.Contains(err.Error(), "não permite leitura") || called {
		t.Fatalf("fonte somente de escrita não pode ser usada para investigar logs: %v", err)
	}
}

func TestDiscoverRejectsWASCategoryWithoutProfile(t *testing.T) {
	// Cenário: LOG-GET-103 — Exige perfil WAS para categoria específica
	// Dado uma categoria de logs WebSphere sem perfil configurado
	// Quando a descoberta resolver a categoria
	// Então deve rejeitar a seleção antes de conectar

	cfg, _ := getFixture()
	request := requestFixture(t.TempDir())
	request.Category = "jvm"
	called := false
	service := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			called = true
			return nil, nil
		},
	}

	_, err := service.Collect(context.Background(), request, nil)
	if err == nil || !strings.Contains(err.Error(), "exige perfil WAS") || called {
		t.Fatalf("categorias específicas exigem perfil WAS real: %v", err)
	}
}

func TestDiscoverCancellationSkipsConnections(t *testing.T) {
	// Cenário: LOG-GET-104 — Não conecta nem publica após cancelar descoberta
	// Dado um contexto cancelado antes do planejamento de logs
	// Quando a descoberta for iniciada
	// Então deve preservar cancelamento sem conectar ou publicar

	cfg, _ := getFixture()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	connected := false
	output := t.TempDir()
	service := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			connected = true
			return nil, nil
		},
	}

	_, err := service.Collect(ctx, requestFixture(output), nil)
	if !errors.Is(err, context.Canceled) || connected {
		t.Fatalf("cancelamento antes da descoberta deve impedir conexão: %v", err)
	}

	if entries, err := os.ReadDir(filepath.Clean(output)); err != nil || len(entries) != 0 {
		t.Fatalf("cancelamento não pode publicar dados: %v / %+v", err, entries)
	}
}

func TestDiscoverWASFFDCExcludesAppLogs(t *testing.T) {
	// Cenário: LOG-GET-105 — Isola FFDC de logs comuns da aplicação
	// Dado um perfil WAS com incidentes FFDC e logs de aplicação
	// Quando a descoberta selecionar a categoria FFDC
	// Então deve preservar apenas incidentes do componente autorizado

	cfg, sourceClient := getFixture()
	source := cfg.Contexts[0].Sources[0]
	source.Kind = "ibm-was"
	// A descoberta deve inspecionar metadados, sem precisar de sessão SSH
	// nem efetuar download para decidir qual categoria pertence ao projeto.
	source.Protocol = "ftps"
	source.Auth = &inventory.AuthProfile{Method: "password", User: "operador", Ref: "alpha/ftps"}
	source.Paths = []string{"/logs"}
	profile := &inventory.LogProfile{
		Format: "was", AppPrefixes: []string{"app"},
		JVMRegex: "^server[0-9]+$",
	}
	sourceClient.list = map[string][]remote.Entry{
		"/logs": {
			{Name: "app", Path: "/logs/app", Directory: true},
			{Name: "ffdc", Path: "/logs/ffdc", Directory: true},
		},
		"/logs/app": {
			{Name: "app-errors.log", Path: "/logs/app/app-errors.log", Size: 80},
		},
		"/logs/ffdc": {
			{Name: "server1_exception.log", Path: "/logs/ffdc/server1_exception.log", Size: 120},
			{Name: "other_exception.log", Path: "/logs/ffdc/other_exception.log", Size: 70},
		},
	}
	connected := 0

	c := &collection{
		ctx:             context.Background(),
		selectedContext: inventory.Context{Logs: profile},
		req:             Request{Category: "ffdc", Mode: "events", Depth: 1, MaxFiles: 10, MaxFileBytes: 1024, MaxTotalBytes: 4096},
		clients:         map[string]remote.Client{},
		stage:           func(bool, string) {},
		connector: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			connected++
			return sourceClient, nil
		},
	}
	if err := c.discoverSource(source); err != nil {
		t.Fatal(err)
	}

	if connected != 1 || sourceClient.opens != 0 || len(c.files) != 1 ||
		c.files[0].entry.Path != "/logs/ffdc/server1_exception.log" ||
		c.plan.SourceBytes != 120 || c.plan.Servers != 1 {
		t.Fatalf("categoria FFDC deve preservar apenas incidentes da JVM autorizada: arquivos=%+v plano=%+v conexões=%d", c.files, c.plan, connected)
	}
}

func TestDiscoverWASExcludesOtherAppLogs(t *testing.T) {
	// Cenário: LOG-GET-106 — Exclui logs de outra aplicação antes da aprovação
	// Dado uma árvore WebSphere compartilhada por aplicações distintas
	// Quando a descoberta selecionar arquivos do projeto
	// Então deve omitir os arquivos pertencentes à outra aplicação

	cfg, client := getFixture()
	src := cfg.Contexts[0].Sources[0]
	src.Kind = "ibm-was"
	// O teste exercita somente a descoberta por metadados. FTPS é um
	// transporte suportado e evita inspeção temporal por SSH na prévia.
	src.Protocol = "ftps"
	src.Auth = &inventory.AuthProfile{Method: "password", User: "operador", Ref: "acme/ftps"}
	src.Paths = []string{"/logs"}
	profile := &inventory.LogProfile{
		Format: "was", AppPrefixes: []string{"app"},
		JVMRegex: "^server[0-9]+$",
	}
	client.list = map[string][]remote.Entry{
		"/logs": {
			{Name: "app", Path: "/logs/app", Directory: true},
			{Name: "server1", Path: "/logs/server1", Directory: true},
			{Name: "README.md", Path: "/logs/README.md", Size: 40},
		},
		"/logs/app": {
			{Name: "app-errors.log", Path: "/logs/app/app-errors.log", Size: 35},
			{Name: "outro-sistema.log", Path: "/logs/app/outro-sistema.log", Size: 27},
		},
	}
	connected := 0
	c := &collection{
		ctx:             context.Background(),
		selectedContext: inventory.Context{Logs: profile},
		req: Request{Category: "app", Mode: "events", Depth: 1,
			MaxFiles: 10, MaxFileBytes: 1024, MaxTotalBytes: 4096},
		clients: map[string]remote.Client{},
		stage:   func(bool, string) {},
		connector: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			connected++
			return client, nil
		},
	}

	err := c.discoverSource(src)
	if err != nil || connected != 1 || len(c.files) != 1 ||
		c.files[0].entry.Path != "/logs/app/app-errors.log" ||
		c.plan.SourceBytes != 35 || c.plan.Servers != 1 || client.opens != 0 {
		t.Fatalf("WAS deve selecionar somente o arquivo do projeto, sem abrir conteúdo: %+v / %+v / %v", c.files, c.plan, err)
	}

	if !strings.HasPrefix(c.files[0].entry.Path, "/logs/app/") {
		t.Fatalf("a categoria selecionada não pode incluir outra aplicação: %+v", c.files)
	}
}

func TestDiscoverRejectsUnknownContext(t *testing.T) {
	// Cenário: LOG-GET-107 — Recusa contexto inexistente antes de autorizar coleta
	// Dado um identificador de contexto ausente do inventário
	// Quando a preparação resolver suas permissões
	// Então deve rejeitar a seleção sem iniciar transferência

	cfg, _ := getFixture()
	req := requestFixture(t.TempDir())
	req.Selection.Project = "projeto-nao-cadastrado"
	// O fixture padrão seleciona --server; para exercitar a ausência de
	// contexto por projeto/ambiente, selecionar explicitamente --env.
	req.Selection.Server = ""
	req.Selection.Env = "development"
	connected := false
	c := &collection{ctx: context.Background(), req: req, clients: map[string]remote.Client{}}
	svc := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			connected = true
			return nil, nil
		},
	}

	err := c.prepare(svc)
	if err == nil || !strings.Contains(err.Error(), "contexto não autorizado") ||
		connected || len(c.clients) != 0 {
		t.Fatalf("inventário sem contexto solicitado não pode preparar transferência: %v", err)
	}
}

// A descoberta de candidatos do get e a listagem seguem a mesma política:
// somente SSH/SFTP inspecionam amostras temporais; FTP/FTPS preservam o
// arquivo quando a data do conteúdo não pode ser verificada pelo protocolo.
func TestDiscoverInspectsPeriodOnlyOverSSH(t *testing.T) {
	// Cenário: LOG-GET-108 — Restringe amostragem remota de período ao protocolo suportado
	// Dado uma descoberta com origens de protocolos diferentes
	// Quando a inspeção temporal avaliar os candidatos
	// Então deve aplicar leitura de período apenas nas origens que a suportam

	period := contract.Period{
		From:  time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}

	for _, tc := range []struct {
		protocol string
		files    int
		opens    int
	}{
		// Cenário: Inspeciona período via SSH e exclui arquivo fora do intervalo
		{"ssh", 0, 1},
		// Cenário: Inspeciona período via SFTP e exclui arquivo fora do intervalo
		{"sftp", 0, 1},
		// Cenário: Mantém candidato FTP sem leitura para amostragem temporal
		{"ftp", 1, 0},
		// Cenário: Mantém candidato FTPS sem leitura para amostragem temporal
		{"ftps", 1, 0},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			cfg, client := getFixture()
			source := cfg.Contexts[0].Sources[0]
			source.Protocol = tc.protocol
			data := []byte("2026-11-15T12:00:00Z início\n2026-11-15T13:00:00Z fim\n")
			client.files["/logs/app.log"] = data
			entries := client.list["/logs"]
			entries[0].Size = int64(len(data))
			client.list["/logs"] = entries
			connected := 0

			c := &collection{
				ctx:     context.Background(),
				req:     Request{Depth: 0, MaxFiles: 10, MaxFileBytes: 1024, MaxTotalBytes: 4096},
				period:  period,
				clients: map[string]remote.Client{},
				stage:   func(bool, string) {},
				connector: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
					connected++
					return client, nil
				},
			}

			err := c.discoverSource(source)
			if err != nil || len(c.files) != tc.files || client.opens != tc.opens ||
				connected != 1 || c.plan.Servers != 1 {
				t.Fatalf("protocolo %s: arquivos=%d leituras=%d conexões=%d plano=%+v erro=%v",
					tc.protocol, len(c.files), client.opens, connected, c.plan, err)
			}
		})
	}
}

// Um servidor remoto comprometido pode anunciar uma entrada cujo Path não
// corresponde ao diretório listado. O filtro de categoria deve consultar o
// caminho real anunciado, sem misturar logs de JVM na coleta de aplicação.
func TestDiscoverWASRejectsOtherCategoryMetadata(t *testing.T) {
	// Cenário: LOG-GET-109 — Não mistura categorias WAS mesmo em diretório autorizado
	// Dado uma origem WebSphere que contém arquivo de outra categoria
	// Quando a descoberta classificar os metadados
	// Então deve excluir arquivos fora da categoria solicitada

	cfg, client := getFixture()
	source := cfg.Contexts[0].Sources[0]
	source.Kind = "ibm-was"
	source.Protocol = "ftps"
	source.Auth = &inventory.AuthProfile{Method: "password", User: "operador", Ref: "empresa/dev/operador"}
	source.Paths = []string{"/logs"}
	client.list = map[string][]remote.Entry{
		"/logs": {
			{Name: "app", Path: "/logs/app", Directory: true},
		},
		"/logs/app": {
			{Name: "app-errors.log", Path: "/logs/app/app-errors.log", Size: 20},
			{Name: "SystemOut.log", Path: "/logs/server1/SystemOut.log", Size: 500},
		},
	}
	profile := &inventory.LogProfile{
		Format: "was", AppPrefixes: []string{"app"}, JVMRegex: "^server[0-9]+$",
	}

	c := &collection{
		ctx:             context.Background(),
		selectedContext: inventory.Context{Logs: profile},
		req: Request{Category: "app", Mode: "events", Depth: 1,
			MaxFiles: 10, MaxFileBytes: 1024, MaxTotalBytes: 4096},
		clients: map[string]remote.Client{},
		stage:   func(bool, string) {},
		connector: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return client, nil
		},
	}
	if err := c.discoverSource(source); err != nil {
		t.Fatal(err)
	}

	if len(c.files) != 1 || c.files[0].entry.Path != "/logs/app/app-errors.log" ||
		c.plan.SourceBytes != 20 || client.opens != 0 {
		t.Fatalf("metadados de JVM não podem ser incluídos na categoria app: arquivos=%+v plano=%+v", c.files, c.plan)
	}
}

// O filtro de categoria deve selecionar uma única família de logs WAS, sem
// atravessar pastas de outras aplicações nem abrir conteúdo remoto. Cada
// cenário representa uma investigação operacional distinta.
func TestDiscoverWASSeparatesAppJVMFFDCNodeagent(t *testing.T) {
	// Cenário: LOG-GET-110 — Isola categorias de aplicação, JVM, FFDC e nodeagent
	// Dado uma árvore WebSphere contendo várias categorias
	// Quando a descoberta selecionar cada categoria
	// Então deve manter somente os arquivos correspondentes sem transferi-los

	for _, tc := range []struct {
		category string
		remote   string
		size     int64
	}{
		// Cenário: Seleciona somente log da aplicação autorizada
		{"app", "/logs/app/app-errors.log", 20},
		// Cenário: Seleciona somente log da JVM autorizada
		{"jvm", "/logs/server1/SystemOut.log", 30},
		// Cenário: Seleciona somente diagnóstico FFDC da JVM autorizada
		{"ffdc", "/logs/ffdc/server1_exception.txt", 40},
		// Cenário: Seleciona somente log do agente de nó
		{"nodeagent", "/logs/nodeagent/trace.log", 50},
	} {
		t.Run(tc.category, func(t *testing.T) {
			cfg, remoteClient := getFixture()
			source := cfg.Contexts[0].Sources[0]
			source.Kind = "ibm-was"
			source.Protocol = "ftps"
			source.Auth = &inventory.AuthProfile{Method: "password", User: "operador", Ref: "empresa/dev/operador"}
			source.Paths = []string{"/logs"}
			remoteClient.list = map[string][]remote.Entry{
				"/logs": {
					{Name: "app", Path: "/logs/app", Directory: true},
					{Name: "server1", Path: "/logs/server1", Directory: true},
					{Name: "ffdc", Path: "/logs/ffdc", Directory: true},
					{Name: "nodeagent", Path: "/logs/nodeagent", Directory: true},
				},
				"/logs/app": {
					{Name: "app-errors.log", Path: "/logs/app/app-errors.log", Size: 20},
					{Name: "outro-errors.log", Path: "/logs/app/outro-errors.log", Size: 80},
				},
				"/logs/server1": {
					{Name: "SystemOut.log", Path: "/logs/server1/SystemOut.log", Size: 30},
				},
				"/logs/ffdc": {
					{Name: "server1_exception.txt", Path: "/logs/ffdc/server1_exception.txt", Size: 40},
					{Name: "outro_exception.txt", Path: "/logs/ffdc/outro_exception.txt", Size: 70},
				},
				"/logs/nodeagent": {
					{Name: "trace.log", Path: "/logs/nodeagent/trace.log", Size: 50},
				},
			}
			profile := &inventory.LogProfile{
				Format: "was", AppPrefixes: []string{"app"}, JVMRegex: "^server[0-9]+$",
			}
			calls := 0

			c := &collection{
				ctx:             context.Background(),
				selectedContext: inventory.Context{Logs: profile},
				req: Request{Category: tc.category, Mode: "events", Depth: 1,
					MaxFiles: 10, MaxFileBytes: 1024, MaxTotalBytes: 4096},
				clients: map[string]remote.Client{},
				stage:   func(bool, string) {},
				connector: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
					calls++
					return remoteClient, nil
				},
			}
			if err := c.discoverSource(source); err != nil {
				t.Fatal(err)
			}

			if len(c.files) != 1 || c.files[0].entry.Path != tc.remote ||
				c.plan.SourceBytes != tc.size || c.plan.Servers != 1 ||
				calls != 1 || remoteClient.opens != 0 {
				t.Fatalf("categoria %q deve manter somente seus logs, sem transferir: arquivos=%+v plano=%+v conexões=%d leituras=%d",
					tc.category, c.files, c.plan, calls, remoteClient.opens)
			}
		})
	}
}

func TestDiscoverRejectsWhitespaceInRemoteHostname(t *testing.T) {
	// Subteste: "../host:/dados/logs" — Recusa servidor com travessia de diretório
	// Subteste: "host_malicioso:/dados/logs" — Recusa servidor com espaços no nome
	// Subteste: "hostname\\falso:/dados/logs" — Recusa servidor com separador invertido no nome
	for _, output := range []string{"host malicioso:/dados/logs", "../host:/dados/logs", "hostname\\falso:/dados/logs"} {
		t.Run(output, func(t *testing.T) {
			got, err := ParseDestination(output)
			if err == nil || !strings.Contains(err.Error(), "servidor de destino inválido") ||
				got.Remote || got.Path != "" {
				t.Fatalf("identificação de servidor insegura não pode habilitar publicação: %+v / %v", got, err)
			}
		})
	}
}

func TestDiscoverWASReusesClassification(t *testing.T) {
	matcher, err := collect.NewWASMatcher(inventory.LogProfile{
		Format: "was", AppPrefixes: []string{"app"}, JVMRegex: "^server[0-9]+$",
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, category string
		entry          remote.Entry
		accepted       bool
	}{
		// Cenário: Permite percorrer diretório JVM correspondente
		{"pasta JVM", "jvm", remote.Entry{Path: "/logs/server1", Directory: true}, true},
		// Cenário: Aceita arquivo da categoria JVM
		{"arquivo JVM", "jvm", remote.Entry{Path: "/logs/server1/SystemOut.log"}, true},
		// Cenário: Exclui diretório de aplicação ao filtrar JVM
		{"pasta de outra categoria", "jvm", remote.Entry{Path: "/logs/app", Directory: true}, false},
		// Cenário: Exclui log de aplicação ao filtrar JVM
		{"arquivo de outra categoria", "jvm", remote.Entry{Path: "/logs/app/app-errors.log"}, false},
		// Cenário: Recusa link simbólico para diretório JVM
		{"link para pasta JVM", "jvm", remote.Entry{Path: "/logs/server1", Directory: true, Link: true}, false},
		// Cenário: Exclui arquivo de categoria desconhecida
		{"arquivo sem categoria reconhecida", "jvm", remote.Entry{Path: "/logs/outros.log"}, false},
		// Cenário: Aceita log de aplicação sem filtro de categoria
		{"sem filtro de categoria", "", remote.Entry{Path: "/logs/app/app-errors.log"}, true},
		// Cenário: Aceita log de aplicação ao selecionar todas as categorias
		{"categoria all", "all", remote.Entry{Path: "/logs/app/app-errors.log"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &collection{req: Request{Category: tc.category}}
			if got := c.matchesRoot("/logs", matcher, tc.entry); got != tc.accepted {
				t.Fatalf("categoria=%q, arquivo=%q: obtido %t, esperado %t", tc.category, tc.entry.Path, got, tc.accepted)
			}
		})
	}

	c := &collection{req: Request{Category: "all"}}
	if !c.matchesRoot("/logs", nil, remote.Entry{Path: "/logs/custom.log"}) {
		t.Fatal("servidor sem perfil WAS não deve receber filtros de categoria")
	}
}

func TestDiscoverCountsCandidatesBeforeNextSource(t *testing.T) {
	// Cenário: Contabiliza candidatos antes de consultar a próxima origem
	c := &collection{
		req:  Request{MaxFileBytes: 1000},
		plan: CollectionPlan{SourceBytes: 20},
	}
	source := inventory.Source{Name: "origem"}
	entries := []remote.Entry{
		{Name: "primeiro.log", Path: "/logs/primeiro.log", Size: 30},
		{Name: "segundo.log", Path: "/logs/segundo.log", Size: -1},
	}

	err := c.appendCandidates(source, "/logs", entries)
	if err == nil || !strings.Contains(err.Error(), "tamanho desconhecido") {
		t.Fatalf("metadado inválido deve interromper a descoberta: %v", err)
	}

	if c.plan.SourceBytes != 50 || len(c.files) != 1 ||
		c.files[0].entry.Path != entries[0].Path || c.files[0].root != "/logs" {
		t.Fatalf("candidatos anteriores preservam sua identidade sem publicar nada: %+v / %+v", c.plan, c.files)
	}
}
