package v5

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestContextViewsResolveRealBindingsAndOmitFictitiousServers(t *testing.T) {
	// Cenário: INV-V5-026 — Exibe somente vínculos reais de cada contexto
	// Dado um catálogo v5 com host compartilhado e recursos em provedores de nuvem
	// Quando as visões de contexto forem construídas
	// Então devem preservar identidades, ordem e vínculos dos recursos declarados
	// E não devem inventar servidores no contexto de cloud

	websphere, err := Load(filepath.Join(fixtures, "valid", "websphere-shared-host"))
	if err != nil {
		t.Fatal(err)
	}

	cloud, err := Load(filepath.Join(fixtures, "valid", "gitlab-render-health"))
	if err != nil {
		t.Fatal(err)
	}

	assertSharedHostContexts(t, websphere)

	cloudViews := ListContexts(map[string]*Inventory{"exemplo": cloud})
	if len(cloudViews) != 1 {
		t.Fatalf("contexto cloud ausente: %+v", cloudViews)
	}

	prod := cloudViews[0]
	if prod.Name != "exemplo/portal/production" || prod.Tier != "production" ||
		prod.DeploymentBindings != 1 || prod.HealthBindings != 1 || prod.BindingCount() != 2 ||
		!reflect.DeepEqual(prod.Resources, []string{"endpoint/portal-health", "service/portal-prod"}) {
		t.Fatalf("vínculos cloud não foram resolvidos: %+v", prod)
	}
}

func TestContextViewCanRepresentProjectWithoutEnvironment(t *testing.T) {
	// Cenário: INV-V5-030 — Não inventa ambientes para projetos sem contexto
	// Dado um projeto de repositório sem ambiente declarado
	// Quando os contextos do inventário forem consultados
	// Então a listagem deve permanecer vazia
	// E não deve resolver um contexto fictício

	one, err := Load(filepath.Join(fixtures, "valid", "repo-only"))
	if err != nil {
		t.Fatal(err)
	}

	contexts := ListContexts(map[string]*Inventory{"exemplo": one})
	if len(contexts) != 0 {
		t.Fatalf("projeto SCM não exige um ambiente falso: %+v", contexts)
	}

	if _, ok := FindContext(map[string]*Inventory{"exemplo": one}, "exemplo/portal/production"); ok {
		t.Fatal("contexto não declarado não pode ser selecionado")
	}
}

func TestContextViewCountsSeveralBindingKindsOnlyInOwnContext(t *testing.T) {
	// Cenário: INV-V5-027 — Não herda vínculos e recursos de outro ambiente
	// Dado um projeto com contextos distintos de desenvolvimento e produção
	// Quando seus recursos e vínculos forem consultados
	// Então deve contabilizar as associações de desenvolvimento
	// E não deve transferi-las para produção ou criar contexto inexistente

	a := &Inventory{
		Environments: []Environment{{ID: "dev", Tier: "nonproduction"}, {ID: "prod", Tier: "production"}},
		Contexts:     []Context{{ProjectRef: "api", EnvironmentRef: "dev"}, {ProjectRef: "api", EnvironmentRef: "prod"}},
		Logs: []LogBinding{{ID: "logs-dev", ContextRef: "equipe/api/dev", Sources: []LogSource{
			{ResourceRef: "host/one"}, {ResourceRef: "host/one"},
		}}},
		Monitoring: []MonitoringBinding{{ID: "mon", ContextRef: "equipe/api/dev", MonitorTargetRef: "monitor-target/dynatrace"}},
		Transfers: []TransferBinding{{ID: "copy", Scope: Scope{Kind: "context", ContextRef: "equipe/api/dev"},
			Source: TransferEndpoint{ResourceRef: "host/one"}, Destination: TransferEndpoint{ResourceRef: "file-store/target"}},
			{ID: "global", Scope: Scope{Kind: "organization"}, Source: TransferEndpoint{ResourceRef: "host/other"}}},
	}
	catalog := map[string]*Inventory{"equipe": a}

	dev, ok := FindContext(catalog, "equipe/api/dev")
	if !ok || dev.BindingCount() != 3 || dev.TransferBindings != 1 ||
		!reflect.DeepEqual(dev.Resources, []string{"file-store/target", "host/one", "monitor-target/dynatrace"}) {
		t.Fatalf("contexto dev inválido: %+v / %v", dev, ok)
	}

	prod, ok := FindContext(catalog, "equipe/api/prod")
	if !ok || prod.BindingCount() != 0 || len(prod.Resources) != 0 || prod.Tier != "production" {
		t.Fatalf("contexto prod não pode herdar recursos de outro ambiente: %+v / %v", prod, ok)
	}

	if _, ok := FindContext(catalog, "equipe/api/staging"); ok {
		t.Fatal("contexto inexistente")
	}
}

func TestContextViewsOrderIsStableAcrossOrganizations(t *testing.T) {
	// Cenário: Ordena contextos de organizações independentemente da ordem do mapa
	catalog := map[string]*Inventory{
		"zz": {Contexts: []Context{{ProjectRef: "portal", EnvironmentRef: "staging"}}},
		"aa": {Contexts: []Context{{ProjectRef: "portal", EnvironmentRef: "production"}}},
	}

	items := ListContexts(catalog)
	if len(items) != 2 || items[0].Name != "aa/portal/production" || items[1].Name != "zz/portal/staging" {
		t.Fatalf("ordem de contextos independente do mapa: %+v", items)
	}
}

func assertSharedHostContexts(t *testing.T, websphere *Inventory) {
	t.Helper()

	hostViews := ListContexts(map[string]*Inventory{"exemplo": websphere})
	if len(hostViews) != 2 ||
		hostViews[0].Name != "exemplo/integracao/homologation-1" ||
		hostViews[1].Name != "exemplo/portal/homologation-1" {
		t.Fatalf("contextos não estão ordenados: %+v", hostViews)
	}

	for _, v := range hostViews {
		if v.Tier != "nonproduction" || v.LogBindings != 1 ||
			!reflect.DeepEqual(v.Resources, []string{"host/was-hml-01"}) {
			t.Fatalf("host compartilhado deve manter identidade: %+v", v)
		}
	}
}
