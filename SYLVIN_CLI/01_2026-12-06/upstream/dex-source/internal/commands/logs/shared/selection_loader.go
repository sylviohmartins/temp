package shared

import (
	"fmt"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/config"
	"dex/internal/shared/inventory"
)

// Resolve seleciona as origens autorizadas pelo catálogo v5 para comandos de leitura.
func (s *Selection) Resolve(cmd *cobra.Command, action string) (inventory.Context, []inventory.Source, error) {
	plan, err := s.ResolvePlan(cmd, action, "", "")
	if err != nil {
		return inventory.Context{}, nil, err
	}

	return plan.Context, plan.Sources, nil
}

// ResolvePlan carrega um único snapshot v5 e devolve o plano operacional
// completo, incluindo autorização de publicação remota quando solicitada.
func (s *Selection) ResolvePlan(cmd *cobra.Command, action, remoteHost, remoteDirectory string) (LogPlan, error) {
	catalog, err := config.Load()
	if err != nil {
		return LogPlan{}, fmt.Errorf("inventário v5: %w", err)
	}

	if contextFlag := cmd.Root().PersistentFlags().Lookup("context"); contextFlag != nil {
		explicit := kit.ContextSelection(cmd)
		if explicit != "" {
			s.Context = explicit
		}
	}

	prompt := kit.Interactive() && !kit.NoInput(cmd) && !kit.JSONEnabled(cmd)
	if flag := cmd.Flags().Lookup("format"); flag != nil && flag.Value.String() != "table" {
		prompt = false
	}

	return s.resolvePlan(catalog, planSelection{
		action: action, interactive: prompt, ask: showSelectionPrompt,
		remoteHost: remoteHost, remoteDirectory: remoteDirectory,
	})
}
