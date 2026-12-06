package search

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	logsearch "dex/internal/commands/logs/search/service"
	"dex/internal/core/ui"
)

func (o *Options) run(cmd *cobra.Command) error {
	if err := o.promptMissing(cmd); err != nil {
		return err
	}

	if err := o.validate(); err != nil {
		return err
	}

	if err := o.checkPath(); err != nil {
		return err
	}

	started := time.Now()

	if !kit.JSONEnabled(cmd) {
		if err := ui.Header(cmd.OutOrStdout(), "Logs · Search", "Pesquisa em streaming com limite de memória por linha."); err != nil {
			return err
		}
	}

	encoder := json.NewEncoder(cmd.OutOrStdout())

	result, err := logsearch.Search(cmd.Context(), logsearch.Options{
		Path: o.Path, Query: o.Query, Regex: o.Regex,
		IgnoreCase: o.IgnoreCase, MaxResults: o.MaxResults,
	}, func(match logsearch.Match) error {
		if kit.JSONEnabled(cmd) {
			return encoder.Encode(map[string]any{"type": "match", "match": match})
		}

		_, writeErr := fmt.Fprintf(cmd.OutOrStdout(), "  %s:%d  %s\n", match.File, match.Line, match.Text)

		return writeErr
	})
	if err != nil {
		return err
	}

	if kit.JSONEnabled(cmd) {
		return encoder.Encode(map[string]any{"type": "summary", "result": result})
	}

	if _, err := fmt.Fprintln(cmd.OutOrStdout()); err != nil {
		return err
	}

	verbose := kit.Verbose(cmd)
	if err := ui.Complete(cmd.OutOrStdout(), fmt.Sprintf("Pesquisa concluída · %d arquivo(s) · %d ocorrência(s)", result.Files, result.Matches), time.Since(started), o.Path, verbose); err != nil {
		return err
	}

	if result.Limited {
		if err := ui.Hint(cmd.OutOrStdout(), "Limite alcançado; refine a pesquisa ou aumente --max-results."); err != nil {
			return err
		}
	}

	return nil
}
