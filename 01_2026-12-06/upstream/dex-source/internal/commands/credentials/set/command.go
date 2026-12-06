package set

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
	"dex/internal/providers/keyring"
)

type credentialWriter interface {
	Set(context.Context, string, string) error
}

type secretPrompt func() (string, string, error)

// New preserva o formulário interativo como único meio de entrada da senha.
func New() *cobra.Command {
	return newWithDependencies(keyring.Store{}, kit.Interactive, promptPassword)
}

// newWithDependencies permite testar validação, confirmação e gravação
// sem acessar D-Bus, o terminal real ou um cofre de produção.
func newWithDependencies(store credentialWriter, interactive func() bool, prompt secretPrompt) *cobra.Command {
	return &cobra.Command{Use: "set <ref>", Short: "Armazena senha no cofre sem gravá-la no YAML", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, args []string) error {
		return run(c, args, store, interactive, prompt)
	}}
}

func run(c *cobra.Command, args []string, store credentialWriter, interactive func() bool, prompt secretPrompt) error {
	ref := args[0]
	if !keyring.ValidRef(ref) {
		return errors.New("referência inválida: use org/ambiente/conta")
	}

	if !interactive() || kit.NoInput(c) || kit.JSONEnabled(c) {
		return errors.New("para proteger a senha, credentials set exige um terminal interativo")
	}

	if err := ui.Header(c.OutOrStdout(), "Credentials · Set", "A senha fica no cofre do sistema; nunca no YAML."); err != nil {
		return err
	}

	secret, confirm, err := prompt()
	if err != nil {
		return err
	}

	if secret == "" || secret != confirm {
		return errors.New("senha vazia ou confirmação diferente; nada foi gravado")
	}

	if err := store.Set(c.Context(), ref, secret); err != nil {
		return err
	}

	if err := ui.Success(c.OutOrStdout(), "Credencial armazenada: "+ref); err != nil {
		return err
	}

	return nil
}
