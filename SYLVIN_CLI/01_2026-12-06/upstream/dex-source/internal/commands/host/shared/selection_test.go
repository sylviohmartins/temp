package shared

import (
	"context"
	"errors"
	"testing"
)

func TestSelectInspectTargetLocal(t *testing.T) {
	// Cenário: HOST-SELECT-001 — Seleciona a própria máquina sem configuração
	// Dado um inventário explicitamente inválido
	// Quando nenhum seletor de host for informado
	// Então a seleção deve permanecer local sem carregar configuração

	t.Setenv("DEX_CONFIG", t.TempDir()+"/inexistente.yaml")
	t.Setenv("DEX_ORGS_DIR", t.TempDir()+"/inexistente")

	target, err := SelectInspectTarget(context.Background(), nil)
	if err != nil || target != LocalTarget || string(target) != "local" {
		t.Fatalf("seleção local incorreta: %q / %v", target, err)
	}
}

func TestSelectInspectTargetRejectsRemote(t *testing.T) {
	// Cenário: HOST-SELECT-002 — Recusa seleção remota sem capacidade
	// Dado seletores explícitos de ID, hostname ou IP
	// Quando a inspeção remota ainda não estiver disponível
	// Então deve recusar o pedido sem selecionar a máquina local

	for _, host := range []string{"host/app", "app.example.test", "192.0.2.10", "2001:db8::1", "local"} {
		target, err := SelectInspectTarget(context.Background(), &host)
		if target != "" || !errors.Is(err, ErrRemoteUnavailable) {
			t.Fatalf("seletor remoto não pode produzir alvo: %q / %q / %v", host, target, err)
		}
	}
}

func TestSelectInspectTargetRejectsEmptyHost(t *testing.T) {
	// Cenário: HOST-SELECT-003 — Recusa seletor vazio sem fallback local
	// Dado um seletor explícito vazio ou composto de espaços
	// Quando a seleção for resolvida
	// Então deve recusar o argumento sem retornar um alvo local

	for _, host := range []string{"", " ", "\t\n"} {
		target, err := SelectInspectTarget(context.Background(), &host)
		if target != "" || !errors.Is(err, ErrEmptyHost) {
			t.Fatalf("seletor vazio deve ser recusado: %q / %v", target, err)
		}
	}
}

func TestSelectInspectTargetCancellation(t *testing.T) {
	// Cenário: HOST-SELECT-004 — Preserva cancelamento antes de selecionar alvo
	// Dado um contexto cancelado
	// Quando a seleção local ou remota for solicitada
	// Então deve preservar a causa do cancelamento sem retornar um alvo

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	host := "192.0.2.10"

	for _, selector := range []*string{nil, &host} {
		target, err := SelectInspectTarget(ctx, selector)
		if target != "" || !errors.Is(err, context.Canceled) {
			t.Fatalf("seleção cancelada deve preservar causa: %q / %v", target, err)
		}
	}
}
