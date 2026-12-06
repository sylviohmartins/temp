//go:build integration && linux

// Package integration testa o executável público Dex em processos isolados,
// conectados a um pseudo-terminal Linux real.
package integration

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/testdata/testfixture"
	"golang.org/x/sys/unix"
)

type terminal struct {
	t        *testing.T
	master   *os.File
	command  *exec.Cmd
	done     chan struct{}
	readDone chan struct{}
	changed  chan struct{}
	mu       sync.Mutex
	output   bytes.Buffer
	waitErr  error
}

const (
	terminalTimeout = 15 * time.Second
	maxTranscript   = 512 * 1024
)

var (
	dexBinary string
	coverDir  string
	ansiCode  = regexp.MustCompile("\x1b(?:\\[[0-?]*[ -/]*[@-~]|\\][^\a]*(?:\a|\x1b\\\\)|[=><])")
)

func TestMain(m *testing.M) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		fmt.Fprintln(os.Stderr, "não foi possível localizar o repositório:", err)
		os.Exit(1)
	}

	buildDir, err := os.MkdirTemp("", "dex-integration-build-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "não foi possível criar diretório de compilação:", err)
		os.Exit(1)
	}

	coverDir = os.Getenv("DEX_INTEGRATION_COVERDIR")
	if coverDir == "" {
		coverDir = filepath.Join(buildDir, "coverage")
	}

	if err := os.MkdirAll(coverDir, 0700); err != nil {
		fmt.Fprintln(os.Stderr, "não foi possível criar diretório de cobertura:", err)

		os.Exit(cleanupIntegrationBuild(buildDir, 1))
	}

	coverDir, err = filepath.Abs(coverDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "não foi possível resolver diretório de cobertura:", err)

		os.Exit(cleanupIntegrationBuild(buildDir, 1))
	}

	dexBinary = filepath.Join(buildDir, "dex")

	fmt.Fprintln(os.Stderr, "[integração] Compilando binário Dex instrumentado (Go)...")
	// -cover instrumenta somente o módulo principal; não inclui dependências externas.
	build := exec.Command("go", "build", "-p", "2", "-cover", "-o", dexBinary, ".")

	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "não foi possível compilar Dex instrumentado: %v\n%s\n", err, output)

		os.Exit(cleanupIntegrationBuild(buildDir, 1))
	}

	fmt.Fprintln(os.Stderr, "[integração] Binário compilado; iniciando cenários de terminal.")

	status := m.Run()
	os.Exit(cleanupIntegrationBuild(buildDir, status))
}

// cleanupIntegrationBuild remove apenas o diretório criado pelo TestMain.
// O diretório de cobertura fornecido externamente permanece intacto.
func cleanupIntegrationBuild(buildDir string, status int) int {
	if err := os.RemoveAll(buildDir); err != nil {
		fmt.Fprintln(os.Stderr, "não foi possível limpar diretório de compilação:", err)

		if status == 0 {
			return 1
		}
	}

	return status
}

// ambienteIsolado impede acesso aos inventários, configurações de usuário,
// estado da auditoria e cofre da sessão real por herança de variáveis.
func isolatedEnvironment(t *testing.T) ([]string, string) {
	t.Helper()

	base := t.TempDir()
	for _, dir := range []string{"home", "config", "state", "cache", "data", "tmp", "orgs"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}

	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + filepath.Join(base, "home"),
		"XDG_CONFIG_HOME=" + filepath.Join(base, "config"),
		"XDG_STATE_HOME=" + filepath.Join(base, "state"),
		"XDG_CACHE_HOME=" + filepath.Join(base, "cache"),
		"XDG_DATA_HOME=" + filepath.Join(base, "data"),
		"TMPDIR=" + filepath.Join(base, "tmp"),
		"DEX_CONFIG=",
		"DEX_ORGS_DIR=" + filepath.Join(base, "orgs"),
		"DEX_CLIENTS_DIR=",
		"GOCOVERDIR=" + coverDir,
		"TERM=xterm-256color",
		"NO_COLOR=1",
		"CLICOLOR=0",
		"CI=",
		"LANG=C.UTF-8",
	}

	return env, base
}

func withEnvironmentVariable(env []string, key, value string) []string {
	prefix := key + "="

	updated := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			updated = append(updated, entry)
		}
	}

	return append(updated, prefix+value)
}

// abrirTerminal utiliza /dev/ptmx e o subsistema devpts do kernel, sem
// dependência externa nem shell. Setsid e Setctty fazem o filho controlar o TTY.
func openTestTerminal(t *testing.T, env []string, args ...string) *terminal {
	t.Helper()
	return openTestTerminalAt(t, "", env, args...)
}

// abrirTerminalEm permite executar uma operação relativa a uma pasta isolada.
// O diretório é definido antes do início do processo, sem alterar o cwd dos testes.
func openTestTerminalAt(t *testing.T, directory string, env []string, args ...string) *terminal {
	t.Helper()

	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("runner Linux precisa oferecer /dev/ptmx e /dev/pts: %v", err)
	}

	var session *terminal

	t.Cleanup(func() {
		if err := master.Close(); err != nil {
			t.Error(err)
		}

		if session != nil {
			select {
			case <-session.readDone:
			case <-time.After(3 * time.Second):
				t.Error("coletor do terminal não terminou após fechamento do PTY")
			}
		}
	})

	slave := openSecondaryPTY(t, master)

	defer func() {
		if err := slave.Close(); err != nil {
			t.Error(err)
		}
	}()

	if err := unix.IoctlSetWinsize(int(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 40, Col: 120}); err != nil {
		t.Fatalf("não foi possível ajustar o terminal: %v", err)
	}

	cmd := exec.Command(dexBinary, args...)
	cmd.Dir = directory
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}

	cmd.Env = env
	if err := cmd.Start(); err != nil {
		t.Fatalf("não foi possível iniciar Dex no terminal: %v", err)
	}

	session = &terminal{t: t, master: master, command: cmd, done: make(chan struct{}), readDone: make(chan struct{}), changed: make(chan struct{}, 1)}
	go waitTerminalProcess(session, cmd)
	go func() {
		defer close(session.readDone)

		session.collect()
	}()

	t.Cleanup(func() {
		stopTerminalProcess(t, session, cmd)
	})

	return session
}

func (s *terminal) collect() {
	chunk := make([]byte, 8192)
	for {
		n, err := s.master.Read(chunk)
		if n > 0 {
			s.mu.Lock()
			if s.output.Len()+n <= maxTranscript {
				_, _ = s.output.Write(chunk[:n])
			}

			s.mu.Unlock()

			select {
			case s.changed <- struct{}{}:
			default:
			}
		}

		if err != nil {
			return
		}
	}
}

func (s *terminal) transcript() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return ansiCode.ReplaceAllString(s.output.String(), "")
}

func (s *terminal) waitFor(text string) {
	s.t.Helper()

	timeout := time.NewTimer(terminalTimeout)
	defer timeout.Stop()

	for {
		if strings.Contains(s.transcript(), text) {
			return
		}

		select {
		case <-s.changed:
		case <-s.done:
			select {
			case <-s.readDone:
			case <-time.After(time.Second):
			}

			if strings.Contains(s.transcript(), text) {
				return
			}

			s.t.Fatalf("Dex terminou antes de exibir %q. Saída:\n%s", text, s.transcript())
		case <-timeout.C:
			s.t.Fatalf("tempo esgotado aguardando %q. Saída:\n%s", text, s.transcript())
		}
	}
}

// mark registra o ponto a partir do qual aguardaremos uma nova tela.
// Isso evita confundir instruções repetidas de formulários anteriores.
func (s *terminal) mark() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.output.Len()
}

func (s *terminal) transcriptSince(mark int) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw := s.output.Bytes()
	if mark < 0 || mark > len(raw) {
		mark = 0
	}

	return ansiCode.ReplaceAllString(string(raw[mark:]), "")
}

// waitForReadyScreen verifica a renderização completa de uma NOVA tela e
// aguarda a saída se estabilizar antes de sendKeys teclas. O Huh pode exibir
// o título do campo antes de finish a inicialização da entrada.
func (s *terminal) waitForReadyScreen(mark int, marker string) {
	s.t.Helper()

	timeoutTimer := time.NewTimer(terminalTimeout)
	defer timeoutTimer.Stop()

	const silencio = 250 * time.Millisecond

	pulso := time.NewTicker(25 * time.Millisecond)
	defer pulso.Stop()

	lastTranscript := ""
	estavelDesde := time.Time{}

	for {
		currentTranscript := s.transcriptSince(mark)
		if strings.Contains(currentTranscript, marker) {
			if currentTranscript != lastTranscript {
				lastTranscript = currentTranscript
				estavelDesde = time.Now()
			}

			if time.Since(estavelDesde) >= silencio {
				return
			}
		}

		select {
		case <-s.changed:
		case <-pulso.C:
		case <-s.done:
			currentTranscript = s.transcriptSince(mark)
			if !strings.Contains(currentTranscript, marker) {
				s.t.Fatalf("Dex terminou antes de exibir a tela %q. Saída:\n%s", marker, s.transcript())
			}

			return
		case <-timeoutTimer.C:
			s.t.Fatalf("tempo esgotado aguardando tela estável %q. Saída:\n%s", marker, s.transcript())
		}
	}
}

func (s *terminal) sendKeys(keys string) {
	s.t.Helper()

	if _, err := s.master.Write([]byte(keys)); err != nil {
		s.t.Fatalf("não foi possível digitar no terminal: %v\n%s", err, s.transcript())
	}
}

func (s *terminal) finish() error {
	s.t.Helper()

	select {
	case <-s.done:
		select {
		case <-s.readDone:
		case <-time.After(time.Second):
		}

		s.mu.Lock()
		defer s.mu.Unlock()

		return s.waitErr
	case <-time.After(terminalTimeout):
		s.t.Fatalf("Dex não encerrou após o fluxo esperado. Saída:\n%s", s.transcript())
		return nil
	}
}

func isolatedV5Inventory(t *testing.T, base string) string {
	t.Helper()

	dir := filepath.Join(base, "orgs", "equipe")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		"index.yaml":        "version: 5\norganization: {id: equipe, label: Equipe}\nincludes: [projects.yaml, environments.yaml, contexts.yaml]\n",
		"projects.yaml":     "projects:\n  - id: app\n    label: Aplicação\n",
		"environments.yaml": "environments:\n  - id: development\n    label: Desenvolvimento\n    tier: nonproduction\n",
		"contexts.yaml":     "contexts:\n  - project_ref: app\n    environment_ref: development\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	return filepath.Join(dir, "index.yaml")
}

func isolatedV5LogsInventory(t *testing.T, base string) string {
	t.Helper()

	return testfixture.WriteAt(t, filepath.Join(base, "orgs", "equipe"), "equipe", "app", "development",
		testfixture.Server{ID: "servidor-teste", Host: "192.0.2.10", Roots: []string{"/var/log/app"}},
	)
}

func openSecondaryPTY(t *testing.T, master *os.File) *os.File {
	t.Helper()

	if err := unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatalf("não foi possível liberar o PTY: %v", err)
	}

	number, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatalf("não foi possível localizar o terminal secundário: %v", err)
	}

	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("não foi possível abrir o terminal secundário: %v", err)
	}

	return slave
}

func waitTerminalProcess(session *terminal, cmd *exec.Cmd) {
	// cmd.Wait bloqueia enquanto o Dex aguarda entrada no PTY.
	// Nunca manter o mutex da saída durante essa espera: o coletor
	// precisa registrá-la para que o teste consiga sendKeys as teclas.
	waitErr := cmd.Wait()

	session.mu.Lock()
	session.waitErr = waitErr
	session.mu.Unlock()
	close(session.done)

	select {
	case session.changed <- struct{}{}:
	default:
	}
}

func stopTerminalProcess(t *testing.T, session *terminal, cmd *exec.Cmd) {
	t.Helper()

	select {
	case <-session.done:
	default:
		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Error(err)
		}

		select {
		case <-session.done:
		case <-time.After(3 * time.Second):
			t.Error("processo Dex não terminou após cancelamento do teste")
		}
	}
}
