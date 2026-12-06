package v5_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

const fixtureRoot = "../../testdata/inventory/v5"

func TestValidFixtureYAMLSyntaxAndIncludes(t *testing.T) {
	// Cenário: SCHEMA-V5-001 — Valida manifests e includes de fixtures reais
	// Dadas organizações v5 de teste com arquivos YAML e fragmentos declarados
	// Quando os manifestos e fragmentos válidos forem inspecionados
	// Então os includes devem ser seguros, únicos e existentes
	// E não deve haver fragmentos YAML omitidos do manifesto
	// Subteste: "ftp-nonproduction" — Valida sintaxe YAML e includes de FTP em ambiente não produtivo
	// Subteste: "gitlab-render-health" — Valida sintaxe YAML e includes de GitLab, Render e verificações de saúde
	// Subteste: "org-alfa" — Valida sintaxe YAML e includes de organização Alfa
	// Subteste: "org-beta" — Valida sintaxe YAML e includes de organização Beta
	// Subteste: "platform-openshift" — Valida sintaxe YAML e includes de plataforma OpenShift
	// Subteste: "policies-presets" — Valida sintaxe YAML e includes de políticas e presets
	// Subteste: "provider-profiles" — Valida sintaxe YAML e includes de perfis de provedores
	// Subteste: "repo-only" — Valida sintaxe YAML e includes de projeto com repositório sem implantação
	// Subteste: "websphere-shared-host" — Valida sintaxe YAML e includes de WebSphere em host compartilhado
	// Subteste: "wildfly-jboss" — Valida sintaxe YAML e includes de WildFly e JBoss EAP

	root := filepath.Join(fixtureRoot, "valid")

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}

	seen := 0

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		seen++
		name := entry.Name()
		dir := filepath.Join(root, name)
		t.Run(name, func(t *testing.T) {
			checkValidFixture(t, dir)
		})
	}

	if seen < 5 {
		t.Errorf("quantidade insuficiente de fixtures válidas: %d", seen)
	}
}

func TestDraft202012ValidFixtures(t *testing.T) {
	// Cenário: SCHEMA-V5-002 — Aceita fixtures estruturais compatíveis com Draft 2020-12
	// Dadas organizações e coleções válidas de fixtures v5
	// Quando cada documento for validado pelos schemas Draft 2020-12
	// Então manifestos e coleções devem satisfazer os schemas correspondentes
	// Subteste: "ftp-nonproduction" — Aceita estrutura v5 de FTP em ambiente não produtivo
	// Subteste: "gitlab-render-health" — Aceita estrutura v5 de GitLab, Render e verificações de saúde
	// Subteste: "org-alfa" — Aceita estrutura v5 de organização Alfa
	// Subteste: "org-beta" — Aceita estrutura v5 de organização Beta
	// Subteste: "platform-openshift" — Aceita estrutura v5 de plataforma OpenShift
	// Subteste: "policies-presets" — Aceita estrutura v5 de políticas e presets
	// Subteste: "provider-profiles" — Aceita estrutura v5 de perfis de provedores
	// Subteste: "repo-only" — Aceita estrutura v5 de projeto com repositório sem implantação
	// Subteste: "websphere-shared-host" — Aceita estrutura v5 de WebSphere em host compartilhado
	// Subteste: "wildfly-jboss" — Aceita estrutura v5 de WildFly e JBoss EAP

	schemas := compileV5Schemas(t)
	rootSchemas := map[string]string{
		"projects": "projects.schema.json", "environments": "environments.schema.json",
		"contexts": "contexts.schema.json", "connections": "connections.schema.json",
		"integrations": "integrations.schema.json", "resources": "resources.schema.json",
		"project_repositories": "repositories.schema.json", "log_bindings": "logs.schema.json",
		"deployment_bindings": "deployments.schema.json", "health_bindings": "health.schema.json",
		"monitoring_bindings": "monitoring.schema.json", "release_bindings": "releases.schema.json",
		"transfer_bindings": "transfers.schema.json", "presets": "presets.schema.json",
		"policies": "policies.schema.json",
	}
	root := filepath.Join(fixtureRoot, "valid")

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}

	for _, fixture := range entries {
		if !fixture.IsDir() {
			continue
		}

		t.Run(fixture.Name(), func(t *testing.T) {
			checkDraftValidFixture(t, filepath.Join(root, fixture.Name()), schemas, rootSchemas)
		})
	}
}

func TestDraft202012RejectsStructuralFixtures(t *testing.T) {
	// Cenário: SCHEMA-V5-003 — Recusa fixtures que violam a estrutura dos schemas
	// Dadas fixtures estruturais negativas com schema e estágio esperados
	// Quando as instâncias forem validadas pelo schema indicado
	// Então cada fixture inválida deve ser rejeitada
	// Subteste: "auth-token-user" — Recusa autenticação por token com campo de usuário
	// Subteste: "deploy-no-source" — Recusa vínculo de implantação sem origem
	// Subteste: "gitlab-both-ids" — Recusa repositório GitLab com identificadores alternativos simultâneos
	// Subteste: "health-empty-status" — Recusa verificação HTTP sem códigos de status esperados
	// Subteste: "https-userinfo" — Recusa URL HTTPS com credenciais embutidas
	// Subteste: "jboss-standalone-with-server-group" — Recusa JBoss standalone com grupo de servidores
	// Subteste: "platform-log-preset" — Recusa preset de logs WAS em origem de plataforma
	// Subteste: "platform-logs-was" — Recusa perfil WAS em origem de plataforma
	// Subteste: "preset-auth" — Recusa parâmetros de autenticação em preset de logs
	// Subteste: "remote-filestore-no-connection" — Recusa armazenamento remoto sem referência de conexão
	// Subteste: "render-extra-field" — Recusa campo não reconhecido na especificação Render
	// Subteste: "render-missing-service-id" — Recusa recurso Render sem identificador de serviço
	// Subteste: "sftp-token" — Recusa autenticação por token em conexão SFTP
	// Subteste: "unknown-project-field" — Recusa campo desconhecido na coleção de projetos
	// Subteste: "version-old" — Recusa manifesto com versão anterior à v5
	// Subteste: "wildfly-domain-without-server-group" — Recusa WildFly domain sem grupo de servidores
	// Subteste: "wildfly-unknown-spec" — Recusa campo não reconhecido na especificação WildFly

	schemas := compileV5Schemas(t)
	root := filepath.Join(fixtureRoot, "invalid", "structural")

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}

	for _, fixture := range entries {
		if !fixture.IsDir() {
			continue
		}

		t.Run(fixture.Name(), func(t *testing.T) {
			checkDraftInvalidFixture(t, filepath.Join(root, fixture.Name()), fixture.Name(), schemas)
		})
	}
}

func TestSchemaJSONReferences(t *testing.T) {
	// Cenário: Valida referências entre os schemas JSON da versão 5
	// Verifica referências locais entre schemas v5 sem depender de resolução externa.
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	documents := map[string]any{}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".schema.json") {
			continue
		}

		raw, err := os.ReadFile(entry.Name())
		if err != nil {
			t.Fatal(err)
		}

		var schema map[string]any
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Errorf("%s: JSON inválido: %v", entry.Name(), err)
			continue
		}

		if schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
			t.Errorf("%s: meta-schema inesperado", entry.Name())
		}

		if schema["$id"] != entry.Name() {
			t.Errorf("%s: $id deve coincidir com o nome local do arquivo", entry.Name())
		}

		documents[entry.Name()] = schema
	}

	if len(documents) < 15 {
		t.Fatalf("inventário de schemas v5 incompleto: %d arquivos", len(documents))
	}

	for filename, schema := range documents {
		walkRefs(t, filename, schema, documents)
	}
}

func TestInvalidFixtureMetadataAndYAML(t *testing.T) {
	// Cenário: Recusa fixtures com metadados ou YAML inválidos
	root := filepath.Join(fixtureRoot, "invalid")
	count := 0

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if d.IsDir() || d.Name() != "expected.json" {
			return nil
		}

		count++

		return checkInvalidFixtureMetadata(path)
	})
	if err != nil {
		t.Fatal(err)
	}

	if count < 20 {
		t.Fatalf("casos negativos insuficientes: %d", count)
	}
}

func checkValidFixture(t *testing.T, dir string) {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join(dir, "index.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	var manifest struct {
		Version  int      `yaml:"version"`
		Includes []string `yaml:"includes"`
	}
	if err := yaml.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}

	if manifest.Version != 5 {
		t.Errorf("fixture deve usar version: 5, recebeu %d", manifest.Version)
	}

	used := checkManifestIncludes(t, dir, manifest.Includes)

	if err := checkYAML(filepath.Join(dir, "index.yaml")); err != nil {
		t.Errorf("index.yaml: %v", err)
	}

	checkFixtureFragments(t, dir, used)
}

func checkManifestIncludes(t *testing.T, dir string, includes []string) map[string]bool {
	t.Helper()

	used := map[string]bool{}
	for _, include := range includes {
		if filepath.IsAbs(include) || filepath.Clean(include) != include ||
			include == "." || strings.HasPrefix(include, "..") || used[include] {
			t.Errorf("include inseguro ou duplicado: %q", include)
			continue
		}

		used[include] = true
		if err := checkYAML(filepath.Join(dir, include)); err != nil {
			t.Errorf("%s: %v", include, err)
		}
	}

	return used
}

func checkFixtureFragments(t *testing.T, dir string, used map[string]bool) {
	t.Helper()

	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".yaml") && file.Name() != "index.yaml" && !used[file.Name()] {
			t.Errorf("fragmento não incluído no manifesto: %s", file.Name())
		}
	}
}

func checkDraftValidFixture(t *testing.T, dir string, schemas map[string]*jsonschema.Schema, rootSchemas map[string]string) {
	t.Helper()

	index := filepath.Join(dir, "index.yaml")

	inst, err := yamlInstance(index)
	if err != nil {
		t.Fatal(err)
	}

	if err := schemas["org.schema.json"].Validate(inst); err != nil {
		t.Errorf("index.yaml: %v", err)
	}

	var manifest struct {
		Includes []string `yaml:"includes"`
	}

	raw, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	if err := yaml.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}

	for _, include := range manifest.Includes {
		checkDraftFragment(t, dir, include, schemas, rootSchemas)
	}
}

func checkDraftFragment(t *testing.T, dir, include string, schemas map[string]*jsonschema.Schema, rootSchemas map[string]string) {
	t.Helper()

	one, err := yamlInstance(filepath.Join(dir, include))
	if err != nil {
		t.Errorf("%s: %v", include, err)
		return
	}

	doc, ok := one.(map[string]any)
	if !ok || len(doc) != 1 {
		t.Errorf("%s: fragmento deve conter uma coleção", include)
		return
	}

	for rootKey := range doc {
		name, exists := rootSchemas[rootKey]
		if !exists {
			t.Errorf("%s: chave-raiz inesperada %q", include, rootKey)
			continue
		}

		if err := schemas[name].Validate(one); err != nil {
			t.Errorf("%s (%s): %v", include, name, err)
		}
	}
}

func checkDraftInvalidFixture(t *testing.T, dir, fixtureName string, schemas map[string]*jsonschema.Schema) {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join(dir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}

	var want struct {
		Schema string `json:"schema"`
		Stage  string `json:"stage"`
		Valid  bool   `json:"valid"`
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}

	schema, ok := schemas[want.Schema]
	if !ok || want.Stage != "schema" || want.Valid {
		t.Fatalf("metadados de cenário inválidos: %s", string(raw))
	}

	inst, err := yamlInstance(filepath.Join(dir, "input.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	if err := schema.Validate(inst); err == nil {
		t.Error(fmt.Errorf("%s: schema %s aceitou fixture inválida", fixtureName, want.Schema))
	}
}

func checkInvalidFixtureMetadata(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	var expected struct {
		ID     string `json:"id"`
		Stage  string `json:"stage"`
		Schema string `json:"schema"`
		Valid  bool   `json:"valid"`
	}
	if err := json.Unmarshal(data, &expected); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	if expected.ID == "" || expected.Stage == "" || expected.Valid {
		return fmt.Errorf("%s: metadados incompletos", path)
	}

	if expected.Schema != "" {
		if _, err := os.Stat(expected.Schema); err != nil {
			return fmt.Errorf("%s: schema %q não encontrado: %w", path, expected.Schema, err)
		}
	}

	return checkInvalidFixtureYAML(path)
}

func checkInvalidFixtureYAML(path string) error {
	for _, filename := range []string{"input.yaml", "index.yaml", "environments.yaml", "connections.yaml"} {
		p := filepath.Join(filepath.Dir(path), filename)
		if _, err := os.Stat(p); err == nil {
			if err := checkYAML(p); err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
		}
	}

	return nil
}

func checkLocalRef(t *testing.T, filename, ref string, documents map[string]any) {
	t.Helper()

	parts := strings.SplitN(ref, "#", 2)

	target, exists := documents[parts[0]]
	if !exists || len(parts) != 2 {
		t.Errorf("%s: referência local inválida %q", filename, ref)
	} else {
		for _, segment := range strings.Split(strings.TrimPrefix(parts[1], "/"), "/") {
			index, valid := target.(map[string]any)
			if !valid {
				t.Errorf("%s: referência %q não encontrada", filename, ref)
				break
			}

			target, exists = index[segment]
			if !exists {
				t.Errorf("%s: referência %q não encontrada", filename, ref)
				break
			}
		}
	}
}

func walkRefs(t *testing.T, filename string, node any, documents map[string]any) {
	t.Helper()

	switch value := node.(type) {
	case map[string]any:
		if ref, ok := value["$ref"].(string); ok {
			checkLocalRef(t, filename, ref, documents)
		}

		if expr, ok := value["pattern"].(string); ok {
			if _, err := regexp.Compile(expr); err != nil {
				t.Errorf("%s: pattern incompatível com regexp Go %q: %v", filename, expr, err)
			}
		}

		for _, child := range value {
			walkRefs(t, filename, child, documents)
		}
	case []any:
		for _, child := range value {
			walkRefs(t, filename, child, documents)
		}
	}
}

func checkYAML(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	var node yaml.Node

	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(&node); err != nil {
		return err
	}

	if len(node.Content) == 0 {
		return fmt.Errorf("documento vazio")
	}

	var decoded any
	if err := node.Decode(&decoded); err != nil {
		return err
	}

	return nil
}

// compileV5Schemas compila as definições locais Draft 2020-12 sem consultar a rede.
func compileV5Schemas(t *testing.T) map[string]*jsonschema.Schema {
	t.Helper()

	compiler := jsonschema.NewCompiler()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0)

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".schema.json") {
			continue
		}

		name := entry.Name()

		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}

		value, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if err := compiler.AddResource(name, value); err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		names = append(names, name)
	}

	schemas := make(map[string]*jsonschema.Schema, len(names))
	for _, name := range names {
		schema, err := compiler.Compile(name)
		if err != nil {
			t.Fatalf("%s: erro ao compilar JSON Schema: %v", name, err)
		}

		schemas[name] = schema
	}

	return schemas
}

func yamlInstance(path string) (any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var node any
	if err := yaml.Unmarshal(raw, &node); err != nil {
		return nil, err
	}

	encoded, err := json.Marshal(node)
	if err != nil {
		return nil, err
	}

	return jsonschema.UnmarshalJSON(bytes.NewReader(encoded))
}
