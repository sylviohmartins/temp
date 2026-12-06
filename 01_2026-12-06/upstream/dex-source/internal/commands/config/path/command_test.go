package path

import (
	"bytes"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"dex/internal/core/paths"
)

func TestPathRejectsUnresolvedLocations(t *testing.T) {
	// Cenário: CONFIG-PATH-001 — Recusa localização incompleta sem exibir caminhos fictícios
	// Dado um conjunto de configurações sem HOME ou caminhos absolutos necessários
	// Quando as localizações da CLI forem consultadas
	// Então deve falhar ao resolver um dos caminhos obrigatórios
	// E não deve retornar relatório parcial como válido

	for _, scenario := range []struct {
		name       string
		configHome bool
		stateHome  bool
		dataHome   bool
		configFile bool
		orgsHome   bool
	}{
		// Cenário: Recusa diretório de configuração sem HOME
		{name: "config directory without HOME"},
		// Cenário: Recusa diretório de estado sem HOME
		{name: "state directory without HOME", configHome: true},
		// Cenário: Recusa diretório de dados sem HOME
		{name: "data directory without HOME", configHome: true, stateHome: true},
		// Cenário: Recusa catálogo padrão sem HOME
		{name: "default catalog without HOME", stateHome: true, dataHome: true, configFile: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("HOME", "")
			t.Setenv("DEX_ORGS_DIR", "")
			t.Setenv("DEX_CONFIG", "")
			t.Setenv("XDG_CONFIG_HOME", "")
			t.Setenv("XDG_STATE_HOME", "")
			t.Setenv("XDG_DATA_HOME", "")

			setPathOverrides(t, root, scenario.configHome, scenario.stateHome, scenario.dataHome, scenario.configFile)

			output, err := runPathQuery(t)
			if err == nil || strings.Contains(output, "\"config\"") ||
				strings.Contains(output, "Localizações XDG") {
				t.Fatalf("caminho obrigatório indisponível não pode gerar localização parcial: %q / %v", output, err)
			}
		})
	}
}

func TestPathUsesExplicitDirsWithoutHome(t *testing.T) {
	// Cenário: CONFIG-PATH-002 — Resolve caminhos explícitos sem depender de HOME
	// Dado um ambiente sem HOME com configuração, catálogo, estado e dados explícitos
	// Quando as localizações forem consultadas em JSON
	// Então deve retornar os caminhos configurados
	// E não deve criar o manifesto consultado

	base := t.TempDir()
	t.Setenv("HOME", "")
	t.Setenv("DEX_CONFIG", filepath.Join(base, "index.yaml"))
	t.Setenv("DEX_ORGS_DIR", filepath.Join(base, "orgs"))
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))

	out, err := runPathQuery(t)
	if err != nil {
		t.Fatal(err)
	}

	for _, fragment := range []string{`"manifest"`, `"state"`, `"orgs"`, `"audit"`} {
		if !strings.Contains(out, fragment) {
			t.Fatalf("saída estruturada deve informar todos os caminhos configurados: %q", out)
		}
	}

	if _, err := os.Stat(filepath.Join(base, "index.yaml")); !os.IsNotExist(err) {
		t.Fatalf("consulta não deve criar arquivos de configuração: %v", err)
	}
}

func TestPathShowsV5LocationsWithoutWrites(t *testing.T) {
	// Cenário: CONFIG-PATH-003 — Apresenta os caminhos v5 sem criar catálogos
	// Dado um manifesto e diretórios de organização declarados no ambiente
	// Quando a localização for consultada em texto
	// Então deve identificar catálogo e manifesto do inventário v5
	// E não deve criar diretórios durante a consulta

	base := t.TempDir()
	t.Setenv("HOME", "")
	t.Setenv("DEX_CONFIG", filepath.Join(base, "orgs", "equipe", "index.yaml"))
	t.Setenv("DEX_ORGS_DIR", filepath.Join(base, "orgs"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))

	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.AddCommand(New())

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"path"})

	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	for _, expected := range []string{
		"Config · Path", "catálogo v5", "Organizações", "Manifesto", "State",
		filepath.Join(base, "orgs"), filepath.Join(base, "orgs", "equipe", "index.yaml"),
	} {
		if !strings.Contains(output.String(), expected) {
			t.Fatalf("localização %q ausente: %s", expected, output.String())
		}
	}

	if _, err := os.Stat(filepath.Join(base, "orgs")); !os.IsNotExist(err) {
		t.Fatalf("comando de consulta não pode criar catálogos: %v", err)
	}
}

func TestPathRejectsLegacyManifest(t *testing.T) {
	// Cenário: CONFIG-PATH-004 — Recusa manifesto com nome incompatível com o inventário v5
	// Dado um caminho de manifesto explícito apontando para config.yaml
	// Quando config path consultar as localizações
	// Então deve exigir index.yaml e retornar erro
	// E não deve informar o manifesto inválido como localização válida

	base := t.TempDir()
	t.Setenv("DEX_CONFIG", filepath.Join(base, "config.yaml"))
	t.Setenv("DEX_ORGS_DIR", filepath.Join(base, "orgs"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))

	output, err := runPathQuery(t)
	if err == nil || !strings.Contains(err.Error(), "index.yaml") ||
		strings.Contains(output, "\"manifest\"") {
		t.Fatalf("localização v5 não pode autorizar arquivo legado: %v / %s", err, output)
	}
}

func TestPathSharesAuditStateDir(t *testing.T) {
	// Cenário: Apresenta o arquivo de auditoria dentro do diretório de estado
	base := t.TempDir()
	t.Setenv("HOME", "")
	t.Setenv("DEX_CONFIG", filepath.Join(base, "index.yaml"))
	t.Setenv("DEX_ORGS_DIR", filepath.Join(base, "orgs"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))

	out, err := runPathQuery(t)
	if err != nil {
		t.Fatal(err)
	}

	var result map[string]string
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatal(err)
	}

	expected, err := paths.AuditFile()
	if err != nil {
		t.Fatal(err)
	}

	if result["audit"] != expected || result["audit"] != filepath.Join(result["state"], "audit.log") {
		t.Fatalf("caminho reportado deve coincidir com o arquivo real de auditoria: %+v", result)
	}
}

func TestPathRejectsUnresolvableRelativeManifest(t *testing.T) {
	// Cenário: Não apresenta caminhos parciais quando manifesto relativo não pode ser resolvido
	if runtime.GOOS != "linux" {
		t.Skip("remoção do diretório de trabalho depende da plataforma")
	}

	base := t.TempDir()
	t.Setenv("DEX_CONFIG", "index.yaml")
	t.Setenv("DEX_ORGS_DIR", filepath.Join(base, "orgs"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))

	dir := filepath.Join(base, "working")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)

	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}

	out, err := runPathQuery(t)
	if !errors.Is(err, os.ErrNotExist) || out != "" {
		t.Fatalf("esperado erro de localização sem saída parcial: %q / %v", out, err)
	}
}

func TestPathPropagatesUnavailableHeader(t *testing.T) {
	// Cenário: Interrompe consulta quando não consegue apresentar o cabeçalho

	base := t.TempDir()
	t.Setenv("DEX_ORGS_DIR", filepath.Join(base, "orgs"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))
	t.Setenv("DEX_CONFIG", "")

	cmd := New()
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{})

	writer := &terminalfixture.RejectedOutput{Fragment: "Config · Path"}
	cmd.SetOut(writer)
	cmd.SetErr(io.Discard)

	if err := cmd.Execute(); !errors.Is(err, io.ErrClosedPipe) || !writer.Failed || writer.AfterFailure != 0 {
		t.Fatalf("consulta deve propagar e interromper saída: %v", err)
	}
}

func runPathQuery(t *testing.T) (string, error) {
	t.Helper()

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("json", false, "")
	root.AddCommand(New())

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"path", "--json"})
	err := root.Execute()

	return output.String(), err
}

func setPathOverrides(t *testing.T, root string, configHome, stateHome, dataHome, configFile bool) {
	t.Helper()

	if configHome {
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	}

	if stateHome {
		t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	}

	if dataHome {
		t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	}

	if configFile {
		override := filepath.Join(root, "index.yaml")
		t.Setenv("DEX_CONFIG", override)
	}
}
