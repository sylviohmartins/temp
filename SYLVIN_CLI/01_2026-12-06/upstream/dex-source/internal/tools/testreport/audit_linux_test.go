package testreport

import (
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestEditorialAuditPreservesOutputOnFileSizeLimit(t *testing.T) {
	// Cenário: Preserva auditoria anterior quando o sistema recusa a escrita por limite de arquivo

	dir := t.TempDir()

	path := filepath.Join(dir, "audit.txt")
	if err := os.WriteFile(path, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}

	view := reportView{Scope: "unit", Groups: []*reportGroup{
		{Cases: []reportCase{{Function: "TestExample"}}},
	}}

	var (
		totals editorialSummary
		err    error
	)

	withFileSizeLimit(t, 128, func() {
		totals, err = writeEditorialAudit(view, path)
	})

	if !errors.Is(err, unix.EFBIG) || !strings.Contains(err.Error(), "write editorial audit") ||
		totals != (editorialSummary{total: 1, documented: 1}) {
		t.Fatalf("falha de escrita deve preservar causa e totais: %+v / %v", totals, err)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != "previous" {
		t.Fatalf("auditoria anterior alterada: %q / %v", got, err)
	}

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "audit.txt" {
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
