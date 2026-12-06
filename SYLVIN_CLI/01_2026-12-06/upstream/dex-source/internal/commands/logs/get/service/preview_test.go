package service

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/commands/logs/shared/testdata/testfixture"
	"dex/internal/core/operation"
	"dex/internal/shared/inventory"
	v5 "dex/internal/shared/inventory/v5"
)

func TestPreviewIsOfflineAndReturnsTypedResult(t *testing.T) {
	// Cenário: LOG-GET-004 — Produz prévia de coleta com período e estado planejado
	// Dado um contexto de coleta válido e um período de uma hora
	// Quando a prévia dry-run for solicitada
	// Então deve retornar o resultado planejado para um servidor
	// E deve calcular corretamente o período e resolver o escopo uma vez

	calls := 0
	svc := Collector{
		ResolveScope: func(context.Context, Request) (CollectionScope, error) { calls++; return fixture(), nil },
		Now:          func() time.Time { return time.Date(2026, 11, 19, 18, 0, 0, 0, time.UTC) },
	}
	events := []operation.Event{}

	result, err := svc.Preview(context.Background(), Request{
		Selection: contract.Selection{Project: "gefor", Env: "production"},
		Last:      "1h", Search: "ERROR", DryRun: true,
	}, func(e operation.Event) { events = append(events, e) })
	if err != nil {
		t.Fatal(err)
	}

	if calls != 1 || len(events) != 3 || len(result.Servers) != 1 || result.Status != "planned" || !result.DryRun {
		t.Fatalf("invalid preview %+v %+v", result, events)
	}

	if result.Period.Until.Sub(result.Period.From) != time.Hour {
		t.Fatal("wrong period")
	}
}
func TestPreviewRequiresDryRunWithoutLoadingInfrastructure(t *testing.T) {
	// Cenário: LOG-GET-005 — Exige dry-run antes de resolver infraestrutura
	// Dado um pedido de prévia sem dry-run
	// Quando a prévia for solicitada
	// Então deve rejeitar a operação
	// E não deve carregar o escopo de infraestrutura

	called := false
	svc := Collector{ResolveScope: func(context.Context, Request) (CollectionScope, error) {
		called = true
		return CollectionScope{}, errors.New("must not execute")
	}}

	_, err := svc.Preview(context.Background(), Request{DryRun: false}, nil)
	if err == nil || called {
		t.Fatalf("remote execution should be blocked: %v", err)
	}
}
func TestPreviewRejectsReadDeniedServer(t *testing.T) {
	// Cenário: LOG-GET-049 — Recusa servidor sem acesso de leitura na prévia
	// Dado um servidor com leitura de logs explicitamente negada
	// Quando o serviço preparar a prévia
	// Então deve rejeitar a origem não autorizada

	cfg := fixture()
	cfg.Sources[0].Access = &inventory.Access{Read: false}
	svc := Collector{ResolveScope: func(context.Context, Request) (CollectionScope, error) { return cfg, nil }}

	_, err := svc.Preview(context.Background(), Request{
		Selection: contract.Selection{Project: "gefor", Env: "production"}, Last: "1h", DryRun: true,
	}, nil)
	if err == nil {
		t.Fatal("read denied server accepted")
	}
}

func TestPreviewShowsLimitsWithoutTransfers(t *testing.T) {
	// Cenário: LOG-GET-050 — Explica limites sem fingir transferências na prévia
	// Dado um planejamento com filtros, limites e destino conhecido
	// Quando a prévia offline for consultada
	// Então deve preservar os parâmetros e informar que nenhuma transferência ocorreu

	svc := previewService()
	req := previewRequest()
	req.Search = "ERROR"
	req.Name = "^SystemOut"
	req.Category = "all"

	got, err := svc.Preview(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}

	if got.Status != "planned" || !got.DryRun || got.Archive != "raw" ||
		got.Output != "" || got.Search != "ERROR" || len(got.Servers) != 1 || len(got.Warnings) != 3 {
		t.Fatalf("prévia deve informar filtros e destino sem simular conexão: %+v", got)
	}

	for _, fragment := range []string{"Nenhuma conexão", "--output", "Filtros"} {
		found := false

		for _, warning := range got.Warnings {
			if strings.Contains(warning, fragment) {
				found = true
			}
		}

		if !found {
			t.Fatalf("aviso %q ausente na prévia: %+v", fragment, got.Warnings)
		}
	}
}

func TestPreviewInventoryFailureSkipsConnections(t *testing.T) {
	// Cenário: LOG-GET-051 — Propaga falha de inventário antes de consultar servidores
	// Dado um carregador de inventário que retorna erro
	// Quando a prévia for solicitada
	// Então deve preservar a causa sem preparar conexões

	cause := errors.New("catálogo v5 indisponível")
	svc := previewService()
	svc.ResolveScope = func(context.Context, Request) (CollectionScope, error) { return CollectionScope{}, cause }

	_, err := svc.Preview(context.Background(), previewRequest(), nil)
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), "inventário") {
		t.Fatalf("falha de inventário deve ser preservada: %v", err)
	}
}

func TestPreviewRejectsUnknownProject(t *testing.T) {
	// Cenário: LOG-GET-052 — Não associa projeto desconhecido a outro ambiente
	// Dado um projeto que não consta no escopo do catálogo
	// Quando a prévia resolver os servidores
	// Então não deve inventar origem nem herdar recursos de outro ambiente

	index := testfixture.Write(t, "acme", "gefor", "production",
		testfixture.Server{ID: "one", Host: "192.0.2.1", Roots: []string{"/logs"}})

	inv, err := v5.Load(filepath.Dir(index))
	if err != nil {
		t.Fatal(err)
	}

	svc := Collector{ResolveScope: func(_ context.Context, req Request) (CollectionScope, error) {
		_, err := v5.ResolveLogTargets(map[string]*v5.Inventory{"acme": inv}, v5.LogSelection{
			Project: req.Selection.Project, Environment: req.Selection.Env, Action: "get",
		})
		if err != nil {
			return CollectionScope{}, err
		}

		return fixture(), nil
	}}
	req := previewRequest()
	req.Selection.Project = "desconhecido"

	got, err := svc.Preview(context.Background(), req, nil)
	if err == nil || got.Status != "" || len(got.Servers) != 0 {
		t.Fatalf("seleção inválida não pode inventar servidores: %+v / %v", got, err)
	}
}

func TestPreviewRejectsInvalidPeriod(t *testing.T) {
	// Cenário: LOG-GET-006 — Recusa período inválido sem produzir plano
	// Dado um período que não pode ser interpretado
	// Quando a prévia for solicitada
	// Então deve retornar erro sem estado de sucesso
	// E não deve incluir servidores no resultado

	svc := previewService()
	req := previewRequest()
	req.Last = "periodo-impossivel"

	got, err := svc.Preview(context.Background(), req, nil)
	if err == nil || got.Status != "" || len(got.Servers) != 0 {
		t.Fatalf("intervalo inválido não pode gerar prévia pronta: %+v / %v", got, err)
	}
}

func TestPreviewCancellationSkipsInventory(t *testing.T) {
	// Cenário: LOG-GET-053 — Não carrega inventário de prévia cancelada
	// Dado um contexto cancelado antes do planejamento
	// Quando a prévia iniciar
	// Então deve preservar context.Canceled sem chamar o carregador

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	loaded := false
	svc := previewService()
	svc.ResolveScope = func(context.Context, Request) (CollectionScope, error) { loaded = true; return fixture(), nil }

	_, err := svc.Preview(ctx, previewRequest(), nil)
	if !errors.Is(err, context.Canceled) || loaded {
		t.Fatalf("cancelamento deve impedir leitura de configuração: %v / carregado=%t", err, loaded)
	}
}

func TestPreviewRejectsReservedOutputBeforeCatalog(t *testing.T) {
	// Cenário: LOG-GET-054 — Valida destino reservado antes de carregar inventário
	// Dado um destino local reservado ou bloqueado
	// Quando a prévia tentar preparar a execução
	// Então deve rejeitar o destino antes de consultar catálogo

	svc := previewService()
	called := false
	svc.ResolveScope = func(context.Context, Request) (CollectionScope, error) { called = true; return fixture(), nil }
	req := previewRequest()
	req.To = "outro-servidor"

	_, err := svc.Preview(context.Background(), req, nil)
	if err == nil || called {
		t.Fatalf("destino ainda indisponível não pode avançar para o inventário: %v", err)
	}
}

func TestPreviewExplicitOutputSkipsTempSuggestion(t *testing.T) {
	// Cenário: Omite sugestão de destino temporário quando há saída explícita
	svc := previewService()
	req := previewRequest()
	req.Output = "/dados/coletas"
	req.Archive = "zip"
	req.Mode = "files"

	got, err := svc.Preview(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}

	if got.Output != req.Output || got.Archive != "zip" || got.Mode != "files" || len(got.Warnings) != 1 {
		t.Fatalf("prévia com destino definido não deve adicionar advertências incorretas: %+v", got)
	}
}

func fixture() CollectionScope {
	return CollectionScope{
		Context: inventory.Context{
			Name: "acme/gefor/production", Organization: "acme", Project: "gefor", Environment: "production",
		},
		Sources: []inventory.Source{{Name: "one", Address: "192.0.2.1", Protocol: "ftps", Access: &inventory.Access{Read: true}}},
		Policy:  v5.TransferPolicy{MinFreeGiB: 5, MaxBatchBytes: 100 << 30},
	}
}

func previewRequest() Request {
	return Request{
		Selection: contract.Selection{Project: "gefor", Env: "production"},
		Last:      "1h", DryRun: true, Mode: "events",
	}
}

func previewService() Collector {
	return Collector{
		ResolveScope: func(context.Context, Request) (CollectionScope, error) { return fixture(), nil },
		Now:          func() time.Time { return time.Date(2026, 11, 19, 18, 0, 0, 0, time.UTC) },
	}
}
