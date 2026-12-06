// Package operation define o ciclo compartilhado e independente da interface
// para as etapas sequenciais dos comandos. A auditoria permanece transversal.
package operation

import (
	"context"
	"fmt"
	"time"
)

type Status string

type Event struct {
	Name     string
	Detail   string
	Status   Status
	Duration time.Duration
}

type Stage struct {
	Name string
	Run  func(context.Context) (detail string, err error)
}
type Reporter func(Event)

const (
	Success  Status = "success"
	Failed   Status = "failed"
	Canceled Status = "canceled"
)

// Run executa as etapas nomeadas na ordem e informa a duração real de cada uma.
// O contrato de eventos não recebe segredos, argumentos nem erros originais.
func Run(ctx context.Context, stages []Stage, report Reporter) error {
	for _, stage := range stages {
		if stage.Name == "" || stage.Run == nil {
			return fmt.Errorf("etapa da operação inválida")
		}

		if err := ctx.Err(); err != nil {
			emit(report, Event{Name: stage.Name, Status: Canceled})
			return err
		}

		started := time.Now()
		detail, err := stage.Run(ctx)

		event := Event{Name: stage.Name, Detail: detail, Duration: time.Since(started), Status: Success}
		if err != nil {
			event.Status = Failed
			if ctx.Err() != nil {
				event.Status = Canceled
			}
		}

		emit(report, event)

		if err != nil {
			return fmt.Errorf("%s: %w", stage.Name, err)
		}
	}

	return nil
}
func emit(reporter Reporter, event Event) {
	if reporter != nil {
		reporter(event)
	}
}
