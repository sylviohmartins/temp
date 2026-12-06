package remove

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
	"dex/internal/providers/keyring"
)

type credentialDeleter interface {
	Delete(context.Context, string) error
}

func New() *cobra.Command { return newWithStore(keyring.Store{}) }

func newWithStore(store credentialDeleter) *cobra.Command {
	return newWithStoreAndConfirmation(store, confirmationForm)
}

func newWithStoreAndConfirmation(store credentialDeleter, build confirmationBuilder) *cobra.Command {
	var yes bool

	remove := &cobra.Command{Use: "remove <ref>", Short: "Remove uma credencial do cofre", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, args []string) error {
		return run(c, args, store, build, yes)
	}}
	remove.Flags().BoolVar(&yes, "yes", false, "Confirma a remoção sem perguntas")

	return remove
}

func run(c *cobra.Command, args []string, store credentialDeleter, build confirmationBuilder, yes bool) error {
	if !keyring.ValidRef(args[0]) {
		return errors.New("referência de credencial inválida")
	}

	if !yes {
		if kit.NoInput(c) || kit.JSONEnabled(c) || !kit.Interactive() {
			return errors.New("remoção exige confirmação; use --yes quando apropriado")
		}

		confirm := false
		if err := build(args[0], &confirm).Run(); err != nil {
			return err
		}

		if !confirm {
			return errors.New("operação cancelada")
		}
	}

	if err := store.Delete(c.Context(), args[0]); err != nil {
		return err
	}

	if kit.JSONEnabled(c) {
		return kit.WriteJSON(c, map[string]any{"ref": args[0], "removed": true})
	}

	if err := ui.Success(c.OutOrStdout(), "Referência removida do cofre: "+args[0]); err != nil {
		return err
	}

	return nil
}
