// Package credentials seleciona o provedor de credenciais sem expor segredos
// na saída dos comandos nem persistir valores sigilosos na configuração.
package credentials

import (
	"context"
	"errors"

	"dex/internal/shared/inventory"
)

type Vault interface {
	Get(context.Context, string) (string, error)
}

// ResolvePassword fornece a senha aos adaptadores remotos quando integrados.
func ResolvePassword(ctx context.Context, auth *inventory.AuthProfile, vault Vault) (string, error) {
	if auth == nil || auth.Method != "password" || auth.Ref == "" {
		return "", errors.New("autenticação por senha exige referência de credencial")
	}

	if vault == nil {
		return "", errors.New("provedor de credenciais indisponível")
	}

	return vault.Get(ctx, auth.Ref)
}
