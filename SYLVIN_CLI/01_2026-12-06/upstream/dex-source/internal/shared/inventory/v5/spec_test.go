package v5

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

type providerSpecCase struct {
	name                string
	resource            string
	provider            string
	expectedDeployment  string
	expectedMode        string
	expectedServerGroup string
}

func TestProviderSpecificSpecsAreNotLostAfterValidation(t *testing.T) {
	// Cenário: INV-V5-028 — Preserva specs de providers após validação
	// Dado um inventário v5 com recursos WildFly e JBoss EAP
	// Quando o inventário for carregado e as specs forem decodificadas
	// Então deve preservar provider, deployment, modo, integrações e autenticação
	// Subteste: "wildfly" — Preserva deployment e modo standalone do WildFly
	// Subteste: "jboss-eap" — Preserva deployment, modo domain e grupo de servidores do JBoss EAP

	variants := []providerSpecCase{
		// Cenário: Preserva deployment e modo standalone do WildFly
		{"wildfly", "pedidos-wildfly", "wildfly", "pedidos.war", "standalone", ""},
		// Cenário: Preserva deployment, modo domain e grupo de servidores do JBoss EAP
		{"jboss-eap", "pedidos-jboss", "jboss-eap", "pedidos.war", "domain", "main-server-group"},
	}

	catalog, err := Load(filepath.Join(fixtures, "valid", "wildfly-jboss"))
	if err != nil {
		t.Fatal(err)
	}

	if catalog.Projects[0].Label != "Pedidos" || catalog.Environments[0].Label != "Homologação" {
		t.Fatalf("labels semânticos foram descartados: %+v, %+v", catalog.Projects[0], catalog.Environments[0])
	}

	for _, scenario := range variants {
		t.Run(scenario.name, func(t *testing.T) {
			assertProviderResourceSpec(t, catalog, scenario)
			assertProviderIntegrationSpec(t, catalog, scenario)
		})
	}

	if catalog.Connections[0].Auth.User != "operator" ||
		catalog.Connections[0].Auth.Ref != "exemplo/wildfly/operator" {
		t.Fatalf("autenticação tipada foi descartada: %+v", catalog.Connections[0].Auth)
	}
}

func TestRenderAndGitlabExternalResourceIDsSurviveParsing(t *testing.T) {
	// Cenário: INV-V5-029 — Preserva identificadores externos Render e GitLab
	// Dado um inventário com recursos Render e GitLab
	// Quando as specs dos recursos forem decodificadas
	// Então deve preservar os identificadores externos dos provedores

	inventory, err := Load(filepath.Join(fixtures, "valid", "gitlab-render-health"))
	if err != nil {
		t.Fatal(err)
	}

	var renderID, repository string

	for _, resource := range inventory.Resources {
		switch resource.Provider {
		case "render":
			var r struct {
				ServiceID string `json:"service_id"`
			}
			if err := resource.Spec.Decode(&r); err != nil {
				t.Fatal(err)
			}

			renderID = r.ServiceID
		case "gitlab":
			var r struct {
				FullPath string `json:"full_path"`
			}
			if err := resource.Spec.Decode(&r); err != nil {
				t.Fatal(err)
			}

			repository = r.FullPath
		}
	}

	if renderID != "srv-example" || repository != "engenharia/portal" {
		t.Fatalf("identidades externas foram descartadas: render=%q, gitlab=%q", renderID, repository)
	}
}

func TestSpecCannotBeDecodedWithoutSchemaValidatedYAML(t *testing.T) {
	// Cenário: INV-V5-035 — Recusa spec ausente e dados incompatíveis
	// Dado um spec de recurso sem conteúdo e campos de provider tipados
	// Quando o spec for decodificado
	// Então deve rejeitar a ausência de dados e aceitar uma configuração válida
	// E deve rejeitar valores incompatíveis com os campos esperados

	var (
		spec ResourceSpec
		data struct {
			Deployment string `json:"deployment"`
		}
	)
	if err := spec.Decode(&data); err == nil {
		t.Fatal("spec não carregado não pode simular campos de provider")
	}

	if err := spec.UnmarshalJSON([]byte(`{"deployment":"pedidos.war"}`)); err != nil {
		t.Fatal(err)
	}

	if err := spec.Decode(&data); err != nil || data.Deployment != "pedidos.war" {
		t.Fatalf("decode não preservou o spec: %+v / %v", data, err)
	}

	if err := spec.UnmarshalJSON([]byte(`{"deployment":123,"hostname":[]}`)); err == nil {
		t.Fatal("valores incompatíveis com os campos comuns devem falhar")
	}
}

func assertProviderResourceSpec(t *testing.T, catalog *Inventory, scenario providerSpecCase) {
	t.Helper()

	found := false

	for _, resource := range catalog.Resources {
		if resource.ID != scenario.resource {
			continue
		}

		found = true

		if resource.Provider != scenario.provider {
			t.Fatalf("provider incorreto: %s", resource.Provider)
		}

		var target struct {
			Deployment  string `json:"deployment"`
			Mode        string `json:"mode"`
			ServerGroup string `json:"server_group"`
		}
		if err := resource.Spec.Decode(&target); err != nil {
			t.Fatal(err)
		}

		if target.Deployment != scenario.expectedDeployment ||
			target.Mode != scenario.expectedMode ||
			target.ServerGroup != scenario.expectedServerGroup {
			t.Fatalf("spec tipado do provider não preservado: %+v", target)
		}
	}

	if !found {
		t.Fatalf("recurso %s ausente", scenario.resource)
	}
}

func assertProviderIntegrationSpec(t *testing.T, catalog *Inventory, scenario providerSpecCase) {
	t.Helper()

	found := false

	for _, integration := range catalog.Integrations {
		if integration.Provider != scenario.provider {
			continue
		}

		found = true

		var settings struct {
			ManagementMode string `json:"management_mode"`
		}
		if err := json.Unmarshal(integration.Spec, &settings); err != nil {
			t.Fatal(err)
		}

		if settings.ManagementMode != scenario.expectedMode {
			t.Fatalf("configuração de integração perdida: %+v", settings)
		}
	}

	if !found {
		t.Fatalf("integração %s ausente", scenario.provider)
	}
}
