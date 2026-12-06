package v5

import (
	"fmt"
	"path"
	"strings"
)

type indexes struct {
	projects     map[string]Project
	environments map[string]Environment
	contexts     map[string]Context
	connections  map[string]Connection
	integrations map[string]Integration
	resources    map[string]Resource
	repositories map[string]ProjectRepository
	presets      map[string]Preset
	bindings     map[string]bool
	policies     map[string]bool
}

func unique[T any](items map[string]T, key, location string, value T) error {
	if _, exists := items[key]; exists {
		return invalid("semantic", "duplicate", location, "identidade duplicada: "+key)
	}

	items[key] = value

	return nil
}

func (i *Inventory) index() (*indexes, error) {
	idx := &indexes{
		projects: map[string]Project{}, environments: map[string]Environment{},
		contexts: map[string]Context{}, connections: map[string]Connection{},
		integrations: map[string]Integration{}, resources: map[string]Resource{},
		repositories: map[string]ProjectRepository{}, presets: map[string]Preset{},
		bindings: map[string]bool{}, policies: map[string]bool{},
	}

	if err := i.indexContexts(idx); err != nil {
		return nil, err
	}

	if err := i.indexResources(idx); err != nil {
		return nil, err
	}

	if err := i.indexOperationalReferences(idx); err != nil {
		return nil, err
	}

	return idx, nil
}

func (i *Inventory) indexContexts(idx *indexes) error {
	org := i.Manifest.Organization.ID
	for _, p := range i.Projects {
		if err := unique(idx.projects, p.ID, "project/"+p.ID, p); err != nil {
			return err
		}
	}

	for _, e := range i.Environments {
		if err := unique(idx.environments, e.ID, "environment/"+e.ID, e); err != nil {
			return err
		}
	}

	for _, c := range i.Contexts {
		key := org + "/" + c.ProjectRef + "/" + c.EnvironmentRef
		if err := unique(idx.contexts, key, "context/"+key, c); err != nil {
			return err
		}
	}

	return nil
}

func (i *Inventory) indexResources(idx *indexes) error {
	for _, c := range i.Connections {
		if err := unique(idx.connections, c.ID, "connection/"+c.ID, c); err != nil {
			return err
		}
	}

	for _, p := range i.Integrations {
		if err := unique(idx.integrations, p.ID, "integration/"+p.ID, p); err != nil {
			return err
		}
	}

	for _, r := range i.Resources {
		if err := unique(idx.resources, r.Ref(), "resource/"+r.Ref(), r); err != nil {
			return err
		}
	}

	return nil
}

func (i *Inventory) indexOperationalReferences(idx *indexes) error {
	for _, r := range i.Repositories {
		if err := unique(idx.repositories, "project-repository/"+r.ID, "repository-binding/"+r.ID, r); err != nil {
			return err
		}
	}

	for _, p := range i.Presets {
		key := fmt.Sprintf("org/%s/%s@%d", p.Kind, p.ID, p.Version)
		if err := unique(idx.presets, key, "preset/"+key, p); err != nil {
			return err
		}
	}

	sets := []struct {
		prefix string
		keys   []string
	}{
		{"project-repository", idsRepositories(i.Repositories)},
		{"log-binding", idsLogs(i.Logs)},
		{"deployment-binding", idsDeployments(i.Deployments)},
		{"health-binding", idsHealth(i.Health)},
		{"monitoring-binding", idsMonitoring(i.Monitoring)},
		{"release-binding", idsReleases(i.Releases)},
		{"transfer-binding", idsTransfers(i.Transfers)},
	}
	for _, set := range sets {
		for _, key := range set.keys {
			ref := set.prefix + "/" + key
			if idx.bindings[ref] {
				return invalid("semantic", "duplicate", "binding/"+ref, "identidade duplicada")
			}

			idx.bindings[ref] = true
		}
	}

	for _, p := range i.Policies {
		key := p.Kind + "/" + p.ID
		if idx.policies[key] {
			return invalid("semantic", "duplicate", "policy/"+key, "identidade duplicada")
		}

		idx.policies[key] = true
	}

	return nil
}

func idsRepositories(s []ProjectRepository) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		out = append(out, x.ID)
	}

	return out
}
func idsLogs(s []LogBinding) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		out = append(out, x.ID)
	}

	return out
}
func idsDeployments(s []DeploymentBinding) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		out = append(out, x.ID)
	}

	return out
}
func idsHealth(s []HealthBinding) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		out = append(out, x.ID)
	}

	return out
}
func idsMonitoring(s []MonitoringBinding) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		out = append(out, x.ID)
	}

	return out
}
func idsReleases(s []ReleaseBinding) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		out = append(out, x.ID)
	}

	return out
}
func idsTransfers(s []TransferBinding) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		out = append(out, x.ID)
	}

	return out
}

func (idx *indexes) project(ref, at string) error {
	if _, ok := idx.projects[ref]; !ok {
		return invalid("semantic", "reference_missing", at, "projeto não encontrado: "+ref)
	}

	return nil
}
func (idx *indexes) environment(ref, at string) error {
	if _, ok := idx.environments[ref]; !ok {
		return invalid("semantic", "reference_missing", at, "ambiente não encontrado: "+ref)
	}

	return nil
}
func (idx *indexes) context(ref, at string) error {
	if _, ok := idx.contexts[ref]; !ok {
		return invalid("semantic", "reference_missing", at, "contexto não encontrado ou fora da organização: "+ref)
	}

	return nil
}
func (idx *indexes) resource(ref, at string, kinds ...string) (Resource, error) {
	r, ok := idx.resources[ref]
	if !ok {
		return Resource{}, invalid("semantic", "reference_missing", at, "recurso não encontrado: "+ref)
	}

	if len(kinds) > 0 {
		for _, kind := range kinds {
			if r.Kind == kind {
				return r, nil
			}
		}

		return Resource{}, invalid("semantic", "type_mismatch", at, "tipo de recurso incompatível: "+ref)
	}

	return r, nil
}
func (idx *indexes) connection(ref, at string) (Connection, error) {
	c, ok := idx.connections[ref]
	if !ok {
		return Connection{}, invalid("semantic", "reference_missing", at, "conexão não encontrada: "+ref)
	}

	return c, nil
}
func (idx *indexes) integration(ref, at string) (Integration, error) {
	v, ok := idx.integrations[ref]
	if !ok {
		return Integration{}, invalid("semantic", "reference_missing", at, "integração não encontrada: "+ref)
	}

	return v, nil
}
func (idx *indexes) repoBinding(ref, at string) (ProjectRepository, error) {
	v, ok := idx.repositories[ref]
	if !ok {
		return ProjectRepository{}, invalid("semantic", "reference_missing", at, "vínculo de repositório não encontrado: "+ref)
	}

	return v, nil
}
func (idx *indexes) preset(ref, kind, at string) (Preset, error) {
	p, ok := idx.presets[ref]
	if !ok {
		return Preset{}, invalid("semantic", "reference_missing", at, "preset inexistente: "+ref)
	}

	if p.Kind != kind {
		return Preset{}, invalid("semantic", "type_mismatch", at, "preset incompatível com a operação")
	}

	return p, nil
}
func (idx *indexes) binding(ref, at string) error {
	if !idx.bindings[ref] {
		return invalid("semantic", "reference_missing", at, "vínculo não encontrado: "+ref)
	}

	return nil
}

func (idx *indexes) validateResources() error {
	// Hierarchical relationships must not form cycles or cross providers.
	states := make(map[string]int, len(idx.resources))

	for ref := range idx.resources {
		if err := idx.visitResource(ref, states); err != nil {
			return err
		}
	}

	return nil
}

func (idx *indexes) visitResource(ref string, states map[string]int) error {
	const (
		visiting = 1
		visited  = 2
	)

	if states[ref] == visiting {
		return invalid("semantic", "resource_cycle", "resource/"+ref, "ciclo em parent_ref")
	}

	if states[ref] == visited {
		return nil
	}

	states[ref] = visiting

	r := idx.resources[ref]
	if r.ParentRef != "" {
		parent, err := idx.resource(r.ParentRef, "resource/"+ref+".parent_ref")
		if err != nil {
			return err
		}

		if r.Provider != parent.Provider && r.Provider != "" && parent.Provider != "" {
			return invalid("semantic", "provider_mismatch", "resource/"+ref+".parent_ref", "provider do pai incompatível")
		}

		if err = idx.visitResource(parent.Ref(), states); err != nil {
			return err
		}
	}

	states[ref] = visited

	return nil
}

func validRoot(root string) bool {
	if !path.IsAbs(root) || root == "/" || path.Clean(root) != root || strings.Contains(root, "\\") || strings.ContainsRune(root, 0) {
		return false
	}

	return true
}
func insideRoot(root, target string) bool {
	if !validRoot(root) || !validRoot(target) {
		return false
	}

	return target == root || strings.HasPrefix(target, root+"/")
}
func resourceConnection(idx *indexes, ref, conn, at string) error {
	r, err := idx.resource(ref, at)
	if err != nil {
		return err
	}

	c, err := idx.connection(conn, at)
	if err != nil {
		return err
	}

	if c.TargetRef != "" && c.TargetRef != r.Ref() {
		// Um armazenamento remoto pode reutilizar a conexão do host pai,
		// mas o vínculo ao host deve ser explícito no inventário.
		if r.Kind != "file-store" || r.ParentRef == "" || c.TargetRef != r.ParentRef {
			return invalid("semantic", "connection_target", at, "conexão atribuída a outro recurso")
		}
	}

	if r.Kind == "host" && r.Spec.Hostname != "" && c.Endpoint.Host != "" && c.Endpoint.Host != r.Spec.Hostname {
		return invalid("semantic", "connection_target", at, "endereço da conexão não coincide com o host")
	}

	if r.Kind == "file-store" && r.Spec.ConnectionRef != "" && r.Spec.ConnectionRef != conn {
		return invalid("semantic", "connection_target", at, "conexão diferente da declarada no armazenamento")
	}

	return nil
}
