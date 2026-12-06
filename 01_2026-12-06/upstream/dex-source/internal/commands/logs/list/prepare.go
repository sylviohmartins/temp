package list

import (
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/core/ui"
	"dex/internal/shared/inventory"
)

// prepare seleciona e verifica as fontes antes da consulta remota.
func (o *Options) prepare(cmd *cobra.Command, stages *listStages, demoSuffix string) (inventory.Context, []inventory.Source, error) {
	selected, servers, err := o.prepareSelection(cmd, stages, demoSuffix)
	if err != nil {
		return inventory.Context{}, nil, err
	}

	servers, err = o.verifySources(stages, selected, servers)
	if err != nil {
		return inventory.Context{}, nil, err
	}

	return selected, servers, nil
}

func (o *Options) prepareSelection(cmd *cobra.Command, stages *listStages, demoSuffix string) (inventory.Context, []inventory.Source, error) {
	terminal, progress := stages.terminal, stages.progress
	// Perguntas interativas não devem competir com o spinner no terminal.
	promptSelection := terminal && o.interactive() && !kit.NoInput(cmd) &&
		(o.Selection.Project == "" || (o.Selection.Env == "" && o.Selection.Server == ""))

	if promptSelection {
		return o.prepareInteractiveSelection(cmd, progress, demoSuffix)
	}

	if terminal {
		initialContext := o.Selection.Env
		if initialContext == "" {
			initialContext = o.Selection.Server
		}

		progress.Heading("Listando logs", o.Selection.Project+" / "+initialContext+demoSuffix)
	}

	stages.start("Validando parâmetros")

	if err := o.validate(); err != nil {
		return inventory.Context{}, nil, stages.fail("Validação de parâmetros", err)
	}

	if err := stages.done("Parâmetros validados"); err != nil {
		return inventory.Context{}, nil, stages.fail("Validação de parâmetros", err)
	}

	stages.start("Carregando projeto e ambiente")

	selected, servers, err := o.resolveContext(cmd)
	if err != nil {
		return inventory.Context{}, nil, stages.fail("Seleção do contexto", err)
	}

	if err := stages.done("Projeto e ambiente selecionados"); err != nil {
		return inventory.Context{}, nil, stages.fail("Seleção do contexto", err)
	}

	if terminal {
		progress.SetContext(listContext(selected, servers, demoSuffix))
	}

	return selected, servers, nil
}

func (o *Options) prepareInteractiveSelection(cmd *cobra.Command, progress *ui.Progress, demoSuffix string) (inventory.Context, []inventory.Source, error) {
	if err := o.validate(); err != nil {
		return inventory.Context{}, nil, err
	}

	selected, servers, err := o.resolveContext(cmd)
	if err != nil {
		return inventory.Context{}, nil, err
	}

	progress.Heading("Listando logs", listContext(selected, servers, demoSuffix))

	return selected, servers, nil
}

func (o *Options) verifySources(stages *listStages, selected inventory.Context, servers []inventory.Source) ([]inventory.Source, error) {
	stages.start("Conferindo permissões de leitura")

	if err := o.checkAccess(servers); err != nil {
		return nil, stages.fail("Verificação de permissões", err)
	}

	if err := stages.done("Permissões de leitura verificadas"); err != nil {
		return nil, stages.fail("Verificação de permissões", err)
	}

	stages.start("Verificando caminhos de logs")

	servers, err := o.checkPaths(servers)
	if err != nil {
		return nil, stages.fail("Verificação dos caminhos", err)
	}

	if err := o.checkCategory(selected, servers); err != nil {
		return nil, stages.fail("Verificação dos caminhos", err)
	}

	if err := stages.done("Caminhos de logs autorizados"); err != nil {
		return nil, stages.fail("Verificação dos caminhos", err)
	}

	if !o.DryRun {
		stages.start("Verificando autenticação configurada")

		if err := o.checkAuthentication(servers); err != nil {
			return nil, stages.fail("Verificação da autenticação", err)
		}

		if err := stages.done("Autenticação configurada"); err != nil {
			return nil, stages.fail("Verificação da autenticação", err)
		}
	}

	return servers, nil
}

// interactive preserva a checagem do terminal real e permite cobrir a seleção
// interativa sem modificar os descritores globais do processo de testes.
func (o *Options) interactive() bool {
	if o.interactiveSelection != nil {
		return o.interactiveSelection()
	}

	return kit.Interactive()
}

// resolveContext mantém o resolvedor público como padrão e possibilita testar
// falhas reais da seleção sem exigir um TTY ou acessar a infraestrutura remota.
func (o *Options) resolveContext(cmd *cobra.Command) (inventory.Context, []inventory.Source, error) {
	if o.resolveSelection != nil {
		return o.resolveSelection(cmd)
	}

	return o.Selection.Resolve(cmd, "list")
}

// listContext apresenta o endereço do servidor quando apenas um foi selecionado.
func listContext(selected inventory.Context, servers []inventory.Source, demoSuffix string) string {
	label := selected.Project + " / " + selected.Environment

	if len(servers) == 1 {
		address := servers[0].Address
		if address == "" {
			address = servers[0].Name
		}

		if address != "" {
			label += " · " + address
		}
	}

	return label + demoSuffix
}
