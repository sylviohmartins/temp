package service

import (
	"context"
	"fmt"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/core/operation"
	"dex/internal/shared/inventory"
)

// Preview elabora uma prévia offline, sem conexões remotas ou alterações no disco.
func (s Collector) Preview(ctx context.Context, request Request, report operation.Reporter) (Result, error) {
	if !request.DryRun {
		return Result{}, fmt.Errorf("prévia offline exige --dry-run")
	}

	if err := CheckPreconditions(request, nil); err != nil {
		return Result{}, err
	}

	now := s.Now
	if now == nil {
		now = time.Now
	}

	var (
		result          Result
		selectedContext inventory.Context
		sources         []inventory.Source
	)

	err := operation.Run(ctx, []operation.Stage{
		{Name: "Configuração validada", Run: func(ctx context.Context) (string, error) {
			if s.ResolveScope == nil {
				return "", fmt.Errorf("inventário v5: plano de inventário não fornecido")
			}

			scope, err := s.ResolveScope(ctx, request)
			if err != nil {
				return "", fmt.Errorf("inventário v5: %w", err)
			}

			selectedContext, sources = scope.Context, scope.Sources

			return selectedContext.Name, nil
		}},
		{Name: "Servidores identificados", Run: func(ctx context.Context) (string, error) {
			if err := CheckPreconditions(request, sources); err != nil {
				return "", err
			}

			return fmt.Sprintf("%d servidor(es)", len(sources)), nil
		}},
		{Name: "Período definido", Run: func(ctx context.Context) (string, error) {
			period, err := contract.ParsePeriod(now(), request.Last, request.Since, request.Until)
			if err != nil {
				return "", err
			}

			result.Period = period

			return period.From.Format(time.RFC3339) + " → " + period.Until.Format(time.RFC3339), nil
		}},
	}, report)
	if err != nil {
		return Result{}, err
	}

	return buildPreviewResult(result, request, selectedContext, sources), nil
}

func buildPreviewResult(result Result, request Request, selectedContext inventory.Context, sources []inventory.Source) Result {
	result.Status = "planned"
	result.DryRun = true
	result.Context = selectedContext.Name
	result.Organization = selectedContext.Organization
	result.Project = selectedContext.Project
	result.Environment = selectedContext.Environment
	result.Servers = make([]Server, 0, len(sources))
	result.Search = request.Search
	result.Mode = request.Mode

	result.Archive = request.Archive
	if result.Archive == "" {
		result.Archive = "raw"
	}

	result.Output = request.Output

	result.Warnings = []string{"Nenhuma conexão ou transferência foi executada."}
	if request.Output == "" {
		result.Warnings = append(result.Warnings, "Sem --output, uma coleta real usará pasta temporária privada, criada somente após a confirmação.")
	}

	for _, server := range sources {
		result.Servers = append(result.Servers, Server{ID: server.Name, Address: server.Address, Protocol: server.Protocol})
	}

	if request.Search != "" || request.Name != "" || request.Level != "" || (request.Category != "" && request.Category != "all") {
		result.Warnings = append(result.Warnings, "Filtros de arquivos e eventos não são aplicados na prévia offline.")
	}

	return result
}
