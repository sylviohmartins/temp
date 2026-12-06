package list

import (
	"context"
	"time"

	"dex/internal/commands/logs/list/service"
	"dex/internal/shared/inventory"
)

type sourceQuery struct {
	context  inventory.Context
	source   inventory.Source
	budget   int
	location *time.Location
	result   *Result
}

// querySource coordena a sessão remota e adapta os metadados para apresentação.
func (o *Options) querySource(ctx context.Context, request sourceQuery) error {
	selectedContext, source, budget := request.context, request.source, request.budget
	location, result := request.location, request.result

	sourceResult, err := service.QuerySource(ctx, service.SourceRequest{
		Context: selectedContext, Source: source, Roots: o.directories(source),
		Depth: o.Depth, Budget: budget, Location: location,
		Filter:  service.Filter{Category: o.Category, NamePattern: o.namePattern, Period: o.period},
		Connect: o.connect, OnStart: o.onServerStart,
		OnConnected: func(name string) {
			result.Servers++

			if o.onServerConnected != nil {
				o.onServerConnected(name)
			}
		},
	})
	appendSourceResult(result, selectedContext, source, sourceResult)

	if err != nil {
		return err
	}

	if o.onServer != nil {
		files := 0

		for _, item := range sourceResult.Entries {
			if !item.File.Link && !item.File.Directory {
				files++
			}
		}

		o.onServer(source.Name, len(sourceResult.Entries), files, sourceResult.Duration)
	}

	return nil
}

func appendSourceResult(result *Result, selectedContext inventory.Context, source inventory.Source, sourceResult service.SourceResult) {
	if sourceResult.Truncated {
		result.Truncated = true
	}

	for _, root := range sourceResult.CheckedRoots {
		result.checkedRoots = append(result.checkedRoots, Entry{
			Server: source.Name, Protocol: source.Protocol, Path: root, Type: "fonte",
			environment: selectedContext.Environment, address: source.Address,
			kind: source.Kind, root: root,
		})
	}

	for _, sourceEntry := range sourceResult.Entries {
		remoteEntry := sourceEntry.File

		entry := Entry{
			Server: source.Name, Protocol: source.Protocol, Path: remoteEntry.Path,
			Bytes: remoteEntry.Size, root: sourceEntry.Root, environment: selectedContext.Environment,
			address: source.Address, kind: source.Kind,
		}
		switch {
		case remoteEntry.Link:
			entry.Type = "link"
		case remoteEntry.Directory:
			entry.Type = "diretório"
		default:
			entry.Type = "arquivo"
		}

		if !remoteEntry.Modified.IsZero() {
			entry.Modified = remoteEntry.Modified.Format(time.RFC3339)
		}

		result.Entries = append(result.Entries, entry)
	}
}
