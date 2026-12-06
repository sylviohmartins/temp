package v5

import (
	"sort"
)

// ContextView is a read-only, provider-independent projection of a validated
// project/environment association. A resource only appears when an operational
// binding links it to this context; projects never require a fictitious server.
type ContextView struct {
	Name               string   `json:"name"`
	Label              string   `json:"label,omitempty"`
	Organization       string   `json:"organization"`
	Project            string   `json:"project"`
	Environment        string   `json:"environment"`
	Tier               string   `json:"tier"`
	LogBindings        int      `json:"log_bindings"`
	DeploymentBindings int      `json:"deployment_bindings"`
	HealthBindings     int      `json:"health_bindings"`
	MonitoringBindings int      `json:"monitoring_bindings"`
	TransferBindings   int      `json:"transfer_bindings"`
	Resources          []string `json:"resources"`
}

func (v ContextView) BindingCount() int {
	return v.LogBindings + v.DeploymentBindings + v.HealthBindings +
		v.MonitoringBindings + v.TransferBindings
}

// ListContexts returns all contexts across organizations in a deterministic order.
// This is a presentation projection, not an alternative YAML schema.
func ListContexts(catalog map[string]*Inventory) []ContextView {
	result := make([]ContextView, 0)
	for org, inv := range catalog {
		tiers := make(map[string]string, len(inv.Environments))
		for _, env := range inv.Environments {
			tiers[env.ID] = env.Tier
		}

		for _, ctx := range inv.Contexts {
			result = append(result, projectContext(inv, org, ctx, tiers[ctx.EnvironmentRef]))
		}
	}

	sort.Slice(result, func(a, b int) bool { return result[a].Name < result[b].Name })

	return result
}

// FindContext returns only declared project/environment associations.
func FindContext(catalog map[string]*Inventory, name string) (ContextView, bool) {
	for _, item := range ListContexts(catalog) {
		if item.Name == name {
			return item, true
		}
	}

	return ContextView{}, false
}

func projectContext(inv *Inventory, org string, ctx Context, tier string) ContextView {
	name := org + "/" + ctx.ProjectRef + "/" + ctx.EnvironmentRef
	item := ContextView{
		Name: name, Label: ctx.Label, Organization: org,
		Project: ctx.ProjectRef, Environment: ctx.EnvironmentRef,
		Tier: tier, Resources: []string{},
	}
	resources := make(map[string]bool)
	add := func(ref string) {
		if ref != "" {
			resources[ref] = true
		}
	}

	item.LogBindings = projectContextLogs(inv, name, add)
	projectContextBindings(inv, &item, add)

	for ref := range resources {
		item.Resources = append(item.Resources, ref)
	}

	sort.Strings(item.Resources)

	return item
}

func projectContextLogs(inv *Inventory, name string, add func(string)) int {
	count := 0

	for _, binding := range inv.Logs {
		if binding.ContextRef != name {
			continue
		}

		count++

		for _, source := range binding.Sources {
			add(source.ResourceRef)
			add(source.MonitorTargetRef)
		}
	}

	return count
}

func projectContextBindings(inv *Inventory, item *ContextView, add func(string)) {
	for _, binding := range inv.Deployments {
		if binding.ContextRef == item.Name {
			item.DeploymentBindings++

			add(binding.TargetRef)
		}
	}

	for _, binding := range inv.Health {
		if binding.ContextRef == item.Name {
			item.HealthBindings++

			add(binding.TargetRef)
		}
	}

	for _, binding := range inv.Monitoring {
		if binding.ContextRef == item.Name {
			item.MonitoringBindings++

			add(binding.MonitorTargetRef)
			add(binding.ServiceResourceRef)
		}
	}

	for _, binding := range inv.Transfers {
		if binding.Scope.Kind == "context" && binding.Scope.ContextRef == item.Name {
			item.TransferBindings++

			add(binding.Source.ResourceRef)
			add(binding.Destination.ResourceRef)
		}
	}
}
