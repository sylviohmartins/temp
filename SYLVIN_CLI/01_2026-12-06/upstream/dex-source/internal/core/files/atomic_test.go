package files

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type atomicFixture struct {
	*os.File
	stage string
	cause error
	steps []string
}

func TestReplaceAtomicPublishesCompleteContent(t *testing.T) {
	// Cenário: Substitui somente o destino após gravação completa e preserva permissões configuradas

	dir := t.TempDir()

	path := filepath.Join(dir, "report.html")
	if err := os.WriteFile(path, []byte("previous"), 0640); err != nil {
		t.Fatal(err)
	}

	mode := os.FileMode(0640)

	err := ReplaceAtomic(path, AtomicOptions{Pattern: ".test-*", Label: "report", Mode: &mode, Sync: true}, func(w io.Writer) error {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != "previous" {
			t.Fatalf("destination must remain unchanged during writing: %q / %v", got, err)
		}

		_, err = io.WriteString(w, "replacement")

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != "replacement" {
		t.Fatalf("complete content not published: %q / %v", got, err)
	}

	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
		t.Fatalf("unexpected permissions: %v / %v", info, err)
	}

	assertAtomicDestination(t, dir, "report.html")
}

func TestReplaceAtomicKeepsPrivateDefault(t *testing.T) {
	// Cenário: Cria relatório com permissões privadas sem sincronização explícita

	dir := t.TempDir()

	path := filepath.Join(dir, "report.html")
	if err := ReplaceAtomic(path, AtomicOptions{Pattern: ".test-*", Label: "report"}, func(w io.Writer) error {
		_, err := io.WriteString(w, "new")
		return err
	}); err != nil {
		t.Fatal(err)
	}

	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("default file must not grant group or other permissions: %v / %v", info, err)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != "new" {
		t.Fatalf("unexpected report: %q / %v", got, err)
	}

	assertAtomicDestination(t, dir, "report.html")
}

func TestReplaceAtomicPreservesDestinationOnFailure(t *testing.T) {
	// Cenário: Preserva destino anterior e encerra o temporário exatamente uma vez em cada falha

	for _, tc := range []struct {
		name  string
		stage string
		sync  bool
		want  string
		steps []string
	}{
		// Cenário: Preserva destino quando não pode criar o temporário
		{"create", "create", true, "create report", nil},
		// Cenário: Preserva destino quando não pode ajustar permissões
		{"chmod", "chmod", true, "chmod report", []string{"chmod", "close"}},
		// Cenário: Preserva destino após falha de escrita parcial
		{"write", "write", true, "write failed", []string{"chmod", "write", "close"}},
		// Cenário: Preserva destino após falha de sincronização
		{"sync", "sync", true, "sync and close report", []string{"chmod", "write", "sync", "close"}},
		// Cenário: Preserva destino após falha de fechamento com sincronização
		{"close-with-sync", "close", true, "sync and close report", []string{"chmod", "write", "sync", "close"}},
		// Cenário: Preserva relatório após falha de fechamento sem sincronização
		{"close-without-sync", "close", false, "close report", []string{"chmod", "write", "close"}},
		// Cenário: Preserva destino após falha na substituição
		{"rename", "rename", true, "publish report", []string{"chmod", "write", "sync", "close", "rename"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()

			path := filepath.Join(dir, "report.html")
			if err := os.WriteFile(path, []byte("previous"), 0640); err != nil {
				t.Fatal(err)
			}

			cause := errors.New("write failed")

			var fixture *atomicFixture

			ops := atomicFailureIO(t, dir, path, tc.stage, cause, &fixture)
			mode := os.FileMode(0600)

			err := replaceAtomic(path, AtomicOptions{Pattern: ".test-*", Label: "report", Mode: &mode, Sync: tc.sync}, func(w io.Writer) error {
				_, err := w.Write([]byte("replacement"))
				return err
			}, ops)
			if !errors.Is(err, cause) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("failure must preserve its cause and stage: %v", err)
			}

			assertAtomicFailure(t, fixture, tc.steps, path, dir)
		})
	}
}

func TestReplaceAtomicPreservesCleanupFailures(t *testing.T) {
	// Cenário: Preserva erro de escrita e falhas de fechamento e limpeza

	dir := t.TempDir()
	destination := filepath.Join(dir, "report")
	writeErr := errors.New("write failure")
	closeErr := errors.New("close failure")
	removeErr := errors.New("remove failure")

	file, err := os.CreateTemp(dir, ".test-*")
	if err != nil {
		t.Fatal(err)
	}

	fixture := &atomicFixture{File: file, stage: "close", cause: closeErr}
	ops := atomicIO{
		createTemp: func(string, string) (atomicFile, error) { return fixture, nil },
		rename: func(string, string) error {
			t.Fatal("unexpected publication")
			return nil
		},
		remove: func(name string) error {
			if name != file.Name() {
				t.Fatalf("unexpected cleanup: %s", name)
			}

			return removeErr
		},
	}

	err = replaceAtomic(destination, AtomicOptions{Label: "report"}, func(io.Writer) error { return writeErr }, ops)
	if !errors.Is(err, writeErr) || !errors.Is(err, closeErr) || !errors.Is(err, removeErr) {
		t.Fatalf("cleanup failures lost: %v", err)
	}

	if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed write must not publish: %v", err)
	}
}

func TestReplaceAtomicAcceptsAlreadyRemovedTemporary(t *testing.T) {
	// Cenário: Não considera falha de limpeza quando o temporário já não existe

	dir := t.TempDir()

	file, err := os.CreateTemp(dir, ".test-*")
	if err != nil {
		t.Fatal(err)
	}

	cause := errors.New("write failure")
	ops := atomicIO{
		createTemp: func(string, string) (atomicFile, error) { return file, nil },
		remove:     func(string) error { return os.ErrNotExist },
	}

	err = replaceAtomic(filepath.Join(dir, "report"), AtomicOptions{}, func(io.Writer) error { return cause }, ops)
	if err != cause {
		t.Fatalf("original cause changed: %v", err)
	}
}

func assertAtomicDestination(t *testing.T, dir, name string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != name {
		t.Fatalf("unexpected directory contents: %v / %v", entries, err)
	}
}

func (f *atomicFixture) Chmod(mode os.FileMode) error {
	f.steps = append(f.steps, "chmod")
	if f.stage == "chmod" {
		return f.cause
	}

	return f.File.Chmod(mode)
}

func (f *atomicFixture) Write(data []byte) (int, error) {
	f.steps = append(f.steps, "write")
	if f.stage == "write" {
		n, err := f.File.Write(data[:1])
		if err != nil {
			return n, err
		}

		return n, f.cause
	}

	return f.File.Write(data)
}

func (f *atomicFixture) Sync() error {
	f.steps = append(f.steps, "sync")
	if f.stage == "sync" {
		return f.cause
	}

	return f.File.Sync()
}

func (f *atomicFixture) Close() error {
	f.steps = append(f.steps, "close")

	err := f.File.Close()
	if f.stage == "close" {
		return errors.Join(err, f.cause)
	}

	return err
}

func assertAtomicFailure(t *testing.T, fixture *atomicFixture, expected []string, path, dir string) {
	t.Helper()

	var steps []string
	if fixture != nil {
		steps = fixture.steps
	}

	if !reflect.DeepEqual(steps, expected) {
		t.Fatalf("unexpected lifecycle: %v, want %v", steps, expected)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != "previous" {
		t.Fatalf("original destination altered: %q / %v", got, err)
	}

	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0640 {
		t.Fatalf("original permissions altered: %v / %v", info, err)
	}

	assertAtomicDestination(t, dir, "report.html")
}

func atomicFailureIO(t *testing.T, dir, path, stage string, cause error, fixture **atomicFixture) atomicIO {
	t.Helper()

	return atomicIO{
		remove: os.Remove,
		createTemp: func(directory, pattern string) (atomicFile, error) {
			if directory != dir || pattern != ".test-*" {
				t.Fatalf("unexpected temporary location: %q / %q", directory, pattern)
			}

			if stage == "create" {
				return nil, cause
			}

			f, err := os.CreateTemp(directory, pattern)
			if err != nil {
				t.Fatal(err)
			}

			*fixture = &atomicFixture{File: f, stage: stage, cause: cause}

			return *fixture, nil
		},
		rename: func(source, destination string) error {
			(*fixture).steps = append((*fixture).steps, "rename")
			if stage != "rename" || source != (*fixture).Name() || destination != path {
				t.Fatalf("unexpected publication: %q / %q", source, destination)
			}

			return cause
		},
	}
}
