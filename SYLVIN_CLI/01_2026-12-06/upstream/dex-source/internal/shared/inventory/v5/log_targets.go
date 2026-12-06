package v5

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// LogSelection selects a declared operation. An unqualified project/environment
// is accepted only when it resolves to one organization.
type LogSelection struct {
	Context      string
	Organization string
	Project      string
	Environment  string
	Resource     string
	Action       string
}

// LogTarget is a validated, offline plan for one filesystem log source.
// It exposes connection metadata, never credentials or an executable adapter.
type LogTarget struct {
	Context    string
	BindingID  string
	Resource   Resource
	Connection Connection
	Roots      []string
	Profile    LogParams
}

// ResolveLogTargets does not attempt any remote connection. A platform or
// observability source without an operational adapter is rejected explicitly,
// rather than silently pretending it is SSH/SFTP.
func ResolveLogTargets(catalog map[string]*Inventory, selection LogSelection) ([]LogTarget, error) {
	switch selection.Action {
	case "list", "get", "search":
	default:
		return nil, fmt.Errorf("ação de logs %q não reconhecida", selection.Action)
	}

	if selection.Context == "" && selection.Project == "" {
		return nil, errors.New("selecione um contexto ou informe o projeto")
	}

	var (
		targets  []LogTarget
		contexts = make(map[string]bool)
	)

	for _, org := range catalog {
		if selection.Organization != "" && selection.Organization != org.Manifest.Organization.ID {
			continue
		}

		var err error

		targets, err = resolveOrganizationLogTargets(org, selection, targets, contexts)
		if err != nil {
			return nil, err
		}
	}

	if len(targets) == 0 {
		return nil, errors.New("nenhuma origem de logs autorizada encontrada para a seleção e ação")
	}

	if len(contexts) > 1 {
		return nil, fmt.Errorf("seleção ambígua entre %d contextos; informe --env ou selecione um contexto com dex env use", len(contexts))
	}

	sort.Slice(targets, func(a, b int) bool {
		if targets[a].BindingID != targets[b].BindingID {
			return targets[a].BindingID < targets[b].BindingID
		}

		return targets[a].Resource.Ref() < targets[b].Resource.Ref()
	})

	return targets, nil
}

func resolveOrganizationLogTargets(org *Inventory, selection LogSelection, targets []LogTarget, contexts map[string]bool) ([]LogTarget, error) {
	resources, connections := logTargetReferences(org)

	for _, binding := range org.Logs {
		if !logBindingMatches(binding, org.Manifest.Organization.ID, selection) {
			continue
		}

		for _, source := range binding.Sources {
			ref := source.ResourceRef
			if source.Kind == "observability" {
				ref = source.MonitorTargetRef
			}

			resource := resources[ref]

			connection := connections[source.ConnectionRef]
			if selection.Resource != "" && !logResourceMatches(selection.Resource, resource, connection) {
				continue
			}

			target, err := buildLogTarget(org, binding, source, resource, connection, selection.Action)
			if err != nil {
				return nil, err
			}

			targets = append(targets, target)
			contexts[target.Context] = true
		}
	}

	return targets, nil
}

func logTargetReferences(org *Inventory) (map[string]Resource, map[string]Connection) {
	resources := make(map[string]Resource, len(org.Resources))
	connections := make(map[string]Connection, len(org.Connections))

	for _, resource := range org.Resources {
		resources[resource.Ref()] = resource
	}

	for _, connection := range org.Connections {
		connections[connection.ID] = connection
	}

	return resources, connections
}

func logBindingMatches(binding LogBinding, organization string, selection LogSelection) bool {
	context := binding.ContextRef
	if selection.Context != "" && context != selection.Context {
		return false
	}

	if selection.Project != "" && !strings.HasPrefix(context, organization+"/"+selection.Project+"/") {
		return false
	}

	if selection.Environment != "" && !strings.HasSuffix(context, "/"+selection.Environment) {
		return false
	}

	return hasOperation(binding.Actions, "logs", selection.Action)
}

func buildLogTarget(org *Inventory, binding LogBinding, source LogSource, resource Resource, connection Connection, action string) (LogTarget, error) {
	if source.Kind != "filesystem" {
		return LogTarget{}, fmt.Errorf("logs %s do provider %q requerem adapter com capability %q; indisponível",
			source.Kind, resource.Provider, action)
	}

	switch connection.Transport {
	case "ssh", "sftp", "ftp", "ftps":
	default:
		return LogTarget{}, fmt.Errorf("transporte %q não suporta leitura de arquivos", connection.Transport)
	}

	profile, ok := org.LogProfiles[binding.ID]
	if !ok {
		return LogTarget{}, fmt.Errorf("perfil efetivo ausente no log binding %s", binding.ID)
	}

	return LogTarget{
		Context: binding.ContextRef, BindingID: binding.ID,
		Resource: resource, Connection: connection,
		Roots: append([]string(nil), source.Roots...), Profile: profile,
	}, nil
}

func logResourceMatches(query string, resource Resource, connection Connection) bool {
	return query == resource.ID || query == resource.Ref() ||
		query == resource.Spec.Hostname || query == connection.ID ||
		query == connection.Endpoint.Host
}
