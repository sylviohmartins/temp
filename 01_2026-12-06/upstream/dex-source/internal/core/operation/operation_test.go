package operation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRunReportsMeasuredStagesInOrder(t *testing.T) {
	// Cenário: CORE-OPERATION-001 — Executa etapas em ordem com eventos e duração
	// Dadas duas etapas operacionais ordenadas
	// Quando a execução for concluída com sucesso
	// Então deve executar ambas e emitir dois eventos na ordem esperada
	// E deve registrar estado de sucesso e duração não negativa

	events := []Event{}
	executed := []string{}

	err := Run(context.Background(), []Stage{
		{Name: "Inventário", Run: func(context.Context) (string, error) { executed = append(executed, "inventory"); return "loaded", nil }},
		{Name: "Validação", Run: func(context.Context) (string, error) {
			executed = append(executed, "validation")
			return "checked", nil
		}},
	}, func(e Event) { events = append(events, e) })
	if err != nil {
		t.Fatal(err)
	}

	if len(events) != 2 || len(executed) != 2 {
		t.Fatalf("wrong stages: %v", events)
	}

	if events[0].Name != "Inventário" || events[1].Status != Success || events[1].Duration < 0 {
		t.Fatalf("bad stages: %+v", events)
	}
}
func TestRunStopsAtFailureWithoutLeakingErrorToEvents(t *testing.T) {
	// Cenário: CORE-OPERATION-002 — Interrompe etapas após falha sem expor segredo no evento
	// Dada uma etapa com erro contendo um valor sensível
	// Quando o fluxo operacional for executado
	// Então deve propagar a causa original sem executar a etapa seguinte
	// E deve emitir somente o evento de falha sem divulgar o valor sensível

	sentinel := errors.New("internal-password-not-for-log")
	executed := false
	events := []Event{}

	err := Run(context.Background(), []Stage{
		{Name: "Pré-requisitos", Run: func(context.Context) (string, error) { return "", sentinel }},
		{Name: "Execução", Run: func(context.Context) (string, error) { executed = true; return "", nil }},
	}, func(e Event) { events = append(events, e) })
	if !errors.Is(err, sentinel) || executed {
		t.Fatalf("should stop at failure: %v", err)
	}

	if len(events) != 1 || events[0].Status != Failed || strings.Contains(events[0].Detail, "internal-password") {
		t.Fatalf("unsafe event: %+v", events)
	}
}
func TestRunHonorsCanceledContext(t *testing.T) {
	// Cenário: CORE-OPERATION-004 — Não executa operação com contexto cancelado
	// Dado um contexto cancelado antes da primeira etapa
	// Quando o executor de operações iniciar
	// Então deve retornar context.Canceled sem chamar a ação

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	called := false

	err := Run(ctx, []Stage{{Name: "Execução", Run: func(context.Context) (string, error) { called = true; return "", nil }}}, nil)
	if !errors.Is(err, context.Canceled) || called {
		t.Fatalf("canceled execution ran: %v", err)
	}

	_ = time.Second
}

func TestOperationRejectsIncompleteStages(t *testing.T) {
	// Cenário: CORE-OPERATION-005 — Recusa etapas incompletas antes de iniciar operação
	// Dado uma operação com etapa sem nome ou função de execução
	// Quando o executor validar o plano
	// Então deve rejeitar a operação sem executar a etapa inválida

	for _, stage := range []Stage{
		{Name: "", Run: func(context.Context) (string, error) { t.Fatal("etapa inválida foi executada"); return "", nil }},
		{Name: "Verificando infraestrutura", Run: nil},
	} {
		err := Run(context.Background(), []Stage{stage}, nil)
		if err == nil || !strings.Contains(err.Error(), "etapa da operação inválida") {
			t.Fatalf("etapa incompleta não deve iniciar operação: %v", err)
		}
	}
}

func TestOperationCancellationSkipsRemainingStages(t *testing.T) {
	// Cenário: CORE-OPERATION-003 — Não publica próxima etapa após cancelamento
	// Dada uma etapa que cancela o contexto e retorna erro
	// Quando a execução operacional for iniciada
	// Então deve preservar a causa e emitir apenas o evento correspondente
	// E não deve executar a etapa de publicação seguinte

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	events := []Event{}
	nextCalled := false
	original := errors.New("transferência remota interrompida")

	err := Run(ctx, []Stage{
		{Name: "Transferindo arquivo", Run: func(context.Context) (string, error) {
			cancel()
			return "bytes parciais não publicados", original
		}},
		{Name: "Publicando resultado", Run: func(context.Context) (string, error) {
			nextCalled = true
			return "", nil
		}},
	}, func(event Event) { events = append(events, event) })
	if !errors.Is(err, original) || nextCalled || len(events) != 1 ||
		events[0].Status != Canceled || events[0].Name != "Transferindo arquivo" {
		t.Fatalf("cancelamento deve interromper publicação sem reportar sucesso: %v / %+v", err, events)
	}
}
