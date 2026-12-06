package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"dex/internal/core/paths"
	v5 "dex/internal/shared/inventory/v5"
)

// Load validates the configured organization catalog without trying any
// legacy inventory format or accessing remote providers.
func Load() (map[string]*v5.Inventory, error) {
	if legacy := os.Getenv("DEX_CLIENTS_DIR"); legacy != "" {
		return nil, fmt.Errorf("DEX_CLIENTS_DIR não é suportado no inventário v5; use DEX_ORGS_DIR")
	}

	if explicit := os.Getenv("DEX_CONFIG"); explicit != "" {
		manifest, err := filepath.Abs(explicit)
		if err != nil {
			return nil, err
		}

		if filepath.Base(manifest) != "index.yaml" {
			return nil, fmt.Errorf("DEX_CONFIG deve apontar para index.yaml na versão 5: %s", explicit)
		}

		one, err := v5.Load(filepath.Dir(manifest))
		if err != nil {
			return nil, fmt.Errorf("inventário %s: %w", manifest, err)
		}

		return map[string]*v5.Inventory{one.Manifest.Organization.ID: one}, nil
	}

	dir, err := paths.OrgsDir()
	if err != nil {
		return nil, err
	}

	return LoadOrgCatalog(dir)
}

// LoadOrgCatalog reads only directories with a valid index.yaml v5. No
// client.yaml or org.yaml fallback is attempted.
func LoadOrgCatalog(directory string) (map[string]*v5.Inventory, error) {
	root, err := validateCatalogRoot(directory)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}

	orgs := make(map[string]*v5.Inventory)

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		if entry.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("organização %q: link simbólico não é permitido", entry.Name())
		}

		if !entry.IsDir() {
			continue
		}

		organizationDir := filepath.Join(root, entry.Name())

		one, err := v5.Load(organizationDir)
		if err != nil {
			return nil, fmt.Errorf("organização %s: %w", entry.Name(), err)
		}

		if err := registerOrganization(orgs, entry.Name(), one); err != nil {
			return nil, err
		}
	}

	if len(orgs) == 0 {
		return nil, fmt.Errorf("nenhuma organização v5 encontrada em %s", root)
	}

	return orgs, nil
}

// Organizations returns stable, sorted names for deterministic terminal
// output independent of filesystem iteration order.
func Organizations(catalog map[string]*v5.Inventory) []string {
	ids := make([]string, 0, len(catalog))
	for id := range catalog {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	return ids
}

func validateCatalogRoot(directory string) (string, error) {
	root, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}

	info, err := os.Lstat(root)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("catálogo v5 não encontrado: %s: %w", root, err)
	}

	if err != nil {
		return "", err
	}

	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("catálogo de organizações deve ser diretório real: %s", root)
	}

	return root, nil
}

// registerOrganization mantém a identidade do manifesto alinhada ao diretório
// e nunca substitui uma organização já registrada no catálogo.
func registerOrganization(catalog map[string]*v5.Inventory, directory string, one *v5.Inventory) error {
	id := one.Manifest.Organization.ID
	if id != directory {
		return fmt.Errorf("organização %q: nome do diretório diverge de organization.id %q", directory, id)
	}

	if _, duplicate := catalog[id]; duplicate {
		return fmt.Errorf("organização duplicada: %s", id)
	}

	catalog[id] = one

	return nil
}
