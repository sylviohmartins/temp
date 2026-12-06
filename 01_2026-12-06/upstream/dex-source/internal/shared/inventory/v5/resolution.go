package v5

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"
)

// policyRequest identifies one authorized action scope without positional arguments.
type policyRequest struct {
	kind, context, binding, resource string
	actions, roots                   []string
	rootKind                         string
}

func mergeLog(base, other LogParams) LogParams {
	if other.Format != "" {
		base.Format = other.Format
	}

	if other.Timezone != "" {
		base.Timezone = other.Timezone
	}

	if other.JVMRegex != "" {
		base.JVMRegex = other.JVMRegex
	}

	if other.AppPrefixes != nil {
		base.AppPrefixes = append([]string(nil), other.AppPrefixes...)
	}

	return base
}

func logCollision(a, b LogParams) bool {
	return (a.Format != "" && b.Format != "") || (a.Timezone != "" && b.Timezone != "") ||
		(a.JVMRegex != "" && b.JVMRegex != "") || (a.AppPrefixes != nil && b.AppPrefixes != nil)
}

func mergeTransfer(base, override TransferParams) TransferParams {
	if override.MinFreeGiB != nil {
		base.MinFreeGiB = override.MinFreeGiB
	}

	if override.MaxBatchBytes != nil {
		base.MaxBatchBytes = override.MaxBatchBytes
	}

	if override.Mode != nil {
		base.Mode = override.Mode
	}

	return base
}

func (i *Inventory) resolve(idx *indexes) error {
	if err := i.resolveLogs(idx); err != nil {
		return err
	}

	if err := i.resolveContextTransfers(idx); err != nil {
		return err
	}

	if err := i.resolveTransfers(idx); err != nil {
		return err
	}

	if err := i.resolveDeployments(idx); err != nil {
		return err
	}

	if err := i.resolveHealthBindings(idx); err != nil {
		return err
	}

	if err := i.resolveReleases(idx); err != nil {
		return err
	}

	return nil
}

func (i *Inventory) resolveLogs(idx *indexes) error {
	for _, b := range i.Logs {
		if len(b.Sources) == 0 || b.Sources[0].Kind != "filesystem" {
			continue
		}

		if err := i.resolveLogBinding(idx, b); err != nil {
			return err
		}
	}

	return nil
}

func (i *Inventory) resolveLogBinding(idx *indexes, b LogBinding) error {
	at := "log-binding/" + b.ID

	var effective LogParams

	if b.PresetRef != "" {
		p, err := idx.preset(b.PresetRef, "logs", at)
		if err != nil {
			return err
		}

		if err := json.Unmarshal(p.Params, &effective); err != nil {
			return invalid("semantic", "preset_params", at, "preset de logs inválido")
		}
	}

	c := idx.contexts[b.ContextRef]
	effective = mergeLog(effective, i.Manifest.Defaults.Logs)
	effective = mergeLog(effective, idx.projects[c.ProjectRef].Defaults.Logs)
	effective = mergeLog(effective, idx.environments[c.EnvironmentRef].Defaults.Logs)
	effective = mergeLog(effective, c.Defaults.Logs)

	if logCollision(b.Profile, b.Settings) {
		return invalid("semantic", "duplicate_parameter", at, "parâmetro de logs repetido em profile e settings")
	}

	effective = mergeLog(effective, b.Profile)

	effective = mergeLog(effective, b.Settings)
	if err := validateEffectiveLogProfile(effective, at); err != nil {
		return err
	}

	for _, s := range b.Sources {
		if err := i.checkPolicy(idx, policyRequest{kind: "logs", context: b.ContextRef, binding: "log-binding/" + b.ID, resource: s.ResourceRef, actions: b.Actions, roots: s.Roots, rootKind: "read"}); err != nil {
			return err
		}
	}

	i.LogProfiles[b.ID] = effective

	return nil
}

func validateEffectiveLogProfile(effective LogParams, at string) error {
	switch effective.Format {
	case "was":
		if len(effective.AppPrefixes) == 0 || effective.JVMRegex == "" {
			return invalid("semantic", "log_profile", at, "perfil efetivo WAS incompleto")
		}

		if _, err := regexp.Compile(effective.JVMRegex); err != nil {
			return invalid("semantic", "log_regex", at, "jvm_regex não é uma expressão RE2 válida")
		}
	case "generic":
		if len(effective.AppPrefixes) != 0 || effective.JVMRegex != "" {
			return invalid("semantic", "log_profile", at, "perfil generic não aceita parâmetros exclusivos de WAS")
		}
	default:
		return invalid("semantic", "log_profile", at, "perfil de logs não suportado")
	}

	if effective.Timezone != "" {
		if _, err := time.LoadLocation(effective.Timezone); err != nil {
			return invalid("semantic", "timezone", at, "timezone IANA inválido")
		}
	}

	return nil
}

func (i *Inventory) resolveContextTransfers(idx *indexes) error {
	for _, c := range i.Contexts {
		ref := i.Manifest.Organization.ID + "/" + c.ProjectRef + "/" + c.EnvironmentRef
		transfer := mergeTransfer(TransferParams{}, i.Manifest.Defaults.Transfer)
		transfer = mergeTransfer(transfer, idx.projects[c.ProjectRef].Defaults.Transfer)
		transfer = mergeTransfer(transfer, idx.environments[c.EnvironmentRef].Defaults.Transfer)
		transfer = mergeTransfer(transfer, c.Defaults.Transfer)

		resolved, err := i.effectiveTransfer(idx, ref, "", nil, transfer)
		if err != nil {
			return err
		}

		i.TransferPolicies[ref] = resolved
	}

	return nil
}

func (i *Inventory) resolveTransfers(idx *indexes) error {
	for _, b := range i.Transfers {
		resolved, err := i.resolveTransferBinding(idx, b, b.Scope.ContextRef)
		if err != nil {
			return err
		}

		i.TransferPolicies["transfer-binding/"+b.ID] = resolved
	}

	return nil
}

func (i *Inventory) resolveDeployments(idx *indexes) error {
	for _, b := range i.Deployments {
		if err := i.checkPolicy(idx, policyRequest{kind: "deployments", context: b.ContextRef, binding: "deployment-binding/" + b.ID, resource: b.TargetRef, actions: b.Actions}); err != nil {
			return err
		}
	}

	return nil
}

func (i *Inventory) resolveHealthBindings(idx *indexes) error {
	for _, b := range i.Health {
		if err := i.resolveHealth(idx, b); err != nil {
			return err
		}
	}

	return nil
}

func (i *Inventory) resolveReleases(idx *indexes) error {
	for _, b := range i.Releases {
		if err := i.checkReleasePolicies(b); err != nil {
			return err
		}
	}

	return nil
}

func (i *Inventory) checkReleasePolicies(b ReleaseBinding) error {
	for _, p := range i.Policies {
		if (p.Kind != "release" && p.Kind != "access") || !scopeMatchesProject(p.Scope, b.ProjectRef) {
			continue
		}

		for _, action := range b.Actions {
			if hasOperation(p.Rules.DeniedOperations, "release", action) ||
				p.Rules.AllowedOperations != nil && !hasOperation(p.Rules.AllowedOperations, "release", action) {
				return invalid("policy", "operation_denied", "release-binding/"+b.ID, "ação não autorizada pela política "+p.ID)
			}
		}
	}

	return nil
}

// resolveTransferBinding calcula parâmetros e restrições no escopo da operação.
// Vínculos organizacionais são validados sem contexto no carregamento e
// reavaliados com o contexto efetivo antes de autorizar publicação remota.
func (i *Inventory) resolveTransferBinding(idx *indexes, b TransferBinding, ctx string) (TransferPolicy, error) {
	at := "transfer-binding/" + b.ID

	var configured TransferParams

	if b.PresetRef != "" {
		p, err := idx.preset(b.PresetRef, "transfer", at)
		if err != nil {
			return TransferPolicy{}, err
		}

		if err := json.Unmarshal(p.Params, &configured); err != nil {
			return TransferPolicy{}, invalid("semantic", "preset_params", at, "preset de transferência inválido")
		}
	}

	configured = mergeTransfer(configured, i.Manifest.Defaults.Transfer)

	if ctx != "" {
		c := idx.contexts[ctx]
		configured = mergeTransfer(configured, idx.projects[c.ProjectRef].Defaults.Transfer)
		configured = mergeTransfer(configured, idx.environments[c.EnvironmentRef].Defaults.Transfer)
		configured = mergeTransfer(configured, c.Defaults.Transfer)
	}

	configured = mergeTransfer(configured, b.Settings)

	resolved, err := i.effectiveTransfer(idx, ctx, at, []string{b.Source.ResourceRef, b.Destination.ResourceRef}, configured)
	if err != nil {
		return TransferPolicy{}, err
	}

	if err := i.checkPolicy(idx, policyRequest{kind: "transfer", context: ctx, binding: at, resource: b.Source.ResourceRef, actions: []string{"copy"}, roots: b.Source.ReadRoots, rootKind: "read"}); err != nil {
		return TransferPolicy{}, err
	}

	if err = i.checkPolicy(idx, policyRequest{kind: "transfer", context: ctx, binding: at, resource: b.Destination.ResourceRef, actions: []string{"copy"}, roots: b.Destination.PublishRoots, rootKind: "publish"}); err != nil {
		return TransferPolicy{}, err
	}

	return resolved, nil
}

// hasOperation compara ações curtas e capabilities qualificadas sem cruzar domínios.
func hasOperation(ops []string, domain, action string) bool {
	if domain == "deployments" {
		// O tipo da política é plural; a capability usa o domínio singular.
		domain = "deployment"
	}

	qualified := domain + "." + action
	for _, candidate := range ops {
		if candidate == action || candidate == qualified {
			return true
		}
	}

	return false
}
func scopeMatchesProject(scope Scope, project string) bool {
	return scope.Kind == "organization" || (scope.Kind == "project" && scope.Ref == project)
}

func policyApplies(idx *indexes, p Policy, context, binding, resource string) bool {
	switch p.Scope.Kind {
	case "organization":
		return true
	case "context":
		return context != "" && p.Scope.Ref == context
	case "binding":
		return binding != "" && p.Scope.Ref == binding
	case "resource":
		return resource != "" && p.Scope.Ref == resource
	case "project":
		return context != "" && idx.contexts[context].ProjectRef == p.Scope.Ref
	case "environment":
		return context != "" && idx.contexts[context].EnvironmentRef == p.Scope.Ref
	}

	return false
}

func (i *Inventory) checkPolicy(idx *indexes, request policyRequest) error {
	for _, p := range i.Policies {
		if p.Kind != request.kind && p.Kind != "access" {
			continue
		}

		if !policyApplies(idx, p, request.context, request.binding, request.resource) {
			continue
		}

		at := request.binding
		if at == "" {
			at = request.resource
		}

		if err := checkPolicyActions(p, request, at); err != nil {
			return err
		}

		if err := checkPolicyTarget(p, request.resource, at); err != nil {
			return err
		}

		if err := checkPolicyRoots(p, request, at); err != nil {
			return err
		}
	}

	return nil
}

func checkPolicyActions(p Policy, request policyRequest, at string) error {
	for _, action := range request.actions {
		if hasOperation(p.Rules.DeniedOperations, request.kind, action) {
			return invalid("policy", "operation_denied", at, "operação negada pela política "+p.ID)
		}

		if p.Rules.AllowedOperations != nil && !hasOperation(p.Rules.AllowedOperations, request.kind, action) {
			return invalid("policy", "operation_denied", at, "operação fora das ações autorizadas")
		}
	}

	return nil
}

func checkPolicyTarget(p Policy, resource, at string) error {
	if len(p.Rules.AllowedTargets) == 0 {
		return nil
	}

	for _, ref := range p.Rules.AllowedTargets {
		if ref == resource {
			return nil
		}
	}

	return invalid("policy", "target_denied", at, "recurso fora dos alvos autorizados")
}

func checkPolicyRoots(p Policy, request policyRequest, at string) error {
	var limits []string

	switch request.rootKind {
	case "read":
		limits = p.Rules.ReadRoots
	case "publish":
		limits = p.Rules.PublishRoots
	}

	if len(limits) == 0 {
		return nil
	}

	for _, root := range request.roots {
		if !allowedPolicyRoot(limits, root) {
			return invalid("policy", "path_denied", at, "caminho fora das raízes autorizadas")
		}
	}

	return nil
}

func allowedPolicyRoot(limits []string, root string) bool {
	for _, allowed := range limits {
		if insideRoot(allowed, root) {
			return true
		}
	}

	return false
}

func (i *Inventory) effectiveTransfer(idx *indexes, context, binding string, resources []string, configured TransferParams) (TransferPolicy, error) {
	effective := configuredTransferPolicy(configured)

	var mandatoryMode string

	for _, p := range i.Policies {
		if p.Kind != "transfer" && p.Kind != "access" {
			continue
		}

		if !transferPolicyApplies(idx, p, context, binding, resources) {
			continue
		}

		at := context
		if binding != "" {
			at = binding
		}

		if err := applyTransferLimits(&effective, configured, p, at); err != nil {
			return TransferPolicy{}, err
		}

		if err := applyTransferMode(&effective, configured, p, at, &mandatoryMode); err != nil {
			return TransferPolicy{}, err
		}

		applyTransferObligations(&effective, p)
	}

	return effective, nil
}

func configuredTransferPolicy(configured TransferParams) TransferPolicy {
	// Compiled defaults are conservative. Explicit values are never silently
	// lowered when a policy supplies a smaller ceiling.
	effective := TransferPolicy{MinFreeGiB: 5, MaxBatchBytes: 1 << 30, Mode: "staged"}
	if configured.MinFreeGiB != nil {
		effective.MinFreeGiB = *configured.MinFreeGiB
	}

	if configured.MaxBatchBytes != nil {
		effective.MaxBatchBytes = *configured.MaxBatchBytes
	}

	if configured.Mode != nil {
		effective.Mode = *configured.Mode
	}

	return effective
}

func transferPolicyApplies(idx *indexes, p Policy, context, binding string, resources []string) bool {
	if policyApplies(idx, p, context, binding, "") {
		return true
	}

	for _, resource := range resources {
		if policyApplies(idx, p, context, binding, resource) {
			return true
		}
	}

	return false
}

func applyTransferLimits(effective *TransferPolicy, configured TransferParams, p Policy, at string) error {
	r := p.Rules
	if r.MinFreeGiB != nil && effective.MinFreeGiB < *r.MinFreeGiB {
		effective.MinFreeGiB = *r.MinFreeGiB
	}

	if r.MaxBatchBytes != nil && effective.MaxBatchBytes > *r.MaxBatchBytes {
		if configured.MaxBatchBytes != nil {
			return invalid("policy", "batch_limit", at, fmt.Sprintf("max_batch_bytes excede o limite da política %s", p.ID))
		}

		effective.MaxBatchBytes = *r.MaxBatchBytes
	}

	return nil
}

func applyTransferMode(effective *TransferPolicy, configured TransferParams, p Policy, at string, mandatoryMode *string) error {
	if p.Rules.Mode == nil {
		return nil
	}

	mode := *p.Rules.Mode
	if *mandatoryMode != "" && *mandatoryMode != mode {
		return invalid("policy", "transfer_mode", at, "políticas de modo incompatíveis")
	}

	*mandatoryMode = mode

	if effective.Mode != mode {
		if configured.Mode != nil {
			return invalid("policy", "transfer_mode", at, "modo incompatível com a política "+p.ID)
		}

		effective.Mode = mode
	}

	return nil
}

func applyTransferObligations(effective *TransferPolicy, p Policy) {
	r := p.Rules
	if r.RequireConfirmation != nil && *r.RequireConfirmation {
		effective.RequireConfirmation = true
	}

	if r.RequireAudit != nil && *r.RequireAudit {
		effective.RequireAudit = true
	}
}
