package list

import (
	"context"

	"dex/internal/commands/logs/shared/collect"
	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/providers/keyring"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

type connector func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error)

// connect permite utilizar um cliente simulado nos testes, sem acessar servidores.
func (o *Options) connect(ctx context.Context, source inventory.Source) (remote.Client, error) {
	if o.connectRemote != nil {
		return o.connectRemote(ctx, source, keyring.Store{}, o.AllowInsecure)
	}

	return collect.Connect(ctx, source, keyring.Store{}, o.AllowInsecure)
}
