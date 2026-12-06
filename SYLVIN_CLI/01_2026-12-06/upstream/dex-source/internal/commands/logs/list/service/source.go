package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

// SourceRequest descreve a consulta remota de um servidor, sem dependências de terminal.
type SourceRequest struct {
	Context     inventory.Context
	Source      inventory.Source
	Roots       []string
	Depth       int
	Budget      int
	Filter      Filter
	Location    *time.Location
	Connect     func(context.Context, inventory.Source) (remote.Client, error)
	OnStart     func(string)
	OnConnected func(string)
}

// SourceEntry preserva a raiz autorizada em que um item foi encontrado.
type SourceEntry struct {
	File remote.Entry
	Root string
}

// SourceResult contém os metadados coletados de uma sessão remota.
type SourceResult struct {
	Connected    bool
	Truncated    bool
	CheckedRoots []string
	Entries      []SourceEntry
	Duration     time.Duration
}

// QuerySource consulta as raízes selecionadas e encerra a sessão antes de concluir.
func QuerySource(ctx context.Context, req SourceRequest) (result SourceResult, retErr error) {
	if err := ctx.Err(); err != nil {
		return result, err
	}

	started := time.Now()

	if req.OnStart != nil {
		req.OnStart(req.Source.Name)
	}

	client, err := req.Connect(ctx, req.Source)
	if err != nil {
		return result, fmt.Errorf("servidor %s: falha ao conectar: %w", req.Source.Name, err)
	}

	result.Connected = true
	// Uma sessão conectada deve ser encerrada também quando a descoberta falha.
	// Erros de fechamento não podem ocultar a causa original da consulta.
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			retErr = errors.Join(retErr,
				fmt.Errorf("servidor %s: falha ao encerrar conexão: %w", req.Source.Name, closeErr))
		}

		if retErr == nil {
			result.Duration = time.Since(started)
		}
	}()

	if err := ctx.Err(); err != nil {
		return result, err
	}

	if req.OnConnected != nil {
		req.OnConnected(req.Source.Name)
	}

	if err := queryRoots(ctx, client, req, &result); err != nil {
		return result, err
	}

	if err := ctx.Err(); err != nil {
		return result, err
	}

	return result, nil
}

func queryRoots(ctx context.Context, client remote.Client, req SourceRequest, result *SourceResult) error {
	var err error

	// A mesma classificação do projeto atende todas as raízes da sessão.
	// Só preparar filtros quando houver orçamento para consultar uma raiz.
	var include, descend func(remote.Entry) bool

	for i, root := range req.Roots {
		remaining := req.Budget - len(result.Entries)
		if remaining <= 0 {
			result.Truncated = true
			break
		}

		if include == nil {
			include, descend, err = BuildMatchers(req.Context, req.Source, req.Filter)
			if err != nil {
				return fmt.Errorf("perfil de logs do projeto: %w", err)
			}
		}

		listed, err := Discover(ctx, client, DiscoveryRequest{
			Source: req.Source, Directory: root, Depth: req.Depth, Limit: remaining,
			Period: req.Filter.Period, Location: req.Location,
			Include: include, Descend: descend,
		})
		if err != nil {
			return fmt.Errorf("servidor %s, pasta %s: %w", req.Source.Name, root, err)
		}

		result.appendRoot(root, listed.Entries)

		if listed.Truncated || len(result.Entries) >= req.Budget && i < len(req.Roots)-1 {
			result.Truncated = true
			break
		}
	}

	return nil
}

func (r *SourceResult) appendRoot(root string, entries []remote.Entry) {
	r.CheckedRoots = append(r.CheckedRoots, root)

	for _, entry := range entries {
		r.Entries = append(r.Entries, SourceEntry{File: entry, Root: root})
	}
}
