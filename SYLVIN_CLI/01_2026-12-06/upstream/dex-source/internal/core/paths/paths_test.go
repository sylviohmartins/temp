package paths

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestXDGPathsSeparateConfigStateAndData(t *testing.T) {
	// Cenário: CORE-PATHS-001 — Separa os caminhos XDG sem criar arquivos
	// Dadas variáveis XDG distintas para configuração, estado e dados
	// Quando os caminhos da aplicação forem resolvidos
	// Então devem apontar para as respectivas raízes
	// E a consulta não deve criar arquivos ou diretórios

	base := t.TempDir()
	configHome := filepath.Join(base, "config")
	stateHome := filepath.Join(base, "state")
	dataHome := filepath.Join(base, "data")

	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("XDG_STATE_HOME", stateHome)
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("DEX_CONFIG", "")
	t.Setenv("DEX_ORGS_DIR", "")

	checks := []struct {
		name     string
		resolve  func() (string, error)
		expected string
	}{
		// Cenário: Resolve diretório de configuração na raiz XDG de configuração
		{"config directory", ConfigDir, filepath.Join(configHome, "dex")},
		// Cenário: Resolve inventário padrão na raiz de configuração
		{"default inventory", ConfigFile, filepath.Join(configHome, "dex", "config.yaml")},
		// Cenário: Resolve catálogo de organizações na raiz de configuração
		{"organization catalog", OrgsDir, filepath.Join(configHome, "dex", "orgs")},
		// Cenário: Resolve diretório de estado na raiz XDG de estado
		{"state directory", StateDir, filepath.Join(stateHome, "dex")},
		// Cenário: Resolve contexto ativo na raiz de estado
		{"contexto ativo", ContextFile, filepath.Join(stateHome, "dex", "context.json")},
		// Cenário: Resolve arquivo de auditoria na raiz de estado
		{"registro de auditoria", AuditFile, filepath.Join(stateHome, "dex", "audit.log")},
		// Cenário: Resolve diretório de dados na raiz XDG de dados
		{"data directory", DataDir, filepath.Join(dataHome, "dex")},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			actual, err := check.resolve()
			if err != nil || actual != check.expected {
				t.Fatalf("caminho XDG incorreto: %q, esperado %q, erro %v", actual, check.expected, err)
			}

			if _, err := os.Stat(actual); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("consultar um caminho não deve criar arquivos ou diretórios: %v", err)
			}
		})
	}
}

func TestExplicitInventoryOverridesXDG(t *testing.T) {
	// Cenário: CORE-PATHS-002 — Prioriza caminho explícito do inventário
	// Dada uma configuração XDG e um caminho explícito em DEX_CONFIG
	// Quando o arquivo de configuração for resolvido
	// Então deve retornar o caminho explicitamente selecionado

	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	override := filepath.Join(base, "inventario.yaml")
	t.Setenv("DEX_CONFIG", override)

	actual, err := ConfigFile()
	if err != nil || actual != override {
		t.Fatalf("DEX_CONFIG deve indicar o inventário explicitamente selecionado: %q / %v", actual, err)
	}
}

func TestOrganizationsDirectoryResolvesExplicitAndXDGPaths(t *testing.T) {
	// Cenário: CORE-PATHS-003 — Resolve diretório XDG ou explícito sem criá-lo
	// Dado caminhos padrão e explícitos para catálogo de organizações
	// Quando a localização for consultada
	// Então deve respeitar a precedência e não criar arquivos

	base := t.TempDir()
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	t.Setenv("DEX_ORGS_DIR", "")

	got, err := OrgsDir()

	expected := filepath.Join(base, "config", "dex", "orgs")
	if err != nil || got != expected {
		t.Fatalf("catálogo padrão deve seguir XDG: %q / %v", got, err)
	}

	if _, err := os.Stat(got); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("consultar o catálogo não pode criá-lo: %v", err)
	}

	for _, override := range []string{filepath.Join(base, "catalogo-alternativo"), "catalogo-relativo"} {
		t.Setenv("DEX_ORGS_DIR", override)
		t.Setenv("XDG_CONFIG_HOME", "")

		got, err := OrgsDir()
		if err != nil || got != override {
			t.Fatalf("caminho explícito não deve ser alterado ou exigir HOME: %q / %v", got, err)
		}
	}
}

func TestOrganizationsDirectoryRequiresHome(t *testing.T) {
	// Cenário: CORE-PATHS-004 — Recusa localização padrão sem HOME resolvível
	// Dado um ambiente sem diretório HOME válido
	// Quando o diretório de organizações for resolvido
	// Então deve retornar erro sem inventar um caminho

	t.Setenv("HOME", "")
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "diretorio-relativo")

	if got, err := OrgsDir(); err == nil || got != "" {
		t.Fatalf("caminho padrão indisponível deve propagar erro sem resultado: %q / %v", got, err)
	}
}

func TestXDGUsesHomeForRelativeDirectories(t *testing.T) {
	// Cenário: CORE-PATHS-005 — Não usa diretório corrente para XDG relativo
	// Dado um valor XDG relativo e uma HOME válida
	// Quando o caminho de configuração for calculado
	// Então deve usar uma localização absoluta baseada em HOME

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "nao/absoluto")
	t.Setenv("XDG_STATE_HOME", ".local/state")
	t.Setenv("XDG_DATA_HOME", "data-relativa")
	t.Setenv("DEX_CONFIG", "")

	for _, tc := range []struct {
		name     string
		resolve  func() (string, error)
		expected string
	}{
		// Cenário: Usa HOME para diretório de configuração com XDG relativo
		{"config", ConfigDir, filepath.Join(home, ".config", "dex")},
		// Cenário: Usa HOME para diretório de estado com XDG relativo
		{"state", StateDir, filepath.Join(home, ".local", "state", "dex")},
		// Cenário: Usa HOME para diretório de dados com XDG relativo
		{"data", DataDir, filepath.Join(home, ".local", "share", "dex")},
		// Cenário: Resolve arquivo de configuração a partir de HOME
		{"config-file", ConfigFile, filepath.Join(home, ".config", "dex", "config.yaml")},
		// Cenário: Resolve arquivo de contexto a partir de HOME
		{"context-file", ContextFile, filepath.Join(home, ".local", "state", "dex", "context.json")},
		// Cenário: Resolve arquivo de auditoria a partir de HOME
		{"audit-file", AuditFile, filepath.Join(home, ".local", "state", "dex", "audit.log")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.resolve()
			if err != nil || got != tc.expected {
				t.Fatalf("XDG relativo não deve mover dados para cwd: %s / %v", got, err)
			}
		})
	}
}

func TestXDGDoesNotInventMissingHome(t *testing.T) {
	// Cenário: CORE-PATHS-006 — Explica indisponibilidade da HOME
	// Dado um ambiente sem HOME nem alternativa válida
	// Quando o caminho XDG for solicitado
	// Então deve retornar erro de localização e não um caminho relativo

	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "config-relativa")
	t.Setenv("XDG_STATE_HOME", "state-relativo")
	t.Setenv("XDG_DATA_HOME", "data-relativa")
	t.Setenv("DEX_CONFIG", "")

	for _, tc := range []struct {
		name    string
		resolve func() (string, error)
	}{
		// Cenário: Recusa resolver diretório de configuração sem HOME
		{"config", ConfigDir},
		// Cenário: Recusa resolver diretório de estado sem HOME
		{"state", StateDir},
		// Cenário: Recusa resolver diretório de dados sem HOME
		{"data", DataDir},
		// Cenário: Recusa resolver arquivo de configuração sem HOME
		{"config-file", ConfigFile},
		// Cenário: Recusa resolver arquivo de contexto sem HOME
		{"context-file", ContextFile},
		// Cenário: Recusa resolver arquivo de auditoria sem HOME
		{"audit-file", AuditFile},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.resolve()
			if err == nil || got != "" {
				t.Fatalf("diretório HOME indisponível não pode ser substituído por valor relativo: %q / %v", got, err)
			}

			if !strings.Contains(strings.ToLower(err.Error()), "home") {
				t.Fatalf("erro de localização deve identificar HOME: %v", err)
			}
		})
	}
}

func TestXDGResolvesRelativeManifestOverride(t *testing.T) {
	// Cenário: CORE-PATHS-007 — Resolve manifesto explícito sem criá-lo
	// Dado um override relativo para caminho do manifesto
	// Quando a configuração resolver o destino
	// Então deve retornar caminho absoluto sem criar o arquivo

	t.Setenv("DEX_CONFIG", filepath.Join("config", "inventario.yaml"))

	got, err := ConfigFile()
	if err != nil || !filepath.IsAbs(got) || filepath.Base(got) != "inventario.yaml" {
		t.Fatalf("caminho de manifesto explícito precisa ser absoluto: %q / %v", got, err)
	}

	if _, err := os.Stat(got); !os.IsNotExist(err) {
		t.Fatalf("resolução de caminho não deve criar o manifesto: %v", err)
	}
}

func TestXDGAbsolute(t *testing.T) {
	// Cenário: Resolve o diretório de configuração XDG absoluto
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	got, err := ConfigDir()
	if err != nil {
		t.Fatal(err)
	}

	if filepath.Base(got) != "dex" {
		t.Fatalf("unexpected directory: %s", got)
	}
}

func TestXDGRelativeIgnored(t *testing.T) {
	// Cenário: Ignora diretório XDG relativo e retorna caminho absoluto
	t.Setenv("XDG_STATE_HOME", "relative/path")

	got, err := StateDir()
	if err != nil {
		t.Fatal(err)
	}

	if !filepath.IsAbs(got) {
		t.Fatalf("expected absolute location: %s", got)
	}
}
