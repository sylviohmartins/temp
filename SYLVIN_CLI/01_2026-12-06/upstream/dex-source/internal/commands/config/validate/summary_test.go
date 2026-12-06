package validate

import (
	"encoding/json"
	"testing"

	v5 "dex/internal/shared/inventory/v5"
)

func TestSummaryCountsV5Entities(t *testing.T) {
	// Cenário: CONFIG-VALIDATE-003 — Resume entidades reais do v5 sem campos legados
	// Dado um catálogo v5 com entidades declaradas em duas organizações
	// Quando o resumo for produzido e convertido para JSON
	// Então deve contar as entidades presentes e conservar version 5
	// E deve incluir resources sem expor campo servers legado

	portal := &v5.Inventory{
		Manifest:     v5.Manifest{Version: 5},
		Projects:     []v5.Project{{ID: "portal"}},
		Environments: []v5.Environment{{ID: "production"}},
		Contexts:     []v5.Context{{ProjectRef: "portal", EnvironmentRef: "production"}},
		Resources:    []v5.Resource{{ID: "site", Kind: "site"}},
		Connections: []v5.Connection{
			{ID: "ftp", Transport: "ftp"},
			{ID: "ftps", Transport: "ftps"},
			{ID: "ssh", Transport: "ssh"},
		},
		Integrations: []v5.Integration{{ID: "netlify", Provider: "netlify"}},
		Logs:         []v5.LogBinding{{ID: "logs"}},
		Health:       []v5.HealthBinding{{ID: "health"}},
		Presets:      []v5.Preset{{ID: "standard", Kind: "health", Version: 1}},
		Policies:     []v5.Policy{{ID: "prod", Kind: "health"}},
	}

	result := summarize(map[string]*v5.Inventory{
		"alfa": portal,
		"beta": {Manifest: v5.Manifest{Version: 5}},
	})
	if result.Version != 5 || result.Organizations != 2 || result.Projects != 1 ||
		result.Environments != 1 || result.Contexts != 1 || result.Resources != 1 ||
		result.Connections != 3 || result.Integrations != 1 || result.Bindings != 2 ||
		result.FTPInsecure != 1 || result.Presets != 1 || result.Policies != 1 {
		t.Fatalf("resumo v5 incorreto: %+v", result)
	}

	assertSummaryJSON(t, result)
}

func TestSummaryHandlesEmptyV5Catalog(t *testing.T) {
	// Cenário: Retorna resumo vazio com versão 5 e contadores zerados
	got := summarize(nil)
	if got.Version != 5 || got.Organizations != 0 || got.Contexts != 0 ||
		got.Resources != 0 || got.Bindings != 0 {
		t.Fatalf("resumo vazio inconsistente: %+v", got)
	}
}

func assertSummaryJSON(t *testing.T, result summary) {
	t.Helper()

	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}

	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}

	if _, legacy := obj["servers"]; legacy {
		t.Fatalf("contrato v5 não deve manter atributo servers: %s", raw)
	}

	if _, found := obj["resources"]; !found {
		t.Fatalf("o JSON v5 deve contar resources: %s", raw)
	}
}
