package validate

import (
	"fmt"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/config"
	"dex/internal/core/ui"
)

func New() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Valida o inventário, suas referências e políticas sem acesso remoto",
		Args:  cobra.NoArgs,
		RunE:  run,
	}
}

func run(cmd *cobra.Command, _ []string) error {
	jsonOutput := kit.JSONEnabled(cmd)
	if !jsonOutput {
		if err := ui.Header(cmd.OutOrStdout(), "Config · Validate", "Validando estrutura, relações e políticas do inventário v5."); err != nil {
			return err
		}
	}

	catalog, err := config.Load()
	if err != nil {
		return err
	}

	stats := summarize(catalog)
	if jsonOutput {
		return kit.WriteJSON(cmd, stats)
	}

	verbose := kit.Verbose(cmd)
	if err := ui.Step(cmd.OutOrStdout(),
		fmt.Sprintf("Inventário válido · %d recursos · %d contextos · %d vínculos", stats.Resources, stats.Contexts, stats.Bindings),
		fmt.Sprintf("Formato v5 · %d organizações · %d projetos · %d conexões", stats.Organizations, stats.Projects, stats.Connections),
		verbose); err != nil {
		return err
	}

	if stats.FTPInsecure > 0 {
		if err := ui.Warning(cmd.OutOrStdout(),
			fmt.Sprintf("%d conexão(ões) FTP sem TLS declarada(s)", stats.FTPInsecure), "", verbose); err != nil {
			return err
		}

		if err := ui.Hint(cmd.OutOrStdout(),
			"FTP exige allow_insecure no inventário, contexto não produtivo e confirmação explícita durante a operação."); err != nil {
			return err
		}
	}

	return nil
}
