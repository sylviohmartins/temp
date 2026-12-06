package shared

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"charm.land/huh/v2"

	v5 "dex/internal/shared/inventory/v5"
)

type planSelection struct {
	action          string
	interactive     bool
	ask             selectionPrompt
	remoteHost      string
	remoteDirectory string
}

// resolvePlan selects only contexts with a declared binding for this operation.
// The prompt never presents contexts merely because a server happens to exist.
func (s *Selection) resolvePlan(catalog map[string]*v5.Inventory, request planSelection) (LogPlan, error) {
	action, interactive, ask := request.action, request.interactive, request.ask
	remoteHost, remoteDirectory := request.remoteHost, request.remoteDirectory
	candidates := logContextCandidates(catalog, action)

	selectedOrganization := ""

	if interactive && s.Context == "" {
		var err error

		selectedOrganization, err = s.promptLogContext(candidates, action, ask)
		if err != nil {
			return LogPlan{}, err
		}
	}

	if s.Project == "" && s.Context == "" {
		return LogPlan{}, errors.New("informe --project ou selecione o projeto interativamente")
	}

	if s.Context == "" && s.Env == "" && s.Server == "" {
		return LogPlan{}, errors.New("informe --env ou --server para localizar a origem de logs")
	}

	plan, err := PlanLogs(catalog, v5.LogSelection{
		Context: s.Context, Organization: selectedOrganization, Project: s.Project,
		Environment: s.Env, Resource: s.Server, Action: action,
	}, remoteHost, remoteDirectory)
	if err != nil {
		return LogPlan{}, err
	}

	s.Context = plan.Context.Name

	return plan, nil
}

func logContextCandidates(catalog map[string]*v5.Inventory, action string) []v5.ContextView {
	contexts := v5.ListContexts(catalog)
	allowedContexts := make(map[string]bool)

	for _, orgInventory := range catalog {
		for _, binding := range orgInventory.Logs {
			for _, bindingAction := range binding.Actions {
				if bindingAction == action {
					allowedContexts[binding.ContextRef] = true
				}
			}
		}
	}

	candidates := make([]v5.ContextView, 0, len(contexts))
	for _, context := range contexts {
		if allowedContexts[context.Name] {
			candidates = append(candidates, context)
		}
	}

	return candidates
}

func (s *Selection) promptLogContext(candidates []v5.ContextView, action string, ask selectionPrompt) (string, error) {
	selectedOrganization := ""

	if s.Project == "" {
		var err error

		selectedOrganization, err = s.promptLogProject(candidates, ask)
		if err != nil {
			return "", err
		}
	}

	if s.Env == "" && s.Server == "" {
		if err := s.promptLogEnvironment(candidates, selectedOrganization, action, ask); err != nil {
			return "", err
		}
	} else if selectedOrganization != "" && s.Env != "" {
		s.Context = selectedOrganization + "/" + s.Project + "/" + s.Env
	}

	return selectedOrganization, nil
}

func (s *Selection) promptLogProject(candidates []v5.ContextView, ask selectionPrompt) (string, error) {
	projects := make(map[string]bool)

	var opts []huh.Option[string]

	for _, candidate := range candidates {
		key := candidate.Organization + "/" + candidate.Project
		if !projects[key] {
			projects[key] = true
			opts = append(opts, huh.NewOption(key, key))
		}
	}

	sort.Slice(opts, func(a, b int) bool { return opts[a].Value < opts[b].Value })

	if len(opts) == 0 {
		return "", errors.New("nenhum projeto com vínculo de logs para a operação")
	}

	var selectedProject string
	if err := ask("Projeto", opts, &selectedProject); err != nil {
		return "", err
	}

	organization, project, _ := strings.Cut(selectedProject, "/")
	s.Project = project

	return organization, nil
}

func (s *Selection) promptLogEnvironment(candidates []v5.ContextView, organization, action string, ask selectionPrompt) error {
	var opts []huh.Option[string]

	for _, candidate := range candidates {
		if candidate.Project != s.Project || (organization != "" && candidate.Organization != organization) {
			continue
		}

		opts = append(opts, huh.NewOption(candidate.Organization+" / "+candidate.Environment, candidate.Name))
	}

	if len(opts) == 0 {
		return fmt.Errorf("projeto %q não possui contextos com logs %s", s.Project, action)
	}

	var selectedContext string
	if err := ask("Ambiente", opts, &selectedContext); err != nil {
		return err
	}

	s.Context = selectedContext
	for _, candidate := range candidates {
		if candidate.Name == selectedContext {
			s.Env = candidate.Environment
			break
		}
	}

	return nil
}
