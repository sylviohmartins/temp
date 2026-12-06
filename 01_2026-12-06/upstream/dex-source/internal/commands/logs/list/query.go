package list

import (
	"context"
	"fmt"
	"time"

	"dex/internal/commands/logs/list/service"
	"dex/internal/shared/inventory"
)

// querySources consulta as fontes selecionadas, respeitando os limites globais.
func (o *Options) querySources(ctx context.Context, selectedContext inventory.Context, sources []inventory.Source) (Result, error) {
	result := Result{
		Status: "success", Context: selectedContext.Name, Entries: []Entry{}, RemoteChecked: !o.DryRun,
		multiServer: len(sources) > 1,
	}
	if o.DryRun {
		return o.preview(selectedContext, sources, result), nil
	}

	if len(sources) > o.MaxResults {
		return Result{}, fmt.Errorf("--max-results (%d) deve ser pelo menos a quantidade de servidores selecionados (%d)", o.MaxResults, len(sources))
	}

	var location *time.Location

	if o.period != nil && selectedContext.Logs != nil && selectedContext.Logs.Timezone != "" {
		var err error

		location, err = time.LoadLocation(selectedContext.Logs.Timezone)
		if err != nil {
			return Result{}, fmt.Errorf("fuso horário do projeto inválido: %w", err)
		}
	}

	err := service.QueryWithBudget(ctx, o.MaxResults, len(sources), func(i, budget int) (int, error) {
		before := len(result.Entries)
		err := o.querySource(ctx, sourceQuery{context: selectedContext, source: sources[i], budget: budget, location: location, result: &result})

		return len(result.Entries) - before, err
	})
	if err != nil {
		return Result{}, err
	}

	if o.onSummaryStart != nil {
		o.onSummaryStart()
	}

	if err := summarizeEntries(&result); err != nil {
		return Result{}, err
	}

	if o.onSummaryDone != nil {
		o.onSummaryDone()
	}

	return result, nil
}

func (o *Options) directories(source inventory.Source) []string {
	if o.Path != "" {
		return []string{o.Path}
	}

	return source.Paths
}
