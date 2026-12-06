package v5

import (
	"strings"
)

func (i *Inventory) validate() error {
	x, err := i.index()
	if err != nil {
		return err
	}

	if err := i.validateTopology(x); err != nil {
		return err
	}

	if err := i.validateOperationalBindings(x); err != nil {
		return err
	}

	return i.resolve(x)
}

func (i *Inventory) validateTopology(x *indexes) error {
	if err := i.validateContexts(x); err != nil {
		return err
	}

	if err := i.validateConnections(x); err != nil {
		return err
	}

	if err := i.validateIntegrations(x); err != nil {
		return err
	}

	if err := i.validateResourceReferences(x); err != nil {
		return err
	}

	if err := x.validateResources(); err != nil {
		return err
	}

	return nil
}

func (i *Inventory) validateOperationalBindings(x *indexes) error {
	if err := i.validateRepositories(x); err != nil {
		return err
	}

	if err := i.validateLogBindings(x); err != nil {
		return err
	}

	if err := i.validateDeployments(x); err != nil {
		return err
	}

	if err := i.validateHealthBindings(x); err != nil {
		return err
	}

	if err := i.validateMonitoring(x); err != nil {
		return err
	}

	if err := i.validateReleases(x); err != nil {
		return err
	}

	if err := i.validateTransfers(x); err != nil {
		return err
	}

	if err := i.validatePolicies(x); err != nil {
		return err
	}

	return nil
}

func (i *Inventory) validateContexts(x *indexes) error {
	org := i.Manifest.Organization.ID
	for _, c := range i.Contexts {
		at := "context/" + org + "/" + c.ProjectRef + "/" + c.EnvironmentRef
		if err := x.project(c.ProjectRef, at); err != nil {
			return err
		}

		if err := x.environment(c.EnvironmentRef, at); err != nil {
			return err
		}
	}

	return nil
}

func (i *Inventory) validateConnections(x *indexes) error {
	org := i.Manifest.Organization.ID
	for _, c := range i.Connections {
		at := "connection/" + c.ID
		if c.TargetRef != "" {
			if _, err := x.resource(c.TargetRef, at); err != nil {
				return err
			}
		}

		if c.Auth.Ref != "" && !strings.HasPrefix(c.Auth.Ref, org+"/") {
			return invalid("semantic", "secret_scope", at, "referência de credencial fora da organização")
		}
	}

	return nil
}

func (i *Inventory) validateIntegrations(x *indexes) error {
	for _, in := range i.Integrations {
		if _, err := x.connection(in.ConnectionRef, "integration/"+in.ID); err != nil {
			return err
		}
	}

	return nil
}

func (i *Inventory) validateResourceReferences(x *indexes) error {
	for _, r := range i.Resources {
		if err := validateResourceReference(x, r); err != nil {
			return err
		}
	}

	return nil
}

func validateResourceReference(x *indexes, r Resource) error {
	at := "resource/" + r.Ref()
	if r.IntegrationRef != "" {
		in, err := x.integration(r.IntegrationRef, at)
		if err != nil {
			return err
		}

		if in.Provider != r.Provider {
			return invalid("semantic", "provider_mismatch", at, "provider da integração incompatível")
		}
	}

	if err := validateResourceCluster(x, r, at); err != nil {
		return err
	}

	if r.Spec.ConnectionRef != "" {
		if err := resourceConnection(x, r.Ref(), r.Spec.ConnectionRef, at); err != nil {
			return err
		}
	}

	return nil
}

func validateResourceCluster(x *indexes, r Resource, at string) error {
	if r.Spec.ClusterRef != "" {
		parent, err := x.resource(r.Spec.ClusterRef, at, "cluster")
		if err != nil {
			return err
		}

		if parent.Provider != r.Provider {
			return invalid("semantic", "provider_mismatch", at, "workload/alvo associado a cluster de outro provider")
		}

		if r.IntegrationRef != "" && r.IntegrationRef != parent.IntegrationRef {
			return invalid("semantic", "provider_mismatch", at, "workload e cluster usam integrações distintas")
		}
	}

	return nil
}

func (i *Inventory) validateRepositories(x *indexes) error {
	for _, b := range i.Repositories {
		at := "project-repository/" + b.ID
		if err := x.project(b.ProjectRef, at); err != nil {
			return err
		}

		if _, err := x.resource(b.RepositoryRef, at, "repository"); err != nil {
			return err
		}

		if b.Subdirectory != "" && (strings.HasPrefix(b.Subdirectory, "/") || strings.Contains(b.Subdirectory, "\\") || !safeRelative(b.Subdirectory)) {
			return invalid("semantic", "unsafe_path", at, "subdiretório inseguro")
		}
	}

	return nil
}

func (i *Inventory) validateLogBindings(x *indexes) error {
	for _, b := range i.Logs {
		if err := validateLogBinding(x, b); err != nil {
			return err
		}
	}

	return nil
}

func validateLogBinding(x *indexes, b LogBinding) error {
	at := "log-binding/" + b.ID
	if err := x.context(b.ContextRef, at); err != nil {
		return err
	}

	for _, s := range b.Sources {
		if err := validateLogSource(x, s, b.ContextRef, at); err != nil {
			return err
		}
	}

	if b.PresetRef != "" {
		if _, err := x.preset(b.PresetRef, "logs", at); err != nil {
			return err
		}
	}

	return nil
}

func validateLogSource(x *indexes, s LogSource, contextRef, at string) error {
	switch s.Kind {
	case "filesystem":
		return validateFilesystemLogSource(x, s, contextRef, at)
	case "platform":
		return validatePlatformLogSource(x, s, at)
	case "observability":
		_, err := x.resource(s.MonitorTargetRef, at, "monitor-target")
		return err
	default:
		return invalid("semantic", "source_kind", at, "tipo de origem de logs não suportado")
	}
}

func validateFilesystemLogSource(x *indexes, s LogSource, contextRef, at string) error {
	if _, err := x.resource(s.ResourceRef, at, "host", "file-store"); err != nil {
		return err
	}

	if err := resourceConnection(x, s.ResourceRef, s.ConnectionRef, at); err != nil {
		return err
	}

	c := x.connections[s.ConnectionRef]
	if c.Transport != "ssh" && c.Transport != "sftp" && c.Transport != "ftps" && c.Transport != "ftp" {
		return invalid("semantic", "transport_mismatch", at, "logs filesystem exigem conexão de arquivos")
	}

	for _, root := range s.Roots {
		if !validRoot(root) {
			return invalid("semantic", "unsafe_path", at, "raiz de logs não normalizada")
		}
	}

	if c.Transport == "ftp" && x.contextTier(contextRef) == "production" {
		return invalid("policy", "ftp_production", at, "FTP sem TLS proibido em produção")
	}

	return nil
}

func validatePlatformLogSource(x *indexes, s LogSource, at string) error {
	r, err := x.resource(s.ResourceRef, at, "workload", "service", "cluster")
	if err != nil {
		return err
	}

	if r.IntegrationRef == "" {
		return invalid("semantic", "integration_required", at, "logs de plataforma exigem integração")
	}

	return nil
}

func (i *Inventory) validateDeployments(x *indexes) error {
	for _, b := range i.Deployments {
		if err := validateDeployment(x, b); err != nil {
			return err
		}
	}

	return nil
}

func validateDeployment(x *indexes, b DeploymentBinding) error {
	at := "deployment-binding/" + b.ID
	if err := x.context(b.ContextRef, at); err != nil {
		return err
	}

	if _, err := x.resource(b.TargetRef, at, "service", "site", "workload", "deployment-target"); err != nil {
		return err
	}

	if b.Source.Kind == "repository" {
		repo, err := x.repoBinding(b.Source.RepositoryBindingRef, at)
		if err != nil {
			return err
		}

		project := x.contexts[b.ContextRef].ProjectRef
		if repo.ProjectRef != project {
			return invalid("semantic", "repository_project", at, "origem de deploy pertence a outro projeto")
		}
	}

	if b.PresetRef != "" {
		if _, err := x.preset(b.PresetRef, "deployments", at); err != nil {
			return err
		}
	}

	return nil
}

func (i *Inventory) validateHealthBindings(x *indexes) error {
	for _, b := range i.Health {
		if err := validateHealthBinding(x, b); err != nil {
			return err
		}
	}

	return nil
}

func validateHealthBinding(x *indexes, b HealthBinding) error {
	at := "health-binding/" + b.ID
	if b.ContextRef != "" {
		if err := x.context(b.ContextRef, at); err != nil {
			return err
		}
	}

	if b.ResourceScopeRef != "" {
		if _, err := x.resource(b.ResourceScopeRef, at); err != nil {
			return err
		}
	}

	r, err := x.resource(b.TargetRef, at)
	if err != nil {
		return err
	}

	if err := validateHealthTarget(r, b.Check.Kind, at); err != nil {
		return err
	}

	if b.PresetRef != "" {
		if _, err := x.preset(b.PresetRef, "health", at); err != nil {
			return err
		}
	}

	return nil
}

func validateHealthTarget(r Resource, kind, at string) error {
	switch kind {
	case "http", "tcp":
		if r.Kind != "endpoint" || r.Spec.Protocol != kind {
			return invalid("semantic", "health_protocol", at, "protocolo do endpoint incompatível com o health check")
		}
	case "platform":
		if r.Kind != "service" && r.Kind != "workload" && r.Kind != "deployment-target" {
			return invalid("semantic", "health_target", at, "health de plataforma requer serviço ou workload")
		}
	}

	return nil
}

func (i *Inventory) validateMonitoring(x *indexes) error {
	for _, b := range i.Monitoring {
		at := "monitoring-binding/" + b.ID
		if err := x.context(b.ContextRef, at); err != nil {
			return err
		}

		if _, err := x.resource(b.MonitorTargetRef, at, "monitor-target"); err != nil {
			return err
		}

		if b.ServiceResourceRef != "" {
			if _, err := x.resource(b.ServiceResourceRef, at, "service", "site", "workload", "deployment-target"); err != nil {
				return err
			}
		}
	}

	return nil
}

func (i *Inventory) validateReleases(x *indexes) error {
	for _, b := range i.Releases {
		at := "release-binding/" + b.ID
		if err := x.project(b.ProjectRef, at); err != nil {
			return err
		}

		repo, err := x.repoBinding(b.RepositoryBindingRef, at)
		if err != nil {
			return err
		}

		if repo.ProjectRef != b.ProjectRef {
			return invalid("semantic", "repository_project", at, "release referencia repositório de outro projeto")
		}

		if b.PresetRef != "" {
			if _, err := x.preset(b.PresetRef, "release", at); err != nil {
				return err
			}
		}
	}

	return nil
}

func (i *Inventory) validateTransfers(x *indexes) error {
	for _, b := range i.Transfers {
		if err := validateTransferBinding(x, b); err != nil {
			return err
		}
	}

	return nil
}

func validateTransferBinding(x *indexes, b TransferBinding) error {
	at := "transfer-binding/" + b.ID
	if b.Scope.Kind == "context" {
		if err := x.context(b.Scope.ContextRef, at); err != nil {
			return err
		}
	}

	if err := validateTransferEndpoint(x, b.Source, true, at); err != nil {
		return err
	}

	if err := validateTransferEndpoint(x, b.Destination, false, at); err != nil {
		return err
	}

	if b.PresetRef != "" {
		if _, err := x.preset(b.PresetRef, "transfer", at); err != nil {
			return err
		}
	}

	usesFTP := x.connections[b.Source.ConnectionRef].Transport == "ftp" ||
		x.connections[b.Destination.ConnectionRef].Transport == "ftp"
	if usesFTP && (b.Scope.Kind != "context" || x.contextTier(b.Scope.ContextRef) != "nonproduction") {
		return invalid("policy", "ftp_production", at, "FTP exige contexto não produtivo explícito")
	}

	return nil
}

func (i *Inventory) validatePolicies(x *indexes) error {
	for _, p := range i.Policies {
		if err := validatePolicyScope(x, p); err != nil {
			return err
		}
	}

	return nil
}

func validateTransferEndpoint(idx *indexes, v TransferEndpoint, source bool, at string) error {
	if _, err := idx.resource(v.ResourceRef, at, "host", "file-store"); err != nil {
		return err
	}

	if err := resourceConnection(idx, v.ResourceRef, v.ConnectionRef, at); err != nil {
		return err
	}

	switch idx.connections[v.ConnectionRef].Transport {
	case "ssh", "sftp", "ftps", "ftp":
	default:
		return invalid("semantic", "transport_mismatch", at, "transferência exige conexão de arquivos")
	}

	roots := v.PublishRoots
	if source {
		roots = v.ReadRoots
	}

	for _, root := range roots {
		if !validRoot(root) {
			return invalid("semantic", "unsafe_path", at, "raiz de transferência não normalizada")
		}
	}

	return nil
}

func safeRelative(s string) bool {
	if s == "." {
		return true
	}

	if s == "" || strings.HasPrefix(s, "/") || strings.Contains(s, "\\") {
		return false
	}

	for _, v := range strings.Split(s, "/") {
		if v == ".." || v == "." || v == "" {
			return false
		}
	}

	return true
}

func (idx *indexes) contextTier(ref string) string {
	c, ok := idx.contexts[ref]
	if !ok {
		return ""
	}

	return idx.environments[c.EnvironmentRef].Tier
}

func validatePolicyScope(idx *indexes, p Policy) error {
	at := "policy/" + p.Kind + "/" + p.ID
	switch p.Scope.Kind {
	case "organization":
		return nil
	case "project":
		return idx.project(p.Scope.Ref, at)
	case "environment":
		return idx.environment(p.Scope.Ref, at)
	case "context":
		return idx.context(p.Scope.Ref, at)
	case "resource":
		_, err := idx.resource(p.Scope.Ref, at)
		return err
	case "binding":
		return idx.binding(p.Scope.Ref, at)
	default:
		return invalid("semantic", "policy_scope", at, "escopo de política desconhecido")
	}
}
