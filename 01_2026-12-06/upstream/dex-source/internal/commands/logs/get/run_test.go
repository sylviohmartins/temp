package get

import (
	"bytes"
	"context"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	getservice "dex/internal/commands/logs/get/service"
	"dex/internal/commands/logs/shared"
	"dex/internal/commands/logs/shared/testdata/testfixture"
	"dex/internal/core/ui"
)

func TestGetCanceledPreviewSkipsRemoteIO(t *testing.T) {
	// Cenário: LOG-GET-018 — Não conclui prévia cancelada durante planejamento
	// Dado um contexto cancelado durante o planejamento offline
	// Quando a prévia for encerrada
	// Então deve preservar cancelamento e não anunciar coleta ou prévia concluída

	prepareOfflineCollectionInventory(t)

	options := validOptions()
	options.DryRun = true
	options.Output = ""
	options.Selection = shared.Selection{Project: "app", Env: "development"}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("no-input", true, "")
	root.PersistentFlags().Bool("verbose", false, "")

	cmd := &cobra.Command{Use: "get"}
	root.AddCommand(cmd)
	cmd.SetContext(ctx)

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)

	err := options.run(cmd)

	var reported *ui.ReportedError
	if !errors.Is(err, context.Canceled) || !errors.As(err, &reported) {
		t.Fatalf("cancelamento da prévia deve preservar a causa e o diagnóstico: %v", err)
	}

	if !strings.Contains(output.String(), "Prévia não concluída") ||
		strings.Contains(output.String(), "Prévia offline concluída") ||
		strings.Contains(output.String(), "Coleta concluída") {
		t.Fatalf("prévia interrompida não pode anunciar sucesso nem coleta remota: %s", output.String())
	}
}

func TestGetPreviewShowsServerWithoutConnecting(t *testing.T) {
	// Cenário: LOG-GET-019 — Mostra escopo da prévia sem efetuar conexão
	// Dado um plano de coleta com servidor selecionado
	// Quando a prévia textual for exibida
	// Então deve apresentar servidor e status planejado sem anunciar conexão

	prepareOfflineCollectionInventory(t)

	o := validOptions()
	o.DryRun = true
	o.Output = ""
	o.Selection = shared.Selection{Project: "app", Server: "192.0.2.10"}

	result, err := runCollectionPreview(t, &o, false, true)
	if err != nil ||
		!strings.Contains(result, "192.0.2.10") ||
		!strings.Contains(result, "Plano pronto") ||
		strings.Contains(result, "Conectando ao servidor") ||
		strings.Contains(result, "Coleta concluída") {
		t.Fatalf("prévia com servidor explícito deve preservar avisos sem conectar: %v / %s", err, result)
	}
}

func TestGetPreviewJSONOmitsProgress(t *testing.T) {
	// Cenário: LOG-GET-020 — Mantém saída JSON da prévia sem texto de progresso
	// Dado uma prévia offline solicitada em formato JSON
	// Quando o resultado for renderizado
	// Então deve devolver JSON estruturado sem spinner ou mensagens de coleta

	prepareOfflineCollectionInventory(t)

	o := validOptions()
	o.DryRun = true
	o.Output = ""
	o.Selection = shared.Selection{Project: "app", Env: "development"}

	raw, err := runCollectionPreview(t, &o, true, true)
	if err != nil {
		t.Fatal(err)
	}

	var result map[string]any
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatalf("saída JSON não pode conter spinner, progresso ou avisos textuais: %v / %s", err, raw)
	}

	if result["status"] != "planned" || result["dry_run"] != true ||
		strings.Contains(raw, "Coleta concluída") ||
		strings.Contains(raw, "Conectando ao servidor") {
		t.Fatalf("prévia JSON deve representar apenas planejamento offline: %+v", result)
	}
}

func TestGetRejectsOptionsBeforeInventory(t *testing.T) {
	// Cenário: LOG-GET-021 — Recusa parâmetros inválidos antes do planejamento
	// Dado uma coleta com limite inválido
	// Quando o comando for executado no terminal
	// Então deve retornar erro de parâmetro sem declarar sucesso

	options := validOptions()
	options.Selection = shared.Selection{Project: "app", Server: "192.0.2.10"}
	options.MaxFiles = 0
	out, err := runCollectionRejection(t, &options)

	var reported *ui.ReportedError
	if err == nil || !errors.As(err, &reported) || !strings.Contains(err.Error(), "--max-files") ||
		strings.Contains(out, "Coleta concluída") {
		t.Fatalf("parâmetros inválidos devem bloquear planejamento e indicar falha: %v / %s", err, out)
	}
}

func TestGetRequiresContext(t *testing.T) {
	// Cenário: LOG-GET-022 — Exige contexto autorizado para iniciar coleta
	// Dado parâmetros válidos sem contexto v5 disponível
	// Quando o comando tentar iniciar a coleta
	// Então deve indicar a ausência do catálogo sem iniciar download

	t.Setenv("DEX_CONFIG", "")
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	options := validOptions()
	options.Selection = shared.Selection{Project: "app", Env: "production"}
	out, err := runCollectionRejection(t, &options)

	var reported *ui.ReportedError
	if err == nil || !errors.As(err, &reported) ||
		!strings.Contains(err.Error(), "catálogo v5") ||
		strings.Contains(out, "Coleta concluída") {
		t.Fatalf("inventário sem contexto não pode iniciar download: %v / %s", err, out)
	}
}

// A mandatory confirmation in v5 is a pre-connection requirement. Headless
// collection must stop without dialing sources or probing the destination.
func TestGetNonInteractiveRejectsRequiredConfirmation(t *testing.T) {
	// Cenário: LOG-GET-023 — Exige confirmação interativa quando a política determina
	// Dado uma política que requer confirmação e um processo não interativo
	// Quando a prévia e a execução real forem solicitadas
	// Então deve permitir planejamento offline e recusar a execução sem autorização
	// Subteste: "text" — Bloqueia coleta textual sem confirmação obrigatória
	// Subteste: "json" — Bloqueia coleta JSON sem confirmação obrigatória

	prepareOfflineCollectionInventory(t)

	index := os.Getenv("DEX_CONFIG")
	dir := filepath.Dir(index)

	raw, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	updated := strings.Replace(string(raw), "logs.yaml]", "logs.yaml, policies.yaml]", 1)
	if updated == string(raw) {
		t.Fatal("fixture v5 sem includes de logs")
	}

	if err := os.WriteFile(index, []byte(updated), 0600); err != nil {
		t.Fatal(err)
	}

	policies := `policies:
  - id: confirmacao-coleta
    kind: transfer
    scope: {kind: context, ref: equipe/app/development}
    rules:
      require_confirmation: true
`
	if err := os.WriteFile(filepath.Join(dir, "policies.yaml"), []byte(policies), 0600); err != nil {
		t.Fatal(err)
	}

	// A valid dry-run may inspect the same inventory without confirmation.
	preview := validOptions()
	preview.Selection = shared.Selection{Project: "app", Env: "development"}
	preview.DryRun = true
	preview.Output = ""

	out, err := runCollectionPreview(t, &preview, true, false)
	if err != nil || !strings.Contains(out, `"status": "planned"`) {
		t.Fatalf("prévia offline não deve exigir confirmação: %v / %s", err, out)
	}

	for _, structured := range []bool{false, true} {
		t.Run(map[bool]string{false: "text", true: "json"}[structured], func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "novo-destino")
			options := validOptions()
			options.Selection = shared.Selection{Project: "app", Env: "development"}
			options.DryRun = false
			options.Output = output

			got, err := runCollectionPreview(t, &options, structured, false)
			if err == nil || !strings.Contains(err.Error(), "confirmação interativa") ||
				strings.Contains(got, "Coleta concluída") ||
				strings.Contains(got, "Conectando ao servidor") {
				t.Fatalf("policy deve bloquear antes de tocar na rede: %v / %s", err, got)
			}

			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("falha anterior à confirmação não pode criar destino: %v", err)
			}
		})
	}
}

func TestGetCanceledExecutionSkipsDestination(t *testing.T) {
	// Cenário: Recusa coleta cancelada antes de preparar destino ou conexão
	prepareOfflineCollectionInventory(t)

	o := validOptions()
	o.Selection = shared.Selection{Project: "app", Env: "development"}
	o.Output = filepath.Join(t.TempDir(), "new-output")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cmd := &cobra.Command{Use: "get"}
	cmd.SetContext(ctx)

	var out bytes.Buffer
	cmd.SetOut(&out)

	err := o.run(cmd)
	if !errors.Is(err, context.Canceled) || !strings.Contains(out.String(), "Planejamento não autorizado") ||
		strings.Contains(out.String(), "Coleta concluída") {
		t.Fatalf("cancelamento deve preceder execução: %s / %v", out.String(), err)
	}

	if _, err := os.Stat(o.Output); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("destino não deve ser criado: %v", err)
	}
}

func TestGetJSONFailureKeepsOutputStructured(t *testing.T) {
	// Cenário: Não mistura progresso à falha estruturada de destino local
	prepareOfflineCollectionInventory(t)

	o := validOptions()
	o.Selection = shared.Selection{Project: "app", Env: "development"}

	o.Output = filepath.Join(t.TempDir(), "existing.log")
	if err := os.WriteFile(o.Output, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}

	out, err := runCollectionPreview(t, &o, true, false)

	var result getservice.Result
	if err == nil || json.Unmarshal([]byte(out), &result) != nil || result.Status != "failed" ||
		!strings.Contains(result.Error, "destino local") || len(result.Files) != 0 {
		t.Fatalf("falha deve ser exclusivamente JSON: %s / %v", out, err)
	}

	raw, readErr := os.ReadFile(o.Output)
	if readErr != nil || string(raw) != "preserve" {
		t.Fatalf("arquivo de destino alterado: %q / %v", raw, readErr)
	}
}

func TestGetFailureIdentifiesTemporaryOutput(t *testing.T) {
	// Cenário: Informa localização temporária após falha sem declarar publicação concluída
	t.Setenv("NO_COLOR", "1")

	cmd := &cobra.Command{Use: "get"}

	var out bytes.Buffer
	cmd.SetOut(&out)

	dir := t.TempDir()
	cause := errors.New("transferência interrompida")

	err := (&Options{Format: "table"}).reportCollectionFailure(cmd, ui.NewProgress(&out),
		getservice.Result{Temporary: true, Output: dir}, time.Now(), false, cause)
	if !errors.Is(err, cause) || !strings.Contains(out.String(), "Dados de coleta temporária, se publicados: "+dir) ||
		strings.Contains(out.String(), "Coleta concluída") {
		t.Fatalf("diagnóstico temporário incorreto: %s / %v", out.String(), err)
	}
}

func TestGetPreviewStopsWhenProgressOrDetailsFail(t *testing.T) {
	// Cenário: Interrompe prévia offline quando não consegue apresentar sua evolução
	// Subteste: "Parâmetros_validados" — Propaga falha ao apresentar validação dos parâmetros
	// Subteste: "Projeto,_servidores_e_acessos_verificados" — Propaga falha ao apresentar verificação dos acessos
	// Subteste: "Prévia_offline_concluída" — Propaga falha ao apresentar conclusão da prévia
	// Subteste: "Configuração_validada:" — Propaga falha ao apresentar detalhes da prévia

	prepareOfflineCollectionInventory(t)

	for _, fragment := range []string{"Parâmetros validados", "Projeto, servidores e acessos verificados", "Prévia offline concluída", "Configuração validada:"} {
		t.Run(fragment, func(t *testing.T) {
			options := validOptions()
			options.DryRun = true
			options.Output = ""
			options.Selection = shared.Selection{Project: "app", Env: "development"}
			root := &cobra.Command{Use: "dex"}
			root.PersistentFlags().Bool("verbose", true, "")

			cmd := &cobra.Command{Use: "get"}
			root.AddCommand(cmd)

			writer := &terminalfixture.RejectedOutput{Fragment: fragment}
			cmd.SetOut(writer)

			if err := options.run(cmd); !errors.Is(err, io.ErrClosedPipe) || !writer.Failed {
				t.Fatalf("falha na prévia não preservada: %q / %v", fragment, err)
			}
		})
	}
}

func TestGetFailedProgressPreservesCause(t *testing.T) {
	// Cenário: Preserva causa operacional quando não consegue apresentar a falha

	cause := errors.New("coleta interrompida")
	writer := &terminalfixture.RejectedOutput{Fragment: ""}
	progress := ui.NewProgress(writer)
	progress.Start("Coleta")

	err := fail(progress, "Coleta não concluída", cause)
	if !errors.Is(err, cause) || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("causas perdidas: %v", err)
	}
}

func prepareOfflineCollectionInventory(t *testing.T) {
	t.Helper()
	path := testfixture.Write(t, "equipe", "app", "development", testfixture.Server{
		ID: "app-01", Host: "192.0.2.10", Roots: []string{"/var/log/app"},
	})
	t.Setenv("DEX_CONFIG", path)
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")
}

func runCollectionPreview(t *testing.T, options *Options, structured, verbose bool) (string, error) {
	t.Helper()

	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", structured, "")
	root.PersistentFlags().Bool("no-input", true, "")
	root.PersistentFlags().Bool("verbose", verbose, "")

	cmd := &cobra.Command{Use: "get"}
	cmd.SetContext(context.Background())
	root.AddCommand(cmd)

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)

	err := options.run(cmd)

	return output.String(), err
}

func runCollectionRejection(t *testing.T, options *Options) (string, error) {
	t.Helper()
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("no-input", true, "")
	root.PersistentFlags().Bool("verbose", false, "")

	cmd := &cobra.Command{Use: "get"}
	root.AddCommand(cmd)

	out := &bytes.Buffer{}
	root.SetOut(out)
	root.SetErr(out)

	returnResult := options.run(cmd)

	return out.String(), returnResult
}
