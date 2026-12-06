package testreport

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditorialAuditWithoutDestination(t *testing.T) {
	// Cenário: Calcula totais editoriais sem exigir publicação de arquivo
	view := reportView{Scope: "unit", Groups: []*reportGroup{
		{Namespace: "core", Command: "files", Capability: "shared utility", Cases: []reportCase{
			{Function: "TestDocumented", Name: "Preserva dados"},
			{Function: "TestFallback", Fallback: true},
			{Function: "TestVariations/invalid", Fallback: true},
		}},
	}}

	got, err := writeEditorialAudit(view, "")
	if err != nil || got != (editorialSummary{total: 3, documented: 1, functions: 1, subtests: 1}) {
		t.Fatalf("contagem editorial incorreta: %+v / %v", got, err)
	}
}

func TestEditorialAuditPreservesDestinationOnPublicationFailure(t *testing.T) {
	// Cenário: Preserva conteúdo anterior e remove arquivo temporário após falha de publicação
	dir := t.TempDir()

	path := filepath.Join(dir, "audit.txt")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}

	previous := filepath.Join(path, "keep.txt")
	if err := os.WriteFile(previous, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}

	view := reportView{Scope: "unit", Groups: []*reportGroup{{Cases: []reportCase{{Function: "TestExample"}}}}}
	totals, err := writeEditorialAudit(view, path)

	var pathErr *os.LinkError
	if err == nil || !strings.Contains(err.Error(), "publish editorial audit") ||
		!errors.As(err, &pathErr) || totals != (editorialSummary{total: 1, documented: 1}) {
		t.Fatalf("falha de publicação deve preservar causa e totais: %+v / %v", totals, err)
	}

	if got, err := os.ReadFile(previous); err != nil || string(got) != "preserve" {
		t.Fatalf("destino anterior modificado: %q / %v", got, err)
	}

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "audit.txt" {
		t.Fatalf("arquivo temporário não removido: %v / %v", entries, err)
	}
}

func TestEditorialAuditRejectsUnwritableDirectory(t *testing.T) {
	// Cenário: Preserva auditoria anterior quando diretório não permite criação de temporário
	dir := t.TempDir()

	path := filepath.Join(dir, "audit.txt")
	if err := os.WriteFile(path, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Error(err)
		}
	})

	probe, err := os.CreateTemp(dir, ".probe-")
	if err == nil {
		if err := probe.Close(); err != nil {
			t.Fatal(err)
		}

		if err := os.Remove(probe.Name()); err != nil {
			t.Fatal(err)
		}

		t.Skip("ambiente permite escrita mesmo sem permissão de diretório")
	}

	if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}

	view := reportView{Scope: "unit", Groups: []*reportGroup{{Cases: []reportCase{{Function: "TestExample", Fallback: true}}}}}

	totals, err := writeEditorialAudit(view, path)
	if !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), "create editorial audit") ||
		totals != (editorialSummary{total: 1, functions: 1}) {
		t.Fatalf("falha de criação deve preservar causa e totais: %+v / %v", totals, err)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != "previous" {
		t.Fatalf("auditoria anterior modificada: %q / %v", got, err)
	}
}
