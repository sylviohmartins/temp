package contract

import (
	"fmt"

	"dex/internal/shared/inventory"
)

// RequireReadAccess aplica a permissão de leitura declarada no inventário
// antes de conectar, tanto na listagem quanto na coleta. A ausência de
// restrições explícitas preserva o contrato legado do inventário.
func RequireReadAccess(source inventory.Source) error {
	if source.Access != nil && !source.Access.Read {
		return fmt.Errorf("servidor %s não permite leitura", source.Name)
	}

	return nil
}
