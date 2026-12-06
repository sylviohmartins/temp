package generate

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
)

// New registra a geração de páginas técnicas a partir da árvore de comandos.
func New() *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Gera a referência dos comandos em português do Brasil",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// Resolver o destino antes de gerar arquivos evita publicar
			// documentos quando o diretório de trabalho ficou indisponível.
			path, err := filepath.Abs(output)
			if err != nil {
				return err
			}

			if err := os.MkdirAll(path, 0755); err != nil {
				return err
			}

			if err := generateReference(c.Root(), path); err != nil {
				return err
			}

			if kit.JSONEnabled(c) {
				return kit.WriteJSON(c, map[string]string{"output": path})
			}

			if err := ui.Success(c.OutOrStdout(), fmt.Sprintf("Referência gerada em %s", path)); err != nil {
				return err
			}

			return nil
		},
	}
	cmd.Flags().StringVar(&output, "output", "docs/reference", "Diretório da referência Markdown")

	return cmd
}
