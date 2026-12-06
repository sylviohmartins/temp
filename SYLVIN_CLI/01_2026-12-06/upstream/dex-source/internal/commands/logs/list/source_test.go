package list

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

type sourceWithCloseFailure struct {
	*fakeClient
	closeErr error
}

func TestListCloseFailurePreventsSuccess(t *testing.T) {
	// Cenário: LOG-LIST-097 — Não declara listagem concluída se sessão falha ao fechar
	// Dado uma origem consultada cujo Close retorna erro
	// Quando a listagem finalizar
	// Então deve preservar a falha sem emitir status ou callback de sucesso

	reason := errors.New("canal SSH finalizado com erro")
	fake := &sourceWithCloseFailure{fakeClient: fixture(), closeErr: reason}
	completed := false
	opts := &Options{Depth: 0, MaxResults: 100, Category: "all",
		connectRemote: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return fake, nil
		},
		onServer: func(string, int, int, time.Duration) { completed = true },
	}
	selected := inventory.Context{Name: "equipe/app/development", Project: "app", Environment: "development"}
	sources := []inventory.Source{{Name: "dev-a", Protocol: "sftp", Address: "192.0.2.10", Paths: []string{"/var/log/app"}}}

	result, err := opts.querySources(context.Background(), selected, sources)
	if !errors.Is(err, reason) || !strings.Contains(err.Error(), "falha ao encerrar conexão") ||
		result.Status != "" || completed || fake.closed != 1 {
		t.Fatalf("falha no fechamento deve impedir resultado final: %+v / %v / callback=%t / fechamentos=%d",
			result, err, completed, fake.closed)
	}
}

func TestListCloseFailureSkipsNextSource(t *testing.T) {
	// Cenário: LOG-LIST-098 — Não abre outro servidor após erro ao fechar origem
	// Dado múltiplas origens cuja primeira sessão falha ao encerrar
	// Quando a listagem tentar prosseguir
	// Então deve propagar a causa sem conectar à próxima fonte

	reason := errors.New("falha na liberação de sessão SFTP")
	first := &sourceWithCloseFailure{fakeClient: fixture(), closeErr: reason}
	opened := 0
	opts := &Options{Depth: 0, MaxResults: 10, Category: "all",
		connectRemote: func(_ context.Context, s inventory.Source, _ credentials.Vault, _ bool) (remote.Client, error) {
			opened++

			if s.Name == "dev-a" {
				return first, nil
			}

			t.Fatal("segundo servidor não pode ser conectado após erro do primeiro")

			return nil, nil
		},
	}
	selected := inventory.Context{Name: "equipe/app/development", Project: "app", Environment: "development"}
	sources := []inventory.Source{
		{Name: "dev-a", Protocol: "sftp", Address: "192.0.2.10", Paths: []string{"/var/log/app"}},
		{Name: "dev-b", Protocol: "sftp", Address: "192.0.2.11", Paths: []string{"/var/log/app"}},
	}

	_, err := opts.querySources(context.Background(), selected, sources)
	if !errors.Is(err, reason) || opened != 1 {
		t.Fatalf("erro de sessão deve interromper consulta em múltiplos servidores: %v / abertas=%d", err, opened)
	}
}

func TestListBudgetExhaustionStillClosesSession(t *testing.T) {
	// Cenário: LOG-LIST-099 — Fecha sessão mesmo sem orçamento de leitura restante
	// Dado um servidor cujo orçamento global foi esgotado
	// Quando a consulta tentar visitar outra raiz
	// Então deve evitar a listagem e encerrar a sessão

	client := fixture()
	connected, closed := 0, false
	opts := &Options{Depth: 0, MaxResults: 10, Category: "all"}
	opts.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		connected++
		return client, nil
	}
	opts.onServer = func(name string, entries, files int, _duration time.Duration) {
		closed = client.closed == 1 && name == "dev-a" && entries == 0 && files == 0
	}
	source := inventory.Source{Name: "dev-a", Address: "192.0.2.10", Protocol: "sftp", Paths: []string{"/var/log/app"}}
	result := &Result{Entries: []Entry{}}

	err := opts.querySource(context.Background(), sourceQuery{context: inventory.Context{Environment: "development"}, source: source, result: result})
	if err != nil || !result.Truncated || len(result.Entries) != 0 ||
		!closed || result.Servers != 1 || connected != 1 {
		t.Fatalf("orçamento esgotado não deve consultar diretório nem deixar sessão aberta: %+v / %v", result, err)
	}
}

func TestListAccountsConnectionBeforeNotification(t *testing.T) {
	// Cenário: LOG-LIST-100 — Contabiliza conexão antes de emitir notificação de servidor
	// Dado uma origem remota conectada e callback de notificação
	// Quando a listagem anunciar o servidor consultado
	// Então deve contabilizar a conexão e encerrar a sessão

	client := fixture()
	result := &Result{Entries: []Entry{}}
	opts := &Options{Depth: 0, MaxResults: 10, Category: "all"}
	opts.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		return client, nil
	}
	observed := false
	opts.onServerConnected = func(name string) {
		observed = name == "dev-a" && result.Servers == 1
	}

	source := inventory.Source{Name: "dev-a", Address: "192.0.2.10", Protocol: "sftp", Paths: []string{"/var/log/app"}}
	if err := opts.querySource(context.Background(), sourceQuery{context: inventory.Context{Environment: "development"}, source: source, budget: 10, result: result}); err != nil {
		t.Fatal(err)
	}

	if !observed || client.closed != 1 {
		t.Fatalf("servidor deve ser contabilizado antes do callback de conexão e a sessão deve ser fechada: %+v", result)
	}
}

// A falha de configuração do perfil WAS é detectada após estabelecer a sessão;
// neste cenário a conexão deve ser fechada antes de retornar erro ao operador.
func TestListInvalidWASProfileClosesSession(t *testing.T) {
	// Cenário: LOG-LIST-101 — Fecha sessão após erro no perfil WebSphere
	// Dado uma conexão remota aberta com regex de perfil WAS inválida
	// Quando a listagem tentar classificar os logs
	// Então deve devolver o diagnóstico e encerrar a conexão

	client := fixture()
	o := &Options{Depth: 0, MaxResults: 20, Category: "all"}
	o.connectRemote = func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
		return client, nil
	}
	selected := inventory.Context{
		Name: "alpha/app/development", Project: "app", Environment: "development",
		Logs: &inventory.LogProfile{Format: "was", JVMRegex: "[", AppPrefixes: []string{"app"}},
	}
	source := inventory.Source{
		Name: "app-01", Protocol: "sftp", Address: "192.0.2.10", Kind: "ibm-was", Paths: []string{"/var/log/app"},
	}
	result := &Result{Entries: []Entry{}}

	err := o.querySource(context.Background(), sourceQuery{context: selected, source: source, budget: 10, result: result})
	if err == nil || !strings.Contains(err.Error(), "perfil de logs do projeto") ||
		!strings.Contains(err.Error(), "logs.jvm_regex") || client.closed != 1 {
		t.Fatalf("perfil malformado deve fechar a sessão e falhar com causa: %v / conexoes encerradas=%d", err, client.closed)
	}
}

func (f *sourceWithCloseFailure) Close() error {
	if err := f.fakeClient.Close(); err != nil {
		return errors.Join(f.closeErr, err)
	}

	return f.closeErr
}
