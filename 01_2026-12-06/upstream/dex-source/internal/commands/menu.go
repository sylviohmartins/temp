package commands

import (
	"context"
	"errors"
	"fmt"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
)

// runRootAction mantém a navegação independente da presença de um TTY.
// O prompt de produção permanece o mesmo; em testes, a entrada acessível é controlada.
func runRootAction(cmd *cobra.Command, args []string, interactive bool, ask func(*string) error) error {
	if len(args) > 0 {
		return fmt.Errorf("argumentos inesperados: %v", args)
	}

	if kit.JSONEnabled(cmd) {
		return errors.New("informe um subcomando em modo --json; consulte --help")
	}

	noInput, err := cmd.Flags().GetBool("no-input")
	if (err == nil && noInput) || !interactive {
		return cmd.Help()
	}

	action := ""

	if err := ui.BrandHeader(cmd.OutOrStdout(), kit.ProductName, kit.ProductTagline, cmd.Root().Version); err != nil {
		return err
	}

	if err := ask(&action); err != nil {
		return err
	}

	return dispatchRootAction(cmd, action)
}

func promptRootAction(action *string) error {
	return rootActionForm(action).Run()
}

func rootActionForm(action *string) *huh.Form {
	return ui.NewForm(huh.NewGroup(huh.NewSelect[string]().Title("O que deseja fazer?").Options(
		huh.NewOption("Logs · Consultar e investigar", "logs"),
		huh.NewOption("Host · Inspecionar máquina", "host"),
		huh.NewOption("Ambientes · Configurar contexto", "env"),
		huh.NewOption("Credenciais · Cofre de acesso", "credentials"),
		huh.NewOption("Configuração · Localizar arquivos", "config"),
	).Value(action)))
}

// dispatchRootAction preserva o encaminhamento dos menus interativos e
// permite verificar a ação selecionada sem inicializar um terminal real.
func dispatchRootAction(cmd *cobra.Command, action string) error {
	switch action {
	case "logs", "host", "env", "credentials", "config":
		target, _, err := cmd.Root().Find([]string{action})
		if err != nil {
			return err
		}

		// A navegação chama RunE diretamente, fora do ciclo padrão do Cobra.
		// Propagar o contexto preserva cancelamento, auditoria e operações filhas.
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}

		target.SetContext(ctx)

		if target.RunE != nil {
			return target.RunE(target, nil)
		}

		return target.Help()
	default:
		return nil
	}
}
