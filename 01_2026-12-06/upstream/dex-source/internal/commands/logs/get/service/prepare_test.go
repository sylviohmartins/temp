package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

// Validação temporal acontece depois de resolver o contexto, mas antes de
// conectar aos servidores ou publicar qualquer artefato.
func TestPrepareRejectsReversedPeriodBeforeConnection(t *testing.T) {
	// Cenário: LOG-GET-048 — Recusa intervalo temporal invertido antes de conectar
	// Dado um período de coleta com fim anterior ao início
	// Quando a preparação validar o intervalo
	// Então deve recusar a operação sem iniciar conexão

	cfg, source := getFixture()
	request := requestFixture(t.TempDir())
	request.Since = "2026-11-20T10:00:00Z"
	request.Until = "2026-11-19T10:00:00Z"
	state := collection{ctx: context.Background(), req: request, clients: map[string]remote.Client{}}
	service := simulatedCollectorFromFixture(cfg, map[string]*remoteFixture{"dev-a": source})

	err := state.prepare(service)
	if err == nil || state.connector != nil || len(state.clients) != 0 {
		t.Fatalf("período invertido não pode iniciar conexões nem preparar publicação: %v", err)
	}
}

func TestPrepareUsesInjectedClockForRelativePeriod(t *testing.T) {
	// Cenário: Calcula período relativo a partir do relógio fornecido
	output := t.TempDir()
	requireCollectionSpace(t, output)

	cfg, source := getFixture()
	req := requestFixture(output)
	req.Since, req.Until = "", ""
	req.Last = "1h"
	fixed := time.Date(2026, 11, 20, 13, 0, 0, 0, time.UTC)
	svc := simulatedCollectorFromFixture(cfg, map[string]*remoteFixture{"dev-a": source})
	svc.Now = func() time.Time { return fixed }

	state := collection{ctx: context.Background(), req: req, clients: map[string]remote.Client{}}
	if err := state.prepare(svc); err != nil {
		t.Fatal(err)
	}

	if !state.period.Until.Equal(fixed) || !state.period.From.Equal(fixed.Add(-time.Hour)) ||
		state.connector == nil {
		t.Fatalf("período relativo deve utilizar o relógio fornecido sem contato remoto: %+v", state.period)
	}
}

func TestPrepareRejectsUnauthorizedScope(t *testing.T) {
	// Cenário: Recusa escopo incompatível com destino ou limites da transferência
	for _, tc := range []struct {
		name, output, want string
		change             func(*CollectionScope)
	}{
		// Cenário: Recusa destino remoto sem vínculo de transferência
		{"missing-binding", "backup:/srv/output", "transfer_binding", func(*CollectionScope) {}},
		// Cenário: Recusa limite solicitado acima do teto autorizado
		{"batch-limit", "", "teto de transferência", func(s *CollectionScope) { s.Policy.MaxBatchBytes = (1 << 20) - 1 }},
		// Cenário: Recusa reserva abaixo do mínimo permitido
		{"unsafe-reserve", "", "teto de transferência", func(s *CollectionScope) { s.Policy.MinFreeGiB = 4 }},
		// Cenário: Recusa reserva superior ao limite permitido
		{"excessive-reserve", "", "teto de transferência", func(s *CollectionScope) { s.Policy.MinFreeGiB = 1025 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, _ := getFixture()
			req := requestFixture(tc.output)
			resolve := scopeForFixture(cfg)
			svc := Collector{
				ResolveScope: func(ctx context.Context, req Request) (CollectionScope, error) {
					scope, err := resolve(ctx, req)
					if err != nil {
						return CollectionScope{}, err
					}

					tc.change(&scope)

					return scope, nil
				},
				Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
					t.Fatal("escopo inválido não pode conectar")
					return nil, nil
				},
			}
			state := collection{ctx: context.Background(), req: req, clients: map[string]remote.Client{}}

			err := state.prepare(svc)
			if err == nil || !strings.Contains(err.Error(), tc.want) || state.connector != nil || len(state.clients) != 0 {
				t.Fatalf("escopo inválido deve falhar antes de I/O: %v", err)
			}
		})
	}
}
