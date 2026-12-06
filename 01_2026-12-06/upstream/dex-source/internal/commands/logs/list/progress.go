package list

import (
	"errors"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"dex/internal/core/ui"
)

// listStages padroniza o progresso e preserva a duração real das verificações.
type listStages struct {
	cmd      *cobra.Command
	progress *ui.Progress
	terminal bool
	verbose  bool
	demo     bool
	started  time.Time
}

func (s *listStages) start(label string) {
	s.started = time.Now()
	if s.terminal {
		s.progress.Start(label)
	}
}

func (s *listStages) done(label string) error {
	if !s.terminal {
		return nil
	}

	elapsed := time.Since(s.started)
	if s.demo && s.progress.Animated() {
		timer := time.NewTimer(700 * time.Millisecond)
		defer timer.Stop()

		select {
		case <-timer.C:
		case <-s.cmd.Context().Done():
			return s.cmd.Context().Err()
		}
	}

	s.progress.SuccessDuration(label, elapsed)

	return s.progress.Err()
}

func (s *listStages) fail(label string, err error) error {
	if !s.terminal {
		return err
	}

	reason := err.Error()
	if strings.Contains(label, "Conexão") || strings.Contains(label, "Listagem") {
		reason = connectionErrorHint(err, s.verbose)
	}

	s.progress.Failure(label+" não concluída", reason)

	if writeErr := s.progress.Err(); writeErr != nil {
		return errors.Join(err, writeErr)
	}

	return &ui.ReportedError{Err: err}
}
