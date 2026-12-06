package status

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
	"dex/internal/providers/keyring"
)

type credentialReader interface {
	Get(context.Context, string) (string, error)
}

func New() *cobra.Command { return newWithStore(keyring.Store{}) }

func newWithStore(store credentialReader) *cobra.Command {
	return &cobra.Command{Use: "status <ref>", Short: "Verifica se a referência existe, sem mostrar o valor", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, args []string) error {
		return run(c, args, store)
	}}
}

func run(c *cobra.Command, args []string, store credentialReader) error {
	if !keyring.ValidRef(args[0]) {
		return errors.New("referência de credencial inválida")
	}

	_, err := store.Get(c.Context(), args[0])
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}

	present := err == nil
	if kit.JSONEnabled(c) {
		return kit.WriteJSON(c, map[string]any{"ref": args[0], "stored": present})
	}

	if err := ui.Header(c.OutOrStdout(), "Credentials · Status", "O valor secreto não é exibido."); err != nil {
		return err
	}

	if present {
		if err := ui.Success(c.OutOrStdout(), "Credencial disponível: "+args[0]); err != nil {
			return err
		}
	} else {
		if err := ui.Hint(c.OutOrStdout(), "Credencial não encontrada: "+args[0]); err != nil {
			return err
		}
	}

	return nil
}
