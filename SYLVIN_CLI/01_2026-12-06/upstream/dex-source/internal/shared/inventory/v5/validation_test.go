package v5

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	schemas "dex/schemas/v5"
)

type invalidFixtureExpectation struct {
	ID      string          `json:"id"`
	Stage   string          `json:"stage"`
	Code    string          `json:"code"`
	Base    string          `json:"base"`
	Replace json.RawMessage `json:"replace"`
}

const fixtures = "../../../../testdata/inventory/v5"

func TestValidInventoryV5(t *testing.T) {
	// Cenário: INV-V5-001 — Carrega inventários v5 válidos
	// Dado um conjunto de organizações com fixtures v5 válidas
	// Quando cada inventário for carregado
	// Então deve preservar versão 5 e identificador de organização
	// Subteste: "ftp-nonproduction" — Carrega inventário v5 válido de FTP em ambiente não produtivo
	// Subteste: "gitlab-render-health" — Carrega inventário v5 válido de GitLab, Render e verificações de saúde
	// Subteste: "org-alfa" — Carrega inventário v5 válido de organização Alfa
	// Subteste: "org-beta" — Carrega inventário v5 válido de organização Beta
	// Subteste: "platform-openshift" — Carrega inventário v5 válido de plataforma OpenShift
	// Subteste: "policies-presets" — Carrega inventário v5 válido de políticas e presets
	// Subteste: "provider-profiles" — Carrega inventário v5 válido de perfis de provedores
	// Subteste: "repo-only" — Carrega inventário v5 válido de projeto com repositório sem implantação
	// Subteste: "websphere-shared-host" — Carrega inventário v5 válido de WebSphere em host compartilhado
	// Subteste: "wildfly-jboss" — Carrega inventário v5 válido de WildFly e JBoss EAP

	valid := filepath.Join(fixtures, "valid")

	dirs, err := os.ReadDir(valid)
	if err != nil {
		t.Fatal(err)
	}

	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}

		t.Run(dir.Name(), func(t *testing.T) {
			got, err := Load(filepath.Join(valid, dir.Name()))
			if err != nil {
				t.Fatal(err)
			}

			if got.Manifest.Version != 5 || got.Manifest.Organization.ID == "" {
				t.Fatal("manifesto não foi resolvido")
			}
		})
	}
}

func TestTwoOrganizationsReuseLocalIdentifiers(t *testing.T) {
	// Cenário: INV-V5-002 — Isola organizações com identificadores locais repetidos
	// Dado um catálogo contendo duas organizações com nomes de recursos locais reutilizados
	// Quando o catálogo for validado
	// Então deve preservar ambas as organizações e seus projetos
	// E deve rejeitar a inclusão duplicada da mesma organização

	valid := filepath.Join(fixtures, "valid")

	catalog, err := ValidateCatalog(filepath.Join(valid, "org-alfa"), filepath.Join(valid, "org-beta"))
	if err != nil {
		t.Fatal(err)
	}

	if len(catalog) != 2 || catalog["alfa"] == nil || catalog["beta"] == nil ||
		len(catalog["alfa"].Projects) != 1 || len(catalog["beta"].Projects) != 1 ||
		catalog["alfa"].Manifest.Organization.ID != "alfa" || catalog["beta"].Manifest.Organization.ID != "beta" ||
		catalog["alfa"].Projects[0].ID != "portal" || catalog["beta"].Projects[0].ID != "portal" {
		t.Fatalf("catálogo não isolou as organizações: %v", len(catalog))
	}

	assertDuplicateOrganization(t, valid)
}

func TestPresetAndRestrictiveTransferPolicies(t *testing.T) {
	// Cenário: INV-V5-003 — Combina presets com políticas restritivas de transferência
	// Dado um inventário com perfis de logs, presets e políticas de transferência
	// Quando a configuração for resolvida
	// Então deve preservar formato, fuso e filtro do perfil WAS
	// E deve aplicar os limites e o modo de transferência esperados

	dir := filepath.Join(fixtures, "valid", "policies-presets")

	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	profile, ok := got.LogProfiles["portal-hml"]
	if !ok || profile.Format != "was" || profile.Timezone != "America/Sao_Paulo" ||
		(profile.JVMRegex == "" || !strings.Contains(profile.JVMRegex, "Srv")) || len(profile.AppPrefixes) != 1 {
		t.Fatalf("perfil de logs incorreto: %+v", profile)
	}

	policy, ok := got.TransferPolicies["exemplo/portal/homologation-1"]
	if !ok || policy.MinFreeGiB != 20 || policy.MaxBatchBytes != 104857600 || policy.Mode != "staged" {
		t.Fatalf("políticas não combinadas por restrição: %+v", policy)
	}
}

func TestInvalidSemanticAndPolicyFixtures(t *testing.T) {
	// Cenário: INV-V5-004 — Rejeita fixtures semânticas e políticas inválidas
	// Dado um conjunto de fixtures inválidas com estágio e diagnóstico esperado
	// Quando cada configuração v5 for carregada
	// Então deve rejeitar o cenário e preservar a identificação da falha
	// Subteste: "policy/batch-too-large" — Recusa política com lote acima do limite permitido
	// Subteste: "policy/ftp-production" — Recusa uso de FTP inseguro em produção
	// Subteste: "semantic/duplicate-context" — Recusa contextos com identidade duplicada
	// Subteste: "semantic/foreign-context" — Recusa referência a contexto de outra organização
	// Subteste: "semantic/preset-version-missing" — Recusa referência a versão inexistente de preset
	// Subteste: "semantic/resource-cycle" — Recusa ciclo de referências entre recursos
	// Subteste: "semantic/unknown-project" — Recusa referência a projeto não declarado
	// Subteste: "semantic/workload-provider-mismatch" — Recusa workload com provedor incompatível

	for _, stage := range []string{"semantic", "policy"} {
		t.Run(stage, func(t *testing.T) {
			checkInvalidFixtureStage(t, stage)
		})
	}
}

func TestRejectsInvalidCredentialScopeAndUnsafeIncludes(t *testing.T) {
	// Cenário: INV-V5-005 — Recusa credenciais externas e includes inseguros
	// Dado um inventário com referências de credencial fora da organização ou includes inseguros
	// Quando os documentos forem carregados
	// Então deve rejeitar o escopo incorreto, links, travessias e YAML incompatível

	t.Run("credential-scope", func(t *testing.T) {
		// Cenário: Recusa referência de credencial de outra organização
		tmp := t.TempDir()
		cloneFixture(t, filepath.Join(fixtures, "valid", "repo-only"), tmp)

		raw, err := os.ReadFile(filepath.Join(tmp, "connections.yaml"))
		if err != nil {
			t.Fatal(err)
		}

		write(t, filepath.Join(tmp, "connections.yaml"), strings.Replace(string(raw), "exemplo/github/main", "outra/github/main", 1))
		_, err = Load(tmp)
		assertFinding(t, err, "semantic", "secret_scope")
	})
	t.Run("symlink-include", func(t *testing.T) {
		// Cenário: Recusa include por link simbólico para arquivo externo
		tmp := t.TempDir()
		write(t, filepath.Join(tmp, "index.yaml"), `version: 5
organization: {id: exemplo, label: Exemplo}
includes: [outside.yaml]
`)
		target := filepath.Join(t.TempDir(), "outside.yaml")
		write(t, target, `projects: []
`)

		if err := os.Symlink(target, filepath.Join(tmp, "outside.yaml")); err != nil {
			t.Skipf("symlink não suportado: %v", err)
		}

		_, err := Load(tmp)
		assertFinding(t, err, "parse", "include")
	})
	t.Run("include-traversal", func(t *testing.T) {
		// Cenário: Recusa include que percorre diretório acima da raiz
		tmp := t.TempDir()
		write(t, filepath.Join(tmp, "index.yaml"), `version: 5
organization: {id: exemplo, label: Exemplo}
includes: [../outside.yaml]
`)

		_, err := Load(tmp)
		if err == nil {
			t.Fatal("include com traversal foi aceito")
		}
	})
	t.Run("duplicate-key", func(t *testing.T) {
		// Cenário: Recusa chave YAML duplicada no documento
		_, _, err := schemas.Parse("projects.yaml", []byte(`projects:
  - id: portal
    id: duplicado
    label: Portal
`))
		if err == nil {
			t.Fatal("chave YAML repetida foi aceita")
		}
	})
	t.Run("multiple-yaml-docs", func(t *testing.T) {
		// Cenário: Recusa múltiplos documentos YAML no mesmo fragmento
		_, _, err := schemas.Parse("projects.yaml", []byte(`projects: []
---
projects: []
`))
		if err == nil {
			t.Fatal("múltiplos documentos foram aceitos")
		}
	})
}

func TestRejectsForbiddenOperationViaPolicy(t *testing.T) {
	// Cenário: INV-V5-006 — Bloqueia operação expressamente proibida por política
	// Dado um inventário com política que proíbe deploy no ambiente de produção
	// Quando as políticas forem validadas
	// Então deve retornar o achado de operação negada

	tmp := t.TempDir()
	cloneFixture(t, filepath.Join(fixtures, "valid", "gitlab-render-health"), tmp)

	policy := `policies:
  - id: no-deploy
    kind: deployments
    scope: {kind: environment, ref: production}
    rules:
      denied_operations: [deploy]
`
	write(t, filepath.Join(tmp, "policies.yaml"), policy)

	raw, err := os.ReadFile(filepath.Join(tmp, "index.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(tmp, "index.yaml"), strings.Replace(string(raw), "  - health.yaml\n", "  - health.yaml\n  - policies.yaml\n", 1))
	_, err = Load(tmp)
	assertFinding(t, err, "policy", "operation_denied")
}

func TestValidationErrorPreservesCauseWithoutLeakingSecrets(t *testing.T) {
	// Cenário: INV-V5-007 — Identifica falhas de validação preservando causas
	// Dado um manifesto ausente e um erro semântico com códigos conhecidos
	// Quando os erros de validação forem examinados
	// Então deve preservar a causa do arquivo ausente e os campos do erro tipado
	// E não deve inventar uma causa de I/O para o achado semântico

	missing := filepath.Join(t.TempDir(), "org-inexistente")

	_, err := Load(missing)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("manifesto ausente deve preservar causa original: %v", err)
	}

	var detail *ValidationError
	if !errors.As(err, &detail) || detail.Stage != "parse" ||
		detail.Code != "manifest" || detail.Location != "index.yaml" ||
		!strings.Contains(detail.Error(), "index.yaml") {
		t.Fatalf("erro tipado deve identificar estágio, código e documento: %v", err)
	}

	// A causa técnica é acessível a erros.Is, mas não alteramos a política
	// de não incluir segredos em mensagens de erros semânticos.
	semantic := invalid("semantic", "reference_missing", "log-binding/example", "recurso inexistente")
	if errors.Unwrap(semantic) != nil || !strings.Contains(semantic.Error(), "reference_missing") {
		t.Fatalf("erro semântico não possui causa de IO: %v", semantic)
	}
}

func TestSafeRelativeRejectsAmbiguousSubpaths(t *testing.T) {
	// Cenário: INV-V5-036 — Aceita somente subdiretórios relativos seguros
	// Dado um conjunto de subdiretórios válidos e caminhos inseguros
	// Quando cada nome relativo for validado
	// Então deve aceitar os caminhos normalizados
	// E deve rejeitar travessias, caminhos absolutos e separadores incompatíveis

	for _, tc := range []struct {
		value string
		want  bool
	}{
		{".", true},
		{"src/pkg", true},
		{"config/env", true},
		{"", false},
		{"../secrets", false},
		{"a/../b", false},
		{"a/./b", false},
		{"a//b", false},
		{"/etc/passwd", false},
		{"a\\b", false},
	} {
		if got := safeRelative(tc.value); got != tc.want {
			t.Fatalf("subdiretório %q foi classificado incorretamente: %t", tc.value, got)
		}
	}
}

func TestSemanticReferences(t *testing.T) {
	// Cenário: Rejeita referências e caminhos semanticamente inválidos
	// Subtestes partem de documentos estruturalmente válidos e conferem o achado exato.
	for _, tc := range []struct {
		name, fixture, file, before, after, code, location string
	}{
		// Cenário: Recusa contexto com ambiente não declarado
		{"missing-environment", "gitlab-render-health", "contexts.yaml", "environment_ref: production", "environment_ref: missing", "reference_missing", "context/exemplo/portal/missing"},
		// Cenário: Recusa conexão vinculada a recurso inexistente
		{"missing-connection-target", "policies-presets", "connections.yaml", "target_ref: host/was-01", "target_ref: host/missing", "reference_missing", "connection/was-01-sftp"},
		// Cenário: Recusa integração sem conexão declarada
		{"missing-integration-connection", "gitlab-render-health", "integrations.yaml", "connection_ref: gitlab-api", "connection_ref: missing", "reference_missing", "integration/gitlab-main"},
		// Cenário: Recusa recurso associado a integração inexistente
		{"missing-integration", "gitlab-render-health", "resources.yaml", "integration_ref: gitlab-main", "integration_ref: missing", "reference_missing", "resource/repository/portal-source"},
		// Cenário: Recusa recurso associado a integração de outro provider
		{"integration-provider-mismatch", "gitlab-render-health", "resources.yaml", "integration_ref: gitlab-main", "integration_ref: render-main", "provider_mismatch", "resource/repository/portal-source"},
		// Cenário: Recusa workload associado a cluster inexistente
		{"missing-cluster", "platform-openshift", "resources.yaml", "cluster_ref: cluster/ocp-main", "cluster_ref: cluster/missing", "reference_missing", "resource/workload/api-workload"},
		// Cenário: Recusa vínculo de repositório com projeto inexistente
		{"missing-repository-project", "gitlab-render-health", "repositories.yaml", "project_ref: portal", "project_ref: missing", "reference_missing", "project-repository/portal-primary"},
		// Cenário: Recusa vínculo com repositório inexistente
		{"missing-repository", "gitlab-render-health", "repositories.yaml", "repository_ref: repository/portal-source", "repository_ref: repository/missing", "reference_missing", "project-repository/portal-primary"},
		// Cenário: Recusa subdiretório de repositório com travessia
		{"unsafe-subdirectory", "gitlab-render-health", "repositories.yaml", "subdirectory: .", "subdirectory: src/../private", "unsafe_path", "project-repository/portal-primary"},
		// Cenário: Recusa origem de logs com recurso inexistente
		{"missing-log-resource", "policies-presets", "logs.yaml", "resource_ref: host/was-01", "resource_ref: host/missing", "reference_missing", "log-binding/portal-hml"},
		// Cenário: Recusa origem de logs sem conexão declarada
		{"missing-log-connection", "policies-presets", "logs.yaml", "connection_ref: was-01-sftp", "connection_ref: missing", "reference_missing", "log-binding/portal-hml"},
		// Cenário: Recusa raiz de logs não normalizada
		{"unsafe-log-root", "policies-presets", "logs.yaml", "/srv/logs/portal", "/srv/logs/../private", "unsafe_path", "log-binding/portal-hml"},
		// Cenário: Recusa origem FTP quando o contexto não está declarado
		{"missing-ftp-context", "ftp-nonproduction", "logs.yaml", "context_ref: equipe/portal/staging", "context_ref: equipe/portal/missing", "reference_missing", "log-binding/portal-staging"},
		// Cenário: Recusa origem de plataforma com workload inexistente
		{"missing-platform-resource", "platform-openshift", "logs.yaml", "resource_ref: workload/api-workload", "resource_ref: workload/missing", "reference_missing", "log-binding/api-prod"},
		// Cenário: Recusa deploy em contexto inexistente
		{"missing-deploy-context", "gitlab-render-health", "deployments.yaml", "context_ref: exemplo/portal/production", "context_ref: exemplo/portal/missing", "reference_missing", "deployment-binding/portal-prod"},
		// Cenário: Recusa deploy sem destino declarado
		{"missing-deploy-target", "gitlab-render-health", "deployments.yaml", "target_ref: service/portal-prod", "target_ref: service/missing", "reference_missing", "deployment-binding/portal-prod"},
		// Cenário: Recusa deploy sem vínculo de repositório declarado
		{"missing-deploy-repository", "gitlab-render-health", "deployments.yaml", "repository_binding_ref: project-repository/portal-primary", "repository_binding_ref: project-repository/missing", "reference_missing", "deployment-binding/portal-prod"},
		// Cenário: Recusa deploy com preset inexistente
		{"missing-deploy-preset", "gitlab-render-health", "deployments.yaml", "    actions: [status, deploy]", "    actions: [status, deploy]\n    preset_ref: org/deployments/missing@1", "reference_missing", "deployment-binding/portal-prod"},
		// Cenário: Recusa health em contexto inexistente
		{"missing-health-context", "gitlab-render-health", "health.yaml", "context_ref: exemplo/portal/production", "context_ref: exemplo/portal/missing", "reference_missing", "health-binding/portal-public"},
		// Cenário: Recusa health com escopo de recurso inexistente
		{"missing-health-scope", "gitlab-render-health", "health.yaml", "context_ref: exemplo/portal/production", "resource_scope_ref: service/missing", "reference_missing", "health-binding/portal-public"},
		// Cenário: Recusa health com destino inexistente
		{"missing-health-target", "gitlab-render-health", "health.yaml", "target_ref: endpoint/portal-health", "target_ref: endpoint/missing", "reference_missing", "health-binding/portal-public"},
		// Cenário: Recusa health HTTP associado a recurso incompatível
		{"health-protocol-mismatch", "gitlab-render-health", "health.yaml", "target_ref: endpoint/portal-health", "target_ref: service/portal-prod", "health_protocol", "health-binding/portal-public"},
		// Cenário: Recusa health com preset inexistente
		{"missing-health-preset", "gitlab-render-health", "health.yaml", "    check:", "    preset_ref: org/health/missing@1\n    check:", "reference_missing", "health-binding/portal-public"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, tc.fixture)
			replaceFixtureText(t, dir, tc.file, tc.before, tc.after)
			assertSemanticFailure(t, dir, tc.code, tc.location)
		})
	}
}

func TestPlatformLogStructure(t *testing.T) {
	// Cenário: Rejeita origens de logs de plataforma estruturalmente inválidas

	for _, tc := range []struct {
		name, file, before, after, cause string
	}{
		// Cenário: Recusa workload sem referência de integração
		{"missing-integration", "resources.yaml", "    integration_ref: ocp-main\n    spec:\n      cluster_ref:", "    spec:\n      cluster_ref:", "integration_ref"},
		// Cenário: Recusa referência de integração vazia
		{"empty-integration", "resources.yaml", "    integration_ref: ocp-main\n    spec:\n      cluster_ref:", "    integration_ref: \"\"\n    spec:\n      cluster_ref:", "integration_ref"},
		// Cenário: Recusa tipo de origem de logs desconhecido
		{"unknown-source", "logs.yaml", "kind: platform", "kind: unknown", "kind"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "platform-openshift")
			replaceFixtureText(t, dir, tc.file, tc.before, tc.after)
			assertLoadFailure(t, dir, "schema", "document", tc.file, tc.cause)
		})
	}
}

func TestMonitoringAndReleaseBindings(t *testing.T) {
	// Cenário: Preserva vínculos declarativos de monitoring e release e rejeita referências inválidas

	t.Run("valid", func(t *testing.T) {
		// Cenário: Carrega vínculos de monitoramento, observabilidade e release
		dir := monitoringReleaseFixture(t)

		inv, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}

		if len(inv.Monitoring) != 1 || inv.Monitoring[0].MonitorTargetRef != "monitor-target/portal-monitor" ||
			inv.Monitoring[0].ServiceResourceRef != "service/portal-prod" ||
			len(inv.Releases) != 1 || inv.Releases[0].ProjectRef != "portal" ||
			inv.Releases[0].RepositoryBindingRef != "project-repository/portal-primary" ||
			inv.Releases[0].PresetRef != "org/release/standard@1" ||
			len(inv.Logs) != 1 || len(inv.Logs[0].Sources) != 1 ||
			inv.Logs[0].Sources[0].MonitorTargetRef != "monitor-target/portal-monitor" {
			t.Fatal("declarative bindings were not preserved")
		}
	})

	for _, tc := range []struct {
		name, file, before, after, code, location string
	}{
		// Cenário: Recusa monitoramento em contexto inexistente
		{"missing-monitor-context", "monitoring.yaml", "exemplo/portal/production", "exemplo/portal/missing", "reference_missing", "monitoring-binding/portal-monitor"},
		// Cenário: Recusa monitoramento com alvo inexistente
		{"missing-monitor-target", "monitoring.yaml", "monitor-target/portal-monitor", "monitor-target/missing", "reference_missing", "monitoring-binding/portal-monitor"},
		// Cenário: Recusa monitoramento com serviço inexistente
		{"missing-monitor-service", "monitoring.yaml", "service/portal-prod", "service/missing", "reference_missing", "monitoring-binding/portal-monitor"},
		// Cenário: Recusa logs de observabilidade com alvo inexistente
		{"missing-observability-target", "logs.yaml", "monitor-target/portal-monitor", "monitor-target/missing", "reference_missing", "log-binding/portal-observability"},
		// Cenário: Recusa release de projeto inexistente
		{"missing-release-project", "releases.yaml", "project_ref: portal", "project_ref: missing", "reference_missing", "release-binding/portal-release"},
		// Cenário: Recusa release com vínculo de repositório inexistente
		{"missing-release-repository", "releases.yaml", "project-repository/portal-primary", "project-repository/missing", "reference_missing", "release-binding/portal-release"},
		// Cenário: Recusa release com preset inexistente
		{"missing-release-preset", "releases.yaml", "org/release/standard@1", "org/release/missing@1", "reference_missing", "release-binding/portal-release"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := monitoringReleaseFixture(t)
			replaceFixtureText(t, dir, tc.file, tc.before, tc.after)
			assertSemanticFailure(t, dir, tc.code, tc.location)
		})
	}
}

func TestClusterCompatibility(t *testing.T) {
	// Cenário: Valida o provider e a integração compartilhados pelo workload e pelo cluster

	for _, tc := range []struct {
		name, cluster, cause string
	}{
		// Cenário: Aceita workload com cluster da mesma integração
		{"matching", "ocp-main", ""},
		// Cenário: Recusa workload com cluster de outro provider
		{"different-provider", "k8s-other", "cluster de outro provider"},
		// Cenário: Recusa workload com cluster de outra integração do mesmo provider
		{"different-integration", "ocp-other", "integrações distintas"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "platform-openshift")
			replaceFixtureText(t, dir, "integrations.yaml", "integrations:\n", `integrations:
  - id: k8s-other
    provider: kubernetes
    connection_ref: ocp-api
    spec: {}
  - id: ocp-other
    provider: openshift
    connection_ref: ocp-api
    spec: {}
`)
			replaceFixtureText(t, dir, "resources.yaml", "resources:\n", `resources:
  - id: k8s-other
    kind: cluster
    provider: kubernetes
    integration_ref: k8s-other
    spec: {}
  - id: ocp-other
    kind: cluster
    provider: openshift
    integration_ref: ocp-other
    spec: {}
`)
			replaceFixtureText(t, dir, "resources.yaml", "cluster_ref: cluster/ocp-main", "cluster_ref: cluster/"+tc.cluster)

			inv, err := Load(dir)
			if tc.cause == "" {
				assertCompatibleWorkload(t, inv, err)
				return
			}

			assertFinding(t, err, "semantic", "provider_mismatch")

			var finding *ValidationError
			if !errors.As(err, &finding) || finding.Location != "resource/workload/api-workload" ||
				!strings.Contains(finding.Cause, tc.cause) || inv != nil {
				t.Fatalf("expected cluster compatibility rejection: %v", err)
			}
		})
	}
}

func TestRepositoryProjectIsolation(t *testing.T) {
	// Cenário: Impede deploy e release com vínculo de repositório de outro projeto

	t.Run("deployment", func(t *testing.T) {
		// Cenário: Recusa origem de deploy pertencente a outro projeto declarado
		dir := fixtureCopy(t, "gitlab-render-health")
		replaceFixtureText(t, dir, "projects.yaml", "projects:\n", "projects:\n  - id: billing\n    label: Billing\n")
		replaceFixtureText(t, dir, "repositories.yaml", "project_ref: portal", "project_ref: billing")
		assertSemanticFailure(t, dir, "repository_project", "deployment-binding/portal-prod")
	})
	t.Run("release", func(t *testing.T) {
		// Cenário: Recusa release associado a repositório de outro projeto declarado
		dir := monitoringReleaseFixture(t)
		replaceFixtureText(t, dir, "projects.yaml", "projects:\n", "projects:\n  - id: billing\n    label: Billing\n")
		replaceFixtureText(t, dir, "releases.yaml", "project_ref: portal", "project_ref: billing")
		assertSemanticFailure(t, dir, "repository_project", "release-binding/portal-release")
	})
}

func TestPlatformHealthTarget(t *testing.T) {
	// Cenário: Distingue health de plataforma de verificações de endpoint

	for _, tc := range []struct {
		name, target, code string
	}{
		// Cenário: Aceita verificação de status de serviço de plataforma
		{"service", "service/portal-prod", ""},
		// Cenário: Recusa endpoint HTTP como alvo de health de plataforma
		{"endpoint", "endpoint/portal-health", "health_target"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "gitlab-render-health")
			write(t, filepath.Join(dir, "health.yaml"), "health_bindings:\n  - id: portal-status\n    resource_scope_ref: service/portal-prod\n    target_ref: "+tc.target+"\n    check: {kind: platform, check_type: status}\n")

			if tc.code != "" {
				assertSemanticFailure(t, dir, tc.code, "health-binding/portal-status")
				return
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			policy, ok := inv.HealthPolicies["portal-status"]
			if len(inv.Health) != 1 || inv.Health[0].Check.Kind != "platform" ||
				inv.Health[0].TargetRef != tc.target || !ok || policy.TimeoutMs != 5000 {
				t.Fatalf("unexpected platform health binding or policy: %+v", policy)
			}
		})
	}
}

func TestInventoryPreservesValidationPrecedence(t *testing.T) {
	// Cenário: Prioriza erros de topologia antes das restrições de logs
	// Dado um inventário com conexão inexistente e raiz de logs insegura
	// Quando as referências forem validadas
	// Então deve preservar a ordem dos diagnósticos sem retornar inventário parcial

	dir := fixtureCopy(t, "policies-presets")
	replaceFixtureText(t, dir, "connections.yaml", "target_ref: host/was-01", "target_ref: host/missing")
	replaceFixtureText(t, dir, "logs.yaml", "/srv/logs/portal", "/srv/logs/../private")
	assertSemanticFailure(t, dir, "reference_missing", "connection/was-01-sftp")

	replaceFixtureText(t, dir, "connections.yaml", "target_ref: host/missing", "target_ref: host/was-01")
	assertSemanticFailure(t, dir, "unsafe_path", "log-binding/portal-hml")
}

func TestTransferBindingValidation(t *testing.T) {
	// Cenário: Valida contexto, origens, destinos e preset de transferência antes da resolução

	for _, tc := range []struct {
		name, before, after, code string
	}{
		// Cenário: Aceita transferência com endpoints autorizados e preset existente
		{"valid", "", "", ""},
		// Cenário: Recusa transferência em contexto inexistente
		{"missing-context", "exemplo/portal/homologation-1", "exemplo/portal/missing", "reference_missing"},
		// Cenário: Recusa origem de transferência inexistente
		{"missing-source", "source:\n      resource_ref: host/was-hml-01", "source:\n      resource_ref: host/missing", "reference_missing"},
		// Cenário: Recusa destino de transferência inexistente
		{"missing-destination", "destination:\n      resource_ref: host/was-hml-01", "destination:\n      resource_ref: host/missing", "reference_missing"},
		// Cenário: Recusa conexão inexistente na origem de transferência
		{"missing-connection", "connection_ref: was-hml-sftp\n      read_roots:", "connection_ref: missing\n      read_roots:", "reference_missing"},
		// Cenário: Recusa conexão HTTPS como transporte de arquivos
		{"invalid-transport", "connection_ref: was-hml-sftp\n      publish_roots:", "connection_ref: host-api\n      publish_roots:", "transport_mismatch"},
		// Cenário: Recusa raiz de publicação com travessia
		{"unsafe-root", "/srv/output", "/srv/output/../private", "unsafe_path"},
		// Cenário: Recusa transferência com preset inexistente
		{"missing-preset", "org/transfer/standard@1", "org/transfer/missing@1", "reference_missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := transferValidationFixture(t)
			if tc.code != "" {
				replaceFixtureText(t, dir, "transfers.yaml", tc.before, tc.after)
				assertSemanticFailure(t, dir, tc.code, "transfer-binding/copy-portal")

				return
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			policy, ok := inv.TransferPolicies["transfer-binding/copy-portal"]
			if len(inv.Transfers) != 1 || len(inv.Transfers[0].Destination.PublishRoots) != 1 ||
				inv.Transfers[0].Destination.PublishRoots[0] != "/srv/output" ||
				!ok || policy.MinFreeGiB != 10 || policy.Mode != "staged" {
				t.Fatalf("unexpected transfer binding or effective policy: %+v", policy)
			}
		})
	}
}

func TestLogsRejectNonFileTransport(t *testing.T) {
	// Cenário: Recusa conexão HTTPS em origem de logs filesystem
	dir := transferValidationFixture(t)
	replaceFixtureText(t, dir, "logs.yaml", "id: portal-hml\n    context_ref: exemplo/portal/homologation-1\n    actions: [list, get, search]\n    sources:\n      - kind: filesystem\n        resource_ref: host/was-hml-01\n        connection_ref: was-hml-sftp", "id: portal-hml\n    context_ref: exemplo/portal/homologation-1\n    actions: [list, get, search]\n    sources:\n      - kind: filesystem\n        resource_ref: host/was-hml-01\n        connection_ref: host-api")
	assertSemanticFailure(t, dir, "transport_mismatch", "log-binding/portal-hml")
}

func TestInventoryRejectsUnknownPolicyScope(t *testing.T) {
	// Cenário: Recusa política com referência a vínculo não declarado no inventário
	dir := fixtureCopy(t, "gitlab-render-health")
	includeFile(t, dir, "policies.yaml", `policies:
  - id: restrict-missing
    kind: access
    scope: {kind: binding, ref: deployment-binding/missing}
    rules: {denied_operations: [deploy]}
`)
	assertSemanticFailure(t, dir, "reference_missing", "policy/access/restrict-missing")
}

func TestSemanticValidationRejectsInvalidLogSource(t *testing.T) {
	// Cenário: Recusa origens de logs inválidas no modelo em memória
	// A validação semântica preserva estas proteções mesmo quando não há
	// um documento YAML a ser validado pelo schema.

	for _, tc := range []struct {
		name, kind, code, cause string
	}{
		// Cenário: Recusa origem de plataforma sem integração associada
		{"missing-integration", "platform", "integration_required", "logs de plataforma exigem integração"},
		// Cenário: Recusa origem com tipo não suportado
		{"unknown-source", "unknown", "source_kind", "tipo de origem de logs não suportado"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := &Inventory{
				Projects:     []Project{{ID: "app"}},
				Environments: []Environment{{ID: "development", Tier: "nonproduction"}},
				Contexts:     []Context{{ProjectRef: "app", EnvironmentRef: "development"}},
				Resources:    []Resource{{ID: "app", Kind: "service"}},
				Logs: []LogBinding{{
					ID: "app-log", ContextRef: "equipe/app/development", Actions: []string{"list"},
					Sources: []LogSource{{Kind: tc.kind, ResourceRef: "service/app"}},
				}},
				LogProfiles: make(map[string]LogParams),
			}
			inv.Manifest.Organization.ID = "equipe"
			err := inv.validate()
			assertFinding(t, err, "semantic", tc.code)

			var finding *ValidationError
			if !errors.As(err, &finding) || finding.Location != "log-binding/app-log" ||
				finding.Cause != tc.cause || len(inv.LogProfiles) != 0 {
				t.Fatalf("invalid source must not publish an effective profile: %v", err)
			}
		})
	}
}

func TestContextTierDoesNotInferMissingContext(t *testing.T) {
	// Cenário: Não classifica contexto desconhecido como ambiente não produtivo

	idx := policyScopeIndexes(t)
	if got := idx.contextTier("equipe/app/development"); got != "nonproduction" {
		t.Fatalf("declared context tier: %q", got)
	}

	if got := idx.contextTier("equipe/app/missing"); got != "" {
		t.Fatalf("unknown context must not receive a tier: %q", got)
	}
}

func assertDuplicateOrganization(t *testing.T, valid string) {
	t.Helper()

	duplicate, err := ValidateCatalog(filepath.Join(valid, "org-alfa"), filepath.Join(valid, "org-alfa"))

	var finding *ValidationError
	if duplicate != nil || !errors.As(err, &finding) || finding.Stage != "semantic" ||
		finding.Code != "organization_duplicate" || finding.Location != "organization/alfa" {
		t.Fatalf("duplicate organization must reject the entire catalog: %+v / %v", duplicate, err)
	}
}

func checkInvalidFixtureStage(t *testing.T, stage string) {
	t.Helper()

	base := filepath.Join(fixtures, "invalid", stage)

	dirs, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}

	count := 0

	for _, entry := range dirs {
		if !entry.IsDir() {
			continue
		}

		count++

		t.Run(entry.Name(), func(t *testing.T) {
			checkInvalidInventoryFixture(t, filepath.Join(base, entry.Name()), stage)
		})
	}

	if count < 2 {
		t.Fatalf("fixtures de %s insuficientes: %d", stage, count)
	}
}

func checkInvalidInventoryFixture(t *testing.T, dir, stage string) {
	t.Helper()

	meta, err := os.ReadFile(filepath.Join(dir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}

	var expected invalidFixtureExpectation
	if err := json.Unmarshal(meta, &expected); err != nil {
		t.Fatal(err)
	}

	if expected.Stage != stage || expected.ID == "" || expected.Code == "" {
		t.Fatalf("expectativa inválida: %s", meta)
	}

	tmp := prepareInvalidInventoryFixture(t, dir, expected)
	assertInvalidInventoryFixture(t, tmp, expected)
}

func prepareInvalidInventoryFixture(t *testing.T, dir string, expected invalidFixtureExpectation) string {
	t.Helper()

	tmp := t.TempDir()
	if expected.Base != "" {
		cloneFixture(t, filepath.Join(fixtures, expected.Base), tmp)
	} else {
		write(t, filepath.Join(tmp, "index.yaml"), `version: 5
organization: {id: exemplo, label: Exemplo}
includes: [resources.yaml]
`)
	}

	applyInvalidFixtureReplacement(t, dir, tmp, expected.Replace)

	return tmp
}

func applyInvalidFixtureReplacement(t *testing.T, dir, tmp string, replacement json.RawMessage) {
	t.Helper()

	if len(replacement) == 0 {
		raw, err := os.ReadFile(filepath.Join(dir, "input.yaml"))
		if err != nil {
			t.Fatal(err)
		}

		write(t, filepath.Join(tmp, "resources.yaml"), string(raw))

		return
	}

	var single string
	if json.Unmarshal(replacement, &single) == nil {
		replaceSingleFixtureFile(t, dir, tmp, single)
		return
	}

	var patches map[string]string
	if err := json.Unmarshal(replacement, &patches); err != nil {
		t.Fatal(err)
	}

	for name, source := range patches {
		raw, err := os.ReadFile(filepath.Join(dir, source))
		if err != nil {
			t.Fatal(err)
		}

		write(t, filepath.Join(tmp, name), string(raw))
	}
}

func replaceSingleFixtureFile(t *testing.T, dir, tmp, single string) {
	t.Helper()

	fixtureFile := filepath.Join(dir, "input.yaml")
	if _, err := os.Stat(fixtureFile); os.IsNotExist(err) {
		fixtureFile = filepath.Join(dir, single)
	}

	raw, err := os.ReadFile(fixtureFile)
	if err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(tmp, single), string(raw))
}

func assertInvalidInventoryFixture(t *testing.T, tmp string, expected invalidFixtureExpectation) {
	t.Helper()

	got, err := Load(tmp)
	if err == nil || got != nil {
		t.Fatal("configuração inválida foi aceita")
	}

	var finding *ValidationError
	if !errors.As(err, &finding) {
		t.Fatalf("esperado ValidationError, recebido %T: %v", err, err)
	}

	if finding.Stage != expected.Stage || finding.Code != expected.Code || finding.Location == "" || finding.Cause == "" {
		t.Fatalf("expected %s/%s with location and cause, got %v", expected.Stage, expected.Code, err)
	}
}

func assertCompatibleWorkload(t *testing.T, inv *Inventory, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}

	for _, resource := range inv.Resources {
		if resource.Ref() == "workload/api-workload" {
			if resource.Spec.ClusterRef != "cluster/ocp-main" || resource.IntegrationRef != "ocp-main" {
				t.Fatalf("unexpected workload reference: %+v", resource)
			}

			return
		}
	}

	t.Fatal("workload not loaded")
}

func transferValidationFixture(t *testing.T) string {
	t.Helper()
	dir := fixtureCopy(t, "websphere-shared-host")
	replaceFixtureText(t, dir, "connections.yaml", "connections:\n", `connections:
  - id: host-api
    target_ref: host/was-hml-01
    transport: https
    endpoint: {url: https://was-hml-01.example.org}
    auth: {method: none}
`)
	includeFile(t, dir, "presets.yaml", `presets:
  - id: standard
    kind: transfer
    version: 1
    params: {min_free_gib: 10, mode: staged}
`)
	includeFile(t, dir, "transfers.yaml", `transfer_bindings:
  - id: copy-portal
    scope: {kind: context, context_ref: exemplo/portal/homologation-1}
    actions: [copy]
    preset_ref: org/transfer/standard@1
    source:
      resource_ref: host/was-hml-01
      connection_ref: was-hml-sftp
      read_roots: [/srv/logs/portal]
    destination:
      resource_ref: host/was-hml-01
      connection_ref: was-hml-sftp
      publish_roots: [/srv/output]
`)

	return dir
}

func replaceFixtureText(t *testing.T, dir, file, before, after string) {
	t.Helper()

	path := filepath.Join(dir, file)

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Count(string(raw), before) != 1 {
		t.Fatalf("expected exactly one marker %q in %s", before, file)
	}

	write(t, path, strings.Replace(string(raw), before, after, 1))
}

func assertSemanticFailure(t *testing.T, dir, code, location string) {
	t.Helper()

	inv, err := Load(dir)
	assertFinding(t, err, "semantic", code)

	var finding *ValidationError
	if !errors.As(err, &finding) || finding.Location != location || finding.Cause == "" || inv != nil {
		t.Fatalf("expected rejection at %s without a partial inventory: %v", location, err)
	}
}

func monitoringReleaseFixture(t *testing.T) string {
	t.Helper()
	dir := fixtureCopy(t, "gitlab-render-health")
	replaceFixtureText(t, dir, "connections.yaml", "connections:\n", "connections:\n  - id: monitor-api\n    transport: https\n    endpoint: {url: https://monitor.example.org}\n    auth: {method: token, ref: exemplo/dynatrace/main}\n")
	replaceFixtureText(t, dir, "integrations.yaml", "integrations:\n", "integrations:\n  - id: monitor-main\n    provider: dynatrace\n    connection_ref: monitor-api\n    spec: {environment_id: example}\n")
	replaceFixtureText(t, dir, "resources.yaml", "resources:\n", "resources:\n  - id: portal-monitor\n    kind: monitor-target\n    provider: dynatrace\n    integration_ref: monitor-main\n    spec: {entity_id: SERVICE-EXAMPLE}\n")
	includeFile(t, dir, "monitoring.yaml", `monitoring_bindings:
  - id: portal-monitor
    context_ref: exemplo/portal/production
    monitor_target_ref: monitor-target/portal-monitor
    service_resource_ref: service/portal-prod
`)
	includeFile(t, dir, "logs.yaml", `log_bindings:
  - id: portal-observability
    context_ref: exemplo/portal/production
    actions: [list]
    sources:
      - kind: observability
        monitor_target_ref: monitor-target/portal-monitor
`)
	includeFile(t, dir, "presets.yaml", `presets:
  - id: standard
    kind: release
    version: 1
    params: {versioning: semver}
`)
	includeFile(t, dir, "releases.yaml", `release_bindings:
  - id: portal-release
    project_ref: portal
    repository_binding_ref: project-repository/portal-primary
    actions: [plan, publish]
    strategy: {versioning: semver}
    preset_ref: org/release/standard@1
`)

	return dir
}

func cloneFixture(t *testing.T, from, to string) {
	t.Helper()

	files, err := os.ReadDir(from)
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range files {
		if f.IsDir() {
			t.Fatalf("fixture com subdiretório inesperado: %s", f.Name())
		}

		if !strings.HasSuffix(f.Name(), ".yaml") {
			continue
		}

		raw, err := os.ReadFile(filepath.Join(from, f.Name()))
		if err != nil {
			t.Fatal(err)
		}

		write(t, filepath.Join(to, f.Name()), string(raw))
	}
}
func write(t *testing.T, path, data string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
func assertFinding(t *testing.T, err error, stage, code string) {
	t.Helper()

	var finding *ValidationError
	if !errors.As(err, &finding) {
		t.Fatalf("esperado erro %s/%s, recebido %v", stage, code, err)
	}

	if finding.Stage != stage || finding.Code != code {
		t.Fatalf("erro esperado %s/%s, recebido %v", stage, code, err)
	}
}
