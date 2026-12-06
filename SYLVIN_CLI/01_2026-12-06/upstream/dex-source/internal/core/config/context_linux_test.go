package config

import (
	"bytes"
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"testing"

	"dex/internal/core/paths"
	"golang.org/x/sys/unix"
)

func TestContextPersistencePreservesStateOnWriteFailure(t *testing.T) {
	// Cenário: CORE-CONFIG-011 — Não ativa contexto após falha de persistência
	// Dado um contexto válido e um limite de tamanho de arquivo imposto pelo sistema
	// Quando a escrita de outra seleção exceder esse limite
	// Então deve propagar a causa, preservar a seleção anterior e descartar o temporário

	isolateConfigEnvironment(t)

	const previous = "alpha/app/development"
	if err := SetActive(previous); err != nil {
		t.Fatal(err)
	}

	filename, err := paths.ContextFile()
	if err != nil {
		t.Fatal(err)
	}

	original, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}

	// O limite de arquivo e o tratamento do sinal são compartilhados pelo
	// processo de teste; este cenário não pode executar em paralelo.
	const maxBytes = 64

	var limit unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_FSIZE, &limit); err != nil {
		t.Skipf("limite de tamanho de arquivo indisponível: %v", err)
	}

	if limit.Cur < maxBytes {
		t.Skip("limite do ambiente inferior ao necessário")
	}

	func() {
		signals := make(chan os.Signal, 1)

		signal.Notify(signals, unix.SIGXFSZ)
		defer signal.Stop(signals)

		limited := limit

		limited.Cur = maxBytes
		if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &limited); err != nil {
			t.Skipf("ambiente não permite restringir tamanho de arquivo: %v", err)
		}

		defer func() {
			if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &limit); err != nil {
				t.Fatalf("não foi possível restaurar limite original: %v", err)
			}
		}()

		err = SetActive("alpha/" + strings.Repeat("a", 128) + "/production")
	}()

	if !errors.Is(err, unix.EFBIG) {
		t.Fatalf("falha de escrita deve preservar a causa do sistema: %v", err)
	}

	assertPreservedSelection(t, filename, previous, original)
}

func assertPreservedSelection(t *testing.T, filename, previous string, original []byte) {
	t.Helper()

	if active, err := Active(); err != nil || active != previous {
		t.Fatalf("falha não pode alterar contexto ativo: %q / %v", active, err)
	}

	if raw, err := os.ReadFile(filename); err != nil || !bytes.Equal(raw, original) {
		t.Fatalf("conteúdo anterior deve permanecer intacto: %q / %v", raw, err)
	}

	if info, err := os.Stat(filename); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("permissões privadas devem permanecer intactas: %v / %v", info, err)
	}

	if entries, err := os.ReadDir(filepath.Dir(filename)); err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(filename) {
		t.Fatalf("falha não pode deixar temporários: %v / %v", entries, err)
	}
}
