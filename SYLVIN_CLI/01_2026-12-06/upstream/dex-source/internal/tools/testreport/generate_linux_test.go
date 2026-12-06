package testreport

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestGeneratePreservesOutputOnFileSizeLimit(t *testing.T) {
	// Cenário: Preserva HTML anterior quando o sistema recusa a escrita do relatório

	root := createModule(t)
	input := writeEvents(t, testEvent{Package: "sample", Test: "TestExample", Action: "pass"})
	dir := t.TempDir()

	output := filepath.Join(dir, "tests.html")
	if err := os.WriteFile(output, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}

	var err error

	withFileSizeLimit(t, 128, func() {
		err = Generate(root, input, "", output)
	})

	if !errors.Is(err, unix.EFBIG) || !strings.Contains(err.Error(), "render report") {
		t.Fatalf("falha de renderização deve preservar causa de escrita: %v", err)
	}

	if got, err := os.ReadFile(output); err != nil || string(got) != "previous" {
		t.Fatalf("relatório anterior alterado: %q / %v", got, err)
	}

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "tests.html" {
		t.Fatalf("falha de renderização não pode deixar temporário: %v / %v", entries, err)
	}
}
