package commands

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

	"github.com/spf13/cobra"

	"dex/internal/core/audit"
)

func TestAuditLogsOutcomesWithoutArguments(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-001 — Registra início e fim da operação sem expor argumentos sensíveis
	// Dado um comando que pode concluir ou falhar com valores sensíveis em argumentos
	// Quando o ciclo de vida executar e auditar a operação
	// Então deve registrar início e estado final sem revelar parâmetros ou segredos

	for _, scenario := range []struct {
		name       string
		shouldFail bool
	}{
		// Cenário: Audita operação bem-sucedida sem revelar argumentos sensíveis
		{"success", false},
		// Cenário: Audita operação com falha sem revelar argumentos sensíveis
		{"failure", true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("XDG_STATE_HOME", dir)

			root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
			root.PersistentFlags().Bool("json", false, "")
			root.PersistentFlags().Bool("verbose", false, "")

			child := &cobra.Command{Use: "run", RunE: func(_ *cobra.Command, _ []string) error {
				if scenario.shouldFail {
					return errors.New("sensitive-value")
				}

				return nil
			}}
			root.AddCommand(child)
			wrapOperations(root)
			root.SetArgs([]string{"run", "--secret=not-a-real-flag"})
			// Erros de interpretação de argumentos não executam comandos; utilizar entradas sensíveis válidas.
			child.Flags().String("secret", "", "")

			err := root.Execute()
			if scenario.shouldFail && err == nil {
				t.Fatal("expected failure")
			}

			if !scenario.shouldFail && err != nil {
				t.Fatal(err)
			}

			assertAuditOutcome(t, dir, scenario.shouldFail)
		})
	}
}

// Uma integração que invoca RunE manualmente não pode provocar panic ou
// concluir auditoria sem registrar os eventos de início e de término.
func TestAuditedCommandGetsNonNilContext(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-002 — Propaga contexto válido para operação chamada diretamente
	// Dado um comando executado diretamente sem ExecuteC
	// Quando a operação auditada iniciar
	// Então deve receber contexto válido e registrar início e fim

	t.Setenv("XDG_STATE_HOME", t.TempDir())

	root := &cobra.Command{Use: "dex"}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("verbose", false, "")

	called := false
	child := &cobra.Command{Use: "operacao", RunE: func(cmd *cobra.Command, _ []string) error {
		called = true

		if cmd.Context() == nil || cmd.Context().Err() != nil {
			t.Fatal("operação deve receber contexto ativo mesmo sem ExecuteC")
		}

		return nil
	}}
	root.AddCommand(child)
	wrapOperations(root)

	if err := child.RunE(child, nil); err != nil {
		t.Fatal(err)
	}

	if !called {
		t.Fatal("operação selecionada não foi executada")
	}

	raw, err := os.ReadFile(filepath.Join(os.Getenv("XDG_STATE_HOME"), "dex", "audit.log"))
	if err != nil || strings.Count(string(raw), "\"event\"") != 2 {
		t.Fatalf("auditoria deve registrar início e fim: %v / %s", err, raw)
	}

	if child.Context() == nil || child.Context().Err() != nil {
		t.Fatal("operação não pode manter contexto nil ou cancelado")
	}
}

// Depois que a operação começa, uma falha de armazenamento não pode
// ser mascarada como sucesso; se a operação já falhou, sua causa prevalece.
func TestAuditFinalizationFailureBlocksSuccess(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-003 — Não transforma falha da auditoria final em sucesso
	// Dado uma execução concluída ou falha cuja auditoria final fica indisponível
	// Quando o comando finalizar
	// Então deve informar falha de auditoria preservando o erro original da operação

	for _, tc := range []struct {
		name       string
		runFailure bool
	}{
		// Cenário: Recusa sucesso quando a auditoria final falha
		{"operacao concluida mas finalizacao indisponivel", false},
		// Cenário: Preserva erro operacional quando a auditoria final também falha
		{"operacao falhou e finalizacao indisponivel", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stateDir := t.TempDir()
			t.Setenv("XDG_STATE_HOME", stateDir)

			original := errors.New("falha operacional original")
			ran := false
			root, _ := auditedTestRoot(func(*cobra.Command, []string) error {
				ran = true

				blockAuditFinalization(t, stateDir)

				if tc.runFailure {
					return original
				}

				return nil
			})
			root.SetArgs([]string{"check"})

			err := root.ExecuteContext(context.Background())
			assertAuditFinalizationError(t, ran, tc.runFailure, original, err)
		})
	}
}

func TestRootRejectsUnexpectedArguments(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-004 — Recusa argumentos inesperados antes de abrir prompts
	// Dado um comando-raiz com argumento não reconhecido
	// Quando sua execução for solicitada
	// Então deve rejeitar a entrada sem iniciar seleção interativa

	t.Setenv("CI", "true")

	root := NewRoot("0.0.0", "dev", "local")

	err := root.RunE(root, []string{"arquivo-externo"})
	if err == nil || !strings.Contains(err.Error(), "argumentos inesperados") {
		t.Fatalf("entrada de raiz nao pode ser interpretada como comando seguro: %v", err)
	}
}

// Se o sistema operacional não conseguir fornecer um identificador para
// a auditoria, o Dex não pode executar uma operação sem rastreabilidade.
func TestAuditIDFailureBlocksExecution(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-005 — Impede execução quando ID de auditoria não pode ser gerado
	// Dado um gerador de identificação de auditoria que falha
	// Quando a operação tentar iniciar
	// Então deve preservar a falha, não executar o comando e não registrar evento fictício

	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)

	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	executed := false

	root.AddCommand(&cobra.Command{Use: "operacao", RunE: func(*cobra.Command, []string) error {
		executed = true
		return nil
	}})

	fail := errors.New("fonte de entropia indisponível")
	calls := 0

	wrapOperationsWithID(root, func() (string, error) {
		calls++
		return "", fail
	})
	root.SetArgs([]string{"operacao"})

	err := root.Execute()
	if err == nil || !errors.Is(err, fail) || !strings.Contains(err.Error(), "não foi possível iniciar auditoria") {
		t.Fatalf("falha do identificador deve impedir execução e preservar a causa: %v", err)
	}

	if calls != 1 || executed {
		t.Fatalf("sem auditoria não pode executar operação: tentativas=%d executada=%t", calls, executed)
	}

	if _, err := os.Stat(filepath.Join(dir, "dex", "audit.log")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("falha antes da auditoria não pode registrar execução fictícia: %v", err)
	}
}

func TestAuditUnavailableBlocksExecution(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-006 — Bloqueia operação quando auditoria está indisponível
	// Dado um diretório de estado inválido que impede criar a auditoria
	// Quando o comando for executado
	// Então deve recusar a operação e preservar os dados existentes

	rootdir := t.TempDir()

	marker := filepath.Join(rootdir, "arquivo-de-estado")
	if err := os.WriteFile(marker, []byte("não apagar"), 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("XDG_STATE_HOME", marker)

	called := false
	root, _ := newAuditedCommand(t, func(*cobra.Command) error {
		called = true
		return nil
	})

	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "auditoria indisponível") || called {
		t.Fatalf("sem auditoria a operação não pode executar: %v", err)
	}

	content, err := os.ReadFile(marker)
	if err != nil || string(content) != "não apagar" {
		t.Fatalf("falha não pode alterar estado externo: %v", err)
	}
}

func TestAuditPreservesCancellationWithoutLeak(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-007 — Audita cancelamento preservando a causa original
	// Dado um comando cancelado por seu contexto
	// Quando o ciclo de vida registrar a interrupção
	// Então deve preservar context.Canceled e registrar o estado final canceled sem expor detalhes sensíveis

	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	root, _ := newAuditedCommand(t, func(c *cobra.Command) error {
		return c.Context().Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := root.ExecuteContext(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento deve preservar erro original: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(state, "dex", "audit.log"))
	if err != nil {
		t.Fatal(err)
	}

	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) != 2 {
		t.Fatalf("início e cancelamento devem ser auditados: %s", data)
	}

	var last audit.Event
	if err := json.Unmarshal(lines[1], &last); err != nil || last.Status != "canceled" || last.Event != "finish" {
		t.Fatalf("evento final deve indicar canceled: %+v / %v", last, err)
	}
}

func TestAuditVerboseRequiresTerminalFormat(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-008 — Exibe auditoria verbosa somente em formato de terminal
	// Dado uma operação auditada com modo verbose e formatos diferentes
	// Quando a saída for renderizada
	// Então deve apresentar mensagem humana apenas na saída de terminal

	for _, format := range []struct {
		name      string
		args      []string
		wantAudit bool
	}{
		// Cenário: Exibe auditoria verbosa na tabela de terminal
		{"tabela", []string{"--verbose", "operacao", "--format", "table"}, true},
		// Cenário: Omite mensagem de auditoria no CSV
		{"csv", []string{"--verbose", "operacao", "--format", "csv"}, false},
		// Cenário: Omite mensagem de auditoria no Markdown
		{"markdown", []string{"--verbose", "operacao", "--format", "md"}, false},
		// Cenário: Omite mensagem de auditoria no JSON
		{"json", []string{"--verbose", "--json", "operacao", "--format", "table"}, false},
	} {
		t.Run(format.name, func(t *testing.T) {
			t.Setenv("NO_COLOR", "1")
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			root, output := newAuditedCommand(t, func(c *cobra.Command) error { return nil })
			root.SetArgs(format.args)

			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}

			has := strings.Contains(output.String(), "Auditoria ")
			if has != format.wantAudit {
				t.Fatalf("mensagem de auditoria deve seguir o formato informado: %q", output.String())
			}
		})
	}
}

func TestAuditIdentifiesDirectCommand(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-009 — Preserva identidade de comando sem namespace
	// Dado um comando auditado executado diretamente na raiz
	// Quando os eventos de auditoria forem gravados
	// Então deve registrar identificação consistente do comando

	t.Setenv("XDG_STATE_HOME", t.TempDir())

	root, _ := newAuditedCommand(t, func(*cobra.Command) error { return nil })
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(os.Getenv("XDG_STATE_HOME"), "dex", "audit.log"))
	if err != nil {
		t.Fatal(err)
	}

	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))

	var first audit.Event
	if err := json.Unmarshal(lines[0], &first); err != nil ||
		first.Namespace != "operacao" || first.Command != "dex operacao" {
		t.Fatalf("comando direto deve registrar namespace coerente: %+v / %v", first, err)
	}
}

func TestAuditInitFailureBlocksExecution(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-010 — Não executa operação sem registrar auditoria inicial
	// Dado um arquivo bloqueando a criação do diretório de auditoria
	// Quando o comando tentar iniciar
	// Então deve falhar sem executar ação nem alterar o arquivo bloqueador

	dir := t.TempDir()
	blocker := filepath.Join(dir, "estado-bloqueado")

	const original = "arquivo de outra aplicação"
	if err := os.WriteFile(blocker, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("XDG_STATE_HOME", blocker)

	called := false
	root, _ := auditedTestRoot(func(*cobra.Command, []string) error {
		called = true
		return nil
	})
	root.SetArgs([]string{"check"})

	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "auditoria indisponível") || called {
		t.Fatalf("sem auditoria não pode haver execução de comando: %v / executado=%t", err, called)
	}

	after, readErr := os.ReadFile(blocker)
	if readErr != nil || string(after) != original {
		t.Fatalf("falha de auditoria não pode alterar arquivo preexistente: %q / %v", after, readErr)
	}
}

func TestAuditRecordsCancellationWithoutOutput(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-011 — Registra cancelamento sem mensagem de auditoria no modo normal
	// Dado uma operação cancelada sem verbose
	// Quando o ciclo de vida finalizar
	// Então deve registrar canceled sem informar success ou mensagem de auditoria na saída

	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	root, output := auditedTestRoot(func(*cobra.Command, []string) error {
		cancel()
		return context.Canceled
	})
	root.SetArgs([]string{"check"})

	if err := root.ExecuteContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento da operação deve manter erro original: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "dex", "audit.log"))
	if err != nil {
		t.Fatal(err)
	}

	if strings.Count(string(data), "\"event\"") != 2 ||
		!strings.Contains(string(data), "\"canceled\"") ||
		strings.Contains(string(data), "\"success\"") ||
		strings.Contains(output.String(), "Auditoria") {
		t.Fatalf("auditoria deve registrar cancelamento sem emitir detalhes em modo normal: log=%s saída=%s", data, output)
	}
}

func TestAuditVerbosePreservesRecordFormat(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-012 — Distingue apresentação verbose do registro persistido
	// Dado um comando concluído com verbose habilitado
	// Quando a auditoria informar sua conclusão
	// Então deve mostrar mensagem de terminal e manter status success estável no log

	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)

	root, output := auditedTestRoot(func(*cobra.Command, []string) error { return nil })
	root.SetArgs([]string{"--verbose", "check"})

	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(output.String(), "Auditoria") || !strings.Contains(output.String(), "concluída") {
		t.Fatalf("modo verbose deve apresentar referência ao registro: %q", output)
	}

	data, err := os.ReadFile(filepath.Join(dir, "dex", "audit.log"))
	if err != nil || strings.Count(string(data), "\"event\"") != 2 ||
		!strings.Contains(string(data), "\"success\"") {
		t.Fatalf("auditoria em disco mantém termos estáveis: %q / %v", data, err)
	}
}

func TestAuditKeepsJSONOutputClean(t *testing.T) {
	// Cenário: CLI-LIFECYCLE-013 — Não mistura auditoria humana à saída JSON
	// Dado um comando que produz JSON e registra auditoria
	// Quando a saída estruturada for emitida
	// Então não deve incluir texto humano de auditoria no documento

	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)

	root, output := auditedTestRoot(func(c *cobra.Command, _ []string) error {
		_, err := c.OutOrStdout().Write([]byte("{\"status\":\"ok\"}\n"))
		return err
	})
	root.SetArgs([]string{"--verbose", "--json", "check"})

	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	if output.String() != "{\"status\":\"ok\"}\n" {
		t.Fatalf("saída estruturada não pode receber observações de auditoria: %q", output.String())
	}
}

func TestAuditStatusMapsToConsoleOnly(t *testing.T) {
	// Cenário: Restringe mapeamento de status à apresentação no terminal
	for status, expected := range map[string]string{
		"success":  "concluída",
		"failed":   "falhou",
		"canceled": "cancelada",
	} {
		if got := auditStatusLabel(status); got != expected {
			t.Errorf("status %q: %q, esperado %q", status, got, expected)
		}
	}
}

func TestAuditPreservesUnknownStatus(t *testing.T) {
	// Cenário: Preserva status desconhecido na auditoria sem inventar sucesso
	if got := auditStatusLabel("interrupted"); got != "interrupted" {
		t.Fatalf("status desconhecido precisa ser preservado: %q", got)
	}
}

func TestAuditPreservesOperationAndPresentationFailures(t *testing.T) {
	// Cenário: Preserva auditoria finalizada e causa operacional quando a saída falha

	for _, cause := range []error{nil, context.Canceled} {
		t.Setenv("XDG_STATE_HOME", t.TempDir())
		root, _ := newAuditedCommand(t, func(*cobra.Command) error { return cause })
		writer := &terminalfixture.RejectedOutput{Fragment: "Auditoria "}
		root.SetOut(writer)
		root.SetErr(io.Discard)
		root.SetArgs([]string{"--verbose", "operacao"})

		err := root.Execute()
		if !errors.Is(err, io.ErrClosedPipe) || (cause != nil && !errors.Is(err, cause)) || !writer.Failed {
			t.Fatalf("causas não preservadas: %v", err)
		}

		data, readErr := os.ReadFile(filepath.Join(os.Getenv("XDG_STATE_HOME"), "dex", "audit.log"))
		if readErr != nil {
			t.Fatal(readErr)
		}

		lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))

		var final audit.Event
		if len(lines) != 2 || json.Unmarshal(lines[1], &final) != nil || final.Event != "finish" {
			t.Fatalf("auditoria final não preservada: %s", data)
		}
	}
}

func newAuditedCommand(t *testing.T, handler func(*cobra.Command) error) (*cobra.Command, *bytes.Buffer) {
	t.Helper()

	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("verbose", false, "")

	child := &cobra.Command{Use: "operacao", RunE: func(c *cobra.Command, _ []string) error { return handler(c) }}
	child.Flags().String("format", "table", "")
	root.AddCommand(child)
	wrapOperations(root)

	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs([]string{"operacao"})

	return root, &buf
}

func auditedTestRoot(run func(*cobra.Command, []string) error) (*cobra.Command, *bytes.Buffer) {
	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("verbose", false, "")

	child := &cobra.Command{Use: "check", RunE: run}
	root.AddCommand(child)

	output := &bytes.Buffer{}
	root.SetOut(output)
	root.SetErr(output)
	wrapOperations(root)

	return root, output
}

func assertAuditOutcome(t *testing.T, dir string, shouldFail bool) {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join(dir, "dex", "audit.log"))
	if err != nil {
		t.Fatal(err)
	}

	text := string(raw)
	if strings.Contains(text, "sensitive-value") || strings.Contains(text, "not-a-real-flag") {
		t.Fatalf("secret appeared in audit: %s", text)
	}

	if strings.Count(text, "\"event\"") != 2 {
		t.Fatalf("expected start and finish: %s", text)
	}

	if shouldFail && !strings.Contains(text, "\"failed\"") {
		t.Fatalf("missing failure: %s", text)
	}
}

func blockAuditFinalization(t *testing.T, stateDir string) {
	t.Helper()

	logFile := filepath.Join(stateDir, "dex", "audit.log")

	info, err := os.Stat(logFile)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("auditoria inicial precisa estar persistida antes da operacao: %v", err)
	}

	if err := os.Remove(logFile); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(logFile, 0700); err != nil {
		t.Fatal(err)
	}
}

func assertAuditFinalizationError(t *testing.T, ran, runFailure bool, original, err error) {
	t.Helper()

	if !ran || err == nil {
		t.Fatalf("falha na auditoria final nao pode declarar sucesso: executou=%t / %v", ran, err)
	}

	if runFailure {
		if !errors.Is(err, original) {
			t.Fatalf("erro original da operacao deve prevalecer sobre falha secundaria: %v", err)
		}
	} else if !strings.Contains(err.Error(), "auditoria final falhou") {
		t.Fatalf("falha posterior a execucao precisa ser comunicada ao operador: %v", err)
	}
}
