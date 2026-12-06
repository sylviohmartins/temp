package service

import (
	"context"
	"fmt"
	"os"
	"time"

	"dex/internal/commands/logs/shared/collect"
	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

// prepare valida a solicitação, resolve inventário e destino e verifica
// a conexão autorizada. A transferência e a publicação ocorrem após o planejamento.
func (c *collection) prepare(collector Collector) error {
	ctx, req := c.ctx, c.req

	req, namePattern, err := validateRequest(req)
	if err != nil {
		return err
	}

	temporary := req.Output == ""

	output, err := collectionDestination(req)
	if err != nil {
		return err
	}

	stage := func(start bool, label string) {
		if collector.OnStage != nil {
			collector.OnStage(Stage{Start: start, Label: label})
		}
	}
	c.stage = stage
	stage(true, "Definindo período e destino")

	scope, err := resolveCollectionScope(ctx, collector, req)
	if err != nil {
		return err
	}

	selectedContext, sources, destinationSource := scope.Context, scope.Sources, scope.Destination
	c.policy = scope.Policy

	if err := validateCollectionDestination(output, destinationSource); err != nil {
		return err
	}

	if c.policy.MaxBatchBytes <= 0 || c.policy.MinFreeGiB < 5 ||
		c.policy.MinFreeGiB > 1024 || req.MaxTotalBytes > c.policy.MaxBatchBytes {
		return fmt.Errorf("--max-size excede o teto de transferência permitido pelo inventário v5")
	}

	c.plan.RequireConfirmation = c.policy.RequireConfirmation

	if err := CheckPreconditions(req, sources); err != nil {
		return err
	}

	period, location, err := collectionPeriod(collector, req, selectedContext)
	if err != nil {
		return err
	}

	stage(false, "Período, destino e política de publicação definidos")

	c.configureConnectors(collector)

	c.selectedContext, c.sources = selectedContext, sources
	c.namePattern = namePattern
	c.output, c.destinationSource = output, destinationSource

	c.period, c.location = period, location
	if err := c.verifyDestination(); err != nil {
		return err
	}

	c.result = Result{Status: "running", DryRun: false, Context: selectedContext.Name, Organization: selectedContext.Organization,
		Project: selectedContext.Project, Environment: selectedContext.Environment, Period: period, Mode: req.Mode,
		Archive: req.Archive, Search: req.Search, Output: req.Output, Temporary: temporary,
		Warnings: []string{}, Servers: []Server{}, Files: []FileResult{}}
	c.req = req

	return nil
}

func collectionDestination(req Request) (Destination, error) {
	if req.Output == "" {
		// O caminho temporário é privado e exclusivo por execução. Não criar
		// arquivos ou diretórios antes de validar e aprovar o plano.
		return Destination{Path: os.TempDir()}, nil
	}

	return ParseDestination(req.Output)
}

func resolveCollectionScope(ctx context.Context, collector Collector, req Request) (CollectionScope, error) {
	if collector.ResolveScope == nil {
		return CollectionScope{}, fmt.Errorf("inventário v5: plano de inventário não fornecido")
	}

	scope, err := collector.ResolveScope(ctx, req)
	if err != nil {
		return CollectionScope{}, fmt.Errorf("inventário v5: %w", err)
	}

	return scope, nil
}

func validateCollectionDestination(output Destination, destinationSource *inventory.Source) error {
	if output.Remote != (destinationSource != nil) {
		return fmt.Errorf("destino remoto exige transfer_binding v5 explícito")
	}

	if destinationSource != nil {
		if destinationSource.Access == nil || !destinationSource.Access.Write {
			return fmt.Errorf("destino remoto não permite escrita")
		}

		if destinationSource.Auth == nil {
			return fmt.Errorf("destino remoto sem autenticação configurada")
		}

		if destinationSource.Protocol != "ssh" && destinationSource.Protocol != "sftp" {
			return fmt.Errorf("destino remoto exige conexão SSH ou SFTP")
		}

		if err := remote.CheckAllowedPath(destinationSource.PublishPaths, output.Path); err != nil {
			return fmt.Errorf("pasta de destino fora das raízes autorizadas: %w", err)
		}
	}

	return nil
}

func collectionPeriod(collector Collector, req Request, selectedContext inventory.Context) (contract.Period, *time.Location, error) {
	now := time.Now
	if collector.Now != nil {
		now = collector.Now
	}

	period, err := contract.ParsePeriod(now(), req.Last, req.Since, req.Until)
	if err != nil {
		return contract.Period{}, nil, err
	}

	var location *time.Location
	if selectedContext.Logs != nil && selectedContext.Logs.Timezone != "" {
		location, err = time.LoadLocation(selectedContext.Logs.Timezone)
		if err != nil {
			return contract.Period{}, nil, fmt.Errorf("logs.timezone inválido: %w", err)
		}
	}

	return period, location, nil
}

func (c *collection) configureConnectors(collector Collector) {
	connector := collector.Connect

	writeConnector := collector.WriteConnect
	if writeConnector == nil && connector != nil {
		// Mantém os conectores injetados pelos consumidores e testes existentes.
		writeConnector = connector
	}

	if connector == nil {
		connector = collect.Connect
	}

	if writeConnector == nil {
		writeConnector = collect.ConnectWrite
	}

	c.connector, c.writeConnector = connector, writeConnector
}
