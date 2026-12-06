// Package service implementa o planejamento e a execução da coleta de logs sem Cobra.
package service

import (
	"context"
	"time"

	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
	v5 "dex/internal/shared/inventory/v5"
)

// CollectionScope is the service-facing, preflight-validated operation scope.
// Loading YAML and selecting providers remain outside this package.
type CollectionScope struct {
	Context     inventory.Context
	Sources     []inventory.Source
	Destination *inventory.Source
	Policy      v5.TransferPolicy
}

// Connector estabelece conexões remotas usando as credenciais configuradas.
type Connector func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error)

type Collector struct {
	ResolveScope func(context.Context, Request) (CollectionScope, error)
	Now          func() time.Time
	Connect      Connector
	WriteConnect Connector
	OnStage      func(Stage)
}
