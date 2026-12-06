package v5

import (
	"errors"
	"fmt"
	"slices"
	"sort"
)

// LogTransferDestination is a destination explicitly authorized for a set of
// log sources. No remote client or secret is opened by this resolver.
type LogTransferDestination struct {
	Context      string
	Resource     Resource
	Connection   Connection
	PublishRoots []string
	Policy       TransferPolicy
	BindingIDs   []string
}

// ResolveLogTransferDestination requires a transfer binding for EVERY selected
// log source. A connection or resource existing in the inventory never grants
// write permission on its own.
func ResolveLogTransferDestination(
	catalog map[string]*Inventory, targets []LogTarget, host, directory string,
) (LogTransferDestination, error) {
	if len(targets) == 0 || host == "" || !validRoot(directory) {
		return LogTransferDestination{}, errors.New("origens e destino absoluto normalizado são obrigatórios")
	}

	context := targets[0].Context
	for _, target := range targets {
		if target.Context != context {
			return LogTransferDestination{}, errors.New("cópia remota não pode atravessar contextos")
		}
	}

	inv, idx, err := resolveLogTransferInventory(catalog, context)
	if err != nil {
		return LogTransferDestination{}, err
	}

	var result LogTransferDestination

	for _, target := range targets {
		candidate, err := inv.resolveLogTransferSource(idx, target, context, host, directory)
		if err != nil {
			return LogTransferDestination{}, err
		}

		if result.Connection.ID == "" {
			result = *candidate
			continue
		}

		result, err = mergeTransferDestinations(result, *candidate, directory)
		if err != nil {
			return LogTransferDestination{}, err
		}
	}

	sort.Strings(result.BindingIDs)

	return result, nil
}

func resolveLogTransferInventory(catalog map[string]*Inventory, context string) (*Inventory, *indexes, error) {
	organization := ""

	if idx := indexSlash(context); idx > 0 {
		organization = context[:idx]
	}

	inv, ok := catalog[organization]
	if !ok || inv.Manifest.Organization.ID != organization {
		return nil, nil, fmt.Errorf("organização %q não encontrada para cópia remota", organization)
	}

	idx, err := inv.index()
	if err != nil {
		return nil, nil, err
	}

	if err := idx.context(context, "transfer"); err != nil {
		return nil, nil, err
	}

	return inv, idx, nil
}

func (i *Inventory) resolveLogTransferSource(idx *indexes, target LogTarget, context, host, directory string) (*LogTransferDestination, error) {
	var candidate *LogTransferDestination

	for _, binding := range i.Transfers {
		if !transferSourceMatches(binding, target, context) {
			continue
		}

		resource := idx.resources[binding.Destination.ResourceRef]

		connection := idx.connections[binding.Destination.ConnectionRef]
		if !transferHostMatches(host, resource, connection) {
			continue
		}

		current, err := i.authorizeLogTransferDestination(idx, binding, context, host, directory, resource, connection)
		if err != nil {
			return nil, err
		}

		if candidate != nil {
			return nil, fmt.Errorf("destino %s possui múltiplos vínculos de transferência para a mesma origem", host)
		}

		candidate = &current
	}

	if candidate == nil {
		return nil, fmt.Errorf("nenhum transfer_binding autoriza copiar %s para %s em %s",
			target.Resource.Ref(), host, context)
	}

	return candidate, nil
}

func transferSourceMatches(binding TransferBinding, target LogTarget, context string) bool {
	if binding.Scope.Kind == "context" && binding.Scope.ContextRef != context {
		return false
	}

	if binding.Scope.Kind != "context" && binding.Scope.Kind != "organization" {
		return false
	}

	if binding.Source.ResourceRef != target.Resource.Ref() ||
		binding.Source.ConnectionRef != target.Connection.ID {
		return false
	}

	return rootsCovered(binding.Source.ReadRoots, target.Roots)
}

func transferHostMatches(host string, resource Resource, connection Connection) bool {
	return host == resource.ID || host == resource.Ref() ||
		host == resource.Spec.Hostname || host == connection.Endpoint.Host
}

func (i *Inventory) authorizeLogTransferDestination(idx *indexes, binding TransferBinding, context, host, directory string, resource Resource, connection Connection) (LogTransferDestination, error) {
	if connection.Transport != "ssh" && connection.Transport != "sftp" {
		return LogTransferDestination{}, fmt.Errorf("destino %s não oferece publicação SSH/SFTP", host)
	}

	if !rootsCovered(binding.Destination.PublishRoots, []string{directory}) {
		return LogTransferDestination{}, fmt.Errorf("destino %s fora das raízes de publicação autorizadas", directory)
	}

	policy, exists := i.TransferPolicies["transfer-binding/"+binding.ID]
	if !exists {
		return LogTransferDestination{}, fmt.Errorf("política efetiva ausente para transferência %s", binding.ID)
	}

	// O vínculo organizacional não tinha contexto na validação inicial.
	// Reaplique parâmetros e políticas antes de conceder autorização.
	if binding.Scope.Kind == "organization" {
		var err error

		policy, err = i.resolveTransferBinding(idx, binding, context)
		if err != nil {
			return LogTransferDestination{}, err
		}
	}

	if policy.Mode != "direct" {
		return LogTransferDestination{}, fmt.Errorf("transferência %s exige modo direct para streaming remoto; política atual: %s", binding.ID, policy.Mode)
	}

	return LogTransferDestination{Context: context, Resource: resource,
		Connection: connection, PublishRoots: append([]string(nil), binding.Destination.PublishRoots...),
		Policy: policy, BindingIDs: []string{binding.ID}}, nil
}

// mergeTransferDestinations consolida autorizações independentes para o mesmo
// destino técnico. Uma composição inválida não disponibiliza permissão parcial.
func mergeTransferDestinations(a, b LogTransferDestination, directory string) (LogTransferDestination, error) {
	if a.Resource.Ref() != b.Resource.Ref() || a.Connection.ID != b.Connection.ID {
		return LogTransferDestination{}, errors.New("origens selecionadas não compartilham o mesmo destino autorizado")
	}

	// Somente raízes comuns que contêm o destino podem ser expostas.
	roots := intersectRoots(a.PublishRoots, b.PublishRoots, directory)
	if len(roots) == 0 {
		return LogTransferDestination{}, errors.New("raízes de publicação dos vínculos são incompatíveis")
	}

	a.PublishRoots = roots
	a.BindingIDs = append(slices.Clone(a.BindingIDs), b.BindingIDs...)
	a.Policy = stricterTransferPolicy(a.Policy, b.Policy)

	return a, nil
}

func rootsCovered(allowed, targets []string) bool {
	for _, target := range targets {
		found := false

		for _, root := range allowed {
			if insideRoot(root, target) {
				found = true
				break
			}
		}

		if !found {
			return false
		}
	}

	return true
}

func intersectRoots(a, b []string, directory string) []string {
	var matching []string

	for _, first := range a {
		for _, second := range b {
			if insideRoot(first, second) && insideRoot(second, directory) {
				matching = append(matching, second)
			} else if insideRoot(second, first) && insideRoot(first, directory) {
				matching = append(matching, first)
			}
		}
	}

	sort.Strings(matching)

	return matching
}

func stricterTransferPolicy(a, b TransferPolicy) TransferPolicy {
	if b.MinFreeGiB > a.MinFreeGiB {
		a.MinFreeGiB = b.MinFreeGiB
	}

	if b.MaxBatchBytes < a.MaxBatchBytes {
		a.MaxBatchBytes = b.MaxBatchBytes
	}

	a.RequireConfirmation = a.RequireConfirmation || b.RequireConfirmation
	a.RequireAudit = a.RequireAudit || b.RequireAudit

	return a
}

func indexSlash(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			return i
		}
	}

	return -1
}
