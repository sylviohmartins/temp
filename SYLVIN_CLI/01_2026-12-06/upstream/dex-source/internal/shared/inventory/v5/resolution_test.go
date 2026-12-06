package v5

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransferReadAndPublishPathsAreSeparate(t *testing.T) {
	// Cenário: INV-V5-008 — Mantém separadas as raízes de leitura e publicação
	// Dado um vínculo de transferência com raízes distintas de leitura e publicação
	// Quando um inventário válido for carregado
	// Então deve aceitar os caminhos autorizados
	// E deve rejeitar publicação fora da política de acesso

	dir := fixtureCopy(t, "websphere-shared-host")
	includeFile(t, dir, "transfers.yaml", `transfer_bindings:
  - id: copy-portal
    scope: {kind: context, context_ref: exemplo/portal/homologation-1}
    actions: [copy]
    source:
      resource_ref: host/was-hml-01
      connection_ref: was-hml-sftp
      read_roots: [/srv/logs/portal]
    destination:
      resource_ref: host/was-hml-01
      connection_ref: was-hml-sftp
      publish_roots: [/srv/output]
`)
	includeFile(t, dir, "policies.yaml", `policies:
  - id: access-roots
    kind: access
    scope: {kind: context, ref: exemplo/portal/homologation-1}
    rules:
      read_roots: [/srv/logs/portal]
      publish_roots: [/srv/output]
`)

	if _, err := Load(dir); err != nil {
		t.Fatalf("raízes separadas válidas foram rejeitadas: %v", err)
	}

	p := filepath.Join(dir, "transfers.yaml")

	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}

	write(t, p, strings.Replace(string(raw), "publish_roots: [/srv/output]", "publish_roots: [/srv/logs/portal]", 1))

	_, err = Load(dir)
	assertFinding(t, err, "policy", "path_denied")
}

func TestConflictingTransferPoliciesAreRejected(t *testing.T) {
	// Cenário: INV-V5-010 — Recusa políticas de transferência com modos conflitantes
	// Dado um inventário com políticas de transferência que definem modos incompatíveis
	// Quando o inventário for carregado
	// Então deve retornar achado de conflito de modo

	dir := fixtureCopy(t, "policies-presets")
	p := filepath.Join(dir, "policies.yaml")

	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}

	write(t, p, string(raw)+`  - id: transfer-direct
    kind: transfer
    scope: {kind: organization}
    rules:
      mode: direct
`)

	_, err = Load(dir)
	assertFinding(t, err, "policy", "transfer_mode")
}

func TestInvalidResolvedLogProfileAndDuplicateSettings(t *testing.T) {
	// Cenário: INV-V5-034 — Recusa regex inválida e configurações de log duplicadas
	// Dado um preset de logs com expressão inválida ou parâmetro duplicado
	// Quando a configuração for resolvida
	// Então deve retornar o achado semântico correspondente em cada caso

	t.Run("regex", func(t *testing.T) {
		// Cenário: Recusa expressão regular inválida no preset de logs
		dir := fixtureCopy(t, "policies-presets")
		p := filepath.Join(dir, "presets.yaml")

		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}

		write(t, p, strings.Replace(string(raw), "'^Srv[[:alnum:]]+$'", "'['", 1))

		_, err = Load(dir)
		assertFinding(t, err, "semantic", "log_regex")
	})
	t.Run("duplicate-settings", func(t *testing.T) {
		// Cenário: Recusa parâmetro de fuso horário duplicado no perfil de logs
		dir := fixtureCopy(t, "policies-presets")
		p := filepath.Join(dir, "logs.yaml")

		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}

		write(t, p, strings.Replace(string(raw),
			"      app_prefixes: [portal]\n",
			"      app_prefixes: [portal]\n      timezone: Etc/UTC\n    settings:\n      timezone: America/Sao_Paulo\n", 1))

		_, err = Load(dir)
		assertFinding(t, err, "semantic", "duplicate_parameter")
	})
}

func TestRemoteFileStoreUsesItsParentHostConnection(t *testing.T) {
	// Cenário: INV-V5-011 — Valida conexão de file-store com o host pai
	// Dado um file-store remoto associado ao host e à sua conexão técnica
	// Quando a origem for usada em transferência autorizada
	// Então a configuração coerente deve ser aceita
	// E uma conexão que viole o alvo deve ser rejeitada

	dir := fixtureCopy(t, "websphere-shared-host")
	resource := filepath.Join(dir, "resources.yaml")

	raw, err := os.ReadFile(resource)
	if err != nil {
		t.Fatal(err)
	}

	write(t, resource, string(raw)+`  - id: remote-logs
    kind: file-store
    parent_ref: host/was-hml-01
    spec:
      storage_type: sftp
      connection_ref: was-hml-sftp
`)
	includeFile(t, dir, "transfers.yaml", `transfer_bindings:
  - id: store-copy
    scope: {kind: context, context_ref: exemplo/portal/homologation-1}
    actions: [copy]
    source:
      resource_ref: file-store/remote-logs
      connection_ref: was-hml-sftp
      read_roots: [/srv/logs/portal]
    destination:
      resource_ref: host/was-hml-01
      connection_ref: was-hml-sftp
      publish_roots: [/srv/output]
`)

	if _, err := Load(dir); err != nil {
		t.Fatalf("conexão do host pai foi rejeitada: %v", err)
	}

	write(t, resource, strings.Replace(string(raw)+`  - id: remote-logs
    kind: file-store
    parent_ref: host/was-hml-01
    spec:
      storage_type: sftp
      connection_ref: was-hml-sftp
`, "    parent_ref: host/was-hml-01\n", "", 1))

	_, err = Load(dir)
	assertFinding(t, err, "semantic", "connection_target")
}

func TestOrganizationFTPRequiresNonProductionContext(t *testing.T) {
	// Cenário: INV-V5-012 — Restringe FTP sem TLS a ambientes não produtivos
	// Dado um vínculo FTP sem TLS com autorização explícita
	// Quando a política alcançar um contexto de produção
	// Então deve rejeitar a configuração
	// E deve aceitar o vínculo quando restrito a contexto não produtivo

	dir := fixtureCopy(t, "websphere-shared-host")
	connection := filepath.Join(dir, "connections.yaml")

	raw, err := os.ReadFile(connection)
	if err != nil {
		t.Fatal(err)
	}

	write(t, connection, string(raw)+`  - id: ftp-was
    transport: ftp
    target_ref: host/was-hml-01
    endpoint: {host: was-hml-01.example.org, port: 21}
    auth: {method: password, user: leitor, ref: exemplo/ftp/main}
    allow_insecure: true
`)
	includeFile(t, dir, "transfers.yaml", `transfer_bindings:
  - id: ftp-copy
    scope: {kind: organization}
    actions: [copy]
    source:
      resource_ref: host/was-hml-01
      connection_ref: ftp-was
      read_roots: [/srv/logs/portal]
    destination:
      resource_ref: host/was-hml-01
      connection_ref: was-hml-sftp
      publish_roots: [/srv/output]
`)
	_, err = Load(dir)
	assertFinding(t, err, "policy", "ftp_production")

	transfer := filepath.Join(dir, "transfers.yaml")

	contents, err := os.ReadFile(transfer)
	if err != nil {
		t.Fatal(err)
	}

	write(t, transfer, strings.Replace(string(contents),
		"scope: {kind: organization}",
		"scope: {kind: context, context_ref: exemplo/portal/homologation-1}", 1))

	if _, err = Load(dir); err != nil {
		t.Fatalf("FTP explicitamente limitado a ambiente não produtivo foi rejeitado: %v", err)
	}
}

func TestPoliciesValidateTypedScopesAndReferences(t *testing.T) {
	// Cenário: INV-V5-013 — Valida escopos tipados e referências declaradas
	// Dado um conjunto de escopos de políticas com referências válidas e inválidas
	// Quando os escopos forem validados
	// Então deve aceitar os vínculos existentes
	// E deve rejeitar escopos incoerentes com o diagnóstico esperado

	x := policyScopeIndexes(t)
	for _, tc := range []struct {
		name     string
		scope    Scope
		wantCode string
	}{
		// Cenário: Aceita escopo de organização sem referência adicional
		{"organization scope", Scope{Kind: "organization"}, ""},
		// Cenário: Aceita política que referencia projeto declarado
		{"projeto existente", Scope{Kind: "project", Ref: "app"}, ""},
		// Cenário: Aceita política que referencia ambiente declarado
		{"ambiente existente", Scope{Kind: "environment", Ref: "development"}, ""},
		// Cenário: Aceita política que referencia contexto declarado
		{"contexto existente", Scope{Kind: "context", Ref: "equipe/app/development"}, ""},
		// Cenário: Aceita política que referencia recurso declarado
		{"recurso existente", Scope{Kind: "resource", Ref: "host/app-dev"}, ""},
		// Cenário: Aceita política que referencia vínculo declarado
		{"binding existente", Scope{Kind: "binding", Ref: "log-binding/service-log"}, ""},
		// Cenário: Recusa política que referencia projeto inexistente
		{"projeto inexistente", Scope{Kind: "project", Ref: "other"}, "reference_missing"},
		// Cenário: Recusa política que referencia ambiente inexistente
		{"ambiente inexistente", Scope{Kind: "environment", Ref: "production"}, "reference_missing"},
		// Cenário: Recusa política que referencia contexto de outra organização
		{"other organization context", Scope{Kind: "context", Ref: "outra/app/development"}, "reference_missing"},
		// Cenário: Recusa política que referencia recurso não declarado
		{"undeclared resource", Scope{Kind: "resource", Ref: "host/unlisted"}, "reference_missing"},
		// Cenário: Recusa política que referencia vínculo não declarado
		{"undeclared binding", Scope{Kind: "binding", Ref: "log-binding/unlisted"}, "reference_missing"},
		// Cenário: Recusa tipo de escopo de política desconhecido
		{"escopo desconhecido", Scope{Kind: "namespace", Ref: "app"}, "policy_scope"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validatePolicyScope(x, Policy{ID: "p", Kind: "access", Scope: tc.scope})
			if tc.wantCode == "" {
				if err != nil {
					t.Fatalf("escopo declarado deveria ser aceito: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantCode) {
				t.Fatalf("escopo inconsistente deve falhar com %s: %v", tc.wantCode, err)
			}
		})
	}
}

func TestPolicyAppliesOnlyWithinScope(t *testing.T) {
	// Cenário: INV-V5-014 — Aplica políticas somente a identidades correspondentes
	// Dado um contexto com projeto, ambiente, recurso e vínculo conhecidos
	// Quando as políticas forem comparadas aos escopos declarados
	// Então deve aplicar apenas aquelas que correspondem ao contexto
	// E não deve inferir identidade de uma operação ausente

	x := policyScopeIndexes(t)
	context := "equipe/app/development"
	binding := "log-binding/service-log"

	resource := "host/app-dev"
	for _, tc := range []struct {
		name  string
		scope Scope
		want  bool
	}{
		// Cenário: Aplica política de organização à operação
		{"organization scope", Scope{Kind: "organization"}, true},
		// Cenário: Aplica política ao projeto correspondente
		{"projeto correspondente", Scope{Kind: "project", Ref: "app"}, true},
		// Cenário: Não aplica política a projeto diferente
		{"projeto diferente", Scope{Kind: "project", Ref: "other"}, false},
		// Cenário: Aplica política ao ambiente correspondente
		{"ambiente correspondente", Scope{Kind: "environment", Ref: "development"}, true},
		// Cenário: Não aplica política a ambiente diferente
		{"ambiente diferente", Scope{Kind: "environment", Ref: "production"}, false},
		// Cenário: Aplica política ao contexto correspondente
		{"contexto correspondente", Scope{Kind: "context", Ref: context}, true},
		// Cenário: Não aplica política a contexto diferente
		{"contexto diferente", Scope{Kind: "context", Ref: "equipe/app/production"}, false},
		// Cenário: Aplica política ao recurso correspondente
		{"recurso correspondente", Scope{Kind: "resource", Ref: resource}, true},
		// Cenário: Não aplica política a recurso diferente
		{"recurso diferente", Scope{Kind: "resource", Ref: "host/other"}, false},
		// Cenário: Aplica política ao vínculo correspondente
		{"binding correspondente", Scope{Kind: "binding", Ref: binding}, true},
		// Cenário: Não aplica política a vínculo diferente
		{"binding diferente", Scope{Kind: "binding", Ref: "log-binding/other"}, false},
		// Cenário: Não aplica política com tipo de escopo desconhecido
		{"invalid scope", Scope{Kind: "unknown", Ref: resource}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := policyApplies(x, Policy{Scope: tc.scope}, context, binding, resource)
			if got != tc.want {
				t.Fatalf("policyApplies(%s) = %t, desejado %t", tc.name, got, tc.want)
			}
		})
	}

	// A policy for one project must never be applied to an unscoped
	// organization-level transfer, and a contextual policy needs a context.
	for _, tc := range []Scope{
		{Kind: "project", Ref: "app"}, {Kind: "environment", Ref: "development"},
		{Kind: "context", Ref: context}, {Kind: "binding", Ref: binding},
		{Kind: "resource", Ref: resource},
	} {
		if policyApplies(x, Policy{Scope: tc}, "", "", "") {
			t.Fatalf("escopo %s não pode ser inferido sem identidade de operação", tc.Kind)
		}
	}
}

func TestReleaseDoesNotInheritOtherProjectPolicy(t *testing.T) {
	// Cenário: INV-V5-015 — Isola políticas de release por projeto
	// Dado um projeto e políticas de organização, projeto, ambiente e contexto
	// Quando o escopo de release for avaliado
	// Então deve aceitar somente as políticas aplicáveis ao projeto escolhido

	for _, tc := range []struct {
		scope   Scope
		project string
		want    bool
	}{
		{Scope{Kind: "organization"}, "app", true},
		{Scope{Kind: "project", Ref: "app"}, "app", true},
		{Scope{Kind: "project", Ref: "billing"}, "app", false},
		{Scope{Kind: "environment", Ref: "development"}, "app", false},
		{Scope{Kind: "context", Ref: "equipe/app/development"}, "app", false},
	} {
		if got := scopeMatchesProject(tc.scope, tc.project); got != tc.want {
			t.Fatalf("escopo %s para projeto %s = %t; esperado %t", tc.scope.Kind, tc.project, got, tc.want)
		}
	}
}

func TestEffectiveLogProfile(t *testing.T) {
	// Cenário: Valida o perfil efetivo de logs depois da combinação de configurações

	for _, tc := range []struct {
		name, params, code string
	}{
		// Cenário: Recusa perfil WAS sem expressão de classificação
		{"incomplete-was", "format: was", "log_profile"},
		// Cenário: Recusa parâmetros exclusivos de WAS em perfil genérico
		{"generic-with-was-parameters", "format: generic", "log_profile"},
		// Cenário: Recusa perfil efetivo sem formato
		{"missing-format", "timezone: Etc/UTC", "log_profile"},
		// Cenário: Recusa fuso horário IANA inexistente
		{"invalid-timezone", "format: was, jvm_regex: '^Srv.*$', timezone: Invalid/Timezone", "timezone"},
		// Cenário: Aceita perfil WAS completo com fuso horário válido
		{"valid", "format: was, jvm_regex: '^Srv.*$', timezone: Etc/UTC", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "policies-presets")
			write(t, filepath.Join(dir, "presets.yaml"), "presets:\n  - id: was-standard\n    kind: logs\n    version: 1\n    params: {"+tc.params+"}\n")

			if tc.code != "" {
				assertSemanticFailure(t, dir, tc.code, "log-binding/portal-hml")
				return
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			profile := inv.LogProfiles["portal-hml"]
			if profile.Format != "was" || profile.Timezone != "Etc/UTC" || profile.JVMRegex != "^Srv.*$" ||
				len(profile.AppPrefixes) != 1 || profile.AppPrefixes[0] != "portal" {
				t.Fatalf("perfil efetivo inesperado: %+v", profile)
			}
		})
	}
}

func TestLogDefaultsPrecedence(t *testing.T) {
	// Cenário: Resolve precedência do preset, defaults e configuração do vínculo

	for _, tc := range []struct {
		name   string
		levels int
		want   string
	}{
		// Cenário: Preserva configuração do preset sem sobrescrita
		{"preset", 0, "America/Sao_Paulo"},
		// Cenário: Prioriza configuração da organização
		{"organization", 1, "Etc/UTC"},
		// Cenário: Prioriza configuração do projeto
		{"project", 2, "Europe/Lisbon"},
		// Cenário: Prioriza configuração do ambiente
		{"environment", 3, "America/New_York"},
		// Cenário: Prioriza configuração do contexto
		{"context", 4, "Asia/Tokyo"},
		// Cenário: Prioriza configuração explícita do vínculo
		{"binding", 5, "Europe/Paris"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "policies-presets")

			patches := []struct{ file, before, after string }{
				{"index.yaml", "defaults:\n", "defaults:\n  logs: {timezone: Etc/UTC}\n"},
				{"projects.yaml", "    label: Portal\n", "    label: Portal\n    defaults: {logs: {timezone: Europe/Lisbon}}\n"},
				{"environments.yaml", "    tier: nonproduction\n", "    tier: nonproduction\n    defaults: {logs: {timezone: America/New_York}}\n"},
				{"contexts.yaml", "    environment_ref: homologation-1\n", "    environment_ref: homologation-1\n    defaults: {logs: {timezone: Asia/Tokyo}}\n"},
				{"logs.yaml", "    profile:\n", "    settings: {timezone: Europe/Paris}\n    profile:\n"},
			}
			for _, patch := range patches[:tc.levels] {
				replaceFixtureText(t, dir, patch.file, patch.before, patch.after)
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			got := inv.LogProfiles["portal-hml"]
			if got.Timezone != tc.want || got.Format != "was" || got.JVMRegex != "^Srv[[:alnum:]]+$" ||
				len(got.AppPrefixes) != 1 || got.AppPrefixes[0] != "portal" {
				t.Fatalf("perfil efetivo inesperado: %+v; timezone esperado %s", got, tc.want)
			}
		})
	}
}

func TestDeploymentPolicyDecisions(t *testing.T) {
	// Cenário: Intersecta permissões e alvos declarados nas políticas de deploy

	for _, tc := range []struct {
		name, rules, code string
	}{
		// Cenário: Aceita ações e destino permitidos
		{"allowed", "allowed_operations: [status, deploy], allowed_targets: [service/portal-prod]", ""},
		// Cenário: Aceita operações de deployment qualificadas pelo domínio canônico
		{"qualified-allowed", "allowed_operations: [deployment.status, deployment.deploy]", ""},
		// Cenário: Recusa autorização para operação homônima de outro domínio
		{"foreign-allow", "allowed_operations: [other.status, deployment.deploy]", "operation_denied"},
		// Cenário: Não confunde nome da política com o domínio da operação
		{"plural-domain", "allowed_operations: [deployments.status, deployment.deploy]", "operation_denied"},
		// Cenário: Não aplica negação de outro domínio ao deployment
		{"foreign-deny", "denied_operations: [other.deploy]", ""},
		// Cenário: Prioriza negação qualificada sobre autorização curta
		{"qualified-deny", "allowed_operations: [status, deploy], denied_operations: [deployment.deploy]", "operation_denied"},
		// Cenário: Recusa ação fora da lista de permissões
		{"unlisted-action", "allowed_operations: [status]", "operation_denied"},
		// Cenário: Prioriza negação explícita mesmo quando a ação é permitida
		{"explicit-denial", "allowed_operations: [status, deploy], denied_operations: [deploy]", "operation_denied"},
		// Cenário: Recusa destino existente fora dos alvos autorizados
		{"unlisted-target", "allowed_targets: [endpoint/portal-health]", "target_denied"},
		// Cenário: Aceita destino autorizado após outro alvo da lista
		{"matching-target", "allowed_targets: [endpoint/portal-health, service/portal-prod]", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "gitlab-render-health")
			includeFile(t, dir, "policies.yaml", "policies:\n  - id: deployment-access\n    kind: access\n    scope: {kind: binding, ref: deployment-binding/portal-prod}\n    rules: {"+tc.rules+"}\n")

			if tc.code != "" {
				assertPolicyFailure(t, dir, tc.code, "deployment-binding/portal-prod")
				return
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			if len(inv.Deployments) != 1 || inv.Deployments[0].TargetRef != "service/portal-prod" ||
				strings.Join(inv.Deployments[0].Actions, ",") != "status,deploy" {
				t.Fatal("vínculo autorizado não preservado")
			}
		})
	}
}

func TestLogPolicyIsolation(t *testing.T) {
	// Cenário: Aplica todas as políticas de logs sem ampliar o escopo de leitura

	for _, tc := range []struct {
		name, rules, code string
	}{
		// Cenário: Aceita raiz contida em ambas as políticas
		{"allowed", "allowed_operations: [list, get, search], read_roots: [/srv/logs/portal]", ""},
		// Cenário: Recusa operação não permitida pela política específica
		{"unlisted-action", "allowed_operations: [list]", "operation_denied"},
		// Cenário: Recusa raiz que compartilha apenas o prefixo textual
		{"similar-prefix", "read_roots: [/srv/logs/port]", "path_denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "websphere-shared-host")
			includeFile(t, dir, "policies.yaml", "policies:\n  - id: global-logs\n    kind: logs\n    scope: {kind: organization}\n    rules: {allowed_operations: [list, get, search], read_roots: [/srv/logs]}\n  - id: portal-logs\n    kind: logs\n    scope: {kind: project, ref: portal}\n    rules: {"+tc.rules+"}\n")

			if tc.code != "" {
				assertPolicyFailure(t, dir, tc.code, "log-binding/portal-hml")
				return
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			if len(inv.LogProfiles) != 2 || len(inv.Logs) != 2 ||
				inv.LogProfiles["portal-hml"].AppPrefixes[0] != "portal" ||
				inv.LogProfiles["integracao-hml"].AppPrefixes[0] != "integracao" {
				t.Fatal("perfis de projetos distintos não preservados")
			}
		})
	}
}

func TestLogAccessPolicyMatchesDomain(t *testing.T) {
	// Cenário: Aplica operações de acesso a logs apenas quando o domínio corresponde

	for _, tc := range []struct {
		name, rules, code string
	}{
		// Cenário: Aceita operações curtas e qualificadas no mesmo conjunto
		{"qualified-allowed", "allowed_operations: [list, logs.get, logs.search]", ""},
		// Cenário: Recusa autorização de outro domínio com ação homônima
		{"foreign-allow", "allowed_operations: [logs.list, other.get, logs.search]", "operation_denied"},
		// Cenário: Recusa prefixo adicional mesmo quando o sufixo parece válido
		{"nested-domain", "allowed_operations: [logs.list, other.logs.get, logs.search]", "operation_denied"},
		// Cenário: Recusa operação com capitalização incompatível
		{"case-sensitive", "allowed_operations: [logs.list, Logs.get, logs.search]", "operation_denied"},
		// Cenário: Não aplica negação de outro domínio a logs
		{"foreign-deny", "denied_operations: [other.get]", ""},
		// Cenário: Nega operação qualificada apesar de autorização curta
		{"qualified-deny", "allowed_operations: [list, get, search], denied_operations: [logs.get]", "operation_denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "websphere-shared-host")
			includeFile(t, dir, "policies.yaml", "policies:\n  - id: logs-access\n    kind: access\n    scope: {kind: binding, ref: log-binding/portal-hml}\n    rules: {"+tc.rules+"}\n")

			if tc.code != "" {
				assertPolicyFailure(t, dir, tc.code, "log-binding/portal-hml")
				return
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			targets, err := ResolveLogTargets(map[string]*Inventory{"exemplo": inv}, LogSelection{
				Context: "exemplo/portal/homologation-1", Action: "get",
			})
			if err != nil || len(targets) != 1 || targets[0].BindingID != "portal-hml" {
				t.Fatalf("autorização de logs deve preservar o vínculo: %+v / %v", targets, err)
			}
		})
	}
}

func TestReleasePolicyDecisions(t *testing.T) {
	// Cenário: Aplica permissões de release apenas ao projeto correspondente

	for _, tc := range []struct {
		name, kind, scope, rules, code string
	}{
		// Cenário: Aceita planejamento e publicação explicitamente permitidos
		{"allowed", "release", "{kind: project, ref: portal}", "allowed_operations: [plan, publish]", ""},
		// Cenário: Aceita operações de release qualificadas
		{"qualified-allowed", "access", "{kind: project, ref: portal}", "allowed_operations: [status, deploy, check, release.plan, release.publish]", ""},
		// Cenário: Recusa autorização de publicação de outro domínio
		{"foreign-allow", "access", "{kind: project, ref: portal}", "allowed_operations: [status, deploy, check, release.plan, artifact.publish]", "operation_denied"},
		// Cenário: Não aplica negação de publicação de outro domínio
		{"foreign-deny", "access", "{kind: project, ref: portal}", "denied_operations: [artifact.publish]", ""},
		// Cenário: Recusa publicação ausente da lista de permissões
		{"unlisted-publish", "release", "{kind: organization}", "allowed_operations: [plan]", "operation_denied"},
		// Cenário: Recusa publicação expressamente negada
		{"denied-publish", "access", "{kind: project, ref: portal}", "denied_operations: [release.publish]", "operation_denied"},
		// Cenário: Ignora restrição de release de outro projeto
		{"other-project", "release", "{kind: project, ref: billing}", "allowed_operations: [plan]", ""},
		// Cenário: Ignora política de deployment na resolução de release
		{"other-capability", "deployments", "{kind: organization}", "allowed_operations: [status, deploy]", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := monitoringReleaseFixture(t)
			replaceFixtureText(t, dir, "projects.yaml", "projects:\n", "projects:\n  - id: billing\n    label: Billing\n")
			includeFile(t, dir, "policies.yaml", "policies:\n  - id: release-access\n    kind: "+tc.kind+"\n    scope: "+tc.scope+"\n    rules: {"+tc.rules+"}\n")

			if tc.code != "" {
				assertPolicyFailure(t, dir, tc.code, "release-binding/portal-release")
				return
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			if len(inv.Releases) != 1 || inv.Releases[0].ProjectRef != "portal" ||
				strings.Join(inv.Releases[0].Actions, ",") != "plan,publish" {
				t.Fatal("release autorizado não preservado")
			}
		})
	}
}

func TestTransferPolicyLimits(t *testing.T) {
	// Cenário: Acumula limites e obrigações de transferência sem sobrescrever restrições

	for _, tc := range []struct {
		name, params, code string
	}{
		// Cenário: Aplica menor teto, maior reserva e obrigações cumulativas
		{"implicit-limits", "min_free_gib: 10", ""},
		// Cenário: Aceita valores explícitos que respeitam todos os limites
		{"explicit-limits", "min_free_gib: 30, max_batch_bytes: 104857600, mode: direct", ""},
		// Cenário: Recusa modo explícito incompatível com política obrigatória
		{"conflicting-mode", "min_free_gib: 10, mode: staged", "transfer_mode"},
		// Cenário: Recusa tamanho explícito acima do teto de transferência
		{"excessive-batch", "min_free_gib: 10, max_batch_bytes: 209715201", "batch_limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := transferValidationFixture(t)
			replaceFixtureText(t, dir, "presets.yaml", "min_free_gib: 10, mode: staged", tc.params)
			includeFile(t, dir, "policies.yaml", `policies:
  - id: binding-limits
    kind: transfer
    scope: {kind: binding, ref: transfer-binding/copy-portal}
    rules: {min_free_gib: 20, max_batch_bytes: 209715200, mode: direct, require_confirmation: true}
  - id: resource-limits
    kind: transfer
    scope: {kind: resource, ref: host/was-hml-01}
    rules: {min_free_gib: 30, max_batch_bytes: 104857600, require_audit: true, require_confirmation: false}
`)

			if tc.code != "" {
				assertPolicyFailure(t, dir, tc.code, "transfer-binding/copy-portal")
				return
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			want := TransferPolicy{MinFreeGiB: 30, MaxBatchBytes: 104857600, Mode: "direct", RequireConfirmation: true, RequireAudit: true}
			if got := inv.TransferPolicies["transfer-binding/copy-portal"]; got != want {
				t.Fatalf("política efetiva = %+v; esperado %+v", got, want)
			}

			if got := inv.TransferPolicies["exemplo/portal/homologation-1"]; got != (TransferPolicy{MinFreeGiB: 5, MaxBatchBytes: 1 << 30, Mode: "staged"}) {
				t.Fatalf("política do vínculo não pode alterar contexto: %+v", got)
			}
		})
	}
}

func TestTransferReadPolicy(t *testing.T) {
	// Cenário: Recusa leitura da origem mesmo quando a publicação está autorizada
	dir := transferValidationFixture(t)
	includeFile(t, dir, "policies.yaml", `policies:
  - id: transfer-access
    kind: access
    scope: {kind: binding, ref: transfer-binding/copy-portal}
    rules: {read_roots: [/srv/logs/other], publish_roots: [/srv/output]}
`)
	assertPolicyFailure(t, dir, "path_denied", "transfer-binding/copy-portal")
}

func TestTransferPresetBatchBoundary(t *testing.T) {
	// Cenário: Rejeita tamanho de lote fora da capacidade numérica do modelo

	for _, tc := range []struct {
		name, batch string
		valid       bool
	}{
		// Cenário: Preserva o maior tamanho de lote representável no modelo
		{"max-int64", "9223372036854775807", true},
		// Cenário: Recusa tamanho de lote superior ao limite de int64
		{"overflow", "9223372036854775808", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := transferValidationFixture(t)
			replaceFixtureText(t, dir, "presets.yaml", "min_free_gib: 10, mode: staged", "max_batch_bytes: "+tc.batch)

			if !tc.valid {
				assertLoadFailure(t, dir, "schema", "document", "presets.yaml", "maximum")
				return
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			if got := inv.TransferPolicies["transfer-binding/copy-portal"].MaxBatchBytes; got != 9223372036854775807 {
				t.Fatalf("tamanho efetivo inesperado: %d", got)
			}
		})
	}
}

func TestTransferDefaultsPrecedence(t *testing.T) {
	// Cenário: Resolve defaults de transferência sem misturar configurações de outros contextos

	for _, tc := range []struct {
		name                     string
		levels                   int
		wantBinding, wantContext int64
	}{
		// Cenário: Aplica preset somente ao vínculo de transferência
		{"preset", 0, 10, 5},
		// Cenário: Prioriza configuração da organização
		{"organization", 1, 20, 20},
		// Cenário: Prioriza configuração do projeto
		{"project", 2, 30, 30},
		// Cenário: Prioriza configuração do ambiente
		{"environment", 3, 40, 40},
		// Cenário: Prioriza configuração do contexto
		{"context", 4, 50, 50},
		// Cenário: Sobrescreve apenas o vínculo com configuração explícita
		{"binding", 5, 60, 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := transferValidationFixture(t)

			applyTransferDefaultPatches(t, dir, tc.levels)

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			binding := inv.TransferPolicies["transfer-binding/copy-portal"]

			context := inv.TransferPolicies["exemplo/portal/homologation-1"]
			if binding.MinFreeGiB != tc.wantBinding || context.MinFreeGiB != tc.wantContext ||
				binding.Mode != "staged" || binding.MaxBatchBytes != 1<<30 {
				t.Fatalf("políticas efetivas inesperadas: vínculo %+v, contexto %+v", binding, context)
			}

			assertOtherContextTransferReserve(t, inv, tc.levels)
		})
	}
}

func TestResolveRejectsInvalidPreset(t *testing.T) {
	// Cenário: Recusa presets ausentes ou incompatíveis na etapa de resolução
	// Verifica a proteção do resolvedor de modelos em memória, independentemente
	// das validações anteriores de schema e de referências.

	for _, tc := range []struct {
		name, kind, params, code, cause string
	}{
		// Cenário: Recusa preset de logs ausente do índice
		{"missing-log", "logs", "", "reference_missing", "preset inexistente"},
		// Cenário: Recusa parâmetros de logs com tipo incompatível
		{"invalid-log", "logs", `{"format":42}`, "preset_params", "preset de logs inválido"},
		// Cenário: Recusa preset de transferência ausente do índice
		{"missing-transfer", "transfer", "", "reference_missing", "preset inexistente"},
		// Cenário: Recusa parâmetros de transferência com tipo incompatível
		{"invalid-transfer", "transfer", `{"max_batch_bytes":"invalid"}`, "preset_params", "preset de transferência inválido"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := &Inventory{
				LogProfiles:      make(map[string]LogParams),
				TransferPolicies: make(map[string]TransferPolicy),
			}
			ref := "org/" + tc.kind + "/standard@1"
			location := "log-binding/test"

			if tc.kind == "logs" {
				inv.Logs = []LogBinding{{ID: "test", PresetRef: ref, Sources: []LogSource{{Kind: "filesystem"}}}}
			} else {
				location = "transfer-binding/test"
				inv.Transfers = []TransferBinding{{ID: "test", PresetRef: ref}}
			}

			if tc.params != "" {
				inv.Presets = []Preset{{ID: "standard", Kind: tc.kind, Version: 1, Params: []byte(tc.params)}}
			}

			idx, err := inv.index()
			if err != nil {
				t.Fatal(err)
			}

			err = inv.resolve(idx)
			assertFinding(t, err, "semantic", tc.code)

			var finding *ValidationError
			if !errors.As(err, &finding) || finding.Location != location || !strings.Contains(finding.Cause, tc.cause) ||
				len(inv.LogProfiles) != 0 || len(inv.TransferPolicies) != 0 {
				t.Fatalf("invalid preset must not publish effective configuration: %v", err)
			}
		})
	}
}

func TestPolicyReportsResourceWithoutBinding(t *testing.T) {
	// Cenário: Identifica o recurso negado quando a operação não possui vínculo

	inv := &Inventory{Policies: []Policy{{
		ID: "deny-copy", Kind: "access",
		Scope: Scope{Kind: "resource", Ref: "host/app-dev"},
		Rules: PolicyRules{DeniedOperations: []string{"copy"}},
	}}}
	idx := policyScopeIndexes(t)
	request := policyRequest{kind: "transfer", resource: "host/app-dev", actions: []string{"copy"}}
	err := inv.checkPolicy(idx, request)
	assertFinding(t, err, "policy", "operation_denied")

	var finding *ValidationError
	if !errors.As(err, &finding) || finding.Location != request.resource ||
		!strings.Contains(finding.Cause, "deny-copy") {
		t.Fatalf("denial must identify the resource and policy: %v", err)
	}

	request.resource = "host/other"
	if err := inv.checkPolicy(idx, request); err != nil {
		t.Fatalf("resource policy must not affect another resource: %v", err)
	}
}

func applyTransferDefaultPatches(t *testing.T, dir string, levels int) {
	t.Helper()

	patches := []struct{ file, before, after string }{
		{"index.yaml", "  - transfers.yaml\n", "  - transfers.yaml\ndefaults: {transfer: {min_free_gib: 20}}\n"},
		{"projects.yaml", "    label: Portal WAS\n", "    label: Portal WAS\n    defaults: {transfer: {min_free_gib: 30}}\n"},
		{"environments.yaml", "    tier: nonproduction\n", "    tier: nonproduction\n    defaults: {transfer: {min_free_gib: 40}}\n"},
		{"contexts.yaml", "  - project_ref: portal\n", "  - project_ref: portal\n    defaults: {transfer: {min_free_gib: 50}}\n"},
		{"transfers.yaml", "    actions: [copy]\n", "    actions: [copy]\n    settings: {min_free_gib: 60}\n"},
	}
	for _, patch := range patches[:levels] {
		replaceFixtureText(t, dir, patch.file, patch.before, patch.after)
	}
}

func assertOtherContextTransferReserve(t *testing.T, inv *Inventory, levels int) {
	t.Helper()

	other := int64(5)
	if levels >= 3 {
		other = 40
	} else if levels >= 1 {
		other = 20
	}

	if got := inv.TransferPolicies["exemplo/integracao/homologation-1"].MinFreeGiB; got != other {
		t.Fatalf("reserva do outro contexto = %d; esperado %d", got, other)
	}
}

func assertPolicyFailure(t *testing.T, dir, code, location string) {
	t.Helper()

	inv, err := Load(dir)
	assertFinding(t, err, "policy", code)

	var finding *ValidationError
	if !errors.As(err, &finding) || finding.Location != location || finding.Cause == "" || inv != nil {
		t.Fatalf("esperado achado em %s sem inventário parcial: %v", location, err)
	}
}

func fixtureCopy(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	cloneFixture(t, filepath.Join(fixtures, "valid", name), dir)

	return dir
}

func includeFile(t *testing.T, dir, filename, content string) {
	t.Helper()
	write(t, filepath.Join(dir, filename), content)

	raw, err := os.ReadFile(filepath.Join(dir, "index.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(dir, "index.yaml"), string(raw)+"  - "+filename+"\n")
}

func policyScopeIndexes(t *testing.T) *indexes {
	t.Helper()

	inv := &Inventory{
		Projects:     []Project{{ID: "app"}},
		Environments: []Environment{{ID: "development", Tier: "nonproduction"}},
		Contexts:     []Context{{ProjectRef: "app", EnvironmentRef: "development"}},
		Resources:    []Resource{{ID: "app-dev", Kind: "host"}},
		Logs:         []LogBinding{{ID: "service-log", ContextRef: "equipe/app/development"}},
	}
	inv.Manifest.Organization.ID = "equipe"

	index, err := inv.index()
	if err != nil {
		t.Fatal(err)
	}

	return index
}
