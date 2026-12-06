package show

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

	"dex/internal/commands/logs/shared/testdata/testfixture"
	"dex/internal/core/config"
)

func TestShowTextUsesLocalContext(t *testing.T) {
	// Cenário: ENV-SHOW-001 — Apresenta recursos declarados no contexto v5
	// Dado um contexto v5 com recursos e vínculos configurados localmente
	// Quando env show for executado em texto
	// Então deve exibir identidade, ambiente e recursos reais
	// E não deve apresentar servidores implícitos do formato antigo

	isolatedShowCatalog(t)

	out, err := runShow(t, "show", "equipe/app/development")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"Env · Show", "equipe/app/development", "Ambiente",
		"development", "app", "1", "host/host-app"} {
		if !strings.Contains(out, want) {
			t.Fatalf("detalhe %q ausente: %s", want, out)
		}
	}

	if strings.Contains(out, "servidor(es)") {
		t.Fatal("v5 usa recursos e vínculos, não servidores implícitos")
	}
}

func TestShowJSONRespectsContextPrecedence(t *testing.T) {
	// Cenário: ENV-SHOW-002 — Respeita a precedência da seleção de contexto em JSON
	// Dado um contexto ativo e seleções explícitas alternativas
	// Quando env show for consultado em JSON
	// Então deve resolver o contexto com a precedência esperada
	// E não deve modificar a seleção ativa durante a consulta

	isolatedShowCatalog(t)

	if err := config.SetActive("equipe/app/development"); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"--json", "show"},
		{"--json", "--context", "equipe/app/development", "show"},
		{"--json", "--context", "outro/app/development", "show", "equipe/app/development"},
	} {
		out, err := runShow(t, args...)
		if err != nil {
			t.Fatal(err)
		}

		var ctx struct {
			Name        string   `json:"name"`
			Resources   []string `json:"resources"`
			LogBindings int      `json:"log_bindings"`
		}
		if err := json.Unmarshal([]byte(out), &ctx); err != nil ||
			ctx.Name != "equipe/app/development" ||
			len(ctx.Resources) != 1 || ctx.Resources[0] != "host/host-app" ||
			ctx.LogBindings != 1 {
			t.Fatalf("saída JSON/precedência inválida: %+v / %v / %s", ctx, err, out)
		}
	}

	current, err := config.Active()
	if err != nil || current != "equipe/app/development" {
		t.Fatalf("consulta não pode modificar seleção: %q / %v", current, err)
	}
}

func TestShowMissingContextDoesNotWriteState(t *testing.T) {
	// Cenário: ENV-SHOW-003 — Não cria estado ao consultar contexto inexistente
	// Dado um ambiente sem contexto ativo
	// Quando env show for executado sem contexto explícito
	// Então deve informar ausência de seleção e não declarar resultado
	// E não deve criar arquivo de estado

	isolatedShowCatalog(t)

	out, err := runShow(t, "show")
	if err == nil || !strings.Contains(err.Error(), "nenhum contexto ativo") ||
		strings.Contains(out, "Env · Show") {
		t.Fatalf("sem contexto não deve afirmar resultado: %v / %s", err, out)
	}

	if _, err := os.Stat(filepath.Join(os.Getenv("XDG_STATE_HOME"), "dex", "context.json")); !os.IsNotExist(err) {
		t.Fatalf("consulta não deve gravar estado: %v", err)
	}
}

func TestShowPropagatesUnavailableHeader(t *testing.T) {
	// Cenário: Não apresenta consulta parcial quando o cabeçalho falha

	isolatedShowCatalog(t)

	cmd := New()
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{"equipe/app/development"})

	writer := &terminalfixture.RejectedOutput{Fragment: "Env · Show"}
	cmd.SetOut(writer)
	cmd.SetErr(io.Discard)

	if err := cmd.Execute(); !errors.Is(err, io.ErrClosedPipe) || !writer.Failed || writer.AfterFailure != 0 {
		t.Fatalf("falha de apresentação não propagada: %v", err)
	}

	if active, err := config.Active(); err != nil || active != "" {
		t.Fatalf("consulta alterou contexto ativo: %q / %v", active, err)
	}
}

func runShow(t *testing.T, args ...string) (string, error) {
	t.Helper()

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().String("context", "", "")
	root.AddCommand(New())

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs(append([]string(nil), args...))
	err := root.Execute()

	return output.String(), err
}

func isolatedShowCatalog(t *testing.T) {
	t.Helper()
	index := testfixture.Write(t, "equipe", "app", "development",
		testfixture.Server{ID: "host-app", Host: "192.0.2.10", Roots: []string{"/var/log/app"}})
	t.Setenv("DEX_CONFIG", index)
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")
}
