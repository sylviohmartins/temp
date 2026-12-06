package shared

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"dex/internal/shared/inventory"
	v5 "dex/internal/shared/inventory/v5"
)

// LogPlan is the operational read plan compiled from validated v5 bindings.
// Source values are transport-facing contracts for the SSH/FTP collectors;
// they neither load YAML nor provide compatibility with older schemas.
type LogPlan struct {
	Context     inventory.Context
	Sources     []inventory.Source
	Targets     []v5.LogTarget
	Destination *inventory.Source
	Policy      v5.TransferPolicy
}

// PlanLogs derives the same selected sources for list/get from the semantic
// inventory. All read paths come from log bindings, never from host metadata.
// Remote publication requires an explicit matching transfer binding per source.
func PlanLogs(
	catalog map[string]*v5.Inventory, selection v5.LogSelection,
	remoteHost, remoteDirectory string,
) (LogPlan, error) {
	targets, err := v5.ResolveLogTargets(catalog, selection)
	if err != nil {
		return LogPlan{}, err
	}

	selected, policy, err := logPlanContext(catalog, targets[0].Context)
	if err != nil {
		return LogPlan{}, err
	}

	if err := populateLogPlanSources(&selected, targets); err != nil {
		return LogPlan{}, err
	}

	plan := LogPlan{Context: selected, Sources: selected.Sources, Targets: targets, Policy: policy}
	if remoteHost == "" {
		return plan, nil
	}

	return planRemotePublication(catalog, plan, remoteHost, remoteDirectory)
}

func logPlanContext(catalog map[string]*v5.Inventory, context string) (inventory.Context, v5.TransferPolicy, error) {
	org, project, environment, ok := splitContextID(context)
	if !ok {
		return inventory.Context{}, v5.TransferPolicy{}, fmt.Errorf("contexto v5 inválido: %s", context)
	}

	inv, exists := catalog[org]
	if !exists {
		return inventory.Context{}, v5.TransferPolicy{}, fmt.Errorf("organização não encontrada: %s", org)
	}

	policy, exists := inv.TransferPolicies[context]
	if !exists {
		return inventory.Context{}, v5.TransferPolicy{}, fmt.Errorf("política de transferência ausente para %s", context)
	}

	selected := inventory.Context{
		Name: context, Organization: org, Project: project, Environment: environment,
		Transfer: inventory.TransferPolicy{
			MinFreeGiB:    int(policy.MinFreeGiB),
			MaxBatchBytes: policy.MaxBatchBytes, Mode: policy.Mode,
		},
	}

	return selected, policy, nil
}

func populateLogPlanSources(selected *inventory.Context, targets []v5.LogTarget) error {
	seen := make(map[string]int)

	for _, target := range targets {
		source, err := toFilesystemSource(target, selected.Organization, selected.Environment)
		if err != nil {
			return err
		}

		profile := &inventory.LogProfile{Format: target.Profile.Format,
			Timezone: target.Profile.Timezone, JVMRegex: target.Profile.JVMRegex,
			AppPrefixes: append([]string(nil), target.Profile.AppPrefixes...)}
		if selected.Logs != nil && !reflect.DeepEqual(*selected.Logs, *profile) {
			// A coleta existente classifica um contexto por um único perfil.
			// Nunca aplicar o perfil de um binding sobre outro silenciosamente.
			return errors.New("contexto possui perfis de logs distintos; requer executor v5 por origem")
		}

		selected.Logs = profile
		if index, duplicate := seen[source.Name]; duplicate {
			if err := mergeLogPlanSource(&selected.Sources[index], source); err != nil {
				return err
			}

			continue
		}

		seen[source.Name] = len(selected.Sources)
		selected.Sources = append(selected.Sources, source)
	}

	sort.Slice(selected.Sources, func(a, b int) bool { return selected.Sources[a].Name < selected.Sources[b].Name })

	return nil
}

func mergeLogPlanSource(previous *inventory.Source, source inventory.Source) error {
	if previous.Address != source.Address || previous.Port != source.Port ||
		previous.Protocol != source.Protocol || !reflect.DeepEqual(previous.Auth, source.Auth) ||
		previous.AllowInsecure != source.AllowInsecure {
		return fmt.Errorf("recurso %s usa conexões diferentes; informe uma seleção específica", source.Name)
	}

	for _, root := range source.Paths {
		if !containsRoot(previous.Paths, root) {
			previous.Paths = append(previous.Paths, root)
		}
	}

	sort.Strings(previous.Paths)

	return nil
}

func planRemotePublication(catalog map[string]*v5.Inventory, plan LogPlan, remoteHost, remoteDirectory string) (LogPlan, error) {
	destination, err := v5.ResolveLogTransferDestination(catalog, plan.Targets, remoteHost, remoteDirectory)
	if err != nil {
		return LogPlan{}, err
	}

	// Transport-only targets receive a write-only scope, never the source's
	// read roots, even when both endpoints resolve to one physical host.
	publish := inventory.Source{
		Organization: plan.Context.Organization, Name: destination.Resource.ID, Label: destination.Resource.Label,
		Hostname: destination.Resource.Spec.Hostname,
		Address:  destination.Connection.Endpoint.Host, Port: destination.Connection.Endpoint.Port,
		Protocol: destination.Connection.Transport, Environment: plan.Context.Environment,
		Access:       &inventory.Access{Read: false, Write: true},
		PublishPaths: append([]string(nil), destination.PublishRoots...),
		Paths:        append([]string(nil), destination.PublishRoots...),
	}

	publish.Auth, err = toFilesystemAuth(destination.Connection.Auth)
	if err != nil {
		return LogPlan{}, err
	}

	plan.Destination = &publish
	// O destino já foi validado contra todas as políticas do contexto.
	// Preserve também os limites conservadores da coleta local no plano remoto.
	plan.Policy = strongerTransferPolicy(plan.Policy, destination.Policy)

	return plan, nil
}

func toFilesystemSource(target v5.LogTarget, org, environment string) (inventory.Source, error) {
	if len(target.Roots) == 0 {
		return inventory.Source{}, fmt.Errorf("servidor %s não possui caminhos de logs configurados", target.Resource.ID)
	}

	conn := target.Connection

	auth, err := toFilesystemAuth(conn.Auth)
	if err != nil {
		return inventory.Source{}, fmt.Errorf("conexão %s: %w", conn.ID, err)
	}

	if conn.Endpoint.Host == "" || conn.Endpoint.Port <= 0 {
		return inventory.Source{}, fmt.Errorf("conexão %s não possui endpoint de arquivos completo", conn.ID)
	}

	if target.Profile.Format != "was" && target.Profile.Format != "generic" {
		return inventory.Source{}, fmt.Errorf("perfil de logs do vínculo %s não é suportado pelo coletor", target.BindingID)
	}

	hostname := target.Resource.Spec.Hostname
	if hostname == conn.Endpoint.Host {
		// Avoid duplicating the same identity in the destination folder.
		hostname = ""
	}

	return inventory.Source{
		Name: target.Resource.ID, Label: target.Resource.Label,
		Organization: org, Environment: environment, Hostname: hostname,
		Address: conn.Endpoint.Host, Port: conn.Endpoint.Port,
		Protocol: conn.Transport, Kind: target.Profile.Format, AllowInsecure: conn.AllowInsecure,
		Paths: append([]string(nil), target.Roots...), Auth: auth,
		Access: &inventory.Access{Read: true, Write: false},
	}, nil
}

func toFilesystemAuth(auth v5.Auth) (*inventory.AuthProfile, error) {
	switch auth.Method {
	case "ssh-agent":
		if auth.User == "" {
			return nil, errors.New("ssh-agent exige usuário")
		}
	case "ssh-key":
		if auth.User == "" || auth.KeyFile == "" {
			return nil, errors.New("ssh-key exige usuário e key_file")
		}
	case "password":
		if auth.User == "" || auth.Ref == "" {
			return nil, errors.New("password exige usuário e referência segura")
		}
	default:
		return nil, fmt.Errorf("método de autenticação %q não suportado pelo adaptador de arquivos", auth.Method)
	}

	return &inventory.AuthProfile{
		Method: auth.Method, User: auth.User, Ref: auth.Ref, Key: auth.KeyFile,
	}, nil
}

func splitContextID(name string) (org, project, environment string, valid bool) {
	parts := strings.Split(name, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", false
	}

	return parts[0], parts[1], parts[2], true
}

func containsRoot(roots []string, root string) bool {
	for _, value := range roots {
		if value == root {
			return true
		}
	}

	return false
}

func strongerTransferPolicy(base, requested v5.TransferPolicy) v5.TransferPolicy {
	if requested.MinFreeGiB > base.MinFreeGiB {
		base.MinFreeGiB = requested.MinFreeGiB
	}

	if requested.MaxBatchBytes < base.MaxBatchBytes {
		base.MaxBatchBytes = requested.MaxBatchBytes
	}

	base.RequireConfirmation = base.RequireConfirmation || requested.RequireConfirmation
	base.RequireAudit = base.RequireAudit || requested.RequireAudit
	base.Mode = requested.Mode

	return base
}
