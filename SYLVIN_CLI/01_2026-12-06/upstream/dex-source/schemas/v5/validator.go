// Package v5 validates the declarative Dex inventory format.
package v5

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

const schemaBase = "https://dex.invalid/schemas/v5/"

//go:embed *.schema.json
var schemasFS embed.FS

var schemaFiles = map[string]string{
	"projects":             "projects.schema.json",
	"environments":         "environments.schema.json",
	"contexts":             "contexts.schema.json",
	"connections":          "connections.schema.json",
	"integrations":         "integrations.schema.json",
	"resources":            "resources.schema.json",
	"project_repositories": "repositories.schema.json",
	"log_bindings":         "logs.schema.json",
	"deployment_bindings":  "deployments.schema.json",
	"health_bindings":      "health.schema.json",
	"monitoring_bindings":  "monitoring.schema.json",
	"release_bindings":     "releases.schema.json",
	"transfer_bindings":    "transfers.schema.json",
	"presets":              "presets.schema.json",
	"policies":             "policies.schema.json",
}

// Compilation publishes either a complete schema set or an error, once per process.
var compiledSchemas = sync.OnceValues(func() (map[string]*jsonschema.Schema, error) {
	return compileSchemas(schemasFS)
})

// Parse validates a single YAML document using the embedded Draft 2020-12
// schemas and returns its collection name and normalized JSON representation.
// It is offline, never reads secrets and does not follow remote JSON $refs.
func Parse(filename string, raw []byte) (string, []byte, error) {
	return parse(filename, raw, compiledSchemas)
}

func compileSchemas(source fs.FS) (map[string]*jsonschema.Schema, error) {
	compiler := jsonschema.NewCompiler()
	// Only resources explicitly registered from the supplied filesystem may be resolved.
	compiler.UseLoader(jsonschema.SchemeURLLoader{})

	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".schema.json") {
			continue
		}

		raw, err := fs.ReadFile(source, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}

		value, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}

		if err := compiler.AddResource(schemaBase+entry.Name(), value); err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
	}

	names := append(slices.Sorted(maps.Values(schemaFiles)), "org.schema.json")

	result := make(map[string]*jsonschema.Schema, len(names))
	for _, name := range names {
		schema, err := compiler.Compile(schemaBase + name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		result[name] = schema
	}

	return result, nil
}

func parse(filename string, raw []byte, load func() (map[string]*jsonschema.Schema, error)) (string, []byte, error) {
	if len(raw) == 0 || len(raw) > 1<<20 {
		return "", nil, fmt.Errorf("%s: tamanho de documento inválido", filename)
	}

	var document yaml.Node

	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(&document); err != nil {
		return "", nil, fmt.Errorf("%s: YAML inválido: %w", filename, err)
	}

	var trailing yaml.Node
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return "", nil, fmt.Errorf("%s: somente um documento YAML por arquivo é permitido", filename)
	}

	var instance map[string]any
	if err := document.Decode(&instance); err != nil {
		return "", nil, fmt.Errorf("%s: YAML inválido: %w", filename, err)
	}

	if len(instance) == 0 {
		return "", nil, fmt.Errorf("%s: documento vazio", filename)
	}

	name, err := documentSchema(filename, instance)
	if err != nil {
		return "", nil, err
	}

	rawJSON, err := json.Marshal(instance)
	if err != nil {
		return "", nil, fmt.Errorf("%s: converter YAML: %w", filename, err)
	}

	if err := validateJSON(filename, name, rawJSON, load); err != nil {
		return "", nil, err
	}

	return name, rawJSON, nil
}

func documentSchema(filename string, instance map[string]any) (string, error) {
	if filepath.Base(filename) == "index.yaml" {
		return "org.schema.json", nil
	}

	if len(instance) != 1 {
		return "", fmt.Errorf("%s: fragmento deve conter uma única coleção", filename)
	}

	var name string

	for key := range instance {
		var ok bool

		name, ok = schemaFiles[key]
		if !ok {
			return "", fmt.Errorf("%s: coleção %q desconhecida", filename, key)
		}
	}

	return name, nil
}

// validateJSON valida a representação normalizada sem converter números
// para float64, preservando a precisão dos limites inteiros do inventário.
func validateJSON(filename, name string, rawJSON []byte, load func() (map[string]*jsonschema.Schema, error)) error {
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(rawJSON))
	if err != nil {
		return fmt.Errorf("%s: JSON inválido: %w", filename, err)
	}

	compiled, err := load()
	if err != nil {
		return fmt.Errorf("compilar JSON Schemas v5: %w", err)
	}

	if err := compiled[name].Validate(value); err != nil {
		return fmt.Errorf("%s: %s: %w", filename, name, err)
	}

	return nil
}
