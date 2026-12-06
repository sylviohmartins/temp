package shared

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"charm.land/huh/v2"

	"dex/internal/commands/logs/shared/testdata/testfixture"
	v5 "dex/internal/shared/inventory/v5"
)

func TestInteractiveSelectionDeduplicatesEnvironments(t *testing.T) {
	// Cenário: LOG-SELECTION-001 — Não duplica opções de ambiente por servidor
	// Dado um projeto com múltiplas origens no mesmo contexto
	// Quando a seleção interativa montar as opções
	// Então deve apresentar cada ambiente uma vez e preservar todas as origens autorizadas

	s := &Selection{Project: "api"}
	calls := 0

	plan, err := resolveSelectionForTest(t, s, selectionCatalog(t), true,
		func(title string, options []huh.Option[string], target *string) error {
			calls++

			if title != "Ambiente" || len(options) != 3 {
				t.Fatalf("cada contexto autorizado deve aparecer uma vez, não cada servidor: %s / %+v", title, options)
			}

			*target = "acme/api/development"

			return nil
		})
	if err != nil || calls != 1 || plan.Context.Name != "acme/api/development" ||
		len(plan.Sources) != 2 || s.Context != plan.Context.Name {
		t.Fatalf("ambiente deve selecionar ambas as origens autorizadas: %+v / %v", plan, err)
	}
}

func TestInteractiveSelectionDeduplicatesProjects(t *testing.T) {
	// Cenário: LOG-SELECTION-002 — Agrupa projetos e ambientes por organização
	// Dado um catálogo de projetos com contextos repetidos
	// Quando a seleção interativa montar projetos e ambientes
	// Então deve preservar organização e projeto sem repetir opções

	s := &Selection{}

	var calls []string

	choose := func(title string, options []huh.Option[string], target *string) error {
		calls = append(calls, title)
		switch title {
		case "Projeto":
			if len(options) != 3 {
				t.Fatalf("projetos devem ser únicos por organização, não por contexto: %+v", options)
			}

			*target = "acme/api"
		case "Ambiente":
			if len(options) != 2 {
				t.Fatalf("ambientes precisam ser filtrados pela organização selecionada: %+v", options)
			}

			*target = "acme/api/production"
		default:
			t.Fatalf("pergunta inesperada: %s", title)
		}

		return nil
	}

	plan, err := resolveSelectionForTest(t, s, selectionCatalog(t), true, choose)
	if err != nil || plan.Context.Name != "acme/api/production" ||
		len(plan.Sources) != 1 || plan.Sources[0].Address != "192.0.2.20" ||
		s.Project != "api" || s.Env != "production" || s.Context != plan.Context.Name ||
		!reflect.DeepEqual(calls, []string{"Projeto", "Ambiente"}) {
		t.Fatalf("seleção deve preservar projeto, organização e ambiente: %+v / %+v / %v", plan, s, err)
	}
}

func TestSelectionWithServerInfersEnvironment(t *testing.T) {
	// Cenário: LOG-SELECTION-003 — Infere ambiente por servidor sem perguntar novamente
	// Dado um servidor conhecido no catálogo v5
	// Quando a seleção interativa resolver o contexto
	// Então deve inferir ambiente dentro da organização selecionada

	s := &Selection{Server: "192.0.2.10"}
	calls := 0

	plan, err := resolveSelectionForTest(t, s, selectionCatalog(t), true,
		func(title string, options []huh.Option[string], target *string) error {
			calls++

			if title != "Projeto" || len(options) != 3 {
				t.Fatalf("--server elimina a pergunta de ambiente e mantém projeto/organização: %s / %+v", title, options)
			}

			*target = "acme/api"

			return nil
		})
	if err != nil || calls != 1 || plan.Context.Environment != "development" ||
		plan.Context.Organization != "acme" || len(plan.Sources) != 1 ||
		plan.Sources[0].Name != "dev-01" || s.Context != "acme/api/development" {
		t.Fatalf("servidor deve inferir ambiente dentro da organização escolhida: %+v / %v", plan, err)
	}
}

func TestSelectionPreservesOrganizationForSharedIP(t *testing.T) {
	// Cenário: LOG-SELECTION-004 — Não troca organização após seleção por IP compartilhado
	// Dado dois recursos de organizações diferentes usando o mesmo IP
	// Quando uma organização for explicitamente selecionada
	// Então deve preservar seu escopo ao resolver o plano

	catalog := selectionCatalog(t)
	// Dois recursos de organizações diferentes usam o mesmo endereço.
	catalog["beta"].Connections[0].Endpoint.Host = "192.0.2.10"
	s := &Selection{Server: "192.0.2.10"}

	plan, err := resolveSelectionForTest(t, s, catalog, true,
		func(title string, _ []huh.Option[string], target *string) error {
			if title != "Projeto" {
				t.Fatalf("IP já identifica a origem dentro do projeto: %s", title)
			}

			*target = "beta/api"

			return nil
		})
	if err != nil || plan.Context.Name != "beta/api/development" ||
		len(plan.Sources) != 1 || plan.Sources[0].Name != "dev-03" {
		t.Fatalf("IP repetido não pode descartar organização explicitamente escolhida: %+v / %v", plan, err)
	}
}

func TestSelectionPropagatesProjectCancellation(t *testing.T) {
	// Cenário: LOG-SELECTION-005 — Não escolhe projeto automaticamente após cancelamento
	// Dado um formulário de projeto que retorna cancelamento
	// Quando a seleção interativa for executada
	// Então deve propagar a causa sem preencher projeto ou contexto

	s := &Selection{}
	canceled := errors.New("seleção de projeto cancelada")

	_, err := resolveSelectionForTest(t, s, selectionCatalog(t), true,
		func(title string, _ []huh.Option[string], _ *string) error {
			if title != "Projeto" {
				t.Fatalf("cancelamento deveria ocorrer no projeto: %s", title)
			}

			return canceled
		})
	if !errors.Is(err, canceled) || s.Project != "" || s.Env != "" || s.Context != "" {
		t.Fatalf("cancelamento não pode preencher escopo por padrão: %+v / %v", s, err)
	}
}

func TestSelectionPropagatesEnvironmentCancellation(t *testing.T) {
	// Cenário: LOG-SELECTION-006 — Não escolhe ambiente automaticamente após cancelamento
	// Dado um projeto informado e um formulário de ambiente cancelado
	// Quando a seleção interativa for executada
	// Então deve propagar o cancelamento sem preencher contexto

	s := &Selection{Project: "api"}
	canceled := errors.New("seleção de ambiente cancelada")

	_, err := resolveSelectionForTest(t, s, selectionCatalog(t), true,
		func(title string, _ []huh.Option[string], _ *string) error {
			if title != "Ambiente" {
				t.Fatalf("não deve perguntar projeto já informado: %s", title)
			}

			return canceled
		})
	if !errors.Is(err, canceled) || s.Env != "" || s.Context != "" {
		t.Fatalf("cancelamento não pode preencher contexto: %+v / %v", s, err)
	}
}

func TestSelectionWithoutBindingsOffersNoOptions(t *testing.T) {
	// Cenário: LOG-SELECTION-007 — Não inventa opções sem vínculos de logs
	// Dado um catálogo de contextos sem log bindings
	// Quando a seleção interativa procurar projetos
	// Então deve retornar ausência de projetos sem abrir o formulário

	catalog := selectionCatalog(t)
	for _, inv := range catalog {
		inv.Logs = nil
	}

	s := &Selection{}
	prompted := false

	_, err := resolveSelectionForTest(t, s, catalog, true,
		func(string, []huh.Option[string], *string) error { prompted = true; return nil })
	if err == nil || !strings.Contains(err.Error(), "nenhum projeto") || prompted {
		t.Fatalf("contextos sem log_bindings não podem aparecer no formulário: %v / %t", err, prompted)
	}
}

func TestNonInteractiveSelectionSkipsPrompts(t *testing.T) {
	// Cenário: LOG-SELECTION-008 — Resolve seleção explícita sem interação
	// Dado um projeto e ambiente fornecidos por flags
	// Quando a seleção for resolvida sem terminal
	// Então deve retornar o contexto correspondente sem abrir formulário

	s := &Selection{Project: "api", Env: "production"}
	prompted := false

	plan, err := resolveSelectionForTest(t, s, selectionCatalog(t), false,
		func(string, []huh.Option[string], *string) error { prompted = true; return nil })
	if err != nil || prompted || plan.Context.Name != "acme/api/production" ||
		len(plan.Sources) != 1 || plan.Sources[0].Address != "192.0.2.20" {
		t.Fatalf("CI deve resolver o contexto sem prompts: %+v / %v / %t", plan, err, prompted)
	}
}

func TestSelectionRejectsAmbiguousOrganization(t *testing.T) {
	// Cenário: LOG-SELECTION-009 — Recusa organização ambígua sem escopo suficiente
	// Dado um projeto e ambiente existentes em organizações diferentes
	// Quando a seleção não informar contexto nem recurso
	// Então deve exigir desambiguação em vez de escolher automaticamente

	s := &Selection{Project: "api", Env: "development"}

	_, err := resolveSelectionForTest(t, s, selectionCatalog(t), false, nil)
	if err == nil || !strings.Contains(err.Error(), "ambígua") {
		t.Fatalf("ambiguidade de organização exige contexto ou recurso: %v", err)
	}
}

func TestSelectionRequiresContextForSharedIP(t *testing.T) {
	// Cenário: LOG-SELECTION-010 — Exige contexto quando organizações compartilham IP
	// Dado um endereço remoto usado por duas organizações
	// Quando projeto e ambiente não distinguirem a origem
	// Então deve rejeitar ambiguidade e aceitar seleção com contexto explícito

	catalog := selectionCatalog(t)
	catalog["beta"].Connections[0].Endpoint.Host = "192.0.2.10"
	s := &Selection{Project: "api", Env: "development", Server: "192.0.2.10"}

	_, err := resolveSelectionForTest(t, s, catalog, false, nil)
	if err == nil || !strings.Contains(err.Error(), "ambígua") {
		t.Fatalf("mesmo endereço entre organizações requer contexto explícito: %v", err)
	}

	s.Context = "beta/api/development"

	plan, err := resolveSelectionForTest(t, s, catalog, false, nil)
	if err != nil || plan.Context.Organization != "beta" || len(plan.Sources) != 1 {
		t.Fatalf("contexto explícito deve resolver a colisão: %+v / %v", plan, err)
	}
}

func TestSelectionRejectsAmbiguousEnvironment(t *testing.T) {
	// Cenário: LOG-SELECTION-011 — Não infere ambiente por IP compartilhado entre contextos
	// Dado um host que atende dois contextos da mesma organização
	// Quando a seleção usar apenas seu endereço
	// Então deve rejeitar a escolha de ambiente ambígua

	catalog := selectionCatalog(t)
	for i := range catalog["acme"].Connections {
		if catalog["acme"].Connections[i].ID == "conn-prod-01" {
			catalog["acme"].Connections[i].Endpoint.Host = "192.0.2.10"
		}
	}

	_, err := resolveSelectionForTest(t, &Selection{Project: "api", Server: "192.0.2.10"}, catalog, false, nil)
	if err == nil || !strings.Contains(err.Error(), "ambígua") {
		t.Fatalf("um endereço com dois ambientes não autoriza escolha arbitrária: %v", err)
	}
}

func TestSelectionRejectsUnboundParameters(t *testing.T) {
	// Cenário: LOG-SELECTION-012 — Recusa seleção sem escopo ou vínculo autorizado
	// Dado um conjunto de seleções sem projeto, ambiente ou binding suficientes
	// Quando o plano de logs for resolvido
	// Então deve rejeitar os pedidos sem inferir origens alternativas

	catalog := selectionCatalog(t)
	for _, tc := range []struct {
		name      string
		selection Selection
	}{
		// Cenário: Recusa seleção sem projeto
		{"sem projeto", Selection{Env: "development"}},
		// Cenário: Recusa seleção sem ambiente ou servidor
		{"sem ambiente ou servidor", Selection{Project: "api"}},
		// Cenário: Recusa ambiente não cadastrado
		{"ambiente inexistente", Selection{Project: "api", Env: "staging"}},
		// Cenário: Recusa servidor não encontrado no catálogo
		{"servidor desconhecido", Selection{Project: "api", Server: "192.0.2.250"}},
		// Cenário: Recusa servidor que não pertence ao projeto
		{"servidor de outro projeto", Selection{Project: "billing", Env: "development", Server: "dev-01"}},
		// Cenário: Recusa projeto não cadastrado
		{"projeto inexistente", Selection{Project: "missing", Env: "development"}},
		// Cenário: Recusa contexto incompatível com o projeto
		{"contexto e projeto divergentes", Selection{Context: "acme/api/development", Project: "billing", Env: "development"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := resolveSelectionForTest(t, &tc.selection, catalog, false, nil); err == nil {
				t.Fatalf("seleção inválida não pode receber contexto alternativo: %+v", tc.selection)
			}
		})
	}
}

func TestSelectionIsolatesBindingProfiles(t *testing.T) {
	// Cenário: LOG-SELECTION-013 — Isola perfil de logs por binding de origem
	// Dado um catálogo com perfis diferentes em organizações distintas
	// Quando cada origem de logs for selecionada
	// Então deve preservar apenas o perfil de seu próprio binding

	catalog := selectionCatalog(t)
	// O perfil efetivo não é herdado pelo nome do projeto e pertence ao binding.
	catalog["beta"].LogProfiles[catalog["beta"].Logs[0].ID] =
		v5.LogParams{Format: "was", AppPrefixes: []string{"beta"}, JVMRegex: "^Srv[[:alnum:]]+$"}

	acme, err := resolveSelectionForTest(t,
		&Selection{Context: "acme/api/development"}, catalog, false, nil)
	if err != nil || acme.Context.Logs == nil || acme.Context.Logs.Format != "generic" {
		t.Fatalf("perfil de outra organização não pode vazar: %+v / %v", acme, err)
	}

	beta, err := resolveSelectionForTest(t,
		&Selection{Context: "beta/api/development"}, catalog, false, nil)
	if err != nil || beta.Context.Logs == nil || beta.Context.Logs.Format != "was" {
		t.Fatalf("perfil do binding escolhido precisa ser efetivo: %+v / %v", beta, err)
	}
}

func TestSelectionRejectsOtherProjectContext(t *testing.T) {
	// Cenário: LOG-SELECTION-014 — Não herda origem de logs de outro projeto
	// Dado um contexto que não possui log binding
	// Quando sua origem for resolvida
	// Então deve informar ausência de fonte sem usar vínculo de outro contexto

	catalog := selectionCatalog(t)
	inv := catalog["acme"]

	logs := inv.Logs[:0]
	for _, binding := range inv.Logs {
		if binding.ContextRef != "acme/api/production" {
			logs = append(logs, binding)
		}
	}

	inv.Logs = logs
	s := &Selection{Project: "api", Env: "production"}

	_, err := resolveSelectionForTest(t, s, catalog, false, nil)
	if err == nil || !strings.Contains(err.Error(), "nenhuma origem") {
		t.Fatalf("contexto sem log_binding não pode herdar fonte: %v", err)
	}
}

func TestSelectionPreservesOrganizationWithExplicitEnvironment(t *testing.T) {
	// Cenário: Preserva a organização selecionada quando o ambiente já foi informado
	// Dado um ambiente compartilhado por projetos de organizações diferentes
	// Quando o usuário selecionar o projeto sem precisar escolher novamente o ambiente
	// Então deve resolver o contexto canônico da organização escolhida

	s := &Selection{Env: "development"}

	var calls []string

	plan, err := resolveSelectionForTest(t, s, selectionCatalog(t), true,
		func(title string, _ []huh.Option[string], target *string) error {
			calls = append(calls, title)
			if title != "Projeto" {
				t.Fatalf("ambiente informado não deve ser perguntado novamente: %s", title)
			}

			*target = "beta/api"

			return nil
		})
	if err != nil || !reflect.DeepEqual(calls, []string{"Projeto"}) ||
		s.Project != "api" || s.Env != "development" || s.Context != "beta/api/development" ||
		plan.Context.Name != s.Context || len(plan.Sources) != 1 || plan.Sources[0].Name != "dev-03" {
		t.Fatalf("seleção deve preservar organização, projeto e ambiente: %+v / %+v / %v", s, plan, err)
	}
}

func TestSelectionWithProjectPromptsForEnvironment(t *testing.T) {
	// Cenário: Solicita ambiente após o projeto ser selecionado
	s := &Selection{Project: "api"}
	calls := 0

	plan, err := resolveSelectionForTest(t, s, selectionCatalog(t), true,
		func(title string, options []huh.Option[string], target *string) error {
			calls++

			if title != "Ambiente" || len(options) != 3 {
				t.Fatalf("projeto explícito deve pedir apenas contexto de ambiente: %s / %+v", title, options)
			}

			*target = "beta/api/development"

			return nil
		})
	if err != nil || calls != 1 || plan.Context.Name != "beta/api/development" {
		t.Fatalf("contexto de outra organização só deve ser escolhido explicitamente: %+v / %v", plan, err)
	}
}

func TestContextSelectionAllowsMissingProject(t *testing.T) {
	// Cenário: Permite selecionar contexto sem projeto pré-selecionado
	s := &Selection{Context: "acme/api/development"}

	plan, err := resolveSelectionForTest(t, s, selectionCatalog(t), false, nil)
	if err != nil || plan.Context.Name != s.Context || len(plan.Sources) != 2 {
		t.Fatalf("contexto canônico deve ser suficiente: %+v / %v", plan, err)
	}
}

func TestSelectionResolvesServerIdentifiers(t *testing.T) {
	catalog := selectionCatalog(t)
	for i := range catalog["acme"].Resources {
		if catalog["acme"].Resources[i].ID == "dev-01" {
			catalog["acme"].Resources[i].Spec.Hostname = "api-dev.internal"
		}
	}

	for _, selected := range []struct{ server, want string }{
		// Cenário: Infere ambiente e seleciona servidor pelo primeiro IP
		{"192.0.2.10", "dev-01"},
		// Cenário: Infere ambiente e seleciona servidor pelo identificador
		{"dev-01", "dev-01"},
		// Cenário: Infere ambiente e seleciona servidor pelo hostname
		{"api-dev.internal", "dev-01"},
		// Cenário: Infere ambiente e seleciona servidor alternativo pelo IP
		{"192.0.2.11", "dev-alt"},
	} {
		t.Run(selected.server, func(t *testing.T) {
			s := &Selection{Project: "api", Server: selected.server}

			plan, err := resolveSelectionForTest(t, s, catalog, false, nil)
			if err != nil || plan.Context.Name != "acme/api/development" ||
				len(plan.Sources) != 1 || plan.Sources[0].Name != selected.want {
				t.Fatalf("servidor deve inferir ambiente e filtrar a origem: %+v / %v", plan, err)
			}
		})
	}
}

func TestEnvironmentSelectionIncludesAllSources(t *testing.T) {
	// Cenário: Inclui todas as origens ao selecionar o ambiente
	s := &Selection{Context: "acme/api/development", Project: "api", Env: "development"}

	plan, err := resolveSelectionForTest(t, s, selectionCatalog(t), false, nil)
	if err != nil || len(plan.Sources) != 2 ||
		plan.Sources[0].Access == nil || !plan.Sources[0].Access.Read ||
		plan.Sources[0].Access.Write {
		t.Fatalf("todas as origens autorizadas devem ser incluídas sem escrita: %+v / %v", plan, err)
	}
}

func TestSelectionRejectsProjectWithoutMatchingAction(t *testing.T) {
	// Cenário: Não oferece ambiente quando projeto não autoriza a ação solicitada
	catalog := selectionCatalog(t)
	selected := &Selection{Project: "billing"}

	for i := range catalog["acme"].Logs {
		if catalog["acme"].Logs[i].ContextRef == "acme/billing/development" {
			catalog["acme"].Logs[i].Actions = []string{"list"}
		}
	}

	plan, err := resolveSelectionForTest(t, selected, catalog, true,
		func(string, []huh.Option[string], *string) error {
			t.Fatal("não deve abrir formulário sem ambientes autorizados")
			return nil
		})
	if err == nil || !strings.Contains(err.Error(), "não possui contextos com logs get") ||
		plan.Context.Name != "" || len(plan.Sources) != 0 || selected.Env != "" || selected.Context != "" {
		t.Fatalf("ação sem vínculo não pode selecionar ambiente: %+v / %v", plan, err)
	}
}

// selectionCatalog monta contextos e bindings reais de logs, validados
// pelo mesmo loader semântico da CLI. Não gera inventário v4 para os testes.
func selectionCatalog(t *testing.T) map[string]*v5.Inventory {
	t.Helper()
	index := testfixture.Write(t, "acme", "api", "development",
		testfixture.Server{ID: "dev-01", Host: "192.0.2.10", Roots: []string{"/logs"}},
		testfixture.Server{ID: "dev-alt", Host: "192.0.2.11", Roots: []string{"/logs"}})
	dir := filepath.Dir(index)
	appendPart := func(name, extra string) {
		t.Helper()

		filename := filepath.Join(dir, name)

		raw, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filename, append(raw, []byte(extra)...), 0600); err != nil {
			t.Fatal(err)
		}
	}
	appendPart("projects.yaml", "  - id: billing\n    label: billing\n")
	appendPart("environments.yaml", "  - id: production\n    label: production\n    tier: production\n")
	appendPart("contexts.yaml", "  - project_ref: api\n    environment_ref: production\n  - project_ref: billing\n    environment_ref: development\n")
	appendPart("resources.yaml", "  - id: prod-01\n    kind: host\n    spec: {hostname: 192.0.2.20}\n  - id: dev-02\n    kind: host\n    spec: {hostname: 192.0.2.30}\n")
	appendPart("connections.yaml",
		"  - id: conn-prod-01\n    transport: sftp\n    target_ref: host/prod-01\n    endpoint: {host: 192.0.2.20, port: 22}\n    auth: {method: ssh-agent, user: leitor}\n"+
			"  - id: conn-dev-02\n    transport: sftp\n    target_ref: host/dev-02\n    endpoint: {host: 192.0.2.30, port: 22}\n    auth: {method: ssh-agent, user: leitor}\n")
	appendPart("logs.yaml",
		"  - id: logs-api-production\n    context_ref: acme/api/production\n    actions: [list, get]\n    sources:\n"+
			"      - kind: filesystem\n        resource_ref: host/prod-01\n        connection_ref: conn-prod-01\n        roots: [/logs]\n    profile: {format: generic}\n"+
			"  - id: logs-billing-development\n    context_ref: acme/billing/development\n    actions: [list, get]\n    sources:\n"+
			"      - kind: filesystem\n        resource_ref: host/dev-02\n        connection_ref: conn-dev-02\n        roots: [/logs]\n    profile: {format: generic}\n")

	acme, err := v5.Load(dir)
	if err != nil {
		t.Fatalf("fixture de seleção v5 inválida: %v", err)
	}

	betaIndex := testfixture.Write(t, "beta", "api", "development",
		testfixture.Server{ID: "dev-03", Host: "192.0.2.40", Roots: []string{"/logs"}})

	beta, err := v5.Load(filepath.Dir(betaIndex))
	if err != nil {
		t.Fatalf("segunda organização v5 inválida: %v", err)
	}

	return map[string]*v5.Inventory{"acme": acme, "beta": beta}
}

func resolveSelectionForTest(t *testing.T, selected *Selection, catalog map[string]*v5.Inventory,
	prompt bool, choose selectionPrompt) (LogPlan, error) {
	t.Helper()
	return selected.resolvePlan(catalog, planSelection{action: "get", interactive: prompt, ask: choose})
}
