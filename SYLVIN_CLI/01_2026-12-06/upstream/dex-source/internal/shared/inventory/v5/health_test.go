package v5

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type healthTimeoutCase struct {
	name                                        string
	organization, project, environment, context int64
	check, settings, want                       int64
}

func TestHealthTimeoutAndCumulativePolicy(t *testing.T) {
	// Cenário: INV-V5-009 — Respeita limite máximo e auditoria de health
	// Dado um check de saúde em produção e uma política de timeout máximo com auditoria
	// Quando o timeout explícito ultrapassar o limite
	// Então a configuração deve ser rejeitada
	// E sem o timeout explícito deve aplicar o limite e exigir auditoria

	dir := fixtureCopy(t, "gitlab-render-health")
	includeFile(t, dir, "policies.yaml", `policies:
  - id: health-prod
    kind: health
    scope: {kind: environment, ref: production}
    rules:
      max_timeout_ms: 4000
      require_audit: true
`)
	_, err := Load(dir)
	assertFinding(t, err, "policy", "health_timeout")

	p := filepath.Join(dir, "health.yaml")

	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}

	write(t, p, strings.Replace(string(raw), "timeout_ms: 5000\n", "", 1))

	inv, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	got := inv.HealthPolicies["portal-public"]
	if got.TimeoutMs != 4000 || !got.RequireAudit {
		t.Fatalf("limite obrigatório de health não foi aplicado: %+v", got)
	}
}

func TestHealthTimeoutPrecedence(t *testing.T) {
	// Cenário: INV-V5-037 — Respeita precedência dos timeouts de health
	// Dado um contexto de saúde v5 com defaults e overrides em diferentes níveis
	// Quando o inventário for carregado a partir de documentos YAML válidos
	// Então deve resolver o timeout conforme a configuração de maior precedência

	for _, tc := range []healthTimeoutCase{
		// Cenário: Usa timeout padrão interno na ausência de configuração
		{name: "built-in default", want: 5000},
		// Cenário: Usa timeout padrão definido na organização
		{name: "organization default", organization: 9000, want: 9000},
		// Cenário: Prioriza timeout do projeto sobre o da organização
		{name: "project default", organization: 9000, project: 8000, want: 8000},
		// Cenário: Prioriza timeout do ambiente sobre o do projeto
		{name: "environment default", organization: 9000, project: 8000, environment: 7000, want: 7000},
		// Cenário: Prioriza timeout do contexto sobre o do ambiente
		{name: "context default", organization: 9000, project: 8000, environment: 7000, context: 6000, want: 6000},
		// Cenário: Prioriza timeout explícito da verificação sobre os defaults
		{name: "explicit check", organization: 9000, project: 8000, environment: 7000, context: 6000, check: 5500, want: 5500},
		// Cenário: Prioriza timeout explícito em settings sobre os defaults
		{name: "explicit settings", organization: 9000, project: 8000, environment: 7000, context: 6000, settings: 4500, want: 4500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := healthTimeoutFixture(t, tc)

			inventory, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			if got := inventory.HealthPolicies["portal-public"].TimeoutMs; got != tc.want {
				t.Fatalf("health timeout = %d; want %d", got, tc.want)
			}
		})
	}
}

func TestHealthTimeoutRejectsDuplicateSettings(t *testing.T) {
	// Cenário: INV-V5-038 — Recusa timeout duplicado no health binding
	// Dado um check de saúde com timeout configurado em check e settings
	// Quando o inventário for validado
	// Então deve rejeitar a configuração com achado de parâmetro duplicado

	dir := fixtureCopy(t, "gitlab-render-health")
	path := filepath.Join(dir, "health.yaml")

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	write(t, path, string(raw)+"    settings:\n      timeout_ms: 4500\n")

	_, err = Load(dir)
	assertFinding(t, err, "semantic", "duplicate_parameter")
}

func TestHealthPresetResolution(t *testing.T) {
	// Cenário: Resolve o timeout do preset de health respeitando configurações mais específicas

	for _, tc := range []struct {
		name, params, organization, check, code string
		want                                    int64
	}{
		// Cenário: Usa timeout padrão quando o preset não define o parâmetro
		{"empty-preset", "{}", "", "", "", 5000},
		// Cenário: Aplica timeout da versão referenciada do preset
		{"preset", "{timeout_ms: 7000}", "", "", "", 7000},
		// Cenário: Prioriza default da organização sobre o preset
		{"organization", "{timeout_ms: 7000}", "6000", "", "", 6000},
		// Cenário: Prioriza timeout explícito do check sobre o preset e a organização
		{"check", "{timeout_ms: 7000}", "6000", "4000", "", 4000},
		// Cenário: Preserva o maior timeout representável no modelo
		{"max-int64", "{timeout_ms: 9223372036854775807}", "", "", "", 9223372036854775807},
		// Cenário: Recusa timeout de preset superior à capacidade do modelo
		{"overflow", "{timeout_ms: 9223372036854775808}", "", "", "document", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "gitlab-render-health")
			includeFile(t, dir, "presets.yaml", "presets:\n  - id: standard\n    kind: health\n    version: 1\n    params: "+tc.params+"\n  - id: standard\n    kind: health\n    version: 2\n    params: {timeout_ms: 9000}\n")
			replaceFixtureText(t, dir, "health.yaml", "    check:\n", "    preset_ref: org/health/standard@1\n    check:\n")
			replaceFixtureText(t, dir, "health.yaml", "      timeout_ms: 5000\n", "")

			if tc.organization != "" {
				replaceFixtureText(t, dir, "index.yaml", "includes:\n", "defaults: {health: {timeout_ms: "+tc.organization+"}}\nincludes:\n")
			}

			if tc.check != "" {
				replaceFixtureText(t, dir, "health.yaml", "      expected_statuses: [200]\n", "      expected_statuses: [200]\n      timeout_ms: "+tc.check+"\n")
			}

			if tc.code != "" {
				assertLoadFailure(t, dir, "schema", tc.code, "presets.yaml", "maximum")
				return
			}

			assertResolvedHealthPreset(t, dir, tc.want)
		})
	}
}

func TestHealthPresetReferences(t *testing.T) {
	// Cenário: Rejeita referências de preset incompatíveis com o health binding

	for _, tc := range []struct {
		name, ref, code string
	}{
		// Cenário: Recusa versão inexistente de um preset de health cadastrado
		{"missing-version", "org/health/standard@2", "reference_missing"},
		// Cenário: Recusa preset de transferência mesmo com identidade cadastrada
		{"wrong-kind", "org/transfer/standard@1", "type_mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "gitlab-render-health")
			includeFile(t, dir, "presets.yaml", `presets:
  - id: standard
    kind: health
    version: 1
    params: {timeout_ms: 7000}
  - id: standard
    kind: transfer
    version: 1
    params: {min_free_gib: 10}
`)
			replaceFixtureText(t, dir, "health.yaml", "    check:\n", "    preset_ref: "+tc.ref+"\n    check:\n")
			assertSemanticFailure(t, dir, tc.code, "health-binding/portal-public")
		})
	}
}

func TestHealthAccessPolicy(t *testing.T) {
	// Cenário: Restringe a operação de health às ações e aos alvos autorizados

	for _, tc := range []struct {
		name, rules, code string
	}{
		// Cenário: Aceita check de endpoint autorizado
		{"allowed", "allowed_operations: [health.check], allowed_targets: [endpoint/portal-health]", ""},
		// Cenário: Recusa check autorizado apenas em outro domínio
		{"foreign-allow", "allowed_operations: [other.check]", "operation_denied"},
		// Cenário: Não aplica negação de outro domínio ao health
		{"foreign-deny", "denied_operations: [other.check]", ""},
		// Cenário: Recusa check não incluído nas operações permitidas
		{"unlisted-operation", "allowed_operations: [status]", "operation_denied"},
		// Cenário: Prioriza negação explícita sobre autorização de check
		{"denied-operation", "allowed_operations: [check], denied_operations: [health.check]", "operation_denied"},
		// Cenário: Recusa check de endpoint fora dos alvos permitidos
		{"unlisted-target", "allowed_targets: [service/portal-prod]", "target_denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "gitlab-render-health")
			includeFile(t, dir, "policies.yaml", "policies:\n  - id: health-access\n    kind: access\n    scope: {kind: binding, ref: health-binding/portal-public}\n    rules: {"+tc.rules+"}\n")

			if tc.code != "" {
				assertPolicyFailure(t, dir, tc.code, "health-binding/portal-public")
				return
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			if got, ok := inv.HealthPolicies["portal-public"]; !ok || got != (HealthPolicy{TimeoutMs: 5000}) {
				t.Fatalf("política autorizada inesperada: %+v", got)
			}
		})
	}
}

func TestHealthPolicyIntersection(t *testing.T) {
	// Cenário: Aplica o menor teto de timeout e preserva auditoria cumulativa

	for _, tc := range []struct {
		name, explicit, code string
		want                 int64
	}{
		// Cenário: Reduz timeout implícito ao menor teto aplicável
		{"implicit", "", "", 3000},
		// Cenário: Aceita timeout explícito exatamente no teto
		{"at-limit", "3000", "", 3000},
		// Cenário: Recusa timeout explícito um milissegundo acima do teto
		{"above-limit", "3001", "health_timeout", 0},
		// Cenário: Preserva timeout explícito inferior aos dois tetos
		{"below-limit", "2500", "", 2500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "gitlab-render-health")

			value := ""
			if tc.explicit != "" {
				value = "      timeout_ms: " + tc.explicit + "\n"
			}

			replaceFixtureText(t, dir, "health.yaml", "      timeout_ms: 5000\n", value)
			includeFile(t, dir, "policies.yaml", `policies:
  - id: global-health
    kind: health
    scope: {kind: organization}
    rules: {max_timeout_ms: 4000, require_audit: true}
  - id: endpoint-health
    kind: health
    scope: {kind: resource, ref: endpoint/portal-health}
    rules: {max_timeout_ms: 3000, require_audit: false}
  - id: other-resource
    kind: health
    scope: {kind: resource, ref: service/portal-prod}
    rules: {max_timeout_ms: 1000}
`)

			if tc.code != "" {
				assertLoadFailure(t, dir, "policy", tc.code, "health-binding/portal-public", "endpoint-health")
				return
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			if got, ok := inv.HealthPolicies["portal-public"]; !ok || got != (HealthPolicy{TimeoutMs: tc.want, RequireAudit: true}) {
				t.Fatalf("política cumulativa inesperada: %+v", got)
			}
		})
	}
}

func TestHealthResourceScopeIsolation(t *testing.T) {
	// Cenário: Não herda defaults nem restrições de projeto em check sem contexto
	dir := fixtureCopy(t, "gitlab-render-health")
	replaceFixtureText(t, dir, "health.yaml", "    context_ref: exemplo/portal/production\n", "    resource_scope_ref: endpoint/portal-health\n")
	replaceFixtureText(t, dir, "health.yaml", "      timeout_ms: 5000\n", "")
	replaceFixtureText(t, dir, "projects.yaml", "    tags: [web]\n", "    tags: [web]\n    defaults: {health: {timeout_ms: 9000}}\n")
	includeFile(t, dir, "policies.yaml", `policies:
  - id: project-health
    kind: health
    scope: {kind: project, ref: portal}
    rules: {max_timeout_ms: 1000}
  - id: resource-health
    kind: health
    scope: {kind: resource, ref: endpoint/portal-health}
    rules: {max_timeout_ms: 3500, require_audit: true}
`)

	inv, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	if got, ok := inv.HealthPolicies["portal-public"]; !ok || got != (HealthPolicy{TimeoutMs: 3500, RequireAudit: true}) ||
		len(inv.Health) != 1 || inv.Health[0].ContextRef != "" || inv.Health[0].ResourceScopeRef != "endpoint/portal-health" {
		t.Fatalf("escopo de health não preservado: %+v", got)
	}
}

func TestResolveHealthRejectsInvalidPreset(t *testing.T) {
	// Cenário: Não publica política efetiva de health com preset inválido em memória

	for _, tc := range []struct {
		name, params, code, cause string
	}{
		// Cenário: Recusa preset de health ausente do índice
		{"missing", "", "reference_missing", "preset inexistente"},
		// Cenário: Recusa timeout de preset com tipo incompatível
		{"invalid", `{"timeout_ms":"invalid"}`, "preset_params", "preset de health inválido"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := &Inventory{HealthPolicies: make(map[string]HealthPolicy)}
			if tc.params != "" {
				inv.Presets = []Preset{{ID: "standard", Kind: "health", Version: 1, Params: []byte(tc.params)}}
			}

			idx, err := inv.index()
			if err != nil {
				t.Fatal(err)
			}

			binding := HealthBinding{ID: "probe", PresetRef: "org/health/standard@1"}
			err = inv.resolveHealth(idx, binding)
			assertFinding(t, err, "semantic", tc.code)

			var finding *ValidationError
			if !errors.As(err, &finding) || finding.Location != "health-binding/probe" ||
				!strings.Contains(finding.Cause, tc.cause) || len(inv.HealthPolicies) != 0 {
				t.Fatalf("invalid health preset must not publish a policy: %v", err)
			}
		})
	}
}

func healthTimeoutFixture(t *testing.T, tc healthTimeoutCase) string {
	t.Helper()

	dir := fixtureCopy(t, "gitlab-render-health")
	patchHealthFixture(t, dir, "health.yaml", "      timeout_ms: 5000\n", "")

	if tc.organization != 0 {
		appendHealthFixture(t, dir, "index.yaml", fmt.Sprintf("defaults:\n  health:\n    timeout_ms: %d\n", tc.organization))
	}

	if tc.project != 0 {
		patchHealthFixture(t, dir, "projects.yaml", "    tags: [web]\n", fmt.Sprintf("    tags: [web]\n    defaults:\n      health:\n        timeout_ms: %d\n", tc.project))
	}

	if tc.environment != 0 {
		patchHealthFixture(t, dir, "environments.yaml", "    tier: production\n", fmt.Sprintf("    tier: production\n    defaults:\n      health:\n        timeout_ms: %d\n", tc.environment))
	}

	if tc.context != 0 {
		patchHealthFixture(t, dir, "contexts.yaml", "    label: Portal · Produção\n", fmt.Sprintf("    label: Portal · Produção\n    defaults:\n      health:\n        timeout_ms: %d\n", tc.context))
	}

	if tc.check != 0 {
		patchHealthFixture(t, dir, "health.yaml", "      expected_statuses: [200]\n", fmt.Sprintf("      expected_statuses: [200]\n      timeout_ms: %d\n", tc.check))
	}

	if tc.settings != 0 {
		appendHealthFixture(t, dir, "health.yaml", fmt.Sprintf("    settings:\n      timeout_ms: %d\n", tc.settings))
	}

	return dir
}

func patchHealthFixture(t *testing.T, dir, filename, before, after string) {
	t.Helper()

	path := filepath.Join(dir, filename)

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(raw), before) {
		t.Fatalf("expected fixture marker %q in %s", before, filename)
	}

	write(t, path, strings.Replace(string(raw), before, after, 1))
}

func appendHealthFixture(t *testing.T, dir, filename, content string) {
	t.Helper()

	path := filepath.Join(dir, filename)

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	write(t, path, string(raw)+content)
}

func assertResolvedHealthPreset(t *testing.T, dir string, want int64) {
	t.Helper()

	inv, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	got, ok := inv.HealthPolicies["portal-public"]
	if !ok || got != (HealthPolicy{TimeoutMs: want}) || len(inv.Health) != 1 ||
		inv.Health[0].PresetRef != "org/health/standard@1" || inv.Health[0].TargetRef != "endpoint/portal-health" {
		t.Fatalf("política ou vínculo de health inesperado: %+v", got)
	}
}
