package commands_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestDomainBoundaries impede que serviços e utilitários importem comandos ou UI.
// Pacotes shared de logs podem ser usados pelos serviços, mas não pelo core/providers.
// Contratos de inventário não dependem do carregador de configuração.
// Config pode reutilizar paths e files para persistir estado sem duplicar I/O.
// Somente o carregador v5 pode reutilizar files para leitura confinada e limitada.
func TestEnforcesDomainImportBoundaries(t *testing.T) {
	// Subteste: "../core/archive" — Verifica fronteiras de importação da compactação
	// Subteste: "../core/audit" — Verifica fronteiras de importação da auditoria
	// Subteste: "../core/config" — Restringe dependências internas da configuração
	// Subteste: "../core/files" — Verifica fronteiras de importação dos arquivos
	// Subteste: "../core/operation" — Verifica fronteiras de importação das operações
	// Subteste: "../core/output" — Verifica fronteiras de importação da saída
	// Subteste: "../core/paths" — Verifica fronteiras de importação dos caminhos
	// Subteste: "../core/size" — Verifica fronteiras de importação dos tamanhos
	// Subteste: "../core/storage" — Verifica fronteiras de importação do armazenamento
	// Subteste: "../core/stream" — Verifica fronteiras de importação dos streams
	// Subteste: "../providers" — Impede dependências de comandos e apresentação nos provedores
	// Subteste: "../shared/inventory" — Impede dependências internas indevidas no inventário
	// Subteste: "logs/get/service" — Restringe dependências do serviço de coleta
	// Subteste: "logs/list/service" — Restringe dependências do serviço de listagem
	// Subteste: "logs/search/service" — Restringe dependências do serviço de pesquisa
	// Subteste: "logs/shared/collect" — Restringe dependências da coleta compartilhada
	// Subteste: "logs/shared/contract" — Restringe dependências dos contratos de logs
	// Subteste: "host/shared" — Isola contratos de inspeção de comandos e apresentação
	// Subteste: "host/inspect/service" — Isola coleta Linux da configuração e apresentação
	// Subteste: "logs/shared/credentials" — Restringe dependências da resolução de credenciais de logs

	for _, root := range []string{
		"host/shared", "host/inspect/service", "logs/shared/collect", "logs/shared/contract", "logs/shared/credentials",
		"logs/get/service", "logs/list/service", "logs/search/service",
		"../core/archive", "../core/audit", "../core/config",
		"../core/files", "../core/operation", "../core/output", "../core/paths",
		"../core/size", "../core/storage", "../core/stream", "../providers",
		"../shared/inventory",
	} {
		t.Run(root, func(t *testing.T) {
			err := walkReportedImports(t, root, func(path, name string) {
				if forbiddenDomainImport(root, path, name) {
					t.Errorf("%s não deve importar o pacote fora de sua camada %q", path, name)
				}
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestProviderBoundaries mantém as dependências de produção dos transports
// restritas aos contratos que eles consomem: o cofre não conhece protocolos,
// FTP e SFTP não se conhecem, e a camada remote não depende de implementações.
func TestEnforcesProviderImportBoundaries(t *testing.T) {
	// Cenário: Respeita limites de importação dos provedores
	allowed := map[string]map[string]bool{
		"remote":  {},
		"keyring": {},
		"ftpfs":   {"dex/internal/providers/remote": true},
		"sshfs":   {"dex/internal/providers/remote": true},
	}

	const root = "../providers"

	err := filepath.WalkDir(root, func(filePath string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() || !strings.HasSuffix(filePath, ".go") || strings.HasSuffix(filePath, "_test.go") {
			return nil
		}

		relative, err := filepath.Rel(root, filePath)
		if err != nil {
			return err
		}

		provider := strings.Split(relative, string(filepath.Separator))[0]

		contracts, ok := allowed[provider]
		if !ok {
			t.Errorf("provider sem política arquitetural explícita: %s", provider)
			return nil
		}

		file, err := parser.ParseFile(token.NewFileSet(), filePath, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}

		return checkProviderImports(t, filePath, provider, contracts, file)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestTechnicalAndDomainIsolation impede regressões nas fronteiras que não
// são cobertas apenas pela compilação: o core não recebe regras de negócio,
// contratos de logs não dependem de operações e a pesquisa local não consulta
// inventário, configuração ou protocolos remotos.
func TestIsolatesTechnicalAndDomainPackages(t *testing.T) {
	// Subteste: "../core" — Isola utilitários técnicos da configuração e apresentação
	// Subteste: "logs/search/service" — Isola pesquisa local de configuração e apresentação
	// Subteste: "logs/shared/contract" — Restringe contratos compartilhados ao inventário
	// Subteste: "host/shared" — Impede dependência dos contratos locais em configuração e infraestrutura

	rules := []struct {
		root    string
		allowed func(filename, imported string) bool
	}{
		{
			root: "../core",
			allowed: func(filename, imported string) bool {
				if strings.HasPrefix(imported, "dex/internal/core/") {
					// Operações técnicas e apresentação não dependem
					// de UI ou persistência para executar sua função.
					return imported != "dex/internal/core/ui" &&
						imported != "dex/internal/core/config"
				}

				// A leitura e persistência do inventário são atribuições
				// explícitas de core/config, não dos demais pacotes core.
				return strings.HasPrefix(filename, "../core/config/") &&
					(imported == "dex/internal/shared/inventory" ||
						imported == "dex/internal/shared/inventory/v5")
			},
		},
		{
			root: "host/shared",
			allowed: func(_, _ string) bool {
				return false
			},
		},
		{
			root: "logs/shared/contract",
			allowed: func(_ string, imported string) bool {
				return imported == "dex/internal/shared/inventory"
			},
		},
		{
			root: "logs/search/service",
			allowed: func(_ string, imported string) bool {
				// A pesquisa é exclusivamente local: mecanismos técnicos
				// são permitidos, mas não configuração ou apresentação.
				return strings.HasPrefix(imported, "dex/internal/core/") &&
					imported != "dex/internal/core/config" &&
					imported != "dex/internal/core/ui"
			},
		},
	}
	for _, rule := range rules {
		t.Run(rule.root, func(t *testing.T) {
			err := walkIsolationImports(t, rule.root, rule.allowed)
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestKitNaoDependeDeConfig impede que os utilitários de apresentação da
// CLI consultem diretamente o inventário ou o estado ativo persistido.
func TestKitDoesNotImportConfig(t *testing.T) {
	// Cenário: Impede dependência direta do kit em config
	err := filepath.WalkDir("kit", func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}

		return checkKitImports(t, path, file)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestLogSelectionBoundaries mantém o carregamento YAML isolado da seleção
// e impede que comandos e serviços operacionais voltem a depender de config.
func TestRestrictsLogSelectionImports(t *testing.T) {
	// Subteste: "logs/get" — Impede carregamento direto de configuração no comando de coleta
	// Subteste: "logs/list" — Impede carregamento direto de configuração no comando de listagem
	// Subteste: "logs/shared" — Restringe carregamento de configuração ao selection_loader.go
	for _, root := range []string{"logs/get", "logs/list", "logs/shared"} {
		t.Run(root, func(t *testing.T) {
			err := walkReportedImports(t, root, func(path, name string) {
				if name == "dex/internal/core/config" && path != "logs/shared/selection_loader.go" {
					t.Errorf("%s: somente selection_loader.go pode importar o carregador %q", path, name)
				}
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestPacotesInternosCorrespondemAosDiretorios protege a nomenclatura Go
// em todos os pacotes de produção, inclusive os serviços dos comandos.
// Testes externos podem usar a convenção <pacote>_test e são excluídos.
func TestMatchesInternalPackageNamesToDirs(t *testing.T) {
	// Cenário: Mantém nomes de pacotes internos compatíveis com diretórios
	err := filepath.WalkDir("..", func(filename string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() || !strings.HasSuffix(filename, ".go") || strings.HasSuffix(filename, "_test.go") {
			return nil
		}

		file, err := parser.ParseFile(token.NewFileSet(), filename, nil, parser.PackageClauseOnly)
		if err != nil {
			return err
		}

		want := filepath.Base(filepath.Dir(filename))
		if got := file.Name.Name; got != want {
			t.Errorf("%s: package %q diverge do diretório %q", filename, got, want)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("não foi possível auditar a organização dos pacotes internos: %v", err)
	}
}

// TestPreflightEmComandosLogs garante que o arquivo de pré-requisitos
// mantém o nome aprovado, sem exigir mudança de funções internas.
func TestRequiresLogPreflightFiles(t *testing.T) {
	for _, name := range []string{
		// Cenário: Exige preflight.go e exclui check.go legado em logs get
		"get",
		// Cenário: Exige preflight.go e exclui check.go legado em logs list
		"list",
		// Cenário: Exige preflight.go e exclui check.go legado em logs search
		"search",
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join("logs", name)
			if _, err := os.Stat(filepath.Join(dir, "preflight.go")); err != nil {
				t.Errorf("preflight.go ausente em %s: %v", dir, err)
			}

			if _, err := os.Stat(filepath.Join(dir, "check.go")); !os.IsNotExist(err) {
				t.Errorf("nome legado check.go presente ou inacessível em %s: %v", dir, err)
			}
		})
	}
}

// TestCollectorNaoReintroduzLeitoresAntigos mantém a coleta e a prévia
// limitadas a planos resolvidos pelo comando, sem selecionar YAML no serviço.
func TestCollectorRejectsLegacyReaders(t *testing.T) {
	// Cenário: Recusa leitores legados na coleta de logs
	for _, filename := range []string{
		"logs/get/service/dependencies.go",
		"logs/get/service/prepare.go",
		"logs/get/service/preview.go",
		"logs/get/service/destination.go",
	} {
		content, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}

		for _, legacy := range []string{
			"inventory.Config", "InventoryLoader", "loadInventory",
			"contract.Resolve(", "ResolveDestination(", "config.Load(",
		} {
			if strings.Contains(string(content), legacy) {
				t.Errorf("%s reintroduziu contrato legado %q na coleta v5", filename, legacy)
			}
		}
	}
}

// TestSelecaoLogsSemResolvedorV4 protege o contrato semântico de seleção,
// separado dos tipos técnicos usados posteriormente pelos adapters remotos.
func TestLogSelectionRejectsV4Resolver(t *testing.T) {
	// Cenário: Recusa resolvedor v4 na seleção de logs
	for _, tc := range []struct {
		filename  string
		forbidden []string
	}{
		{"logs/shared/selection.go", []string{"inventory.Config", "contract.Resolve(", "func (s *Selection) resolve("}},
		{"logs/shared/selection_contexts.go", []string{"inventory.Config", "contract.Resolve("}},
		{"logs/shared/contract/selection.go", []string{"inventory.Config", "func Resolve("}},
	} {
		content, err := os.ReadFile(tc.filename)
		if err != nil {
			t.Fatal(err)
		}

		for _, old := range tc.forbidden {
			if strings.Contains(string(content), old) {
				t.Errorf("%s voltou a depender da seleção legada %q", tc.filename, old)
			}
		}
	}
}

// TestCatalogoOperacionalSomenteV5 impede reintrodução de parsers e schemas
// antigos após a migração: tipos técnicos de filesystem não são modelos YAML.
func TestCatalogRejectsLegacySchemas(t *testing.T) {
	// Cenário: Recusa schemas antigos no catálogo do CLI
	removed := []string{
		"../core/config/config.go",
		"../core/config/catalog.go",
		"../core/config/org_catalog.go",
		"../core/config/fragments.go",
		"../core/config/init.go",
		"../shared/inventory/auth.go",
		"../shared/inventory/organization.go",
		"../shared/inventory/validation.go",
		"../../schemas/contexts.schema.json",
		"../../schemas/destinations.schema.json",
		"../../schemas/org.schema.json",
		"../../schemas/projects.schema.json",
		"../../schemas/servers.schema.json",
	}
	for _, name := range removed {
		if _, err := os.Lstat(name); !os.IsNotExist(err) {
			t.Errorf("%s não pode permanecer como parser/schema legado: %v", name, err)
		}
	}

	model, err := os.ReadFile("../shared/inventory/models.go")
	if err != nil {
		t.Fatal(err)
	}

	for _, obsolete := range []string{
		"type Config struct", "type Client struct", "type Organization struct",
		"type Project struct", "type Destination struct", "yaml:\"",
	} {
		if strings.Contains(string(model), obsolete) {
			t.Errorf("contrato técnico de filesystem contém modelo YAML legado: %q", obsolete)
		}
	}
}

func TestEnforcesInteractionBoundaries(t *testing.T) {
	// Cenário: Verifica as fronteiras entre interfaces e capacidades sem exigir diretórios vazios

	for _, root := range []string{"..", "../../main.go", "../../cmd", "../../schemas"} {
		err := walkReportedImports(t, root, func(path, name string) {
			if strings.HasSuffix(path, "_test.go") {
				return
			}

			source := strings.TrimPrefix(filepath.ToSlash(filepath.Dir(path)), "../")
			if forbiddenInteractionImport(source, name) {
				t.Errorf("%s não deve importar %q: responsabilidade fora de sua fronteira", path, name)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestInteractionBoundaryRules(t *testing.T) {
	// Cenário: Distingue dependências permitidas e proibidas na arquitetura compartilhada

	cases := []struct {
		name      string
		source    string
		imported  string
		forbidden bool
	}{
		{"command-feature", "commands/logs/search", "dex/internal/features/logs/search", false},
		{"console-tui", "commands/console", "dex/internal/tui", false},
		{"command-tui", "commands/logs/search", "dex/internal/tui", true},
		{"console-page", "commands/console", "dex/internal/tui/pages/logs", true},
		{"nested-console-tui", "commands/console/other", "dex/internal/tui", true},
		{"main-tui", "..", "dex/internal/tui", true},
		{"core-feature", "core/operation", "dex/internal/features/logs/search", true},
		{"shared-feature", "shared/inventory", "dex/internal/features/logs/search", true},
		{"provider-feature", "providers/sshfs", "dex/internal/features/logs/search", true},
		{"feature-feature", "features/logs/search", "dex/internal/features/logs/shared", false},
		{"feature-core", "features/logs/search", "dex/internal/core/files", false},
		{"feature-shared", "features/logs/search", "dex/internal/shared/inventory", false},
		{"feature-provider", "features/logs/search", "dex/internal/providers/remote", false},
		{"feature-stdlib", "features/logs/search", "context", false},
		{"feature-command", "features/logs/search", "dex/internal/commands/logs", true},
		{"feature-tui", "features/logs/search", "dex/internal/tui/pages/logs", true},
		{"feature-ui", "features/logs/search", "dex/internal/core/ui", true},
		{"feature-output", "features/logs/search", "dex/internal/core/output", true},
		{"feature-cobra", "features/logs/search", "github.com/spf13/cobra", true},
		{"feature-pflag", "features/logs/search", "github.com/spf13/pflag", true},
		{"feature-huh", "features/logs/search", "charm.land/huh/v2", true},
		{"feature-bubbletea", "features/logs/search", "charm.land/bubbletea/v2", true},
		{"feature-bubbles", "features/logs/search", "charm.land/bubbles/v2/textinput", true},
		{"feature-lipgloss", "features/logs/search", "charm.land/lipgloss/v2", true},
		{"feature-legacy-bubbletea", "features/logs/search", "github.com/charmbracelet/bubbletea", true},
		{"feature-tools", "features/logs/search", "dex/internal/tools/testreport", true},
		{"tui-page", "tui", "dex/internal/tui/pages/logs", false},
		{"tui-feature", "tui/pages/logs", "dex/internal/features/logs/search", false},
		{"tui-ui", "tui", "dex/internal/core/ui", false},
		{"tui-output", "tui", "dex/internal/core/output", false},
		{"tui-shared", "tui", "dex/internal/shared/inventory", false},
		{"tui-bubbletea", "tui", "charm.land/bubbletea/v2", false},
		{"tui-command", "tui", "dex/internal/commands/logs/search", true},
		{"tui-provider", "tui", "dex/internal/providers/sshfs", true},
		{"tui-config", "tui", "dex/internal/core/config", true},
		{"tui-audit", "tui", "dex/internal/core/audit", true},
		{"tui-cobra", "tui", "github.com/spf13/cobra", true},
		{"tui-pflag", "tui", "github.com/spf13/pflag", true},
		{"tui-tools", "tui", "dex/internal/tools/testreport", true},
		{"similar-prefix", "features/logs/search", "charm.land/huh-example", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := forbiddenInteractionImport(tc.source, tc.imported); got != tc.forbidden {
				t.Errorf("importação %s → %s: proibida=%t, esperado=%t", tc.source, tc.imported, got, tc.forbidden)
			}
		})
	}
}

func walkReportedImports(t *testing.T, root string, visit func(path, name string)) error {
	t.Helper()

	return filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Errorf("falha ao analisar %s: %v", path, err)
			return nil
		}

		for _, spec := range file.Imports {
			name, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Errorf("import inválido em %s: %v", path, err)
				continue
			}

			visit(path, name)
		}

		return nil
	})
}

func forbiddenDomainImport(root, path, name string) bool {
	shared := strings.HasPrefix(root, "logs/") &&
		strings.HasPrefix(name, "dex/internal/commands/logs/shared/")

	shared = shared || (root == "host/inspect/service" && name == "dex/internal/commands/host/shared")
	if strings.HasPrefix(name, "dex/internal/commands/") && !shared {
		return true
	}

	if strings.HasPrefix(root, "../core/") && strings.HasPrefix(name, "dex/internal/providers/") {
		return true
	}

	return forbiddenConfigImport(root, name) ||
		(strings.HasPrefix(root, "../shared/inventory") && strings.HasPrefix(name, "dex/internal/") &&
			(filepath.ToSlash(path) != "../shared/inventory/v5/load.go" || name != "dex/internal/core/files")) ||
		strings.HasPrefix(name, "dex/internal/core/ui") ||
		inPackage(name, "dex/internal/tui") ||
		isPresentationImport(name)
}

func forbiddenInteractionImport(source, imported string) bool {
	switch {
	case inPackage(source, "features"):
		return forbiddenFeatureImport(imported)
	case inPackage(source, "tui"):
		return forbiddenTUIImport(imported)
	case inPackage(imported, "dex/internal/tui"):
		return source != "commands/console" || imported != "dex/internal/tui"
	case inPackage(imported, "dex/internal/features"):
		return !inPackage(source, "commands")
	default:
		return false
	}
}

func forbiddenFeatureImport(imported string) bool {
	if isPresentationImport(imported) {
		return true
	}

	if !inPackage(imported, "dex/internal") {
		return false
	}

	if inPackage(imported, "dex/internal/core") {
		return inPackage(imported, "dex/internal/core/ui") ||
			inPackage(imported, "dex/internal/core/output")
	}

	return !inPackage(imported, "dex/internal/features") &&
		!inPackage(imported, "dex/internal/shared") &&
		!inPackage(imported, "dex/internal/providers")
}

func forbiddenTUIImport(imported string) bool {
	if inPackage(imported, "github.com/spf13/cobra") || inPackage(imported, "github.com/spf13/pflag") {
		return true
	}

	if !inPackage(imported, "dex/internal") {
		return false
	}

	if inPackage(imported, "dex/internal/core") {
		return inPackage(imported, "dex/internal/core/config") ||
			inPackage(imported, "dex/internal/core/audit")
	}

	return !inPackage(imported, "dex/internal/tui") &&
		!inPackage(imported, "dex/internal/features") &&
		!inPackage(imported, "dex/internal/shared")
}

func isPresentationImport(imported string) bool {
	if inPackage(imported, "github.com/spf13/cobra") || inPackage(imported, "github.com/spf13/pflag") {
		return true
	}

	for _, prefix := range []string{"charm.land/", "github.com/charmbracelet/"} {
		for _, name := range []string{"huh", "bubbletea", "bubbles", "lipgloss"} {
			if inPackage(imported, prefix+name) {
				return true
			}
		}
	}

	return false
}

func inPackage(name, root string) bool {
	return name == root || strings.HasPrefix(name, root+"/")
}

func forbiddenConfigImport(root, name string) bool {
	if root == "../core/config" && strings.HasPrefix(name, "dex/internal/") {
		return name != "dex/internal/core/paths" &&
			name != "dex/internal/core/files" &&
			name != "dex/internal/shared/inventory" &&
			name != "dex/internal/shared/inventory/v5"
	}

	return (root == "host/inspect/service" || root == "logs/get/service" || root == "logs/list/service" ||
		strings.HasPrefix(root, "logs/shared/") || strings.HasPrefix(root, "../providers")) &&
		name == "dex/internal/core/config"
}

func walkIsolationImports(t *testing.T, root string, allowed func(filename, imported string) bool) error {
	t.Helper()

	return filepath.WalkDir(root, func(filename string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() || !strings.HasSuffix(filename, ".go") ||
			strings.HasSuffix(filename, "_test.go") {
			return nil
		}

		file, err := parser.ParseFile(token.NewFileSet(), filename, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}

		return checkIsolationImports(t, filename, file, allowed)
	})
}

func checkIsolationImports(t *testing.T, filename string, file *ast.File, allowed func(filename, imported string) bool) error {
	t.Helper()

	for _, spec := range file.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return err
		}

		if strings.HasPrefix(imported, "dex/internal/") && !allowed(filename, imported) {
			t.Errorf("%s não deve importar %q: responsabilidade fora de sua fronteira", filename, imported)
		}
	}

	return nil
}

func checkProviderImports(t *testing.T, filePath, provider string, contracts map[string]bool, file *ast.File) error {
	t.Helper()

	for _, imported := range file.Imports {
		name, err := strconv.Unquote(imported.Path.Value)
		if err != nil {
			return err
		}

		if strings.HasPrefix(name, "dex/internal/") && !contracts[name] {
			t.Errorf("%s: provider %s não deve depender de %q", filePath, provider, name)
		}
	}

	return nil
}

func checkKitImports(t *testing.T, path string, file *ast.File) error {
	t.Helper()

	for _, spec := range file.Imports {
		name, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return err
		}

		if name == "dex/internal/core/config" {
			t.Errorf("%s: utilitários de terminal não devem carregar configuração", path)
		}
	}

	return nil
}
