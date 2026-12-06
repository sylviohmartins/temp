package contract

import (
	"testing"

	"dex/internal/shared/inventory"
)

func TestReadAccessProtectsLogSources(t *testing.T) {
	// Cenário: LOG-CONTRACT-001 — Impõe leitura autorizada à origem de logs
	// Dada uma origem de logs com permissões de leitura distintas
	// Quando o contrato de leitura for aplicado
	// Então deve aceitar acesso não restringido ou explicitamente autorizado
	// E deve rejeitar acesso somente de escrita ou leitura negada

	for _, tc := range []struct {
		name   string
		access *inventory.Access
		denied bool
	}{
		// Cenário: Permite leitura quando o acesso não está restringido
		{name: "unspecified permissions"},
		// Cenário: Permite leitura expressamente autorizada
		{name: "read allowed", access: &inventory.Access{Read: true}},
		// Cenário: Recusa origem com permissão apenas de escrita
		{name: "write only", access: &inventory.Access{Write: true}, denied: true},
		// Cenário: Recusa origem com leitura negada
		{name: "access denied", access: &inventory.Access{}, denied: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := RequireReadAccess(inventory.Source{Name: "servidor", Access: tc.access})
			if tc.denied {
				if err == nil || err.Error() != "servidor servidor não permite leitura" {
					t.Fatalf("origem não autorizada deve falhar com erro compatível: %v", err)
				}

				return
			}

			if err != nil {
				t.Fatalf("permissão de leitura válida foi recusada: %v", err)
			}
		})
	}
}
