// Package paths resolve os caminhos portáveis do padrão XDG sem criá-los.
package paths

import (
	"os"
	"path/filepath"
)

func ConfigDir() (string, error) { return xdg("XDG_CONFIG_HOME", ".config") }

// OrgsDir resolve o catálogo de organizações sem criar diretórios.
// A localização explícita mantém seu valor original, inclusive se relativa.
func OrgsDir() (string, error) {
	if dir := os.Getenv("DEX_ORGS_DIR"); dir != "" {
		return dir, nil
	}

	base, err := ConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(base, "orgs"), nil
}

func StateDir() (string, error) { return xdg("XDG_STATE_HOME", filepath.Join(".local", "state")) }
func DataDir() (string, error)  { return xdg("XDG_DATA_HOME", filepath.Join(".local", "share")) }
func ConfigFile() (string, error) {
	if override := os.Getenv("DEX_CONFIG"); override != "" {
		return filepath.Abs(override)
	}

	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "config.yaml"), nil
}
func ContextFile() (string, error) {
	dir, err := StateDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "context.json"), nil
}
func AuditFile() (string, error) {
	dir, err := StateDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "audit.log"), nil
}
func xdg(env, fallback string) (string, error) {
	if path := os.Getenv(env); filepath.IsAbs(path) {
		return filepath.Join(path, "dex"), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, fallback, "dex"), nil
}
