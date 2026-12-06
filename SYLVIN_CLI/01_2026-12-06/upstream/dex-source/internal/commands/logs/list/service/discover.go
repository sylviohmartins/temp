package service

import (
	"context"
	"time"

	"dex/internal/commands/logs/shared/collect"
	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

// DiscoveryRequest delimita a consulta a uma raiz autorizada e seus filtros.
type DiscoveryRequest struct {
	Source    inventory.Source
	Directory string
	Depth     int
	Limit     int
	Period    *contract.Period
	Location  *time.Location
	Include   func(remote.Entry) bool
	Descend   func(remote.Entry) bool
}

// Discover aplica filtros de metadados e inspeciona datas remotas somente em SSH/SFTP.
func Discover(ctx context.Context, client remote.Client, req DiscoveryRequest) (collect.Discovery, error) {
	predicate := func(ctx context.Context, file remote.Entry) (bool, error) {
		if req.Include != nil && !req.Include(file) {
			return false, nil
		}

		if req.Period == nil || file.Directory {
			return true, nil
		}

		return collect.ProbePeriodForProtocol(ctx, client, file,
			req.Source.Protocol, *req.Period, req.Location)
	}

	return collect.DiscoverMatching(ctx, client, collect.DiscoveryOptions{
		Roots: req.Source.Paths, Directory: req.Directory,
		MaxDepth: req.Depth, MaxEntries: req.Limit,
		Include: predicate, Descend: req.Descend,
	})
}
