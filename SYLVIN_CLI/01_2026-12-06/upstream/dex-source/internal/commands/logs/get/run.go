package get

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	getservice "dex/internal/commands/logs/get/service"
	"dex/internal/commands/logs/shared"
	"dex/internal/core/operation"
	"dex/internal/core/output"
	"dex/internal/core/size"
	"dex/internal/core/ui"
)

// run mantém a prévia offline separada da coleta real e seus efeitos.
func (o *Options) run(cmd *cobra.Command) error {
	terminal, err := o.initializeRun(cmd)
	if err != nil {
		return err
	}

	progress := o.startRunProgress(cmd, terminal)

	req, scope, err := o.prepareRun(cmd, progress, terminal)
	if err != nil {
		return err
	}

	verbose := kit.Verbose(cmd)
	started := time.Now()

	collector := authorizedCollector(scope)
	if err := o.requireInteractiveCollection(cmd, collector, req, progress, terminal); err != nil {
		return err
	}

	result, events, err := o.executeCollection(cmd, collector, req, progress, terminal, started, verbose)
	if err != nil {
		return err
	}

	if err := finishRunProgress(cmd, progress, events, terminal, verbose); err != nil {
		return err
	}

	return o.output(cmd, result, started, verbose)
}

func (o *Options) initializeRun(cmd *cobra.Command) (bool, error) {
	if cmd.Context() == nil {
		cmd.SetContext(context.Background())
	}

	if kit.JSONEnabled(cmd) {
		o.Format = "json"
	}

	terminal := o.Format == "table"
	if o.Last == "" && o.Since == "" && terminal && kit.Interactive() && !kit.NoInput(cmd) {
		if err := shared.PromptPeriod(&o.Last); err != nil {
			return false, err
		}
	}

	return terminal, nil
}

func (o *Options) startRunProgress(cmd *cobra.Command, terminal bool) *ui.Progress {
	var progress *ui.Progress
	if terminal {
		progress = ui.NewProgress(cmd.OutOrStdout())

		contextLabel := o.Selection.Env
		if contextLabel == "" {
			contextLabel = o.Selection.Server
		}

		action := "Coletando logs"
		if o.DryRun {
			action = "Planejando coleta"
		}

		progress.Heading(action, o.Selection.Project+" / "+contextLabel)
		progress.Start("Validando parâmetros")
	}

	return progress
}

func (o *Options) prepareRun(cmd *cobra.Command, progress *ui.Progress, terminal bool) (getservice.Request, getservice.CollectionScope, error) {
	if err := o.validate(); err != nil {
		return getservice.Request{}, getservice.CollectionScope{}, fail(progress, "Parâmetros inválidos", err)
	}

	if terminal {
		progress.Success("Parâmetros validados")

		if err := progress.Err(); err != nil {
			return getservice.Request{}, getservice.CollectionScope{}, err
		}

		progress.Start("Conferindo projeto, permissões e caminhos")
	}

	req, scope, err := o.prepare(cmd)
	if err != nil {
		return getservice.Request{}, getservice.CollectionScope{}, fail(progress, "Seleção não concluída", err)
	}

	if terminal {
		progress.Success("Projeto, servidores e acessos verificados")

		contextLabel := o.Selection.Project + " / " + req.Selection.Env
		if o.Selection.Server != "" {
			contextLabel += " · " + o.Selection.Server
		}

		progress.SetContext(contextLabel)

		if err := progress.Err(); err != nil {
			return getservice.Request{}, getservice.CollectionScope{}, err
		}
	}

	return req, scope, nil
}

func authorizedCollector(scope getservice.CollectionScope) getservice.Collector {
	// O preflight fornece o escopo v5 já autorizado. Confirmar e coletar não
	// recarregam YAML nem reavaliam bindings durante a mesma execução.
	return getservice.Collector{
		ResolveScope: func(ctx context.Context, _ getservice.Request) (getservice.CollectionScope, error) {
			if err := ctx.Err(); err != nil {
				return getservice.CollectionScope{}, err
			}

			return scope, nil
		},
	}
}

func (o *Options) requireInteractiveCollection(cmd *cobra.Command, collector getservice.Collector, req getservice.Request, progress *ui.Progress, terminal bool) error {
	// A mandatory confirmation must be rejected before even probing or
	// authenticating the remote destination in headless execution.
	if !o.DryRun && (!terminal || !kit.Interactive() || kit.NoInput(cmd)) {
		resolvedScope, scopeErr := collector.ResolveScope(cmd.Context(), req)
		if scopeErr != nil {
			return fail(progress, "Planejamento não autorizado", scopeErr)
		}

		if resolvedScope.Policy.RequireConfirmation {
			return fail(progress, "Confirmação obrigatória",
				errors.New("política v5 exige confirmação interativa antes da conexão"))
		}
	}

	return nil
}

func (o *Options) executeCollection(cmd *cobra.Command, collector getservice.Collector, req getservice.Request, progress *ui.Progress, terminal bool, started time.Time, verbose bool) (getservice.Result, []operation.Event, error) {
	if o.DryRun {
		return previewCollection(cmd, collector, req, progress, terminal)
	}

	collector.OnStage = func(stage getservice.Stage) {
		if !terminal {
			return
		}

		if stage.Start {
			progress.Start(stage.Label)
		} else {
			progress.Success(stage.Label)
		}
	}

	result, err := collector.Collect(cmd.Context(), req, func(plan getservice.CollectionPlan) error {
		return confirmCollect(cmd, progress, plan, req, terminal)
	})
	if err != nil {
		return result, nil, o.reportCollectionFailure(cmd, progress, result, started, verbose, err)
	}

	return result, nil, nil
}

func previewCollection(cmd *cobra.Command, collector getservice.Collector, req getservice.Request, progress *ui.Progress, terminal bool) (getservice.Result, []operation.Event, error) {
	var events []operation.Event

	if terminal {
		progress.Start("Planejando coleta offline")
	}

	result, err := collector.Preview(cmd.Context(), req, func(e operation.Event) { events = append(events, e) })
	if err != nil {
		return result, nil, fail(progress, "Prévia não concluída", err)
	}

	if terminal {
		progress.Success("Prévia offline concluída")
	}

	return result, events, nil
}

func finishRunProgress(cmd *cobra.Command, progress *ui.Progress, events []operation.Event, terminal, verbose bool) error {
	if terminal {
		progress.Finish()

		if err := progress.Err(); err != nil {
			return err
		}

		for _, event := range events {
			if verbose && event.Detail != "" {
				if err := ui.Hint(cmd.OutOrStdout(), event.Name+": "+event.Detail); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

// reportCollectionFailure preserva o código de saída de erro, sem perder
// metadados de um ZIP já publicado quando apenas a limpeza posterior falhou.
func (o *Options) reportCollectionFailure(cmd *cobra.Command, progress *ui.Progress,
	result getservice.Result, started time.Time, verbose bool, cause error,
) error {
	result.Status = "failed"

	result.Error = cause.Error()
	if o.Format == "json" {
		if err := o.output(cmd, result, started, verbose); err != nil {
			return errors.Join(cause, fmt.Errorf("não foi possível emitir resultado JSON: %w", err))
		}

		return cause
	}

	failure := fail(progress, "Coleta não concluída", cause)

	if o.Format == "table" {
		if err := renderCollectionFailure(cmd, result, cause); err != nil {
			return err
		}
	}

	return failure
}

func renderCollectionFailure(cmd *cobra.Command, result getservice.Result, cause error) error {
	printer := output.NewPrinter(cmd.OutOrStdout())

	if result.Archive == "zip" && result.ArchivePath != "" {
		printer.Println("    ZIP publicado antes da falha")
		printer.Printf("    Pacote        %s\n", result.ArchivePath)
		printer.Printf("    Compactação   %s no pacote\n", size.Format(result.WrittenBytes))
		printer.Printf("    SHA-256       %s\n", result.ArchiveSHA256)

		if result.CleanupPath != "" {
			printer.Printf("    Temporário    %s · remoção não confirmada\n", result.CleanupPath)
		}
	}

	if result.Temporary && result.Output != "" {
		if writeErr := ui.Hint(printer, "Dados de coleta temporária, se publicados: "+result.Output); writeErr != nil {
			return errors.Join(cause, writeErr)
		}
	}

	if err := printer.Err(); err != nil {
		return errors.Join(cause, fmt.Errorf("não foi possível emitir resultado da coleta: %w", err))
	}

	return nil
}

func fail(progress *ui.Progress, title string, err error) error {
	if progress == nil {
		return err
	}

	progress.FailureCurrent(title, err.Error())

	if writeErr := progress.Err(); writeErr != nil {
		return errors.Join(err, writeErr)
	}

	return &ui.ReportedError{Err: err}
}
