package v5

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInventoryRejectsDuplicateIdentities(t *testing.T) {
	// Cenário: Rejeita identidades repetidas nas coleções do inventário
	// Cada caso duplica uma declaração estruturalmente válida, sem alterar referências.

	for _, tc := range []struct {
		name, fixture, file, location string
	}{
		// Cenário: Recusa dois projetos com o mesmo identificador
		{"project", "gitlab-render-health", "projects.yaml", "project/portal"},
		// Cenário: Recusa dois ambientes com o mesmo identificador
		{"environment", "gitlab-render-health", "environments.yaml", "environment/production"},
		// Cenário: Recusa duas conexões com o mesmo identificador
		{"connection", "gitlab-render-health", "connections.yaml", "connection/gitlab-api"},
		// Cenário: Recusa duas integrações com o mesmo identificador
		{"integration", "gitlab-render-health", "integrations.yaml", "integration/gitlab-main"},
		// Cenário: Recusa dois recursos com o mesmo tipo e identificador
		{"resource", "gitlab-render-health", "resources.yaml", "resource/repository/portal-source"},
		// Cenário: Recusa dois vínculos de repositório com o mesmo identificador
		{"repository", "gitlab-render-health", "repositories.yaml", "repository-binding/portal-primary"},
		// Cenário: Recusa dois presets com o mesmo tipo, identificador e versão
		{"preset", "policies-presets", "presets.yaml", "preset/org/logs/was-standard@1"},
		// Cenário: Recusa dois vínculos de logs com o mesmo identificador
		{"log-binding", "policies-presets", "logs.yaml", "binding/log-binding/portal-hml"},
		// Cenário: Recusa dois vínculos de deploy com o mesmo identificador
		{"deployment-binding", "gitlab-render-health", "deployments.yaml", "binding/deployment-binding/portal-prod"},
		// Cenário: Recusa dois vínculos de health com o mesmo identificador
		{"health-binding", "gitlab-render-health", "health.yaml", "binding/health-binding/portal-public"},
		// Cenário: Recusa duas políticas com o mesmo tipo e identificador
		{"policy", "policies-presets", "policies.yaml", "policy/transfer/transfer-org"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, tc.fixture)
			duplicateFirstDeclaration(t, dir, tc.file)
			assertSemanticFailure(t, dir, "duplicate", tc.location)
		})
	}
}

func TestAdditionalBindingsRejectDuplicateIdentities(t *testing.T) {
	// Cenário: Rejeita identidades repetidas de monitoring, release e transferência

	for _, tc := range []struct {
		name           string
		fixture        func(*testing.T) string
		file, location string
	}{
		// Cenário: Recusa dois vínculos de monitoramento com o mesmo identificador
		{"monitoring", monitoringReleaseFixture, "monitoring.yaml", "binding/monitoring-binding/portal-monitor"},
		// Cenário: Recusa dois vínculos de release com o mesmo identificador
		{"release", monitoringReleaseFixture, "releases.yaml", "binding/release-binding/portal-release"},
		// Cenário: Recusa dois vínculos de transferência com o mesmo identificador
		{"transfer", transferValidationFixture, "transfers.yaml", "binding/transfer-binding/copy-portal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := tc.fixture(t)
			duplicateFirstDeclaration(t, dir, tc.file)
			assertSemanticFailure(t, dir, "duplicate", tc.location)
		})
	}
}

func TestDistinctTypedIdentities(t *testing.T) {
	// Cenário: Preserva identidades distintas por tipo de recurso e versão de preset
	dir := fixtureCopy(t, "policies-presets")
	replaceFixtureText(t, dir, "resources.yaml", "resources:\n", `resources:
  - id: was-01
    kind: endpoint
    spec: {protocol: http, url: https://was.example.org/health}
`)
	replaceFixtureText(t, dir, "presets.yaml", "presets:\n", `presets:
  - id: was-standard
    kind: logs
    version: 2
    params: {format: generic}
`)

	inv, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(inv.Resources) != 2 || inv.Resources[0].Ref() != "endpoint/was-01" ||
		inv.Resources[1].Ref() != "host/was-01" || len(inv.Presets) != 2 ||
		inv.Presets[0].Version != 2 || inv.Presets[1].Version != 1 ||
		inv.LogProfiles["portal-hml"].Format != "was" {
		t.Fatalf("identidades tipadas ou versão de preset não preservadas: %+v", inv)
	}
}

func TestReferencesRejectIncompatibleTypes(t *testing.T) {
	// Cenário: Rejeita referências existentes de tipo incompatível com a operação

	t.Run("deployment-target", func(t *testing.T) {
		// Cenário: Recusa endpoint como destino de deploy
		dir := fixtureCopy(t, "gitlab-render-health")
		replaceFixtureText(t, dir, "deployments.yaml", "target_ref: service/portal-prod", "target_ref: endpoint/portal-health")
		assertSemanticFailure(t, dir, "type_mismatch", "deployment-binding/portal-prod")
	})
	t.Run("health-preset", func(t *testing.T) {
		// Cenário: Recusa preset de release em verificação de health
		dir := monitoringReleaseFixture(t)
		replaceFixtureText(t, dir, "health.yaml", "    check:", "    preset_ref: org/release/standard@1\n    check:")
		assertSemanticFailure(t, dir, "type_mismatch", "health-binding/portal-public")
	})
}

func TestResourceParentReferences(t *testing.T) {
	// Cenário: Valida a existência e a compatibilidade do recurso pai

	for _, tc := range []struct {
		name, parent, code string
	}{
		// Cenário: Recusa hierarquia com recurso pai inexistente
		{"missing-parent", "service/missing", "reference_missing"},
		// Cenário: Recusa hierarquia entre recursos de providers distintos
		{"different-provider", "repository/portal-source", "provider_mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "gitlab-render-health")
			replaceFixtureText(t, dir, "resources.yaml", "    integration_ref: render-main\n", "    integration_ref: render-main\n    parent_ref: "+tc.parent+"\n")
			assertSemanticFailure(t, dir, tc.code, "resource/service/portal-prod.parent_ref")
		})
	}
}

func TestHostConnectionAddress(t *testing.T) {
	// Cenário: Restringe a conexão à identidade e ao endereço do host autorizado

	t.Run("different-address", func(t *testing.T) {
		// Cenário: Recusa conexão cujo endereço não corresponde ao host autorizado
		dir := fixtureCopy(t, "websphere-shared-host")
		replaceFixtureText(t, dir, "connections.yaml", "host: was-hml-01.example.org", "host: other.example.org")
		assertSemanticFailure(t, dir, "connection_target", "log-binding/portal-hml")
	})
	t.Run("different-target", func(t *testing.T) {
		// Cenário: Recusa conexão atribuída a outro host mesmo quando ambos possuem o mesmo endereço
		dir := fixtureCopy(t, "websphere-shared-host")
		replaceFixtureText(t, dir, "resources.yaml", "resources:\n", `resources:
  - id: alternate-host
    kind: host
    spec: {hostname: was-hml-01.example.org, os: linux}
`)
		replaceFixtureText(t, dir, "connections.yaml", "target_ref: host/was-hml-01", "target_ref: host/alternate-host")
		assertLoadFailure(t, dir, "semantic", "connection_target", "log-binding/portal-hml", "conexão atribuída a outro recurso")
	})
}

func TestFileStoreConnectionBinding(t *testing.T) {
	// Cenário: Restringe o armazenamento remoto à conexão declarada

	for _, tc := range []struct {
		name, connection string
	}{
		// Cenário: Aceita transferência pela conexão declarada do armazenamento
		{"declared", "was-hml-sftp"},
		// Cenário: Recusa outra conexão mesmo quando pertence ao host pai
		{"alternative", "alternate-sftp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := transferValidationFixture(t)
			replaceFixtureText(t, dir, "connections.yaml", "connections:\n", `connections:
  - id: alternate-sftp
    target_ref: host/was-hml-01
    transport: sftp
    endpoint: {host: was-hml-01.example.org, port: 22}
    auth: {method: ssh-agent, user: alternate}
`)
			replaceFixtureText(t, dir, "resources.yaml", "resources:\n", `resources:
  - id: remote-logs
    kind: file-store
    parent_ref: host/was-hml-01
    spec: {storage_type: sftp, connection_ref: was-hml-sftp}
`)
			replaceFixtureText(t, dir, "transfers.yaml", "source:\n      resource_ref: host/was-hml-01\n      connection_ref: was-hml-sftp", "source:\n      resource_ref: file-store/remote-logs\n      connection_ref: "+tc.connection)

			if tc.connection != "was-hml-sftp" {
				assertSemanticFailure(t, dir, "connection_target", "transfer-binding/copy-portal")
				return
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			if len(inv.Transfers) != 1 || inv.Transfers[0].Source.ResourceRef != "file-store/remote-logs" ||
				inv.Transfers[0].Source.ConnectionRef != tc.connection {
				t.Fatal("origem autorizada não preservada")
			}
		})
	}
}

func TestResourceConnectionRejectsMissingResource(t *testing.T) {
	// Cenário: Recusa associação de conexão a recurso ausente do índice

	inv := &Inventory{Connections: []Connection{{ID: "sftp", Transport: "sftp", TargetRef: "host/missing"}}}

	idx, err := inv.index()
	if err != nil {
		t.Fatal(err)
	}

	const location = "log-binding/app-log"

	err = resourceConnection(idx, "host/missing", "sftp", location)
	assertFinding(t, err, "semantic", "reference_missing")

	var finding *ValidationError
	if !errors.As(err, &finding) || finding.Location != location ||
		finding.Cause != "recurso não encontrado: host/missing" {
		t.Fatalf("missing resource must retain its identity: %v", err)
	}
}

func duplicateFirstDeclaration(t *testing.T, dir, file string) {
	t.Helper()

	filename := filepath.Join(dir, file)

	raw, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}

	// Os documentos de fixture contêm uma coleção YAML de declarações em bloco.
	content := strings.TrimRight(string(raw), "\n")

	start := strings.Index(content, "\n  - ")
	if start < 0 {
		t.Fatalf("declaração ausente em %s", file)
	}

	item := content[start:]
	if next := strings.Index(item[1:], "\n  - "); next >= 0 {
		item = item[:next+1]
	}

	write(t, filename, content+item+"\n")
}
