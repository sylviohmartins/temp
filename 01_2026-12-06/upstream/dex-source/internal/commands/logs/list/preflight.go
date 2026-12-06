package list

import (
	"fmt"

	"dex/internal/commands/logs/shared/collect"
	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

// checkAccess valida a permissão declarada e o suporte ao protocolo.
func (o *Options) checkAccess(servers []inventory.Source) error {
	for _, source := range servers {
		if err := contract.RequireReadAccess(source); err != nil {
			return err
		}

		if source.Protocol == "openshift" {
			return fmt.Errorf("servidor %s: listagem por OpenShift ainda não disponível", source.Name)
		}
	}

	return nil
}

// checkPaths garante que a listagem permaneça nas raízes autorizadas.
func (o *Options) checkPaths(servers []inventory.Source) ([]inventory.Source, error) {
	var allowed []inventory.Source

	for _, source := range servers {
		if len(source.Paths) == 0 {
			return nil, fmt.Errorf("servidor %s não possui caminhos de logs configurados", source.Name)
		}

		if o.Path != "" {
			if err := remote.CheckAllowedPath(source.Paths, o.Path); err != nil {
				continue
			}
		}

		allowed = append(allowed, source)
	}

	if len(allowed) == 0 {
		return nil, fmt.Errorf("caminho %q não está autorizado para os servidores selecionados", o.Path)
	}

	return allowed, nil
}

// checkAuthentication verifica a existência de um perfil para execução remota.
func (o *Options) checkAuthentication(servers []inventory.Source) error {
	if o.DryRun {
		return nil
	}

	for _, source := range servers {
		if source.Auth == nil {
			return fmt.Errorf("servidor %s: configure a autenticação no inventário", source.Name)
		}
	}

	return nil
}

// checkCategory impede usar categorias WAS em plataformas sem esse perfil.
func (o *Options) checkCategory(selected inventory.Context, servers []inventory.Source) error {
	if o.Category == "" || o.Category == "all" {
		return nil
	}

	for _, source := range servers {
		if !collect.SupportsCategory(selected.Logs, source.Kind, o.Category) {
			return fmt.Errorf("--category %q está disponível apenas em projetos com perfil WAS configurado no inventário", o.Category)
		}
	}

	return nil
}
