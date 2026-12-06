package v5

import "encoding/json"

// resolveHealth calculates the effective timeout. Platform readiness and HTTP
// reachability are distinct operations; this phase never contacts providers.
func (i *Inventory) resolveHealth(idx *indexes, binding HealthBinding) error {
	at := "health-binding/" + binding.ID

	explicit, err := i.configuredHealthTimeout(idx, binding, at)
	if err != nil {
		return err
	}

	const defaultTimeoutMs int64 = 5000

	effective := HealthPolicy{TimeoutMs: defaultTimeoutMs}
	if explicit != nil {
		effective.TimeoutMs = *explicit
	}

	if err := i.applyHealthPolicies(idx, binding, at, explicit, &effective); err != nil {
		return err
	}

	if err := i.checkPolicy(idx, policyRequest{kind: "health", context: binding.ContextRef, binding: at, resource: binding.TargetRef, actions: []string{"check"}}); err != nil {
		return err
	}

	i.HealthPolicies[binding.ID] = effective

	return nil
}

func (i *Inventory) configuredHealthTimeout(idx *indexes, binding HealthBinding, at string) (*int64, error) {
	explicit, err := healthPresetTimeout(idx, binding.PresetRef, at)
	if err != nil {
		return nil, err
	}

	if i.Manifest.Defaults.Health.TimeoutMs != nil {
		explicit = i.Manifest.Defaults.Health.TimeoutMs
	}

	if binding.ContextRef != "" {
		ctx := idx.contexts[binding.ContextRef]
		for _, params := range []HealthParams{
			idx.projects[ctx.ProjectRef].Defaults.Health,
			idx.environments[ctx.EnvironmentRef].Defaults.Health,
			ctx.Defaults.Health,
		} {
			if params.TimeoutMs != nil {
				explicit = params.TimeoutMs
			}
		}
	}

	if binding.Check.TimeoutMs != nil && binding.Settings.TimeoutMs != nil {
		return nil, invalid("semantic", "duplicate_parameter", at, "timeout_ms repetido em check e settings")
	}

	if binding.Check.TimeoutMs != nil {
		explicit = binding.Check.TimeoutMs
	}

	if binding.Settings.TimeoutMs != nil {
		explicit = binding.Settings.TimeoutMs
	}

	return explicit, nil
}

func healthPresetTimeout(idx *indexes, ref, at string) (*int64, error) {
	if ref == "" {
		return nil, nil
	}

	preset, err := idx.preset(ref, "health", at)
	if err != nil {
		return nil, err
	}

	var params HealthParams
	if err := json.Unmarshal(preset.Params, &params); err != nil {
		return nil, invalid("semantic", "preset_params", at, "preset de health inválido")
	}

	return params.TimeoutMs, nil
}

func (i *Inventory) applyHealthPolicies(idx *indexes, binding HealthBinding, at string, explicit *int64, effective *HealthPolicy) error {
	for _, policy := range i.Policies {
		if policy.Kind != "health" && policy.Kind != "access" {
			continue
		}

		if !policyApplies(idx, policy, binding.ContextRef, at, binding.TargetRef) {
			continue
		}

		if max := policy.Rules.MaxTimeoutMs; max != nil && effective.TimeoutMs > *max {
			if explicit != nil {
				return invalid("policy", "health_timeout", at, "timeout_ms excede a política "+policy.ID)
			}

			effective.TimeoutMs = *max
		}

		if required := policy.Rules.RequireAudit; required != nil && *required {
			effective.RequireAudit = true
		}
	}

	return nil
}
