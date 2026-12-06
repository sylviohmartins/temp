package storage

import (
	"math"
	"testing"
)

func TestHasReserveHandlesLimitsWithoutOverflow(t *testing.T) {
	// Cenário: CORE-STORAGE-003 — Valida reserva de disco e limites numéricos
	// Dados valores de espaço livre, reserva e próxima escrita em fronteiras válidas e inválidas
	// Quando a margem mínima de armazenamento for verificada
	// Então deve aceitar somente os casos com saldo suficiente
	// E deve rejeitar configurações inválidas e condições de estouro

	for _, tc := range []struct {
		name                string
		free, reserve, next int64
		ok                  bool
	}{
		// Cenário: Aceita escrita que preserva margem acima da reserva
		{"sobra margem", 20, 10, 5, true},
		// Cenário: Aceita escrita que preserva exatamente a reserva
		{"limite exato", 15, 10, 5, true},
		// Cenário: Recusa escrita que consumiria a reserva
		{"saldo insuficiente", 14, 10, 5, false},
		// Cenário: Aceita escrita de zero bytes com saldo igual à reserva
		{"reserva exata para zero", 10, 10, 0, true},
		// Cenário: Recusa escrita quando só resta a reserva
		{"reserva esgotada", 10, 10, 1, false},
		// Cenário: Recusa espaço livre abaixo da reserva mesmo sem escrita
		{"disco menor que reserva", 9, 10, 0, false},
		// Cenário: Recusa espaço livre negativo
		{"invalid disk size", -1, 10, 1, false},
		// Cenário: Recusa reserva negativa
		{"invalid reserve", 10, -1, 1, false},
		// Cenário: Recusa próxima escrita de tamanho negativo
		{"invalid next write", 10, 1, -1, false},
		// Cenário: Aceita valores máximos sem exceder a reserva
		{"maximum integers", math.MaxInt64, math.MaxInt64 - 1, 1, true},
		// Cenário: Recusa soma que excederia o limite numérico
		{"integer overflow", math.MaxInt64, math.MaxInt64 - 1, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := HasReserve(tc.free, tc.reserve, tc.next); got != tc.ok {
				t.Fatalf("orçamento: disponível=%d, reserva=%d, próximo=%d: got=%t want=%t", tc.free, tc.reserve, tc.next, got, tc.ok)
			}
		})
	}
}
