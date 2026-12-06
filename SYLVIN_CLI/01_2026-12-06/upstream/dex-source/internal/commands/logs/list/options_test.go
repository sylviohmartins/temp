package list

import "testing"

func TestListRejectsInvalidFiltersBeforeConnect(t *testing.T) {
	// Cenário: LOG-LIST-018 — Rejeita filtros de listagem inválidos
	// Dado um conjunto de filtros inválidos
	// Quando as opções do comando forem validadas
	// Então deve rejeitar cada configuração sem permitir a consulta

	for _, tt := range []struct {
		name string
		opts Options
	}{
		// Cenário: Recusa categoria de logs desconhecida
		{"categoria desconhecida", Options{Category: "outro"}},
		// Cenário: Recusa expressão regular inválida
		{"invalid regex", Options{Name: "["}},
		// Cenário: Recusa períodos absoluto e relativo simultâneos
		{"conflicting period", Options{Last: "1d", Since: "2026-11-19T00:00:00-03:00"}},
		// Cenário: Recusa data final sem início do período
		{"missing start time", Options{Until: "2026-11-19T00:00:00-03:00"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.opts.Format, tt.opts.MaxResults = "table", 200
			if err := tt.opts.validate(); err == nil {
				t.Fatal("filtro inválido aceito")
			}
		})
	}
}
