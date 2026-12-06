package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/core/storage"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
	v5 "dex/internal/shared/inventory/v5"
)

// collectorFixture descreve somente dados técnicos injetados nos testes de
// execução. Não é um schema nem um carregador de inventário v1–v4.
type collectorFixture struct {
	Projects []collectorProject
	Contexts []inventory.Context
	Servers  []inventory.Source
}

type collectorProject struct {
	ID           string
	Organization string
	Logs         *inventory.LogProfile
}

type remoteFixture struct {
	files map[string][]byte
	list  map[string][]remote.Entry
	opens int
}

// Um wrapper preserva as operações reais do cliente simulado, mas permite
// exercitar o fechamento de uma conexão após cada etapa da coleta.
type sourceWithCloseFailure struct {
	remote.Client
	closed    int
	listCalls int
	closeErr  error
}

type targetWithCloseFailure struct {
	*targetFixture
	closed   int
	closeErr error
}

type targetFixture struct {
	files map[string]*bytes.Buffer
}

type writerFixture struct{ io.Writer }

func TestCollectFiltersEventsWithoutChangingSource(t *testing.T) {
	// Cenário: LOG-GET-001 — Coleta somente eventos selecionados sem modificar a origem
	// Dado um log remoto com eventos dentro e fora do filtro
	// Quando a coleta aprovada for executada
	// Então deve publicar somente o evento correspondente no caminho esperado
	// E deve preservar os bytes da origem
	// E uma segunda coleta não deve sobrescrever o destino existente

	output := t.TempDir()

	free, _, err := storage.Probe(output)
	if err != nil {
		t.Fatal(err)
	}

	if free < 6*storage.GiB {
		t.Skip("integração local exige reserva de 5 GiB")
	}

	cfg, remoteData := getFixture()
	before := append([]byte(nil), remoteData.files["/logs/app.log"]...)
	svc := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return remoteData, nil
		}}
	approved := false

	result, err := svc.Collect(context.Background(), requestFixture(output), func(plan CollectionPlan) error {
		if plan.Files != 1 || plan.SourceBytes != int64(len(before)) {
			t.Fatalf("plano incorreto: %+v", plan)
		}

		approved = true

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if !approved || result.Completed != 1 || result.Events != 1 || result.WrittenBytes == 0 {
		t.Fatalf("coleta incompleta: %+v", result)
	}

	assertFilteredCollectionOutput(t, output, result)

	if !bytes.Equal(before, remoteData.files["/logs/app.log"]) {
		t.Fatal("origem foi modificada")
	}

	if _, err := svc.Collect(context.Background(), requestFixture(output), nil); err == nil {
		t.Fatal("sobrescrita deveria ser recusada")
	}
}

func TestCollectRequiresApprovalBeforeWriting(t *testing.T) {
	// Cenário: LOG-GET-002 — Propaga recusa da aprovação da coleta
	// Dado um plano de coleta que exige confirmação
	// Quando a confirmação retornar um erro de recusa
	// Então a coleta deve propagar esse erro
	// E deve limitar a abertura da origem à inspeção temporal

	cfg, remoteData := getFixture()
	output := t.TempDir()
	svc := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return remoteData, nil
		}}

	_, err := svc.Collect(context.Background(), requestFixture(output), func(CollectionPlan) error { return errors.New("recusado") })
	if err == nil || !strings.Contains(err.Error(), "recusado") {
		t.Fatalf("aprovação ignorada: %v", err)
	}

	if remoteData.opens != 1 {
		t.Fatalf("esperada somente inspeção temporal: %d", remoteData.opens)
	}
}

func TestCollectSkipsFilesWithoutMatchingEvents(t *testing.T) {
	// Cenário: LOG-GET-071 — Não publica arquivo sem eventos correspondentes
	// Dado um log sem ocorrências que atendam ao filtro
	// Quando a coleta de eventos terminar
	// Então não deve criar arquivo de destino

	output := t.TempDir()

	free, _, err := storage.Probe(output)
	if err != nil {
		t.Fatal(err)
	}

	if free < 6*storage.GiB {
		t.Skip("integração local exige reserva de 5 GiB")
	}

	cfg, remoteData := getFixture()
	request := requestFixture(output)
	request.Search = "TERMO_INEXISTENTE"
	svc := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return remoteData, nil
		}}

	result, err := svc.Collect(context.Background(), request, nil)
	if err != nil {
		t.Fatal(err)
	}

	if result.Completed != 0 || result.Skipped != 1 || result.WrittenBytes != 0 {
		t.Fatalf("resultado sem correspondências incorreto: %+v", result)
	}

	if len(result.Files) != 0 {
		t.Fatal("arquivo publicado sem evento selecionado")
	}
}

func TestCollectFilesPreservesEventsOutsidePeriod(t *testing.T) {
	// Cenário: LOG-GET-072 — Preserva bytes integrais no modo files
	// Dado um arquivo remoto com eventos dentro e fora do período
	// Quando a coleta copiar o arquivo no modo files
	// Então deve preservar integralmente os bytes da origem

	output := t.TempDir()

	free, _, err := storage.Probe(output)
	if err != nil {
		t.Fatal(err)
	}

	if free < 7*storage.GiB {
		t.Skip("download completo reserva espaço adicional")
	}

	cfg, remoteData := getFixture()
	request := requestFixture(output)
	request.Mode = "files"
	request.Search = ""
	svc := Collector{ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return remoteData, nil
		}}

	result, err := svc.Collect(context.Background(), request, nil)
	if err != nil {
		t.Fatal(err)
	}

	if result.Completed != 1 || result.WrittenBytes != int64(len(remoteData.files["/logs/app.log"])) {
		t.Fatalf("volume da cópia integral incorreto: %+v", result)
	}

	actual, err := os.ReadFile(result.Files[0].Destination)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, remoteData.files["/logs/app.log"]) {
		t.Fatal("modo files deve preservar bytes originais")
	}
}

func TestCollectFilesRejectsEventFilters(t *testing.T) {
	// Cenário: LOG-GET-073 — Recusa filtros de eventos no modo de arquivos integrais
	// Dado um pedido files com parâmetros exclusivos do modo events
	// Quando a coleta validar a configuração
	// Então deve exigir o modo de eventos antes de prosseguir

	req := requestFixture(t.TempDir())
	req.Mode = "files"

	_, err := (Collector{}).Collect(context.Background(), req, nil)
	if err == nil || !strings.Contains(err.Error(), "--mode events") {
		t.Fatalf("contrato de modo não validado: %v", err)
	}
}

func TestCollectRejectsTimezoneBeforeConnection(t *testing.T) {
	// Cenário: LOG-GET-074 — Valida fuso de eventos antes de conectar
	// Dado uma configuração de logs com timezone inválido
	// Quando a coleta preparar a origem
	// Então deve informar o erro de fuso sem autenticar

	cfg, source := getFixture()
	cfg.Projects[0].Logs.Timezone = "Fuso/QueNaoExiste"
	called := false
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			called = true
			return source, nil
		},
	}

	_, err := service.Collect(context.Background(), requestFixture(t.TempDir()), nil)
	if err == nil || !strings.Contains(err.Error(), "timezone") || called {
		t.Fatalf("fuso inválido precisa ser diagnosticado antes de autenticar: %v", err)
	}
}

func TestCollectRejectsInvalidWASRegex(t *testing.T) {
	// Cenário: LOG-GET-075 — Recusa regex WAS inválida antes de ler logs
	// Dado um perfil WebSphere com jvm_regex inválida
	// Quando a coleta tentar descobrir candidatos
	// Então deve recusar o perfil sem aprovar nem abrir arquivos

	cfg, source := getFixture()
	cfg.Contexts[0].Sources[0].Kind = "ibm-was"
	cfg.Projects[0].Logs = &inventory.LogProfile{
		Format: "was", Timezone: "America/Sao_Paulo", AppPrefixes: []string{"api"}, JVMRegex: "[",
	}
	service := collectorFromFixture(t, cfg, source)
	req := requestFixture(t.TempDir())
	req.Category = "all"
	approved := false

	_, err := service.Collect(context.Background(), req, func(CollectionPlan) error { approved = true; return nil })
	if err == nil || !strings.Contains(err.Error(), "jvm_regex") || approved || source.opens != 0 {
		t.Fatalf("perfil WAS inválido não deve aprovar coleta nem inspecionar conteúdo: %v", err)
	}
}

func TestCollectSkipsEmptyZipWithoutMatches(t *testing.T) {
	// Cenário: LOG-GET-076 — Não publica ZIP vazio quando nenhum evento corresponde
	// Dado um conjunto de logs sem eventos compatíveis com o filtro
	// Quando a coleta compactada for executada
	// Então deve finalizar sem pacote e sem arquivos parciais

	dir := t.TempDir()
	requireCollectionSpace(t, dir)

	cfg, source := getFixture()
	req := requestFixture(dir)
	req.Archive = "zip"
	req.Search = "TOKEN_INEXISTENTE"
	service := collectorFromFixture(t, cfg, source)

	result, err := service.Collect(context.Background(), req, nil)
	if err != nil || result.Candidates != 1 || result.Completed != 0 || result.Skipped != 1 ||
		result.ArchivePath != "" || result.WrittenBytes != 0 || result.Status != "success" {
		t.Fatalf("ZIP sem eventos não pode ser publicado, mas a consulta deve concluir: %+v / %v", result, err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("ZIP vazio ou parcial não pode permanecer: %+v / %v", entries, err)
	}
}

func TestCollectRetainsUndatedEvents(t *testing.T) {
	// Cenário: LOG-GET-077 — Mantém evento sem data quando filtro temporal é inconclusivo
	// Dado um evento de log sem timestamp confiável
	// Quando a coleta filtrar o período
	// Então deve preservar o evento e informar aviso sobre data incerta

	dir := t.TempDir()
	requireCollectionSpace(t, dir)

	cfg, source := getFixture()
	data := []byte("falha sem timestamp confiável\n  stack trace recebido\n")
	source.files["/logs/app.log"] = data
	source.list["/logs"] = []remote.Entry{{Name: "app.log", Path: "/logs/app.log", Size: int64(len(data))}}
	req := requestFixture(dir)
	req.Search = ""
	service := collectorFromFixture(t, cfg, source)

	result, err := service.Collect(context.Background(), req, nil)
	if err != nil || result.Completed != 1 || result.UnknownDates != 1 || result.Events != 1 ||
		len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "1 evento sem data") {
		t.Fatalf("evento sem data deve permanecer com aviso editorial singular: %+v / %v", result, err)
	}

	payload, err := os.ReadFile(result.Files[0].Destination)
	if err != nil || !strings.Contains(string(payload), "stack trace recebido") {
		t.Fatalf("evento sem data não pode ser descartado: %q / %v", payload, err)
	}
}

func TestCollectRejectionSkipsTempDirectory(t *testing.T) {
	// Cenário: LOG-GET-078 — Não cria destino temporário após aprovação negada
	// Dado um plano de coleta cujo operador recusou a transferência
	// Quando a execução tentar iniciar
	// Então deve preservar a recusa sem criar saída temporária

	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	cfg, source := getFixture()
	service := collectorFromFixture(t, cfg, source)
	request := requestFixture("")
	refusal := errors.New("aprovação não concedida pelo operador")

	_, err := service.Collect(context.Background(), request, func(CollectionPlan) error { return refusal })
	if !errors.Is(err, refusal) {
		t.Fatalf("aprovação negativa deve impedir a escrita: %v", err)
	}

	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) != 0 {
		t.Fatalf("sem aprovação nenhum diretório temporário deve existir: %+v / %v", entries, err)
	}
}

func TestCollectSeparatesServersByIP(t *testing.T) {
	// Cenário: LOG-GET-079 — Isola publicações de servidores diferentes
	// Dado um plano com dois servidores e nomes de log coincidentes
	// Quando a coleta distribuída for aprovada
	// Então deve separar os arquivos pelo servidor e preservar seus eventos filtrados

	dir := t.TempDir()
	requireCollectionSpace(t, dir)

	cfg, sourceA := getFixture()
	sourceB := &remoteFixture{files: map[string][]byte{}, list: map[string][]remote.Entry{}}
	sourceB.files["/logs/app.log"] = append([]byte(nil), sourceA.files["/logs/app.log"]...)
	sourceB.list["/logs"] = []remote.Entry{{Name: "app.log", Path: "/logs/app.log",
		Size: int64(len(sourceB.files["/logs/app.log"]))}}
	serverB := cfg.Contexts[0].Sources[0]
	serverB.Name, serverB.Address = "dev-b", "192.0.2.11"
	cfg.Contexts[0].Sources = append(cfg.Contexts[0].Sources, serverB)
	service := simulatedCollectorFromFixture(cfg, map[string]*remoteFixture{"dev-a": sourceA, "dev-b": sourceB})
	req := requestFixture(dir)
	req.Selection.Server = ""
	req.Selection.Env = "development"
	accepted := false

	got, err := service.Collect(context.Background(), req, func(plan CollectionPlan) error {
		accepted = true

		want := int64(2 * len(sourceA.files["/logs/app.log"]))
		if plan.Servers != 2 || plan.Files != 2 || plan.SourceBytes != want {
			t.Fatalf("plano deve consolidar ambos os servidores antes da aprovação: %+v", plan)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if !accepted || got.Status != "success" || got.Completed != 2 || got.Events != 2 ||
		len(got.Files) != 2 || got.WrittenBytes == 0 {
		t.Fatalf("coleta distribuída incompleta: %+v", got)
	}

	if got.Files[0].Destination == got.Files[1].Destination {
		t.Fatalf("logs homônimos de servidores distintos devem ter destinos isolados: %+v", got.Files)
	}

	assertSeparateServerFiles(t, got)
}

func TestCollectNoFilesSkipsZipAndDirectories(t *testing.T) {
	// Cenário: LOG-GET-090 — Não gera ZIP nem pastas quando não há logs
	// Dado um plano cuja descoberta não encontrou candidatos
	// Quando a coleta em modo ZIP for executada
	// Então não deve publicar arquivo ou diretório parcial

	dir := t.TempDir()
	requireCollectionSpace(t, dir)

	cfg, source := getFixture()
	source.list["/logs"] = nil
	req := requestFixture(dir)
	req.Archive = "zip"
	service := simulatedCollectorFromFixture(cfg, map[string]*remoteFixture{"dev-a": source})
	approved := false

	got, err := service.Collect(context.Background(), req, func(plan CollectionPlan) error {
		approved = true

		if plan.Files != 0 {
			t.Fatalf("sem logs não pode anunciar candidato: %+v", plan)
		}

		return nil
	})
	if err != nil || !approved || got.Completed != 0 || got.Candidates != 0 ||
		got.ArchivePath != "" || got.WrittenBytes != 0 {
		t.Fatalf("nenhum ZIP deve ser publicado sem candidatos: %+v / %v", got, err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("coleta sem arquivos não deve deixar ZIP parcial: %+v / %v", entries, err)
	}
}

func TestCollectInventoryFailureSkipsConnections(t *testing.T) {
	// Cenário: LOG-GET-080 — Não conecta quando carregamento de inventário falha
	// Dado um carregador v5 que retorna erro
	// Quando a coleta tentar resolver as origens
	// Então deve preservar o erro do inventário sem acessar a rede

	req := requestFixture(t.TempDir())
	original := errors.New("catálogo de organizações indisponível")
	connected := false
	service := Collector{
		ResolveScope: func(context.Context, Request) (CollectionScope, error) { return CollectionScope{}, original },
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			connected = true
			return nil, nil
		},
	}

	_, err := service.Collect(context.Background(), req, nil)
	if !errors.Is(err, original) || connected || !strings.Contains(err.Error(), "inventário") {
		t.Fatalf("não pode conectar quando o inventário falha: %v", err)
	}
}

// A coleta sem --output deve criar a pasta apenas após aprovação e comunicar
// explicitamente o ciclo de vida temporário ao operador.
func TestCollectCreatesPrivateTempAfterApproval(t *testing.T) {
	// Cenário: LOG-GET-081 — Só cria temporário privado após aprovação
	// Dado uma coleta sem --output e com arquivos selecionados
	// Quando a publicação receber autorização explícita
	// Então deve criar destino privado somente após a aprovação

	tmp := t.TempDir()
	requireCollectionSpace(t, tmp)
	t.Setenv("TMPDIR", tmp)

	cfg, source := getFixture()
	svc := simulatedCollectorFromFixture(cfg, map[string]*remoteFixture{"dev-a": source})
	called := false

	got, err := svc.Collect(context.Background(), requestFixture(""), func(p CollectionPlan) error {
		called = true

		if p.Files != 1 || p.SourceBytes <= 0 {
			t.Fatalf("plano antes da publicação deve conter somente arquivos selecionados: %+v", p)
		}

		matches, readErr := os.ReadDir(tmp)
		if readErr != nil || len(matches) != 0 {
			t.Fatalf("pasta temporária não pode existir antes da autorização: %+v / %v", matches, readErr)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if !called || !got.Temporary || got.Status != "success" || got.Completed != 1 ||
		!strings.HasPrefix(got.Output, tmp+string(os.PathSeparator)) || len(got.Files) != 1 ||
		!strings.Contains(strings.Join(got.Warnings, " "), "Destino temporário") {
		t.Fatalf("destino temporário autorizado precisa comunicar o caminho e sua expiração: %+v", got)
	}

	assertApprovedTemporaryOutput(t, got, tmp)
}

func TestCollectZipPackagesMultipleLogsOnce(t *testing.T) {
	// Cenário: LOG-GET-082 — Publica único ZIP de vários logs sem arquivos soltos
	// Dado dois logs autorizados para o mesmo pacote
	// Quando a coleta ZIP for concluída
	// Então deve publicar pacote com duas entradas sem temporários soltos

	output := t.TempDir()
	requireCollectionSpace(t, output)

	cfg, origin := getFixture()
	other := []byte("2026/11/19 12:10:00 | ERROR outra ocorrência independente\n")
	origin.files["/logs/another.log"] = other
	origin.list["/logs"] = append(origin.list["/logs"], remote.Entry{
		Name: "another.log", Path: "/logs/another.log", Size: int64(len(other)),
	})
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return origin, nil
		},
	}
	req := requestFixture(output)
	req.Archive = "zip"

	result, err := service.Collect(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}

	if result.Completed != 2 || result.Events != 2 || result.ArchivePath == "" ||
		len(result.Files) != 2 || result.WrittenBytes == 0 || result.SelectedBytes == 0 {
		t.Fatalf("dois logs devem compor um único pacote válido: %+v", result)
	}

	assertCollectedZIPEntries(t, result, output)
}

func TestCollectCloseFailurePreventsEmptySuccess(t *testing.T) {
	// Cenário: LOG-GET-083 — Não anuncia sucesso quando fechamento de origem falha
	// Dado um plano sem arquivos cuja sessão remota falha ao fechar
	// Quando a coleta finalizar
	// Então deve registrar falha e preservar a causa do fechamento

	cfg, source := getFixture()
	source.list["/logs"] = nil
	closeFailure := errors.New("SSH recusou encerrar sessão")
	origin := &sourceWithCloseFailure{Client: source, closeErr: closeFailure}
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return origin, nil
		},
	}

	result, err := service.Collect(context.Background(), requestFixture(t.TempDir()), nil)
	if !errors.Is(err, closeFailure) || !strings.Contains(err.Error(), "servidor dev-a: falha ao encerrar conexão") ||
		origin.closed != 1 || result.Status != "failed" || result.Error != err.Error() ||
		result.Candidates != 0 || result.Completed != 0 {
		t.Fatalf("fechamento falho não pode declarar coleta bem-sucedida: %+v / %v / fechamentos=%d", result, err, origin.closed)
	}
}

func TestCollectPreservesRejectionAndCloseErrors(t *testing.T) {
	// Cenário: LOG-GET-084 — Preserva recusa e falhas de fechamento de origem e destino
	// Dado uma publicação recusada e duas sessões que falham ao fechar
	// Quando o orquestrador encerrar a coleta
	// Então deve conservar todas as causas sem publicar arquivo

	cfg, source := getFixture()
	cfg.Servers = []inventory.Source{{
		Name: "share", Address: "10.200.240.158", Organization: "acme",
		Protocol: "sftp", Access: &inventory.Access{Write: true},
		Auth:         &inventory.AuthProfile{Method: "ssh-agent"},
		PublishPaths: []string{"/dados/logs"},
	}}
	rejected := errors.New("operador recusou a publicação")
	readFailure := errors.New("origem não encerrou")
	writeFailure := errors.New("destino não encerrou")
	origin := &sourceWithCloseFailure{Client: source, closeErr: readFailure}
	target := &targetWithCloseFailure{
		targetFixture: &targetFixture{files: map[string]*bytes.Buffer{}},
		closeErr:      writeFailure,
	}
	svc := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return origin, nil
		},
		WriteConnect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return target, nil
		},
	}

	result, err := svc.Collect(context.Background(),
		requestFixture("10.200.240.158:/dados/logs/coletas"), func(CollectionPlan) error { return rejected })
	if !errors.Is(err, rejected) || !errors.Is(err, readFailure) || !errors.Is(err, writeFailure) ||
		origin.closed != 1 || target.closed != 1 ||
		result.Status != "failed" || result.Error != err.Error() ||
		!strings.Contains(err.Error(), "destino remoto") {
		t.Fatalf("recusa e falhas de encerramento devem coexistir: %+v / %v / origem=%d destino=%d",
			result, err, origin.closed, target.closed)
	}

	if len(target.files) != 0 {
		t.Fatalf("recusa da publicação não pode gerar arquivo remoto: %+v", target.files)
	}
}

func TestCollectCancellationAfterApprovalWins(t *testing.T) {
	// Cenário: LOG-GET-085 — Preserva cancelamento após aprovação sem arquivos
	// Dado uma coleta aprovada cujo contexto é cancelado antes da execução
	// Quando o orquestrador finalizar sem candidatos
	// Então deve manter status de cancelamento em vez de sucesso

	cfg, source := getFixture()
	source.list["/logs"] = nil
	origin := &sourceWithCloseFailure{Client: source}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	svc := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return origin, nil
		},
	}
	approved := false

	result, err := svc.Collect(ctx, requestFixture(t.TempDir()), func(CollectionPlan) error {
		approved = true

		cancel()

		return nil
	})
	if !approved || !errors.Is(err, context.Canceled) || origin.closed != 1 ||
		result.Status == "success" {
		t.Fatalf("cancelamento entre planejamento e execução não pode ser declarado sucesso: %+v / %v / fechamentos=%d", result, err, origin.closed)
	}
}

func TestCollectCancellationClosesOriginConnection(t *testing.T) {
	// Cenário: LOG-GET-003 — Fecha origem após cancelamento durante a conexão
	// Dado um contexto cancelado enquanto a conexão de origem é estabelecida
	// Quando a coleta tentar continuar
	// Então deve preservar o erro de cancelamento
	// E deve fechar a origem uma vez, sem iniciar a descoberta
	// E não deve declarar a operação como concluída

	cfg, source := getFixture()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	origin := &sourceWithCloseFailure{Client: source}
	svc := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			cancel()
			return origin, nil
		},
	}

	result, err := svc.Collect(ctx, requestFixture(t.TempDir()), nil)
	if !errors.Is(err, context.Canceled) || origin.closed != 1 ||
		origin.listCalls != 0 || result.Status == "success" {
		t.Fatalf("cancelamento após estabelecer origem não pode iniciar descoberta: %+v / %v / encerramentos=%d, listagens=%d",
			result, err, origin.closed, origin.listCalls)
	}
}

func TestCollectCancellationClosesDestinationConnection(t *testing.T) {
	// Cenário: LOG-GET-086 — Fecha destino cancelado sem conectar à origem
	// Dado um cancelamento durante conexão do destino de publicação
	// Quando a coleta tentar abrir sessões remotas
	// Então deve encerrar o destino sem acessar a origem

	cfg, _ := getFixture()
	cfg.Servers = []inventory.Source{{
		Name: "share", Address: "10.200.240.158", Organization: "acme",
		Protocol: "sftp", Access: &inventory.Access{Write: true},
		Auth:         &inventory.AuthProfile{Method: "ssh-agent"},
		PublishPaths: []string{"/dados/logs"},
	}}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	target := &targetWithCloseFailure{
		targetFixture: &targetFixture{files: map[string]*bytes.Buffer{}},
	}
	sourceConnected := false
	svc := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			sourceConnected = true
			return nil, errors.New("não deveria conectar a origem")
		},
		WriteConnect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			cancel()
			return target, nil
		},
	}

	result, err := svc.Collect(ctx, requestFixture("10.200.240.158:/dados/logs/coletas"), nil)
	if !errors.Is(err, context.Canceled) || target.closed != 1 ||
		sourceConnected || result.Status == "success" {
		t.Fatalf("cancelamento ao conectar destino deve encerrar sessão sem acessar origem: %+v / %v / encerramentos=%d, origem=%t",
			result, err, target.closed, sourceConnected)
	}
}

func TestCollectDiscoveryCancellationSkipsConnection(t *testing.T) {
	// Cenário: LOG-GET-087 — Não cria sessão quando descoberta é cancelada
	// Dado um contexto cancelado antes de abrir conexão remota
	// Quando a descoberta tentar construir plano de coleta
	// Então deve retornar cancelamento sem conexão nem plano válido

	cfg, _ := getFixture()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	connected := false
	c := &collection{
		ctx:     ctx,
		req:     Request{Depth: 0, MaxFiles: 10},
		clients: map[string]remote.Client{},
		connector: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			connected = true
			return nil, errors.New("não deveria conectar")
		},
	}

	err := c.discoverSource(cfg.Contexts[0].Sources[0])
	if !errors.Is(err, context.Canceled) || connected || len(c.clients) != 0 ||
		len(c.files) != 0 || c.plan.Servers != 0 {
		t.Fatalf("descoberta cancelada não pode estabelecer conexão nem criar plano: %v / %+v", err, c.plan)
	}
}

func TestCollectLateCancellationReportsPartialResult(t *testing.T) {
	// Cenário: LOG-GET-088 — Informa resultado parcial ao cancelar após publicação
	// Dado um pacote já transferido e contexto cancelado antes da conclusão
	// Quando a coleta tentar finalizar
	// Então deve preservar a publicação realizada sem declarar sucesso

	cfg, source := getFixture()
	cfg.Servers = []inventory.Source{{
		Name: "share", Address: "10.200.240.158", Organization: "acme",
		Protocol: "sftp", Access: &inventory.Access{Write: true},
		Auth:         &inventory.AuthProfile{Method: "ssh-agent"},
		PublishPaths: []string{"/dados/logs"},
	}}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	origin := &sourceWithCloseFailure{Client: source}
	target := &targetWithCloseFailure{
		targetFixture: &targetFixture{files: map[string]*bytes.Buffer{}},
	}
	canceled := false
	svc := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return origin, nil
		},
		WriteConnect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return target, nil
		},
		OnStage: func(stage Stage) {
			if !stage.Start && strings.HasPrefix(stage.Label, "Arquivo transferido e verificado") {
				canceled = true

				cancel()
			}
		},
	}

	result, err := svc.Collect(ctx, requestFixture("10.200.240.158:/dados/logs/coletas"), nil)
	if !canceled || !errors.Is(err, context.Canceled) || result.Status == "success" ||
		result.Completed != 1 || len(result.Files) != 1 || len(target.files) != 1 ||
		origin.closed != 1 || target.closed != 1 {
		t.Fatalf("cancelamento após publicação deve reportar os dados já gravados sem declarar sucesso: %+v / %v / origem=%d destino=%d",
			result, err, origin.closed, target.closed)
	}
}

func TestCollectSFTPPublishesWithoutLocalStaging(t *testing.T) {
	// Cenário: LOG-GET-089 — Filtra e publica diretamente por SFTP sem staging local
	// Dado uma coleta remota com destino SFTP autorizado
	// Quando os eventos forem filtrados e publicados entre servidores
	// Então deve transferir apenas eventos selecionados e registrar etapas reais

	cfg, src := getFixture()
	cfg.Servers = []inventory.Source{{
		Name: "share", Address: "10.200.240.158", Organization: "acme", Protocol: "sftp",
		Access: &inventory.Access{Write: true}, Auth: &inventory.AuthProfile{Method: "ssh-agent"},
		PublishPaths: []string{"/dados/logs"},
	}}
	target := &targetFixture{files: map[string]*bytes.Buffer{}}

	var calls []string

	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(_ context.Context, server inventory.Source, _ credentials.Vault, _ bool) (remote.Client, error) {
			calls = append(calls, server.Name)
			if server.Name == "share" {
				return target, nil
			}

			return src, nil
		},
	}

	var stages []Stage

	service.OnStage = func(stage Stage) { stages = append(stages, stage) }
	req := requestFixture("10.200.240.158:/dados/logs/coletas")

	result, err := service.Collect(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}

	if result.Events != 1 || result.Completed != 1 || len(calls) != 2 {
		t.Fatalf("coleta remota incompleta: %+v; conexões %v", result, calls)
	}

	expected := path.Join("/dados/logs/coletas", "192.0.2.10", "app.log.events.log")

	data := target.files[expected]
	if data == nil || !strings.Contains(data.String(), "ERROR correto") || strings.Contains(data.String(), "INFO normal") {
		t.Fatalf("destino incorreto: %s, conteúdo %v", expected, data)
	}

	var started, finished int

	for _, stage := range stages {
		if stage.Start {
			started++
		} else {
			finished++
		}
	}

	if started < 5 || finished != started {
		t.Fatalf("etapas sem correspondência entre operação e conclusão: %+v", stages)
	}
}

func TestCollectRejectsInvalidLimitsBeforeConnection(t *testing.T) {
	// Cenário: Recusa limites inválidos antes de conectar ao servidor
	called := false
	req := requestFixture(t.TempDir())
	req.MaxFiles = 0
	svc := Collector{Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		called = true
		return nil, nil
	}}

	_, err := svc.Collect(context.Background(), req, nil)
	if err == nil || called {
		t.Fatalf("limites inválidos chegaram à conexão: %v", err)
	}
}

func TestCollectStagesShowIPWithoutInternalID(t *testing.T) {
	// Cenário: Exibe IP nas etapas sem expor identificador interno
	output := t.TempDir()

	free, _, err := storage.Probe(output)
	if err != nil {
		t.Fatal(err)
	}

	if free < 6*storage.GiB {
		t.Skip("o teste exige a reserva de espaço livre")
	}

	cfg, remoteData := getFixture()

	var labels []string

	svc := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return remoteData, nil
		},
		OnStage: func(stage Stage) { labels = append(labels, stage.Label) },
	}
	refused := errors.New("coleta cancelada no teste")

	_, err = svc.Collect(context.Background(), requestFixture(output), func(CollectionPlan) error { return refused })
	if !errors.Is(err, refused) {
		t.Fatalf("a coleta deveria parar antes da publicação: %v", err)
	}

	found := false

	for _, label := range labels {
		if strings.Contains(label, "dev-a") {
			t.Fatalf("identificador interno apareceu no progresso: %q", label)
		}

		if label == "1 arquivo encontrado em 192.0.2.10" {
			found = true
		}
	}

	if !found {
		t.Fatalf("a descoberta deveria apresentar o IP e a quantidade correta: %v", labels)
	}
}

func TestCollectPreservesRequestValidationPrecedence(t *testing.T) {
	// Cenário: Prioriza limites e categoria inválidos antes de destino e inventário
	// Dado uma solicitação com limites, categoria, expressão regular e destino inválidos
	// Quando a coleta validar os parâmetros
	// Então deve preservar a precedência dos erros sem consultar o inventário

	request := requestFixture("192.0.2.10:diretorio-relativo")
	request.MaxFiles = 0
	request.Category = "invalid"
	request.Name = "["
	called := false
	service := Collector{ResolveScope: func(context.Context, Request) (CollectionScope, error) {
		called = true
		return CollectionScope{}, nil
	}}

	assertCollectionRequestError(t, service, request, "limites de coleta inválidos")
	request.MaxFiles = 10
	assertCollectionRequestError(t, service, request, "--category deve ser")
	request.Category = "all"
	assertCollectionRequestError(t, service, request, "--name inválido")
	request.Name = ""
	assertCollectionRequestError(t, service, request, "caminho absoluto")

	if called {
		t.Fatal("solicitação inválida não deve consultar o inventário")
	}
}

func TestCollectRejectsDestinationBeforeInventory(t *testing.T) {
	// Cenário: Recusa destino inválido antes de consultar o inventário
	loadCalled := false
	service := Collector{ResolveScope: func(context.Context, Request) (CollectionScope, error) {
		loadCalled = true
		return CollectionScope{}, nil
	}}
	request := requestFixture("192.0.2.10:diretorio-relativo")

	_, err := service.Collect(context.Background(), request, nil)
	if err == nil || !strings.Contains(err.Error(), "caminho absoluto") || loadCalled {
		t.Fatalf("destino remoto relativo não pode chegar à configuração: %v", err)
	}
}

func TestCollectRejectsMissingAuthAfterInventory(t *testing.T) {
	// Cenário: Recusa coleta sem autenticação após carregar inventário
	cfg, source := getFixture()
	cfg.Contexts[0].Sources[0].Auth = nil
	called := false
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			called = true
			return source, nil
		},
	}
	req := requestFixture(t.TempDir())

	_, err := service.Collect(context.Background(), req, nil)
	if err == nil || !strings.Contains(err.Error(), "autenticação não configurada") || called {
		t.Fatalf("origem sem autenticação deve falhar na descoberta, antes de conectar: %v", err)
	}
}

func TestCollectStopsAtFileLimitAcrossRoots(t *testing.T) {
	// Cenário: Respeita o limite de arquivos entre múltiplas raízes
	cfg, source := getFixture()
	cfg.Contexts[0].Sources[0].Paths = []string{"/logs", "/logs/outros"}
	source.list["/logs/outros"] = []remote.Entry{{Name: "app2.log", Path: "/logs/outros/app2.log", Size: 100}}
	req := requestFixture(t.TempDir())
	req.MaxFiles = 1
	service := collectorFromFixture(t, cfg, source)
	approved := false

	_, err := service.Collect(context.Background(), req, func(CollectionPlan) error { approved = true; return nil })
	if err == nil || !strings.Contains(err.Error(), "limite de 1 arquivos atingido") || approved {
		t.Fatalf("uma segunda raiz não pode contornar limite de arquivos: %v", err)
	}
}

func TestCollectFilesSkipsEmptySource(t *testing.T) {
	// Cenário: Ignora origem sem arquivos disponíveis na coleta
	dir := t.TempDir()
	requireCollectionSpace(t, dir)

	cfg, source := getFixture()
	source.files["/logs/app.log"] = []byte{}
	source.list["/logs"] = []remote.Entry{{Name: "app.log", Path: "/logs/app.log", Size: 0}}
	req := requestFixture(dir)
	req.Mode, req.Search = "files", ""
	service := simulatedCollectorFromFixture(cfg, map[string]*remoteFixture{"dev-a": source})

	got, err := service.Collect(context.Background(), req, nil)
	if err != nil || got.Completed != 0 || got.Skipped != 1 || len(got.Files) != 0 {
		t.Fatalf("arquivo remoto vazio não pode gerar publicação fictícia: %+v / %v", got, err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("arquivo remoto vazio não pode criar diretórios: %+v / %v", entries, err)
	}
}

func TestCollectNameFilterSkipsUnmatchedFiles(t *testing.T) {
	// Cenário: Ignora arquivos fora do filtro de nomes
	dir := t.TempDir()
	requireCollectionSpace(t, dir)

	cfg, source := getFixture()
	req := requestFixture(dir)
	req.Name = "^arquivo-ausente\\.log$"
	service := simulatedCollectorFromFixture(cfg, map[string]*remoteFixture{"dev-a": source})

	got, err := service.Collect(context.Background(), req, nil)
	if err != nil || got.Candidates != 0 || got.Completed != 0 || got.Events != 0 || source.opens != 0 {
		t.Fatalf("nome sem correspondência deve evitar abrir origem: %+v / %v", got, err)
	}
}

func TestCollectRejectsFileAsOutputBeforeSource(t *testing.T) {
	// Cenário: Recusa arquivo como diretório de saída antes de acessar a origem
	dir := t.TempDir()

	path := filepath.Join(dir, "saida.log")
	if err := os.WriteFile(path, []byte("manter"), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, source := getFixture()
	connected := false
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			connected = true
			return source, nil
		},
	}

	_, err := service.Collect(context.Background(), requestFixture(path), nil)
	if err == nil || connected {
		t.Fatalf("destino que é arquivo não pode ser usado para coleta: %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil || string(content) != "manter" {
		t.Fatalf("falha de destino não pode modificar arquivo existente: %v", err)
	}
}

func TestCollectUndatedWarningsUseCorrectCount(t *testing.T) {
	for _, tc := range []struct {
		name     string
		count    int
		expected string
	}{
		// Cenário: Mantém um evento sem data e apresenta aviso no singular
		{"um evento sem data", 1, "1 evento sem data identificável foi mantido"},
		// Cenário: Mantém dois eventos sem data e apresenta aviso no plural
		{"dois eventos sem data", 2, "2 eventos sem data identificável foram mantidos"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := t.TempDir()
			requireCollectionSpace(t, output)

			cfg, source := getFixture()

			var payload strings.Builder
			for i := 0; i < tc.count; i++ {
				payload.WriteString("2026-13-19T10:00:00Z ERROR registro com data inválida\n")
			}

			bytes := []byte(payload.String())
			source.files["/logs/app.log"] = bytes
			source.list["/logs"] = []remote.Entry{{Name: "app.log", Path: "/logs/app.log", Size: int64(len(bytes))}}
			svc := simulatedCollectorFromFixture(cfg, map[string]*remoteFixture{"dev-a": source})

			got, err := svc.Collect(context.Background(), requestFixture(output), nil)
			if err != nil {
				t.Fatal(err)
			}

			if got.UnknownDates != int64(tc.count) || got.Events != int64(tc.count) ||
				got.Completed != 1 || !strings.Contains(strings.Join(got.Warnings, " "), tc.expected) {
				t.Fatalf("eventos sem data devem permanecer e receber aviso gramatical correto: %+v", got)
			}
		})
	}
}

func TestCollectSeparatesServerOutputsAndChecksums(t *testing.T) {
	// Cenário: Separa arquivos e checksums por servidor na coleta
	output := t.TempDir()
	requireCollectionSpace(t, output)

	cfg, first := getFixture()
	second := &remoteFixture{
		files: map[string][]byte{
			"/logs/app.log": []byte("2026/11/19 12:00:00 | ERROR falha no servidor B\n"),
		},
		list: map[string][]remote.Entry{
			"/logs": {{Name: "app.log", Path: "/logs/app.log", Size: 50}},
		},
	}
	second.list["/logs"][0].Size = int64(len(second.files["/logs/app.log"]))
	serverB := cfg.Contexts[0].Sources[0]
	serverB.Name = "dev-b"
	serverB.Address = "192.0.2.20"
	cfg.Contexts[0].Sources = append(cfg.Contexts[0].Sources, serverB)
	connected := []string{}
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(_ context.Context, source inventory.Source, _ credentials.Vault, _ bool) (remote.Client, error) {
			connected = append(connected, source.Name)
			if source.Name == "dev-b" {
				return second, nil
			}

			return first, nil
		},
	}
	req := requestFixture(output)
	req.Selection.Server = ""
	req.Selection.Env = "development"
	planSeen := false

	result, err := service.Collect(context.Background(), req, func(plan CollectionPlan) error {
		planSeen = true

		if plan.Servers != 2 || plan.Files != 2 {
			t.Fatalf("o plano deve considerar os dois servidores antes de publicar: %+v", plan)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if !planSeen || result.Completed != 2 || result.Events != 2 || result.Candidates != 2 ||
		len(result.Files) != 2 || len(connected) != 2 {
		t.Fatalf("coleta multiponto não pode omitir servidores: %+v / %v", result, connected)
	}

	assertSeparateServerChecksums(t, result)
}

func TestCollectRequiresMandatoryApproval(t *testing.T) {
	// Cenário: Recusa publicação sem callback de confirmação exigido pela política
	cfg, source := getFixture()
	output := t.TempDir()
	requireCollectionSpace(t, output)
	svc := collectorFromFixture(t, cfg, source)
	resolve := svc.ResolveScope
	svc.ResolveScope = func(ctx context.Context, req Request) (CollectionScope, error) {
		scope, err := resolve(ctx, req)
		scope.Policy.RequireConfirmation = true

		return scope, err
	}

	result, err := svc.Collect(context.Background(), requestFixture(output), nil)
	if err == nil || !strings.Contains(err.Error(), "confirmação explícita da coleta") ||
		result.Status != "failed" || len(result.Files) != 0 || source.opens != 1 {
		t.Fatalf("coleta não autorizada deve limitar-se à inspeção temporal: %+v / %v", result, err)
	}

	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 0 {
		t.Fatalf("coleta sem aprovação não pode publicar arquivos: %v / %v", entries, err)
	}
}

func (f *remoteFixture) List(ctx context.Context, name string) ([]remote.Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	v, ok := f.list[name]
	if !ok {
		return nil, errors.New("diretório ausente")
	}

	return v, nil
}
func (f *remoteFixture) Open(ctx context.Context, name string, offset int64) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	b, ok := f.files[name]
	if !ok || offset < 0 || offset > int64(len(b)) {
		return nil, errors.New("arquivo ausente")
	}

	f.opens++

	return io.NopCloser(bytes.NewReader(b[offset:])), nil
}
func (f *remoteFixture) Close() error { return nil }

func getFixture() (collectorFixture, *remoteFixture) {
	payload := []byte("2026/11/18 11:00:00 | fora\n2026/11/19 11:00:00 | ERROR correto\n2026/11/19 11:01:00 | INFO normal\n")
	f := &remoteFixture{files: map[string][]byte{"/logs/app.log": payload},
		list: map[string][]remote.Entry{"/logs": {{Name: "app.log", Path: "/logs/app.log", Size: int64(len(payload))}}}}
	cfg := collectorFixture{
		Projects: []collectorProject{{ID: "app", Organization: "acme", Logs: &inventory.LogProfile{Format: "generic", Timezone: "America/Sao_Paulo"}}},
		Contexts: []inventory.Context{{Name: "acme/app/development", Organization: "acme", Project: "app", Environment: "development",
			Sources: []inventory.Source{{Name: "dev-a", Organization: "acme", Address: "192.0.2.10", Protocol: "sftp",
				Kind: "linux", Paths: []string{"/logs"}, Auth: &inventory.AuthProfile{Method: "ssh-key"}, Access: &inventory.Access{Read: true}}}}}}

	return cfg, f
}

func requestFixture(output string) Request {
	return Request{Selection: contract.Selection{Project: "app", Server: "192.0.2.10"},
		Since: "2026-11-19T00:00:00-03:00", Until: "2026-11-19T23:59:59-03:00",
		Output: output, Mode: "events", Search: "ERROR", Depth: 1, MaxFiles: 10, MaxFileBytes: 1 << 20, MaxTotalBytes: 1 << 20}
}

// scopeForFixture reproduz o contrato técnico já resolvido pelo preflight v5.
// Estes testes exercitam coleta, publicação e cancelamento, sem analisar YAML
// nem executar resolvedores de inventário legado.
func scopeForFixture(cfg collectorFixture) func(context.Context, Request) (CollectionScope, error) {
	return func(ctx context.Context, req Request) (CollectionScope, error) {
		if err := ctx.Err(); err != nil {
			return CollectionScope{}, err
		}

		selected, err := fixtureCollectionContext(cfg, req)
		if err != nil {
			return CollectionScope{}, err
		}

		sources := fixtureCollectionSources(selected, req)
		if len(sources) == 0 {
			return CollectionScope{}, fmt.Errorf("origem não autorizada para a seleção")
		}

		destination, err := fixtureCollectionDestination(cfg, selected, req)
		if err != nil {
			return CollectionScope{}, err
		}

		return CollectionScope{
			Context: selected, Sources: sources, Destination: destination,
			Policy: v5.TransferPolicy{MinFreeGiB: 5, MaxBatchBytes: 100 << 30, Mode: "direct"},
		}, nil
	}
}

func assertCollectionRequestError(t *testing.T, service Collector, request Request, want string) {
	t.Helper()

	_, err := service.Collect(context.Background(), request, nil)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("precedência de validação incorreta: esperado %q, obtido %v", want, err)
	}
}

func assertFilteredCollectionOutput(t *testing.T, output string, result Result) {
	t.Helper()

	// Não reconstruir caminhos absolutos da origem; manter somente a raiz
	// de coleta, o IP do servidor e o arquivo relativo à pasta de logs.
	expected := filepath.Join(output, "192.0.2.10", "app.log.events.log")
	if result.Files[0].Destination != expected {
		t.Fatalf("layout de saída inesperado: %s (esperado %s)", result.Files[0].Destination, expected)
	}

	got, err := os.ReadFile(result.Files[0].Destination)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(got), "ERROR correto") || strings.Contains(string(got), "INFO normal") || strings.Contains(string(got), "fora") {
		t.Fatalf("conteúdo coletado incorreto: %q", got)
	}
}

func assertSeparateServerFiles(t *testing.T, got Result) {
	t.Helper()

	for _, f := range got.Files {
		data, err := os.ReadFile(f.Destination)
		if err != nil || !bytes.Contains(data, []byte("ERROR correto")) || bytes.Contains(data, []byte("INFO normal")) {
			t.Fatalf("arquivo filtrado incorreto para %s: %q / %v", f.Server, data, err)
		}
	}
}

func assertApprovedTemporaryOutput(t *testing.T, got Result, tmp string) {
	t.Helper()

	stat, err := os.Stat(got.Output)
	if err != nil || !stat.IsDir() || stat.Mode().Perm() != 0700 {
		t.Fatalf("pasta temporária publicada deve ser privada: %v / %v", stat, err)
	}

	if !strings.HasPrefix(got.Files[0].Destination, got.Output+string(os.PathSeparator)) {
		t.Fatalf("arquivo coletado não pode escapar do destino temporário: %+v", got.Files)
	}

	data, err := os.ReadFile(got.Files[0].Destination)
	if err != nil || !strings.Contains(string(data), "ERROR correto") {
		t.Fatalf("dados não publicados corretamente: %q / %v", data, err)
	}

	if filepath.Dir(got.Output) != tmp {
		t.Fatalf("destino temporário deve estar no diretório configurado: %s", got.Output)
	}
}

func assertCollectedZIPEntries(t *testing.T, result Result, output string) {
	t.Helper()

	archive, err := zip.OpenReader(result.ArchivePath)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := archive.Close(); err != nil {
			t.Error(err)
		}
	}()

	if len(archive.File) != 2 {
		t.Fatalf("ZIP final deve possuir duas entradas independentes, recebidas %d", len(archive.File))
	}

	names := map[string]bool{}
	for _, file := range archive.File {
		names[file.Name] = true
	}

	for _, expected := range []string{
		"192.0.2.10/app.log.events.log", "192.0.2.10/another.log.events.log",
	} {
		if !names[expected] {
			t.Fatalf("entrada de log não encontrada no ZIP: %s", expected)
		}
	}

	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 1 || filepath.Ext(entries[0].Name()) != ".zip" {
		t.Fatalf("coleta ZIP não pode deixar arquivos de origem ou temporários soltos: %+v / %v", entries, err)
	}
}

func assertSeparateServerChecksums(t *testing.T, result Result) {
	t.Helper()

	checksums := map[string]string{}
	for _, f := range result.Files {
		checksums[f.Server] = f.SHA256

		data, err := os.ReadFile(f.Destination)
		if err != nil || !bytes.Contains(data, []byte("ERROR")) {
			t.Fatalf("destino precisa conter somente eventos selecionados: %s / %v", f.Destination, err)
		}

		if !strings.Contains(f.Destination, "192.0.2.") || !strings.HasSuffix(f.Destination, "app.log.events.log") {
			t.Fatalf("arquivo deve manter a pasta do servidor: %s", f.Destination)
		}
	}

	if checksums["dev-a"] == "" || checksums["dev-b"] == "" || checksums["dev-a"] == checksums["dev-b"] {
		t.Fatalf("cada servidor deve preservar checksum de seus próprios dados: %+v", checksums)
	}
}

func fixtureCollectionContext(cfg collectorFixture, req Request) (inventory.Context, error) {
	if len(cfg.Contexts) != 1 {
		return inventory.Context{}, fmt.Errorf("fixture exige um único contexto explícito")
	}

	selected := cfg.Contexts[0]
	if req.Selection.Project != selected.Project ||
		(req.Selection.Env != "" && req.Selection.Env != selected.Environment) ||
		(req.Selection.Context != "" && req.Selection.Context != selected.Name) {
		return inventory.Context{}, fmt.Errorf("contexto não autorizado para a seleção")
	}

	for _, project := range cfg.Projects {
		if project.ID == selected.Project && project.Organization == selected.Organization {
			selected.Logs = project.Logs
			break
		}
	}

	return selected, nil
}

func fixtureCollectionSources(selected inventory.Context, req Request) []inventory.Source {
	sources := make([]inventory.Source, 0, len(selected.Sources))
	for _, source := range selected.Sources {
		if req.Selection.Server == "" || req.Selection.Server == source.Name ||
			req.Selection.Server == source.Address || req.Selection.Server == source.Hostname {
			sources = append(sources, source)
		}
	}

	return sources
}

func fixtureCollectionDestination(cfg collectorFixture, selected inventory.Context, req Request) (*inventory.Source, error) {
	var destination *inventory.Source

	if req.Output != "" {
		output, err := ParseDestination(req.Output)
		if err != nil {
			return nil, err
		}

		if output.Remote {
			for _, source := range cfg.Servers {
				if source.Organization == selected.Organization &&
					(source.Address == output.Host || source.Name == output.Host) {
					copy := source
					copy.Paths = append([]string(nil), source.PublishPaths...)
					destination = &copy

					break
				}
			}
		}
	}

	return destination, nil
}

func collectorFromFixture(t *testing.T, cfg collectorFixture, source *remoteFixture) Collector {
	t.Helper()

	return Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return source, nil
		},
	}
}

func simulatedCollectorFromFixture(cfg collectorFixture, connections map[string]*remoteFixture) Collector {
	return Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(_ context.Context, src inventory.Source, _ credentials.Vault, _ bool) (remote.Client, error) {
			client := connections[src.Name]
			if client == nil {
				return nil, errors.New("servidor sem implementação simulada")
			}

			return client, nil
		},
	}
}

func requireCollectionSpace(t *testing.T, dir string) {
	t.Helper()

	free, _, err := storage.Probe(dir)
	if err != nil {
		t.Fatal(err)
	}

	if free <= 5*storage.GiB+64*1024*1024 {
		t.Skip("a integração local exige reserva de 5 GiB mais 64 MiB para os artefatos")
	}
}

func (c *sourceWithCloseFailure) Close() error {
	c.closed++
	return c.closeErr
}

// Contabiliza consultas para assegurar que a descoberta não começa após cancelamento.
func (c *sourceWithCloseFailure) List(ctx context.Context, name string) ([]remote.Entry, error) {
	c.listCalls++
	return c.Client.List(ctx, name)
}

func (c *targetWithCloseFailure) Close() error {
	c.closed++
	return c.closeErr
}

func (t *targetFixture) List(context.Context, string) ([]remote.Entry, error) {
	return nil, errors.New("destino não deve listar")
}
func (t *targetFixture) Open(context.Context, string, int64) (io.ReadCloser, error) {
	return nil, errors.New("destino não deve ler")
}
func (t *targetFixture) Close() error                           { return nil }
func (t *targetFixture) MkdirAll(context.Context, string) error { return nil }
func (t *targetFixture) OpenCreate(_ context.Context, filename string) (io.WriteCloser, error) {
	if _, exists := t.files[filename]; exists {
		return nil, errors.New("arquivo já existe")
	}

	buf := new(bytes.Buffer)
	t.files[filename] = buf

	return writerFixture{buf}, nil
}
func (t *targetFixture) Remove(_ context.Context, name string) error {
	delete(t.files, name)
	return nil
}

func (writerFixture) Close() error { return nil }
