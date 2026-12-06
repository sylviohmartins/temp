package v5

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"dex/internal/core/files"
	schemas "dex/schemas/v5"
)

// ValidationError identifies the offline validation stage without exposing a secret.
type ValidationError struct {
	Stage    string
	Code     string
	Location string
	Cause    string
	Err      error
}

const maxDocumentBytes = 1 << 20

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%s (%s) em %s: %s", e.Stage, e.Code, e.Location, e.Cause)
}

func (e *ValidationError) Unwrap() error { return e.Err }

// Load reads and validates a single v5 organization without remote access.
// It never reads the credential store or runs an operational adapter.
func Load(root string) (result *Inventory, retErr error) {
	directory, err := openInventoryRoot(root)
	if err != nil {
		return nil, &ValidationError{Stage: "parse", Code: "manifest", Location: "index.yaml", Cause: err.Error(), Err: err}
	}

	defer func() { retErr = files.JoinClose(retErr, directory) }()

	raw, err := safeRead(directory, "index.yaml")
	if err != nil {
		return nil, &ValidationError{Stage: "parse", Code: "manifest", Location: "index.yaml", Cause: err.Error(), Err: err}
	}

	_, normalized, err := schemas.Parse("index.yaml", raw)
	if err != nil {
		return nil, invalid("schema", "manifest", "index.yaml", err.Error())
	}

	return loadDocuments(directory, normalized)
}

// ValidateCatalog checks organizational isolation while permitting the same
// project and environment IDs in different organizations.
func ValidateCatalog(roots ...string) (map[string]*Inventory, error) {
	catalog := make(map[string]*Inventory, len(roots))
	for _, root := range roots {
		inv, err := Load(root)
		if err != nil {
			return nil, err
		}

		org := inv.Manifest.Organization.ID
		if _, ok := catalog[org]; ok {
			return nil, invalid("semantic", "organization_duplicate", "organization/"+org, "organização duplicada no catálogo")
		}

		catalog[org] = inv
	}

	return catalog, nil
}

func invalid(stage, code, where, message string) error {
	return &ValidationError{Stage: stage, Code: code, Location: where, Cause: message}
}

// loadDocuments converte o manifesto normalizado e carrega seus fragmentos.
// O inventário só é disponibilizado após a conversão e validação completas.
func loadDocuments(root *os.Root, normalized []byte) (*Inventory, error) {
	inventory := &Inventory{
		LogProfiles:      make(map[string]LogParams),
		HealthPolicies:   make(map[string]HealthPolicy),
		TransferPolicies: make(map[string]TransferPolicy),
	}
	if err := json.Unmarshal(normalized, &inventory.Manifest); err != nil {
		return nil, &ValidationError{Stage: "parse", Code: "manifest", Location: "index.yaml", Cause: err.Error(), Err: err}
	}

	loaded := map[string]bool{"index.yaml": true}
	for _, name := range inventory.Manifest.Includes {
		if loaded[name] {
			return nil, invalid("parse", "include_duplicate", "index.yaml", "fragmento duplicado")
		}

		loaded[name] = true

		raw, err := safeRead(root, name)
		if err != nil {
			return nil, &ValidationError{Stage: "parse", Code: "include", Location: name, Cause: err.Error(), Err: err}
		}

		schemaName, data, err := schemas.Parse(name, raw)
		if err != nil {
			return nil, invalid("schema", "document", name, err.Error())
		}

		if err := inventory.addDocument(schemaName, data); err != nil {
			return nil, &ValidationError{Stage: "parse", Code: "document", Location: name, Cause: err.Error(), Err: err}
		}
	}

	if err := inventory.validate(); err != nil {
		return nil, err
	}

	return inventory, nil
}

// openInventoryRoot fixa o diretório usado pelo manifesto e todos os includes.
// A inspeção inicial rejeita uma raiz que já seja um link simbólico.
func openInventoryRoot(root string) (*os.Root, error) {
	base, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	info, err := os.Lstat(base)
	if err != nil {
		return nil, err
	}

	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("diretório de inventário inválido")
	}

	return os.OpenRoot(base)
}

func safeRead(root *os.Root, name string) ([]byte, error) {
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, "\\") ||
		strings.HasPrefix(name, "..") || !filepath.IsLocal(filepath.FromSlash(name)) {
		return nil, errors.New("include inseguro")
	}

	// Lstat mantém a rejeição explícita de links e componentes não regulares.
	// A abertura e a leitura permanecem confinadas à mesma raiz.
	current := ""

	parts := strings.Split(name, "/")
	for idx, segment := range parts {
		current = path.Join(current, segment)

		info, err := root.Lstat(filepath.FromSlash(current))
		if err != nil {
			return nil, err
		}

		if info.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("include não pode ser symlink")
		}

		if idx < len(parts)-1 && !info.IsDir() {
			return nil, errors.New("diretório do include inválido")
		}

		if idx == len(parts)-1 && (!info.Mode().IsRegular() || info.Size() > maxDocumentBytes) {
			return nil, errors.New("include não é arquivo regular de tamanho permitido")
		}
	}

	return files.ReadRegularLimited(root.FS(), name, maxDocumentBytes)
}

func (i *Inventory) addDocument(schemaName string, data []byte) error {
	switch schemaName {
	case "projects.schema.json":
		return appendCollection(data, "projects", &i.Projects)
	case "environments.schema.json":
		return appendCollection(data, "environments", &i.Environments)
	case "contexts.schema.json":
		return appendCollection(data, "contexts", &i.Contexts)
	case "connections.schema.json":
		return appendCollection(data, "connections", &i.Connections)
	case "integrations.schema.json":
		return appendCollection(data, "integrations", &i.Integrations)
	case "resources.schema.json":
		return appendCollection(data, "resources", &i.Resources)
	default:
		return i.addOperationalDocument(schemaName, data)
	}
}

func (i *Inventory) addOperationalDocument(schemaName string, data []byte) error {
	switch schemaName {
	case "repositories.schema.json":
		return appendCollection(data, "project_repositories", &i.Repositories)
	case "logs.schema.json":
		return appendCollection(data, "log_bindings", &i.Logs)
	case "deployments.schema.json":
		return appendCollection(data, "deployment_bindings", &i.Deployments)
	case "health.schema.json":
		return appendCollection(data, "health_bindings", &i.Health)
	case "monitoring.schema.json":
		return appendCollection(data, "monitoring_bindings", &i.Monitoring)
	case "releases.schema.json":
		return appendCollection(data, "release_bindings", &i.Releases)
	case "transfers.schema.json":
		return appendCollection(data, "transfer_bindings", &i.Transfers)
	case "presets.schema.json":
		return appendCollection(data, "presets", &i.Presets)
	case "policies.schema.json":
		return appendCollection(data, "policies", &i.Policies)
	default:
		return fmt.Errorf("documento não suportado: %s", schemaName)
	}
}

// appendCollection decodifica uma coleção já validada pelo schema e só altera
// o inventário após a conversão completa de todos os seus elementos.
func appendCollection[T any](data []byte, collection string, destination *[]T) error {
	var document map[string][]T
	if err := json.Unmarshal(data, &document); err != nil {
		return err
	}

	*destination = append(*destination, document[collection]...)

	return nil
}
