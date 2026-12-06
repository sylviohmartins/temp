package get

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	getservice "dex/internal/commands/logs/get/service"
	"dex/internal/commands/logs/shared"
	"dex/internal/core/ui"
)

// O v5 exige autenticação declarada inclusive na prévia offline.
// Um schema inválido deve ser rejeitado antes de qualquer acesso à rede.
func TestGetRequiresAuthBeforeRemoteIO(t *testing.T) {
	// Cenário: LOG-GET-009 — Recusa origem sem autenticação antes de conectar
	// Dado um inventário v5 com autenticação obrigatória ausente
	// Quando a coleta real tentar preparar a origem
	// Então deve rejeitar o schema sem declarar conexão ou sucesso

	prepareOfflineCollectionInventory(t)

	manifest := os.Getenv("DEX_CONFIG")
	file := filepath.Join(filepath.Dir(manifest), "connections.yaml")

	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	broken := strings.Replace(string(raw), "auth: ", "credential: ", 1)
	if broken == string(raw) {
		t.Fatal("fixture sem autenticação")
	}

	if err := os.WriteFile(file, []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}

	options := validOptions()
	options.Selection = shared.Selection{Project: "app", Env: "development"}
	options.DryRun = false
	options.Output = t.TempDir()
	output, err := runCollectionRejection(t, &options)

	var reported *ui.ReportedError
	if err == nil || !errors.As(err, &reported) || !strings.Contains(err.Error(), "schema") {
		t.Fatalf("auth ausente deve falhar na validação v5: %v / %s", err, output)
	}

	if strings.Contains(output, "Conectando ao servidor") || strings.Contains(output, "Coleta concluída") {
		t.Fatalf("schema inválido não pode tentar conexão: %s", output)
	}
}

func TestGetRejectsUnsupportedOpenShiftAdapter(t *testing.T) {
	// Cenário: LOG-GET-010 — Recusa provider sem adapter operacional
	// Dado um recurso OpenShift ainda sem adapter de coleta
	// Quando a coleta tentar preparar conexão
	// Então deve informar a falta de adapter sem conectar

	manifest := filepath.Join("..", "..", "..", "..", "testdata", "inventory", "v5", "valid", "platform-openshift", "index.yaml")
	t.Setenv("DEX_CONFIG", manifest)
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")

	options := validOptions()
	options.Selection = shared.Selection{Project: "api", Env: "production"}
	options.DryRun = false
	options.Output = t.TempDir()
	output, err := runCollectionRejection(t, &options)

	var reported *ui.ReportedError
	if err == nil || !errors.As(err, &reported) || !strings.Contains(err.Error(), "adapter") {
		t.Fatalf("provider não compilado deve falhar antes da conexão: %v / %s", err, output)
	}

	if strings.Contains(output, "Conectando ao servidor") || strings.Contains(output, "Coleta concluída") {
		t.Fatalf("provider indisponível não pode tentar conexão: %s", output)
	}
}

func TestGetPreflightRejectsUnsupportedDestinations(t *testing.T) {
	// Cenário: Rejeita destinos inválidos sem retornar escopo parcial
	for _, tc := range []struct {
		name, output, to, want string
	}{
		// Cenário: Recusa destino remoto relativo antes de carregar inventário
		{"relative-remote", "192.0.2.10:logs", "", "caminho absoluto"},
		// Cenário: Recusa opção de destino ainda não suportada
		{"unsupported-to", "", "backup", "--to ainda não disponível"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prepareOfflineCollectionInventory(t)

			o := validOptions()
			o.Output, o.To = tc.output, tc.to
			o.Selection = shared.Selection{Project: "app", Env: "development"}

			if tc.name == "relative-remote" {
				t.Setenv("DEX_CONFIG", filepath.Join(t.TempDir(), "missing.yaml"))
			}

			cmd := &cobra.Command{Use: "get"}

			req, scope, err := o.prepare(cmd)
			if err == nil || !strings.Contains(err.Error(), tc.want) || req != (getservice.Request{}) ||
				scope.Context.Name != "" || len(scope.Sources) != 0 || scope.Destination != nil {
				t.Fatalf("preflight deve recusar sem escopo parcial: %+v / %+v / %v", req, scope, err)
			}
		})
	}
}

func TestGetPreflightReusesAuthorizedScope(t *testing.T) {
	// Cenário: Reutiliza escopo autorizado na verificação prévia
	prepareOfflineCollectionInventory(t)

	root := &cobra.Command{Use: "dex"}
	root.PersistentFlags().Bool("no-input", true, "")

	cmd := &cobra.Command{Use: "get"}
	root.AddCommand(cmd)

	options := validOptions()
	options.Selection = shared.Selection{Project: "app", Env: "development"}

	options.Output = ""
	if err := options.validate(); err != nil {
		t.Fatal(err)
	}

	request, scope, err := options.prepare(cmd)
	if err != nil || request.Selection.Context != "equipe/app/development" ||
		scope.Context.Name != request.Selection.Context ||
		len(scope.Sources) != 1 || scope.Sources[0].Name != "app-01" ||
		scope.Destination != nil || scope.Policy.MinFreeGiB < 5 {
		t.Fatalf("o preflight deve produzir um único escopo de leitura autorizado: %+v / %+v / %v", request, scope, err)
	}

	options.Output = "192.0.2.20:/srv/backup"
	if err := options.validate(); err != nil {
		t.Fatal(err)
	}

	_, _, err = options.prepare(cmd)
	if err == nil || !strings.Contains(err.Error(), "transfer_binding") {
		t.Fatalf("publicação sem binding deve falhar antes de qualquer conexão: %v", err)
	}
}

func TestGetRejectsIncompleteInventoryInBothModes(t *testing.T) {
	// Cenário: Exige autenticação e raízes declaradas também no planejamento offline
	for _, tc := range []struct {
		name, file, old, replacement string
		dryRun                       bool
	}{
		// Cenário: Recusa prévia sem autenticação declarada
		{"preview-auth", "connections.yaml", "auth: ", "credential: ", true},
		// Cenário: Recusa prévia sem raízes autorizadas
		{"preview-roots", "logs.yaml", "roots: ", "unrecognized_roots: ", true},
		// Cenário: Recusa coleta sem raízes autorizadas
		{"collect-roots", "logs.yaml", "roots: ", "unrecognized_roots: ", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prepareOfflineCollectionInventory(t)

			removeGetInventoryDeclaration(t, tc.file, tc.old, tc.replacement)

			o := validOptions()
			o.Selection = shared.Selection{Project: "app", Env: "development"}
			o.DryRun = tc.dryRun
			o.Output = filepath.Join(t.TempDir(), "new-output")

			req, scope, err := o.prepare(&cobra.Command{Use: "get"})
			if err == nil || !strings.Contains(err.Error(), "schema") || req != (getservice.Request{}) ||
				scope.Context.Name != "" || len(scope.Sources) != 0 || scope.Destination != nil {
				t.Fatalf("inventário incompleto não pode produzir escopo: %+v / %+v / %v", req, scope, err)
			}

			if _, err := os.Stat(o.Output); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("destino não deve ser criado: %v", err)
			}
		})
	}
}

func removeGetInventoryDeclaration(t *testing.T, file, old, replacement string) {
	t.Helper()

	filename := filepath.Join(filepath.Dir(os.Getenv("DEX_CONFIG")), file)

	raw, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}

	changed := strings.Replace(string(raw), old, replacement, 1)
	if changed == string(raw) {
		t.Fatal("fixture não contém a declaração exigida")
	}

	if err := os.WriteFile(filename, []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
}
