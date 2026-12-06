package testorder

import (
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestCheckPreservesSourceOnFileSizeLimit(t *testing.T) {
	// Cenário: Preserva fonte, permissões e diagnóstico quando a reescrita excede o limite do sistema

	root := t.TempDir()
	for _, dir := range []string{"cmd", "internal", "schemas", "tests"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}

	dir := filepath.Join(root, "internal")

	path := filepath.Join(dir, "sample_test.go")
	if err := os.WriteFile(path, []byte(disorderedSource), 0640); err != nil {
		t.Fatal(err)
	}

	before, err := Check(root, false)
	if err != nil || before.Files != 1 || len(before.Issues) == 0 {
		t.Fatalf("fixture deve exigir reorganização: %+v / %v", before, err)
	}

	var report Report

	withFileSizeLimit(t, 128, func() {
		report, err = Check(root, true)
	})

	assertFileSizeLimitPreservesSource(t, path, dir, before, report, err)

	// A restauração do limite permite corrigir normalmente o mesmo arquivo.
	fixed, err := Check(root, true)
	if err != nil || fixed.Changed != 1 {
		t.Fatalf("nova tentativa deve concluir a reorganização: %+v / %v", fixed, err)
	}

	after, err := Check(root, false)
	if err != nil || len(after.Issues) != 0 {
		t.Fatalf("arquivo reorganizado deve passar na verificação: %+v / %v", after, err)
	}
}

func assertFileSizeLimitPreservesSource(t *testing.T, path, dir string, before, report Report, err error) {
	t.Helper()

	var cause *os.PathError
	if !errors.Is(err, unix.EFBIG) || !errors.As(err, &cause) || cause.Op != "write" ||
		report.Files != 1 || report.Changed != 0 || len(report.Issues) != len(before.Issues) {
		t.Fatalf("falha de escrita deve preservar causa e diagnóstico: %+v / %v", report, err)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != disorderedSource {
		t.Fatalf("fonte original alterada: %q / %v", got, err)
	}

	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0640 {
		t.Fatalf("permissões originais alteradas: %v / %v", info, err)
	}

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "sample_test.go" {
		t.Fatalf("falha de escrita não pode deixar temporário: %v / %v", entries, err)
	}
}

// withFileSizeLimit restringe apenas o limite flexível do processo de teste.
// Não executar em paralelo: o limite e o tratamento de SIGXFSZ são compartilhados.
func withFileSizeLimit(t *testing.T, maxBytes uint64, run func()) {
	t.Helper()

	var original unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_FSIZE, &original); err != nil {
		t.Skipf("limite de tamanho de arquivo indisponível: %v", err)
	}

	if original.Cur < maxBytes {
		t.Skip("limite de tamanho do ambiente já é inferior ao necessário")
	}

	signals := make(chan os.Signal, 1)

	signal.Notify(signals, unix.SIGXFSZ)
	defer signal.Stop(signals)

	limited := original

	limited.Cur = maxBytes
	if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &limited); err != nil {
		t.Skipf("ambiente não permite limitar tamanho de arquivo: %v", err)
	}

	defer func() {
		if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &original); err != nil {
			t.Fatalf("não foi possível restaurar limite original: %v", err)
		}
	}()

	run()
}
