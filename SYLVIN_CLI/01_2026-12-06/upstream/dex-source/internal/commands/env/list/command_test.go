package list

import (
	"bytes"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"dex/internal/core/config"
	v5 "dex/internal/shared/inventory/v5"
)

func TestListReportsMissingManifest(t *testing.T) {
	// Cenário: ENV-LIST-001 — Propaga erro quando o manifesto selecionado não existe
	// Dado um manifesto explicitamente configurado que não existe
	// Quando a listagem JSON de contextos for solicitada
	// Então deve preservar o erro de arquivo ausente
	// E não deve devolver uma lista de contextos fictícia

	isolatedContextEnvironment(t)
	file := filepath.Join(t.TempDir(), "index.yaml")
	t.Setenv("DEX_CONFIG", file)

	output, err := runContextList(t, "json")
	if !errors.Is(err, os.ErrNotExist) || strings.Contains(output, "contexts") {
		t.Fatalf("manifesto explícito ausente deve ser erro: %v / %q", err, output)
	}
}

func TestListRejectsCorruptActiveState(t *testing.T) {
	// Cenário: ENV-LIST-002 — Recusa estado ativo corrompido sem produzir JSON válido
	// Dado um inventário v5 válido e um estado ativo com JSON inválido
	// Quando a listagem de contextos for solicitada
	// Então deve retornar erro em vez de tratar o estado como ausente
	// E não deve apresentar uma resposta de contextos como sucesso

	manifest, contextFile := isolatedContextEnvironment(t)
	prepareV5ContextCatalog(t, manifest, true)

	if err := os.MkdirAll(filepath.Dir(contextFile), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(contextFile, []byte("{estado-invalido"), 0600); err != nil {
		t.Fatal(err)
	}

	output, err := runContextList(t, "json")
	if err == nil || strings.Contains(output, "\"contexts\"") {
		t.Fatalf("estado inválido não deve produzir JSON: %v / %q", err, output)
	}
}

func TestListMarksOnlyActiveContext(t *testing.T) {
	// Cenário: ENV-LIST-003 — Destaca somente o contexto ativo sem inventar recursos
	// Dado um inventário com dois contextos e um deles ativado
	// Quando a listagem for exibida em texto e JSON
	// Então deve identificar apenas a seleção ativa
	// E deve manter o catálogo declarado sem inventar recursos

	manifest, _ := isolatedContextEnvironment(t)
	prepareV5ContextCatalog(t, manifest, true)

	if err := config.SetActive("equipe/app/staging"); err != nil {
		t.Fatal(err)
	}

	table, err := runContextList(t, "text")
	if err != nil || !strings.Contains(table, "* equipe/app/staging") ||
		!strings.Contains(table, "  equipe/app/development") ||
		!strings.Contains(table, "0 recurso(s) · 0 vínculo(s)") {
		t.Fatalf("listagem deve marcar contexto, sem inventar servidor: %v / %q", err, table)
	}

	raw, err := runContextList(t, "json")
	if err != nil {
		t.Fatal(err)
	}

	var payload struct {
		Active   string           `json:"active"`
		Contexts []v5.ContextView `json:"contexts"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil ||
		payload.Active != "equipe/app/staging" || len(payload.Contexts) != 2 ||
		payload.Contexts[0].Tier != "nonproduction" ||
		payload.Contexts[1].Label != "Homologação" {
		t.Fatalf("JSON v5 deve preservar contextos e seleção: %+v / %v", payload, err)
	}
}

func TestListExplainsEmptyCatalog(t *testing.T) {
	// Cenário: Orienta a configuração inicial quando não há contextos cadastrados
	manifest, _ := isolatedContextEnvironment(t)
	prepareV5ContextCatalog(t, manifest, false)

	output, err := runContextList(t, "text")
	if err != nil {
		t.Fatalf("instalação sem contextos deve orientar: %v", err)
	}

	for _, expected := range []string{"Env · List", "Nenhum contexto configurado", "dex config init"} {
		if !strings.Contains(output, expected) {
			t.Fatalf("orientação de primeira configuração ausente (%q): %q", expected, output)
		}
	}

	if strings.Contains(output, "servidor(es)") {
		t.Fatalf("v5 não deve inventar servidores: %q", output)
	}
}

func TestListPropagatesUnavailableOutput(t *testing.T) {
	// Cenário: Preserva falhas de apresentação na consulta de contextos vazios
	// Subteste: "Env_·_List" — Propaga falha no cabeçalho da listagem de contextos
	// Subteste: "Nenhum_contexto_configurado" — Propaga falha ao apresentar ausência de contextos

	manifest, _ := isolatedContextEnvironment(t)
	prepareV5ContextCatalog(t, manifest, false)

	for _, fragment := range []string{"Env · List", "Nenhum contexto configurado"} {
		t.Run(fragment, func(t *testing.T) {
			cmd := New()
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs([]string{})

			writer := &terminalfixture.RejectedOutput{Fragment: fragment}
			cmd.SetOut(writer)
			cmd.SetErr(io.Discard)

			if err := cmd.Execute(); !errors.Is(err, io.ErrClosedPipe) || !writer.Failed || writer.AfterFailure != 0 {
				t.Fatalf("falha de saída não preservada: %v", err)
			}
		})
	}
}

func isolatedContextEnvironment(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("DEX_CONFIG", "")
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))

	return filepath.Join(root, "config", "dex", "orgs", "equipe", "index.yaml"),
		filepath.Join(root, "state", "dex", "context.json")
}

func prepareV5ContextCatalog(t *testing.T, manifest string, withContexts bool) {
	t.Helper()

	dir := filepath.Dir(manifest)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		"index.yaml":        "version: 5\norganization: {id: equipe, label: Equipe}\nincludes: [projects.yaml, environments.yaml, contexts.yaml]\n",
		"projects.yaml":     "projects:\n  - id: app\n    label: Aplicação\n",
		"environments.yaml": "environments:\n  - id: development\n    label: Desenvolvimento\n    tier: nonproduction\n  - id: staging\n    label: Homologação\n    tier: nonproduction\n",
		"contexts.yaml":     "contexts: []\n",
	}
	if withContexts {
		files["contexts.yaml"] = "contexts:\n  - project_ref: app\n    environment_ref: development\n    label: Desenvolvimento\n  - project_ref: app\n    environment_ref: staging\n    label: Homologação\n"
	}

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func runContextList(t *testing.T, format string) (string, error) {
	t.Helper()

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("json", false, "")
	root.AddCommand(New())

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)

	args := []string{"list"}
	if format == "json" {
		args = append(args, "--json")
	}

	root.SetArgs(args)
	err := root.Execute()

	return out.String(), err
}
