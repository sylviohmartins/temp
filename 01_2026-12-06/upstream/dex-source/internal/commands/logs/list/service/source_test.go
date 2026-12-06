package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

type sourceClientFixture struct {
	directories map[string][]remote.Entry
	visited     []string
	closed      int
	closeErr    error
	openErr     error
	opened      int
	content     []byte
	cancel      context.CancelFunc
	onClose     func()
}

func TestListSourceClosesBeforeReturningMetadata(t *testing.T) {
	// Cenário: LOG-LIST-011 — Encerra sessão e preserva metadados consultados
	// Dadas duas raízes remotas com arquivos, diretórios e links
	// Quando a consulta de uma origem for executada
	// Então deve preservar metadados, raízes e ordem dos eventos observáveis
	// E deve encerrar a sessão antes de concluir a consulta

	modified := time.Date(2026, 11, 19, 12, 30, 0, 0, time.UTC)
	client := &sourceClientFixture{directories: map[string][]remote.Entry{
		"/logs/app": {
			{Name: "app.log", Path: "/logs/app/app.log", Size: 100, Modified: modified},
			{Name: "atalho.log", Path: "/logs/app/atalho.log", Link: true},
		},
		"/logs/jvm": {
			{Name: "erro.log", Path: "/logs/jvm/erro.log", Size: 50},
		},
	}}

	var events []string

	client.onClose = func() { events = append(events, "sessão encerrada") }
	req := sourceRequestForTest(client, "/logs/app", "/logs/jvm")
	req.OnStart = func(string) { events = append(events, "iniciada") }
	req.OnConnected = func(string) { events = append(events, "conectada") }
	req.Connect = func(context.Context, inventory.Source) (remote.Client, error) {
		events = append(events, "autenticada")
		return client, nil
	}

	result, err := QuerySource(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}

	if !result.Connected || result.Truncated || client.closed != 1 ||
		len(result.CheckedRoots) != 2 || len(result.Entries) != 3 {
		t.Fatalf("consulta não preservou os metadados e o encerramento: %+v / conexões=%d", result, client.closed)
	}

	if result.CheckedRoots[0] != "/logs/app" || result.CheckedRoots[1] != "/logs/jvm" ||
		result.Entries[0].Root != "/logs/app" || result.Entries[2].Root != "/logs/jvm" ||
		result.Entries[0].File.Modified != modified || !result.Entries[1].File.Link {
		t.Fatalf("raiz, ordem e natureza dos arquivos devem ser preservadas: %+v", result)
	}

	want := []string{"iniciada", "autenticada", "conectada", "sessão encerrada"}
	if strings.Join(events, "|") != strings.Join(want, "|") {
		t.Fatalf("ordem de autenticação e conclusão alterada: %v", events)
	}

	if result.Duration < 0 {
		t.Fatalf("tempo de execução inválido: %s", result.Duration)
	}
}

func TestListSourceBudgetSkipsRemainingRoots(t *testing.T) {
	// Cenário: LOG-LIST-087 — Respeita orçamento sem visitar raízes pendentes
	// Dado um servidor com várias raízes e limite de resultados
	// Quando a consulta consumir o orçamento disponível
	// Então deve parar nas raízes restantes e encerrar a sessão

	for _, tc := range []struct {
		name       string
		budget     int
		wantVisits int
		wantRoots  int
		wantFiles  int
	}{
		// Cenário: Não visita raízes quando o orçamento está esgotado
		{"zero budget skips all roots", 0, 0, 0, 0},
		// Cenário: Consulta apenas primeira raiz quando resta uma entrada
		{"uma entrada reserva somente a primeira raiz", 1, 1, 1, 1},
		// Cenário: Consulta ambas as raízes com orçamento suficiente
		{"sufficient budget visits both roots", 3, 2, 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &sourceClientFixture{directories: map[string][]remote.Entry{
				"/logs/app": {{Name: "app.log", Path: "/logs/app/app.log"}},
				"/logs/jvm": {{Name: "jvm.log", Path: "/logs/jvm/jvm.log"}},
			}}
			req := sourceRequestForTest(client, "/logs/app", "/logs/jvm")
			req.Budget = tc.budget

			got, err := QuerySource(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}

			if !got.Connected || client.closed != 1 || len(client.visited) != tc.wantVisits ||
				len(got.CheckedRoots) != tc.wantRoots || len(got.Entries) != tc.wantFiles ||
				got.Truncated != (tc.budget < 2) {
				t.Fatalf("consulta ultrapassou orçamento ou deixou sessão aberta: %+v / visitas=%v / fechamentos=%d",
					got, client.visited, client.closed)
			}
		})
	}
}

func TestListSourceAuthFailureDoesNotConnect(t *testing.T) {
	// Cenário: LOG-LIST-088 — Não declara conexão após falha de autenticação
	// Dado um servidor cujo conector retorna erro
	// Quando a consulta tentar autenticar
	// Então deve preservar a causa sem anunciar conexão bem-sucedida

	reason := errors.New("identidade SSH não autorizada")
	called := []string{}
	req := sourceRequestForTest(nil, "/logs/app")
	req.OnStart = func(string) { called = append(called, "início") }
	req.OnConnected = func(string) { called = append(called, "conectado") }
	req.Connect = func(context.Context, inventory.Source) (remote.Client, error) {
		return nil, reason
	}

	got, err := QuerySource(context.Background(), req)
	if !errors.Is(err, reason) || !strings.Contains(err.Error(), "dev-a: falha ao conectar") ||
		got.Connected || len(got.Entries) != 0 || len(called) != 1 || called[0] != "início" {
		t.Fatalf("conexão recusada não pode produzir sucesso: %+v / %v / eventos=%v", got, err, called)
	}
}

func TestListSourceInvalidWASClosesSession(t *testing.T) {
	// Cenário: LOG-LIST-089 — Fecha sessão após detectar perfil WAS inválido
	// Dado um servidor autenticado com perfil WebSphere inválido
	// Quando a consulta preparar o filtro
	// Então deve fechar a sessão sem descobrir arquivos

	client := &sourceClientFixture{directories: map[string][]remote.Entry{"/logs": {}}}
	req := sourceRequestForTest(client, "/logs")
	req.Source.Kind = "ibm-was"
	req.Context.Logs = &inventory.LogProfile{Format: "was", AppPrefixes: []string{"app"}, JVMRegex: "["}

	got, err := QuerySource(context.Background(), req)
	if err == nil || !strings.Contains(err.Error(), "perfil de logs do projeto") ||
		client.closed != 1 || len(client.visited) != 0 || !got.Connected {
		t.Fatalf("perfil inválido deve falhar antes da descoberta e fechar a sessão: %+v / %v", got, err)
	}
}

func TestListSourceSecondRootFailureStopsQuery(t *testing.T) {
	// Cenário: LOG-LIST-090 — Interrompe consulta depois de falhar na segunda raiz
	// Dado um servidor com três raízes e erro na segunda
	// Quando a consulta percorrer os diretórios
	// Então deve preservar o resultado parcial sem visitar a terceira raiz e fechar a sessão

	client := &sourceClientFixture{directories: map[string][]remote.Entry{
		"/logs/app": {{Name: "app.log", Path: "/logs/app/app.log"}},
	}}
	req := sourceRequestForTest(client, "/logs/app", "/logs/inexistente", "/logs/jvm")

	got, err := QuerySource(context.Background(), req)
	if err == nil || !strings.Contains(err.Error(), "dev-a, pasta /logs/inexistente") ||
		client.closed != 1 || len(client.visited) != 2 ||
		len(got.CheckedRoots) != 1 || len(got.Entries) != 1 {
		t.Fatalf("falha na segunda raiz deve conservar os dados parciais sem visitar a terceira: %+v / %v", got, err)
	}
}

func TestListSourceCloseFailurePreventsSuccess(t *testing.T) {
	// Cenário: LOG-LIST-091 — Preserva erro de fechamento após consulta remota
	// Dado um cliente cuja operação Close retorna erro
	// Quando a consulta finalizar
	// Então deve propagar a falha em vez de declarar conclusão

	reason := errors.New("canal SSH finalizou com falha")
	client := &sourceClientFixture{
		directories: map[string][]remote.Entry{"/logs": {}},
		closeErr:    reason,
	}

	got, err := QuerySource(context.Background(), sourceRequestForTest(client, "/logs"))
	if !errors.Is(err, reason) || !strings.Contains(err.Error(), "falha ao encerrar conexão") ||
		client.closed != 1 || !got.Connected {
		t.Fatalf("falha de encerramento deve chegar ao chamador: %+v / %v", got, err)
	}
}

func TestListSourceCancellationSkipsNextRoot(t *testing.T) {
	// Cenário: LOG-LIST-092 — Para antes da próxima raiz quando o contexto cancela
	// Dado um contexto cancelado após a primeira raiz
	// Quando a consulta tentar avançar à próxima
	// Então deve preservar context.Canceled e encerrar a sessão

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	client := &sourceClientFixture{
		directories: map[string][]remote.Entry{"/logs/app": {{Name: "app.log", Path: "/logs/app/app.log"}}},
		cancel:      cancel,
	}

	got, err := QuerySource(ctx, sourceRequestForTest(client, "/logs/app", "/logs/jvm"))
	if !errors.Is(err, context.Canceled) || client.closed != 1 ||
		len(client.visited) != 1 || len(got.CheckedRoots) != 1 {
		t.Fatalf("cancelamento deve interromper as demais raízes e fechar a sessão: %+v / %v", got, err)
	}
}

func TestListSourceSamplingErrorPropagates(t *testing.T) {
	// Cenário: LOG-LIST-093 — Propaga falha da inspeção temporal na origem
	// Dado uma amostra remota cujo leitor falha
	// Quando o filtro temporal avaliar os arquivos
	// Então deve preservar o erro sem publicar entradas parciais e encerrar a sessão

	reason := errors.New("permissão de leitura parcial negada")
	client := &sourceClientFixture{
		directories: map[string][]remote.Entry{"/logs": {
			{Name: "app.log", Path: "/logs/app.log", Size: 100},
		}},
		openErr: reason,
	}
	req := sourceRequestForTest(client, "/logs")
	req.Filter.Period = &contract.Period{
		From:  time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}

	got, err := QuerySource(context.Background(), req)
	if !errors.Is(err, reason) || client.closed != 1 || client.opened != 1 ||
		len(got.CheckedRoots) != 0 || len(got.Entries) != 0 {
		t.Fatalf("falha de inspeção não pode gerar inventário parcial dessa raiz: %+v / %v", got, err)
	}
}

func TestListSourcePreservesQueryAndCloseErrors(t *testing.T) {
	// Cenário: LOG-LIST-094 — Preserva erros de consulta e encerramento
	// Dado uma falha de listagem acompanhada de erro ao fechar a sessão
	// Quando a consulta terminar
	// Então deve preservar as duas causas e fechar a sessão uma vez

	closeFailure := errors.New("sessão SSH não encerrou")
	client := &sourceClientFixture{directories: map[string][]remote.Entry{},
		closeErr: closeFailure}
	req := sourceRequestForTest(client, "/logs")

	got, err := QuerySource(context.Background(), req)
	if err == nil || !strings.Contains(err.Error(), "diretório /logs não encontrado") ||
		!errors.Is(err, closeFailure) || client.closed != 1 || !got.Connected {
		t.Fatalf("falha de descoberta e encerramento devem ser preservadas, fechando uma única vez: %+v / %v", got, err)
	}
}

func TestListSourceLastRootCancellationPreventsSuccess(t *testing.T) {
	// Cenário: LOG-LIST-095 — Não anuncia sucesso após cancelar a última raiz
	// Dado um contexto cancelado durante a última raiz e falha ao encerrar conexão
	// Quando a consulta finalizar
	// Então deve preservar cancelamento e erro de fechamento sem status de sucesso

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	closeFailure := errors.New("falha ao fechar sessão cancelada")
	client := &sourceClientFixture{
		directories: map[string][]remote.Entry{
			"/logs": {{Name: "app.log", Path: "/logs/app.log"}},
		},
		cancel: cancel, closeErr: closeFailure,
	}

	got, err := QuerySource(ctx, sourceRequestForTest(client, "/logs"))
	if !errors.Is(err, context.Canceled) || !errors.Is(err, closeFailure) ||
		client.closed != 1 || len(got.CheckedRoots) != 1 ||
		len(got.Entries) != 1 {
		t.Fatalf("cancelamento após a última raiz deve ser propagado junto com o fechamento: %+v / %v", got, err)
	}
}

func TestListSourceEarlyCancellationSkipsConnect(t *testing.T) {
	// Cenário: LOG-LIST-096 — Não abre conector de consulta previamente cancelada
	// Dado um contexto cancelado antes da abertura remota
	// Quando a listagem iniciar
	// Então deve retornar context.Canceled sem invocar o conector

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	called := false
	req := sourceRequestForTest(nil, "/logs")
	req.Connect = func(context.Context, inventory.Source) (remote.Client, error) {
		called = true
		return nil, errors.New("não deveria conectar")
	}

	result, err := QuerySource(ctx, req)
	if !errors.Is(err, context.Canceled) || called || result.Connected {
		t.Fatalf("cancelamento anterior à conexão deve impedir abertura de sessão: %+v / %v", result, err)
	}
}

func TestListSourceCancellationDuringConnectClosesSession(t *testing.T) {
	// Cenário: LOG-LIST-012 — Fecha sessão cancelada antes de listar diretórios
	// Dado um contexto cancelado durante a conexão remota
	// Quando a consulta de uma origem prosseguir
	// Então deve propagar o cancelamento e fechar a sessão aberta
	// E não deve visitar diretórios nem emitir evento de conexão concluída

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	client := &sourceClientFixture{directories: map[string][]remote.Entry{"/logs": {}}}
	connected := false
	req := sourceRequestForTest(client, "/logs")
	req.Connect = func(context.Context, inventory.Source) (remote.Client, error) {
		cancel()
		return client, nil
	}
	req.OnConnected = func(string) { connected = true }

	result, err := QuerySource(ctx, req)
	if !errors.Is(err, context.Canceled) || client.closed != 1 ||
		len(client.visited) != 0 || connected || !result.Connected {
		t.Fatalf("sessão aberta durante cancelamento deve ser encerrada sem realizar listagem: %+v / %v", result, err)
	}
}

func (c *sourceClientFixture) List(ctx context.Context, root string) ([]remote.Entry, error) {
	c.visited = append(c.visited, root)
	if c.cancel != nil && len(c.visited) == 1 {
		defer c.cancel()
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	entries, ok := c.directories[root]
	if !ok {
		return nil, fmt.Errorf("diretório %s não encontrado", root)
	}

	return entries, nil
}

func (c *sourceClientFixture) Open(_ context.Context, _ string, offset int64) (io.ReadCloser, error) {
	c.opened++
	if c.openErr != nil {
		return nil, c.openErr
	}

	if offset < 0 || offset > int64(len(c.content)) {
		return nil, errors.New("deslocamento remoto inválido")
	}

	return io.NopCloser(bytes.NewReader(c.content[offset:])), nil
}

func (c *sourceClientFixture) Close() error {
	c.closed++
	if c.onClose != nil {
		c.onClose()
	}

	return c.closeErr
}

func sourceRequestForTest(client remote.Client, roots ...string) SourceRequest {
	return SourceRequest{
		Context: inventory.Context{Project: "app", Environment: "development"},
		Source:  inventory.Source{Name: "dev-a", Protocol: "sftp", Paths: roots},
		Roots:   roots,
		Depth:   0,
		Budget:  20,
		Filter:  Filter{Category: "all"},
		Connect: func(context.Context, inventory.Source) (remote.Client, error) { return client, nil },
	}
}
