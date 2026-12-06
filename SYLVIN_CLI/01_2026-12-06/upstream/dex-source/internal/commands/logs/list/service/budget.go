package service

import (
	"context"
	"fmt"
)

// ServerBudget reserva ao menos uma entrada para cada servidor ainda pendente.
func ServerBudget(maxResults, listedEntries, pendingServers int) (int, error) {
	if pendingServers < 1 {
		return 0, fmt.Errorf("quantidade de servidores pendentes inválida")
	}

	remaining := maxResults - listedEntries
	if remaining < pendingServers {
		return 0, fmt.Errorf("limite de resultados insuficiente para consultar todos os servidores")
	}

	return (remaining + pendingServers - 1) / pendingServers, nil
}

// QueryWithBudget distribui a capacidade restante entre consultas sequenciais.
// Cada consulta informa quantas entradas utilizou; resultados fora do orçamento
// interrompem a operação antes de consultar as origens seguintes.
func QueryWithBudget(ctx context.Context, maxResults, servers int, query func(index, budget int) (int, error)) error {
	listed := 0

	for i := 0; i < servers; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		budget, err := ServerBudget(maxResults, listed, servers-i)
		if err != nil {
			return err
		}

		count, err := query(i, budget)
		if err != nil {
			return err
		}

		if count < 0 || count > budget {
			return fmt.Errorf("consulta retornou quantidade de entradas fora do orçamento: %d de %d", count, budget)
		}

		listed += count
	}

	return nil
}
