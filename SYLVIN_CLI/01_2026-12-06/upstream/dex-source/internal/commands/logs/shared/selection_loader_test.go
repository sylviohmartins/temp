package shared

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestSelectionPropagatesInventoryReadError(t *testing.T) {
	// Cenário: LOG-LOADER-001 — Não usa formato legado após falha do inventário v5
	// Dado um manifesto v5 explícito que não existe
	// Quando a seleção carregar a configuração
	// Então deve propagar a falha sem fallback para formato antigo

	t.Setenv("DEX_CONFIG", filepath.Join(t.TempDir(), "index.yaml"))
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("CI", "true")

	root := &cobra.Command{Use: "dex"}
	root.PersistentFlags().String("context", "", "")

	cmd := &cobra.Command{Use: "list"}
	root.AddCommand(cmd)

	_, _, err := (&Selection{Project: "portal", Env: "development"}).Resolve(cmd, "list")
	if err == nil || !strings.Contains(err.Error(), "inventário v5") {
		t.Fatalf("falha do manifesto v5 explícito não pode usar outro formato: %v", err)
	}
}

func TestSelectionPlanPreservesTypedAccess(t *testing.T) {
	// Cenário: LOG-LOADER-002 — Mantém acessos tipados do inventário no plano
	// Dado um inventário v5 válido com recursos e log bindings
	// Quando o plano de seleção for carregado
	// Então deve preservar somente os acessos efetivos declarados

	path := filepath.Join("..", "..", "..", "..", "testdata", "inventory", "v5", "valid", "websphere-shared-host", "index.yaml")
	t.Setenv("DEX_CONFIG", path)
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("CI", "true")

	root := &cobra.Command{Use: "dex"}
	root.PersistentFlags().Bool("no-input", true, "")

	cmd := &cobra.Command{Use: "get"}
	root.AddCommand(cmd)

	selected := &Selection{Project: "portal", Server: "was-hml-01.example.org"}

	plan, err := selected.ResolvePlan(cmd, "get", "", "")
	if err != nil {
		t.Fatal(err)
	}

	if plan.Context.Name != "exemplo/portal/homologation-1" ||
		len(plan.Sources) != 1 || plan.Sources[0].Address != "was-hml-01.example.org" ||
		plan.Sources[0].Access == nil || !plan.Sources[0].Access.Read ||
		plan.Sources[0].Access.Write || plan.Destination != nil ||
		plan.Policy.MaxBatchBytes <= 0 || plan.Policy.MinFreeGiB < 5 {
		t.Fatalf("o plano precisa preservar somente os acessos efetivos do v5: %+v", plan)
	}
}

func TestSelectionLoadsInventoryWithoutPrompt(t *testing.T) {
	// Cenário: Carrega a seleção do inventário sem perguntar novamente
	path := filepath.Join("..", "..", "..", "..", "testdata", "inventory", "v5", "valid", "websphere-shared-host", "index.yaml")
	t.Setenv("DEX_CONFIG", path)
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("CI", "true")

	root := &cobra.Command{Use: "dex"}
	root.PersistentFlags().Bool("no-input", true, "")
	root.PersistentFlags().Bool("json", false, "")

	cmd := &cobra.Command{Use: "list"}
	cmd.Flags().String("format", "json", "")
	root.AddCommand(cmd)

	selected := &Selection{Project: "portal", Server: "was-hml-01.example.org"}

	ctx, sources, err := selected.Resolve(cmd, "list")
	if err != nil || ctx.Name != "exemplo/portal/homologation-1" ||
		len(sources) != 1 || sources[0].Address != "was-hml-01.example.org" ||
		selected.Env != "" {
		t.Fatalf("seleção deve inferir contexto v5 pelo recurso: %+v / %+v / %v", ctx, sources, err)
	}
}

func TestSelectionHonorsExplicitContext(t *testing.T) {
	// Cenário: Aplica contexto global explícito sem inferir outro projeto
	path := filepath.Join("..", "..", "..", "..", "testdata", "inventory", "v5", "valid", "websphere-shared-host", "index.yaml")
	t.Setenv("DEX_CONFIG", path)
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("CI", "true")

	for _, tc := range []struct {
		name, project, context string
		wantError              bool
	}{
		// Cenário: Resolve o contexto global sem argumentos adicionais
		{"explicit", "", "exemplo/integracao/homologation-1", false},
		// Cenário: Recusa projeto conflitante com contexto global
		{"conflict", "portal", "exemplo/integracao/homologation-1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := &cobra.Command{Use: "dex"}
			root.PersistentFlags().String("context", tc.context, "")
			root.PersistentFlags().Bool("no-input", true, "")

			cmd := &cobra.Command{Use: "get"}
			root.AddCommand(cmd)

			selection := &Selection{Project: tc.project, Context: "exemplo/portal/homologation-1"}

			plan, err := selection.ResolvePlan(cmd, "get", "", "")
			if tc.wantError {
				if err == nil || plan.Context.Name != "" || len(plan.Sources) != 0 {
					t.Fatalf("contexto conflitante não pode produzir plano: %+v / %v", plan, err)
				}

				return
			}

			if err != nil || selection.Context != tc.context || plan.Context.Name != tc.context ||
				len(plan.Sources) != 1 || len(plan.Sources[0].Paths) != 1 || plan.Sources[0].Paths[0] != "/srv/logs/integracao" {
				t.Fatalf("contexto explícito deve restringir as raízes: %+v / %v", plan, err)
			}
		})
	}
}
