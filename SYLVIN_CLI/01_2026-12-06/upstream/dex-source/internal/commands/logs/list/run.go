package list

import (
	"context"
	"time"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
)

func (o *Options) run(cmd *cobra.Command) error {
	if kit.JSONEnabled(cmd) {
		o.Format = "json"
	}

	terminal := o.Format == "table"
	verbose := kit.Verbose(cmd)

	var progress *ui.Progress
	if terminal {
		progress = ui.NewProgress(cmd.OutOrStdout())
	}

	stages := &listStages{cmd: cmd, progress: progress, terminal: terminal, verbose: verbose, demo: o.DemoProgress}
	started := time.Now()

	demoSuffix := ""
	if o.DemoProgress {
		demoSuffix = " · demonstração"
	}

	selectedContext, sources, err := o.prepare(cmd, stages, demoSuffix)
	if err != nil {
		return err
	}

	// As callbacks de domínio continuam recebendo os IDs internos;
	// somente os textos de progresso utilizam os endereços do inventário.
	serverAddresses := make(map[string]string, len(sources))
	for _, source := range sources {
		serverAddresses[source.Name] = source.Address
	}

	displayServer := func(id string) string {
		if address := serverAddresses[id]; address != "" {
			return address
		}

		return id
	}

	ctx, cancel := context.WithTimeout(cmd.Context(), 2*time.Minute)
	defer cancel()

	stageLabel := "Consulta"

	if terminal && !o.DryRun {
		o.onServerStart = func(name string) {
			stageLabel = "Conexão com " + displayServer(name)
			progress.Start("Conectando ao servidor " + displayServer(name))
		}
		o.onServerConnected = func(name string) {
			progress.Success("Conectado ao servidor " + displayServer(name))
			stageLabel = "Listagem em " + displayServer(name)
			progress.Start("Listando arquivos em " + displayServer(name))
		}
		o.onServer = func(name string, total, files int, _ time.Duration) {
			progress.Success(serverResultLabel(total, files, displayServer(name)))

			stageLabel = "Consulta"
		}
		o.onSummaryStart = func() {
			stageLabel = "Conferência de tamanhos"

			progress.Start("Conferindo tamanhos dos arquivos")
		}
		o.onSummaryDone = func() {
			progress.Success("Tamanhos dos arquivos conferidos")

			stageLabel = "Consulta"
		}
	}

	result, err := o.querySources(ctx, selectedContext, sources)
	if err != nil {
		return stages.fail(stageLabel, err)
	}

	result.DurationMS = time.Since(started).Milliseconds()

	if terminal {
		progress.Finish()

		if err := progress.Err(); err != nil {
			return err
		}
	}

	return o.output(cmd, result)
}
