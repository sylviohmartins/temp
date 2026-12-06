package main

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestMainRejectsUnknownArgumentsWithFailureExit(t *testing.T) {
	// Cenário: CLI-ENTRY-001 — Retorna status de falha para argumento desconhecido
	// Dado um executável com argumento não reconhecido
	// Quando o ponto de entrada for executado
	// Então deve retornar código de saída 1 e diagnóstico do argumento

	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")

	exitCode, _, stderr := captureMainOutput(t, "--opcao-desconhecida")
	if exitCode != 1 || !strings.Contains(stderr, "unknown flag") {
		t.Fatalf("argumentos inválidos devem produzir status 1 e erro: status=%d stderr=%q", exitCode, stderr)
	}
}

func TestMainDoesNotRepeatDisplayedErrors(t *testing.T) {
	// Cenário: CLI-ENTRY-002 — Não repete no stderr um erro já apresentado no progresso
	// Dado um comando que comunica falha no progresso visível
	// Quando o ponto de entrada finalizar com erro
	// Então deve retornar status não zero
	// E não deve duplicar a mensagem no stderr

	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("DEX_CONFIG", "")
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	exitCode, stdout, stderr := captureMainOutput(t,
		"--no-input", "logs", "list", "--project", "desconhecido", "--env", "development")
	if exitCode != 1 {
		t.Fatalf("contexto sem fontes deve produzir status de falha: %d / %s / %s", exitCode, stdout, stderr)
	}

	if !strings.Contains(stdout, "não concluída") {
		t.Fatalf("falha operacional deve ser apresentada uma única vez na etapa correspondente: %s", stdout)
	}

	if stderr != "" {
		t.Fatalf("erro já apresentado pelo progresso não pode ser repetido no stderr: %q", stderr)
	}
}

// Executa o ponto de entrada verdadeiro com --version, sem contato com
// rede, sistema de credenciais ou projetos do usuário.
func TestEntrypointShowsExecutableVersion(t *testing.T) {
	// Cenário: Exibe a versão do executável sem acessar serviços externos
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")

	beforeArgs := os.Args
	beforeStdout := os.Stdout

	t.Cleanup(func() { os.Args = beforeArgs; os.Stdout = beforeStdout })

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}()

	os.Stdout = writer
	os.Args = []string{"dex", "--version"}

	main()

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	os.Stdout = beforeStdout

	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(raw), "Dex CLI") || !strings.Contains(string(raw), effectiveVersion()) {
		t.Fatalf("ponto de entrada deve exibir versão real do binário: %q", raw)
	}
}

func TestExecutableUsesInitialVersion(t *testing.T) {
	// Cenário: Retorna a versão declarada em VERSION na ausência de publicação

	raw, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatal(err)
	}

	want := strings.TrimSpace(string(raw))
	if got := effectiveVersion(); want == "" || got != want {
		t.Fatalf("versão inicial divergente: esperada %q, obtida %q", want, got)
	}
}

func TestPublishedVersionOverridesDefault(t *testing.T) {
	// Cenário: Prioriza a versão publicada sobre a versão padrão
	anterior := version
	version = "v1.2.3"

	t.Cleanup(func() { version = anterior })

	if got := effectiveVersion(); got != "v1.2.3" {
		t.Fatalf("a versão publicada não foi aplicada: %q", got)
	}
}

func TestMainPreservesExitCodeWhenStderrIsClosed(t *testing.T) {
	// Cenário: Retorna código de falha uma única vez quando stderr está fechado

	beforeArgs, beforeErr, beforeExit := os.Args, os.Stderr, exitProcess

	t.Cleanup(func() { os.Args, os.Stderr, exitProcess = beforeArgs, beforeErr, beforeExit })

	file, err := os.CreateTemp(t.TempDir(), "stderr-*")
	if err != nil {
		t.Fatal(err)
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	os.Stderr = file
	os.Args = []string{"dex", "--opcao-desconhecida"}

	var codes []int

	exitProcess = func(code int) { codes = append(codes, code) }

	main()

	if len(codes) != 1 || codes[0] != 1 {
		t.Fatalf("código de saída incorreto: %v", codes)
	}
}

func captureMainOutput(t *testing.T, args ...string) (int, string, string) {
	t.Helper()

	oldArgs, oldOut, oldErr, oldExit := os.Args, os.Stdout, os.Stderr, exitProcess

	t.Cleanup(func() {
		os.Args, os.Stdout, os.Stderr, exitProcess = oldArgs, oldOut, oldErr, oldExit
	})

	stdoutReader, stdoutWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := stdoutReader.Close(); err != nil {
			t.Error(err)
		}
	}()

	stderrReader, stderrWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := stderrReader.Close(); err != nil {
			t.Error(err)
		}
	}()

	os.Args = append([]string{"dex"}, args...)
	os.Stdout, os.Stderr = stdoutWriter, stderrWriter
	exitCode := 0
	exitProcess = func(code int) { exitCode = code }

	main()

	if err := stdoutWriter.Close(); err != nil {
		t.Fatal(err)
	}

	if err := stderrWriter.Close(); err != nil {
		t.Fatal(err)
	}

	os.Stdout, os.Stderr = oldOut, oldErr

	stdout, err := io.ReadAll(stdoutReader)
	if err != nil {
		t.Fatal(err)
	}

	stderr, err := io.ReadAll(stderrReader)
	if err != nil {
		t.Fatal(err)
	}

	return exitCode, string(stdout), string(stderr)
}
