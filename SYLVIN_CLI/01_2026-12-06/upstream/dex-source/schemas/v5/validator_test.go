package v5

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
)

func TestParseRejectsInvalidDocuments(t *testing.T) {
	// Cenário: SCHEMA-V5-004 — Rejeita documentos YAML incompatíveis com o contrato v5
	// Dado um conjunto de documentos vazios, malformados, ambíguos ou com coleções inválidas
	// Quando cada documento for analisado pelo parser público
	// Então a análise deve falhar com diagnóstico útil e sem JSON normalizado

	for _, tc := range []struct {
		name string
		file string
		raw  []byte
		want string
	}{
		// Cenário: Recusa documento sem conteúdo
		{"empty input", "projects.yaml", nil, "tamanho de documento inválido"},
		// Cenário: Recusa documento acima do limite de tamanho
		{"oversized input", "projects.yaml", bytes.Repeat([]byte("x"), 1<<20+1), "tamanho de documento inválido"},
		// Cenário: Recusa documento com sintaxe YAML inválida
		{"malformed yaml", "projects.yaml", []byte("projects: [\n"), "YAML inválido"},
		// Cenário: Recusa arquivo com múltiplos documentos YAML
		{"multiple documents", "projects.yaml", []byte("projects: []\n---\nprojects: []\n"), "somente um documento YAML"},
		// Cenário: Recusa chaves YAML duplicadas antes da validação estrutural
		{"duplicate-key", "projects.yaml", []byte("projects: []\nprojects: []\n"), "YAML inválido"},
		// Cenário: Recusa valores não representáveis em JSON
		{"non-finite", "projects.yaml", []byte("projects: .nan\n"), "converter YAML"},
		// Cenário: Recusa documento com mapeamento vazio
		{"empty mapping", "projects.yaml", []byte("{}\n"), "documento vazio"},
		// Cenário: Recusa documento com mais de uma coleção
		{"multiple collections", "projects.yaml", []byte("projects: []\nenvironments: []\n"), "uma única coleção"},
		// Cenário: Recusa coleção não reconhecida pelo schema v5
		{"unknown collection", "unknown.yaml", []byte("unknown_collection: []\n"), "coleção"},
		// Cenário: Recusa coleção de projetos com tipo incompatível
		{"invalid collection type", "projects.yaml", []byte("projects: false\n"), "projects.schema.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name, normalized, err := Parse(tc.file, tc.raw)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Parse(%q) error = %v; want %q", tc.file, err, tc.want)
			}

			if name != "" || normalized != nil {
				t.Fatalf("rejected document returned usable content: name=%q json=%s", name, normalized)
			}
		})
	}
}

func TestParseNormalizesValidDocuments(t *testing.T) {
	// Cenário: SCHEMA-V5-005 — Preserva coleções válidas em JSON normalizado
	// Dado um manifesto e um fragmento reais de uma organização v5 válida
	// Quando o parser público validar cada documento
	// Então deve devolver o schema correspondente e JSON decodificável com os dados esperados

	for _, tc := range []struct {
		name       string
		file       string
		wantSchema string
		wantKey    string
	}{
		// Cenário: Normaliza manifesto de organização preservando dados e schema
		{"organization manifest", "index.yaml", "org.schema.json", "organization"},
		// Cenário: Normaliza coleção de projetos preservando dados e schema
		{"projects collection", "projects.yaml", "projects.schema.json", "projects"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("../../testdata/inventory/v5", "valid", "repo-only", tc.file))
			if err != nil {
				t.Fatal(err)
			}

			name, normalized, err := Parse(tc.file, raw)
			if err != nil {
				t.Fatal(err)
			}

			if name != tc.wantSchema {
				t.Fatalf("schema = %q; want %q", name, tc.wantSchema)
			}

			assertNormalizedDocument(t, normalized, tc.wantKey)
		})
	}
}

func TestCompileSchemasRejectsInvalidSources(t *testing.T) {
	// Cenário: Rejeita fontes de schemas inválidas sem publicar conjunto parcial

	for _, tc := range []struct {
		name   string
		source fs.FS
		want   string
	}{
		// Cenário: Preserva falha ao enumerar a fonte de schemas
		{"read-directory", fstest.MapFS{".": {Data: []byte("not a directory")}}, ""},
		// Cenário: Recusa diretório utilizado como arquivo de schema
		{"read-schema", fstest.MapFS{"common.schema.json/child": {Data: []byte("x")}}, "common.schema.json"},
		// Cenário: Recusa JSON de schema malformado
		{"malformed-json", fstest.MapFS{"common.schema.json": {Data: []byte("{")}}, "common.schema.json"},
		// Cenário: Recusa nome de schema que não forma uma URL de registro válida
		{"invalid-resource-url", fstest.MapFS{"invalid%zz.schema.json": {Data: []byte(`{}`)}}, "invalid URL escape"},
		// Cenário: Recusa conjunto sem schema obrigatório
		{"missing-schema", fstest.MapFS{"README.md": {Data: []byte("ignore")}}, "connections.schema.json"},
		// Cenário: Recusa schema com tipo inválido
		{"invalid-schema", fstest.MapFS{"connections.schema.json": {Data: []byte(`{"type":"unknown"}`)}}, "connections.schema.json"},
		// Cenário: Recusa referência remota sem acessar a rede
		{"remote-reference", fstest.MapFS{"connections.schema.json": {Data: []byte(`{"$ref":"https://example.invalid/schema.json"}`)}}, "example.invalid"},
		// Cenário: Recusa referência a arquivo fora dos schemas registrados
		{"external-file", fstest.MapFS{"connections.schema.json": {Data: []byte(`{"$ref":"file:///unregistered.schema.json"}`)}}, "unregistered.schema.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := compileSchemas(tc.source)
			if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("esperada falha de compilação sem conjunto parcial: %v / %v", got, err)
			}
		})
	}
}

func TestValidateJSONRejectsMalformedRepresentation(t *testing.T) {
	// Cenário: Recusa JSON normalizado inválido antes de consultar schemas

	calls := 0

	err := validateJSON("index.yaml", "org.schema.json", []byte(`{"version":5,`), func() (map[string]*jsonschema.Schema, error) {
		calls++
		return nil, errors.New("schema loader must not run")
	})
	if err == nil || !strings.Contains(err.Error(), "index.yaml: JSON inválido") || calls != 0 {
		t.Fatalf("malformed JSON must fail before schema loading: %v / calls=%d", err, calls)
	}
}

func TestParsePreservesCompilationFailure(t *testing.T) {
	// Cenário: Preserva causa da falha de compilação sem devolver documento utilizável
	cause := errors.New("schema indisponível")

	name, normalized, err := parse("projects.yaml", []byte("projects: []\n"), func() (map[string]*jsonschema.Schema, error) {
		return nil, cause
	})
	if name != "" || normalized != nil || !errors.Is(err, cause) || !strings.Contains(err.Error(), "compilar JSON Schemas v5") {
		t.Fatalf("falha de compilação não preservada: %q / %s / %v", name, normalized, err)
	}
}

func TestCompileSchemasIncludesAllCollections(t *testing.T) {
	// Cenário: Compila todos os schemas incorporados e disponibiliza conjunto completo
	got, err := compileSchemas(schemasFS)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != len(schemaFiles)+1 || got["org.schema.json"] == nil {
		t.Fatalf("conjunto de schemas incompleto: %d", len(got))
	}

	for _, name := range schemaFiles {
		if got[name] == nil {
			t.Fatalf("schema ausente: %s", name)
		}
	}
}

func assertNormalizedDocument(t *testing.T, normalized []byte, wantKey string) {
	t.Helper()

	var document map[string]any
	if err := json.Unmarshal(normalized, &document); err != nil {
		t.Fatalf("invalid normalized JSON: %v", err)
	}

	if document[wantKey] == nil {
		t.Fatalf("normalized JSON lost %q: %v", wantKey, document)
	}
}
