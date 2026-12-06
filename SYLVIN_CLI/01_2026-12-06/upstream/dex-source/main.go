package main

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"dex/internal/commands"
	"dex/internal/core/ui"
)

//go:embed VERSION
var initialVersion string

// version permite sobrescrever a versão durante a publicação.
var version string
var commit = "none"
var date = "unknown"

// exitProcess permite verificar o código de saída sem encerrar a suíte;
// a execução normal mantém os.Exit como comportamento real do processo.
var exitProcess = os.Exit

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := commands.Execute(ctx, commands.NewRoot(effectiveVersion(), commit, date)); err != nil {
		var alreadyShown *ui.ReportedError
		if !errors.As(err, &alreadyShown) {
			if writeErr := ui.Failure(os.Stderr, err.Error(), "", false); writeErr != nil {
				// Não há outro canal de diagnóstico quando stderr falha.
				exitProcess(1)
				return
			}
		}

		exitProcess(1)
	}
}

func effectiveVersion() string {
	if release := strings.TrimSpace(version); release != "" {
		return release
	}

	return strings.TrimSpace(initialVersion)
}
