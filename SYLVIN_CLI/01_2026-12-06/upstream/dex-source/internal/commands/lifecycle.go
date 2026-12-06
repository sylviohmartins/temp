package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/audit"
	"dex/internal/core/ui"
)

// wrapOperations aplica a auditoria compartilhada aos comandos públicos finais.
// Menus interativos de namespaces e a ajuda não são interceptados.
func wrapOperations(root *cobra.Command) {
	wrapOperationsWithID(root, audit.NewID)
}

// wrapOperationsWithID permite reproduzir uma falha real na geração do
// identificador da auditoria, sem manipular a entropia do sistema operacional.
func wrapOperationsWithID(root *cobra.Command, newID func() (string, error)) {
	var walk func(*cobra.Command)

	walk = func(cmd *cobra.Command) {
		if cmd != root && len(cmd.Commands()) == 0 && cmd.RunE != nil {
			run := cmd.RunE
			cmd.RunE = func(c *cobra.Command, args []string) error {
				return runAudited(c, args, run, newID)
			}
		}

		for _, child := range cmd.Commands() {
			walk(child)
		}
	}
	walk(root)
}

func structuredOutput(c *cobra.Command) bool {
	if kit.JSONEnabled(c) {
		return true
	}

	flag := c.Flags().Lookup("format")
	if flag == nil {
		return false
	}

	value := flag.Value.String()

	return value == "json" || value == "csv" || value == "md" || value == "markdown"
}

// auditStatusLabel apresenta o estado em linguagem natural sem alterar
// os valores estáveis de auditoria registrados em disco.
func auditStatusLabel(status string) string {
	switch status {
	case "success":
		return "concluída"
	case "failed":
		return "falhou"
	case "canceled":
		return "cancelada"
	default:
		return status
	}
}

func runAudited(c *cobra.Command, args []string, run func(*cobra.Command, []string) error, newID func() (string, error)) error {
	// Invocações diretas de RunE também precisam de contexto válido.
	if c.Context() == nil {
		c.SetContext(context.Background())
	}

	id, err := newID()
	if err != nil {
		return fmt.Errorf("não foi possível iniciar auditoria: %w", err)
	}

	name := c.CommandPath()
	parts := strings.Fields(name)

	namespace := c.Name()
	if len(parts) > 1 {
		namespace = parts[1]
	}

	writer := audit.Writer{}
	started := time.Now()

	e := audit.Event{RunID: id, Command: name, Namespace: namespace, Task: c.Name(), Event: "start", Status: "started"}
	if err := writer.Append(e); err != nil {
		// Em caso de falha, a operação é bloqueada para garantir o registro de auditoria.
		return fmt.Errorf("auditoria indisponível, execução bloqueada: %w", err)
	}

	err = run(c, args)

	status := operationStatus(c.Context(), err)

	e.Event = "finish"
	e.Status = status

	e.DurationMS = time.Since(started).Milliseconds()
	if finishErr := writer.Append(e); finishErr != nil {
		if err != nil {
			return err
		}

		return fmt.Errorf("operação concluída mas auditoria final falhou: %w", finishErr)
	}

	return reportAudit(c, e, err)
}

func operationStatus(ctx context.Context, err error) string {
	status := "success"
	if err != nil {
		status = "failed"
	}

	if ctx.Err() != nil {
		status = "canceled"
	}

	return status
}

func reportAudit(c *cobra.Command, e audit.Event, err error) error {
	verbose := kit.Verbose(c)
	if verbose && !structuredOutput(c) {
		if writeErr := ui.Hint(c.OutOrStdout(), fmt.Sprintf("Auditoria %s · %s · %dms", e.RunID, auditStatusLabel(e.Status), e.DurationMS)); writeErr != nil {
			return errors.Join(err, writeErr)
		}
	}

	return err
}
