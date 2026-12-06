package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestListBudgetReservesPendingServers(t *testing.T) {
	// Cenário: LOG-LIST-077 — Reserva orçamento para servidores ainda não consultados
	// Dado uma listagem com vários servidores e limite global compartilhado
	// Quando o orçamento por fonte for calculado
	// Então deve reservar capacidade para as fontes pendentes e rejeitar limites insuficientes

	cases := []struct {
		name      string
		max       int
		collected int
		pending   int
		want      int
		errText   string
	}{
		// Cenário: Distribui limite entre três servidores pendentes
		{"distributes limit across three servers", 5, 0, 3, 2, ""},
		// Cenário: Redistribui a capacidade restante entre servidores
		{"redistributes remaining limit", 5, 2, 2, 2, ""},
		// Cenário: Reserva capacidade para o último servidor
		{"reserves entry for last server", 5, 4, 1, 1, ""},
		// Cenário: Recusa orçamento insuficiente para servidores pendentes
		{"rejects insufficient budget for pending server", 2, 1, 2, 0, "limite de resultados insuficiente"},
		// Cenário: Recusa quantidade inválida de servidores pendentes
		{"rejects invalid server count", 5, 0, 0, 0, "servidores pendentes inválida"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ServerBudget(tc.max, tc.collected, tc.pending)
			if tc.errText != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errText) {
					t.Fatalf("orçamento inválido deveria explicar a causa: %d / %v", got, err)
				}

				return
			}

			if err != nil || got != tc.want {
				t.Fatalf("esperado orçamento de %d, recebido %d / %v", tc.want, got, err)
			}
		})
	}
}

func TestServerBudgetPreservesPendingCapacity(t *testing.T) {
	// Cenário: Preserva capacidade para todas as origens em cada orçamento válido da CLI

	const maxResults = 2000
	// O orçamento depende da capacidade restante, não do limite original.
	// Cada par restante/pendentes representa um estado válido da consulta.
	for remaining := 1; remaining <= maxResults; remaining++ {
		for pending := 1; pending <= remaining; pending++ {
			budget, err := ServerBudget(maxResults, maxResults-remaining, pending)
			if err != nil || budget < 1 || remaining-budget < pending-1 {
				t.Fatalf("budget must reserve one entry per pending source: remaining=%d pending=%d budget=%d err=%v",
					remaining, pending, budget, err)
			}

			// A divisão arredonda para cima sem entregar capacidade adicional.
			if budget*pending < remaining || (budget-1)*pending >= remaining {
				t.Fatalf("budget must be the smallest sufficient share: remaining=%d pending=%d budget=%d",
					remaining, pending, budget)
			}
		}
	}
}

func TestQueryWithBudgetRejectsInvalidConsumption(t *testing.T) {
	// Cenário: Interrompe consultas quando a capacidade é insuficiente ou o resultado viola o orçamento

	cause := errors.New("query unavailable")
	for _, tc := range []struct {
		name                string
		max, servers, count int
		queryErr            error
		cancel              bool
		calls               int
		want                string
	}{
		// Cenário: Recusa capacidade insuficiente sem consultar a primeira origem
		{"insufficient", 1, 2, 0, nil, false, 0, "limite de resultados insuficiente"},
		// Cenário: Recusa retorno negativo de entradas sem consultar outra origem
		{"negative", 4, 2, -1, nil, false, 1, "fora do orçamento"},
		// Cenário: Recusa consumo superior ao limite reservado
		{"excess", 4, 2, 3, nil, false, 1, "fora do orçamento"},
		// Cenário: Preserva causa da consulta malsucedida e interrompe as demais
		{"query-failure", 4, 2, 1, cause, false, 1, "query unavailable"},
		// Cenário: Não consulta origens após cancelamento
		{"canceled", 4, 2, 0, nil, true, 0, "context canceled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			if tc.cancel {
				cancel()
			}

			calls := 0

			err := QueryWithBudget(ctx, tc.max, tc.servers, func(index, budget int) (int, error) {
				calls++

				if index != 0 || budget != 2 {
					t.Fatalf("unexpected query: index=%d budget=%d", index, budget)
				}

				return tc.count, tc.queryErr
			})
			assertInvalidBudgetConsumption(t, err, tc.queryErr, tc.cancel, calls, tc.calls, tc.want)
		})
	}
}

func TestQueryWithBudgetRedistributesCapacity(t *testing.T) {
	// Cenário: Redistribui capacidade não utilizada preservando ordem e limite global

	var budgets []int

	counts := []int{0, 3, 2}

	err := QueryWithBudget(context.Background(), 5, len(counts), func(index, budget int) (int, error) {
		if index != len(budgets) {
			t.Fatalf("unexpected query order: %d", index)
		}

		budgets = append(budgets, budget)

		return counts[index], nil
	})
	if err != nil || !slices.Equal(budgets, []int{2, 3, 2}) {
		t.Fatalf("unexpected distribution: %v / %v", budgets, err)
	}
}

func assertInvalidBudgetConsumption(t *testing.T, err, queryErr error, canceled bool, calls, expectedCalls int, want string) {
	t.Helper()

	if calls != expectedCalls || err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("query must stop: calls=%d err=%v", calls, err)
	}

	if queryErr != nil && !errors.Is(err, queryErr) ||
		canceled && !errors.Is(err, context.Canceled) {
		t.Fatalf("original cause lost: %v", err)
	}
}
