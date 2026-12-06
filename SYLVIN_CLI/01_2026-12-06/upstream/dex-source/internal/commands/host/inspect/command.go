package inspect

import (
	"context"
	"errors"
	"time"

	"github.com/spf13/cobra"

	"dex/internal/commands/host/inspect/service"
	"dex/internal/commands/host/shared"
	"dex/internal/commands/kit"
	"dex/internal/core/ui"
)

type collector func(context.Context, func(service.Stage, bool)) (shared.Inspection, error)

var errPartial = errors.New("inspeção parcial: algumas informações estão indisponíveis")

// New disponibiliza a inspeção da própria máquina Linux.
func New() *cobra.Command {
	return &cobra.Command{
		Use:     "inspect",
		Short:   "Consulta recursos e processos da máquina local",
		Args:    cobra.NoArgs,
		Example: "dex host inspect\ndex host inspect --json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, service.Inspect)
		},
	}
}

func run(cmd *cobra.Command, collect collector) error {
	started := time.Now()

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	if _, err := shared.SelectInspectTarget(ctx, nil); err != nil {
		return err
	}

	if kit.JSONEnabled(cmd) {
		return runJSON(cmd, ctx, collect)
	}

	progress := ui.NewProgress(cmd.OutOrStdout())
	progress.Heading("Inspecionando host", "local")
	progress.Start("Identificando host")

	result, err := collect(ctx, func(stage service.Stage, ok bool) {
		recordStage(progress, stage, ok)
	})
	if err != nil {
		progress.FailureCurrent("Inspeção interrompida", err.Error())

		if writeErr := progress.Err(); writeErr != nil {
			return errors.Join(err, writeErr)
		}

		return &ui.ReportedError{Err: err}
	}

	progress.Finish()

	if err := progress.Err(); err != nil {
		return err
	}

	if err := render(cmd.OutOrStdout(), result); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	elapsed := time.Since(started)
	if err := inspectionError(result); err != nil {
		if writeErr := ui.Conclusion(cmd.OutOrStdout(), "Inspeção concluída com alertas", elapsed, true); writeErr != nil {
			return errors.Join(err, writeErr)
		}

		return &ui.ReportedError{Err: err}
	}

	return ui.Conclusion(cmd.OutOrStdout(), "Inspeção concluída com sucesso", elapsed, false)
}

func recordStage(progress *ui.Progress, stage service.Stage, ok bool) {
	labels := [...]string{"Host identificado", "Sistema consultado", "Recursos medidos"}
	failures := [...]string{"Identificação incompleta", "Sistema parcialmente consultado", "Recursos parcialmente medidos"}
	next := [...]string{"Consultando sistema", "Medindo recursos"}

	if ok {
		progress.Success(labels[stage])
	} else {
		progress.Failure(failures[stage], "")
		progress.FreezeHeading()
	}

	if stage != service.StageResources {
		progress.Start(next[stage])
	}
}

func inspectionError(result shared.Inspection) error {
	if len(result.Failures) > 0 {
		return errPartial
	}

	return nil
}

func runJSON(cmd *cobra.Command, ctx context.Context, collect collector) error {
	result, err := collect(ctx, nil)
	if err != nil {
		return err
	}

	if err := kit.WriteJSON(cmd, result); err != nil {
		return err
	}

	return inspectionError(result)
}
