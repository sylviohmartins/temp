package service

import (
	"errors"
	"fmt"
	"regexp"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/shared/inventory"
)

// CheckPreconditions verifica os requisitos sem abrir conexões remotas.
func CheckPreconditions(request Request, servers []inventory.Source) error {
	if request.To != "" {
		return fmt.Errorf("--to ainda não disponível")
	}

	for _, server := range servers {
		if err := contract.RequireReadAccess(server); err != nil {
			return err
		}
	}

	return nil
}

// validateRequest verifica o contrato do serviço e compila o filtro de nomes.
func validateRequest(req Request) (Request, *regexp.Regexp, error) {
	if req.DryRun {
		return req, nil, errors.New("a coleta real não utiliza --dry-run")
	}

	if req.To != "" {
		return req, nil, errors.New("--to ainda não está habilitado; use --output IP:/pasta para SFTP autorizado")
	}

	if req.Archive == "" {
		req.Archive = "raw"
	}

	if req.Archive != "raw" && req.Archive != "zip" {
		return req, nil, errors.New("--archive deve ser raw ou zip")
	}

	if req.Mode != "events" && req.Mode != "files" {
		return req, nil, errors.New("--mode deve ser events ou files")
	}

	if req.Mode == "files" && (req.Search != "" || req.Level != "") {
		return req, nil, errors.New("--search e --level exigem --mode events")
	}

	if err := validateCollectionLimits(req); err != nil {
		return req, nil, err
	}

	if !contract.ValidCategory(req.Category) {
		return req, nil, errors.New("--category deve ser all, app, jvm, ffdc ou nodeagent")
	}

	var namePattern *regexp.Regexp

	if req.Name != "" {
		var err error

		namePattern, err = contract.CompileNamePattern(req.Name)
		if err != nil {
			return req, nil, fmt.Errorf("--name inválido: %w", err)
		}
	}

	return req, namePattern, nil
}

func validateCollectionLimits(req Request) error {
	if req.MaxFiles < 1 || req.MaxFiles > 2000 || !contract.ValidDepth(req.Depth) ||
		req.MaxFileBytes < 1 || req.MaxTotalBytes < 1 {
		return errors.New("limites de coleta inválidos")
	}

	return nil
}
