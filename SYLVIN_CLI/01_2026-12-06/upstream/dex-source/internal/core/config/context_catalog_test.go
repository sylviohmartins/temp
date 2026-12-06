package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dex/internal/core/paths"
	v5 "dex/internal/shared/inventory/v5"
)

func TestContextResolutionUsesNameOrActiveSelection(t *testing.T) {
	// Cenário: CORE-CONFIG-004 — Respeita contexto explícito antes da seleção ativa
	// Dado um catálogo v5 com contexto ativo e outro informado por nome
	// Quando a resolução consultar uma seleção explícita ou herdada
	// Então deve localizar o contexto correto, rejeitar nomes não declarados
	// E preservar a seleção ativa durante todas as consultas

	isolateConfigEnvironment(t)
	t.Setenv("DEX_ORGS_DIR", organizationFixtures(t))

	const (
		active   = "alfa/portal/production"
		explicit = "beta/portal/production"
	)

	if err := SetActive(active); err != nil {
		t.Fatal(err)
	}

	direct, err := Resolve(explicit)
	if err != nil || direct.Name != explicit || direct.Organization != "beta" {
		t.Fatalf("explicit context must take precedence over active selection: %+v / %v", direct, err)
	}

	inherited, err := Resolve("")
	if err != nil || inherited.Name != active || inherited.Organization != "alfa" {
		t.Fatalf("implicit resolution must use the active context: %+v / %v", inherited, err)
	}

	got, err := Resolve("alfa/portal/staging")
	if got.Name != "" || err == nil || !strings.Contains(err.Error(), "não encontrado") {
		t.Fatalf("undeclared explicit context must not fall back to the active one: %+v / %v", got, err)
	}

	if selected, err := Active(); err != nil || selected != active {
		t.Fatalf("resolution must not change active selection: %q / %v", selected, err)
	}
}

func TestContextResolutionRejectsMissingContext(t *testing.T) {
	// Cenário: CORE-CONFIG-005 — Distingue contexto ausente de seleção não realizada
	// Dado um catálogo sem contexto ativo ou com nome inexistente
	// Quando a resolução for solicitada
	// Então deve retornar diagnóstico específico sem inventar um contexto

	isolateConfigEnvironment(t)
	t.Setenv("DEX_CONFIG", filepath.Join(fixturesV5, "org-alfa", "index.yaml"))

	_, err := Resolve("")
	if err == nil || !strings.Contains(err.Error(), "nenhum contexto ativo") {
		t.Fatalf("sem contexto ativo deve solicitar uma seleção: %v", err)
	}

	_, err = Resolve("alfa/portal/unknown")
	if err == nil || !strings.Contains(err.Error(), "não encontrado") {
		t.Fatalf("o contexto inexistente deve ser identificado: %v", err)
	}
}

func TestContextResolutionPropagatesInvalidInventory(t *testing.T) {
	// Cenário: CORE-CONFIG-006 — Não aceita inventário legado no contexto v5
	// Dado um manifesto de inventário anterior à versão 5
	// Quando o contexto ativo for resolvido
	// Então deve rejeitar a versão incompatível

	isolateConfigEnvironment(t)
	root := t.TempDir()

	index := filepath.Join(root, "index.yaml")
	if err := os.WriteFile(index, []byte("version: 4\norganization: {id: alfa, label: Alfa}\nincludes: []\n"), 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DEX_CONFIG", index)

	if err := SetActive("alfa/portal/production"); err != nil {
		t.Fatal(err)
	}

	var finding *v5.ValidationError

	got, err := Resolve("")
	if got.Name != "" || !errors.As(err, &finding) || finding.Stage != "schema" ||
		finding.Code != "manifest" || finding.Location != "index.yaml" {
		t.Fatalf("legacy inventory must preserve the manifest validation finding: %+v / %v", got, err)
	}
}

func TestContextResolutionPropagatesInvalidActiveState(t *testing.T) {
	// Cenário: CORE-CONFIG-007 — Não altera estado ativo corrompido ao consultá-lo
	// Dado um arquivo de seleção ativa contendo JSON inválido
	// Quando a resolução tentar carregar a seleção
	// Então deve propagar o erro de parsing e preservar o arquivo

	isolateConfigEnvironment(t)

	filename, err := paths.ContextFile()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}

	original := []byte("{\"name\":")
	if err := os.WriteFile(filename, original, 0600); err != nil {
		t.Fatal(err)
	}

	got, err := Resolve("")

	var syntax *json.SyntaxError
	if got.Name != "" || !errors.As(err, &syntax) || !strings.Contains(err.Error(), "unexpected end of JSON input") {
		t.Fatalf("comando sem --context deve propagar erro do estado persistido: %v", err)
	}

	data, readErr := os.ReadFile(filename)
	if readErr != nil || !bytes.Equal(data, original) {
		t.Fatalf("validação não pode modificar JSON corrompido: %q / %v", data, readErr)
	}
}

func TestContextCatalogPropagatesLoadError(t *testing.T) {
	// Cenário: Não disponibiliza contextos de catálogo inexistente
	isolateConfigEnvironment(t)
	t.Setenv("DEX_ORGS_DIR", filepath.Join(t.TempDir(), "missing"))

	if got, err := ListContexts(); got != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("catálogo ausente deve preservar causa: %+v / %v", got, err)
	}
}

func TestResolveRejectsMalformedNameBeforeLoading(t *testing.T) {
	// Cenário: Valida identificação explícita antes de acessar catálogo
	isolateConfigEnvironment(t)
	t.Setenv("DEX_ORGS_DIR", filepath.Join(t.TempDir(), "missing"))

	if got, err := Resolve("alfa/portal"); got.Name != "" || err == nil || !strings.Contains(err.Error(), "organização/projeto/ambiente") {
		t.Fatalf("contexto inválido deve ser rejeitado antes da leitura: %+v / %v", got, err)
	}
}
