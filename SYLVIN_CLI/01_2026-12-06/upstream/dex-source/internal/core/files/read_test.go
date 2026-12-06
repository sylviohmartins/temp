package files

import (
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

type readFixtureFS struct {
	fstest.MapFS
	open func(string) (fs.File, error)
}

type readFixtureFile struct {
	fs.File
	stat     func() (fs.FileInfo, error)
	reader   io.Reader
	reads    int
	closes   int
	closeErr error
}

type partialReadFailure struct{ cause error }

func TestReadRegularLimitedBoundaries(t *testing.T) {
	// Cenário: Respeita limites de leitura, inclusive arquivo vazio e tamanho exato

	for _, tc := range []struct {
		name, content string
		limit         int64
		wantError     bool
	}{
		// Cenário: Aceita arquivo vazio com limite zero
		{"empty", "", 0, false},
		// Cenário: Aceita conteúdo no limite exato
		{"exact", "abc", 3, false},
		// Cenário: Recusa arquivo maior que o limite
		{"oversized", "abcd", 3, true},
		// Cenário: Recusa limite negativo
		{"negative", "", -1, true},
		// Cenário: Recusa limite que não permite detectar um byte excedente
		{"overflow", "", math.MaxInt64, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{"file": &fstest.MapFile{Data: []byte(tc.content)}}

			got, err := ReadRegularLimited(fsys, "file", tc.limit)
			if tc.wantError {
				if got != nil || err == nil || !strings.Contains(err.Error(), "size limit") {
					t.Fatalf("invalid size must not return content: %q / %v", got, err)
				}

				return
			}

			if err != nil || string(got) != tc.content {
				t.Fatalf("content changed: %q / %v", got, err)
			}
		})
	}
}

func TestReadRegularLimitedRechecksOpenedFile(t *testing.T) {
	// Cenário: Verifica novamente metadados e conteúdo do arquivo aberto antes de devolver dados

	const limit = 3

	cause := errors.New("device unavailable")

	for _, tc := range []struct {
		name, stage, want string
		reads             bool
	}{
		// Cenário: Propaga falha de metadados após abertura
		{"stat-failure", "stat", "", false},
		// Cenário: Recusa diretório substituído após inspeção inicial
		{"changed-type", "directory", "not regular", false},
		// Cenário: Recusa arquivo cujo tamanho cresceu antes da leitura
		{"changed-size", "size", "size limit", false},
		// Cenário: Recusa conteúdo que excede o tamanho informado pelos metadados
		{"growth-during-read", "growth", "size limit", true},
		// Cenário: Propaga falha de leitura sem retornar conteúdo parcial
		{"read-failure", "read", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := fstest.MapFS{
				"file":  &fstest.MapFile{Data: []byte("abc")},
				"large": &fstest.MapFile{Data: []byte("abcd")},
				"dir":   &fstest.MapFile{Mode: fs.ModeDir},
			}

			opened, err := base.Open("file")
			if err != nil {
				t.Fatal(err)
			}

			file := &readFixtureFile{File: opened}
			file.stat = recheckedStat(base, opened, tc.stage, cause)

			var reader *strings.Reader

			switch tc.stage {
			case "growth":
				reader = strings.NewReader("abcdef")
				file.reader = reader
			case "read":
				file.reader = &partialReadFailure{cause: cause}
			}

			fsys := readFixtureFS{MapFS: base, open: func(name string) (fs.File, error) {
				if name != "file" {
					t.Fatalf("unexpected file: %q", name)
				}

				return file, nil
			}}

			got, err := ReadRegularLimited(fsys, "file", limit)
			if got != nil || err == nil || file.closes != 1 || (file.reads > 0) != tc.reads {
				t.Fatalf("invalid file must be discarded and closed: %q / %v / reads=%d closes=%d",
					got, err, file.reads, file.closes)
			}

			assertReadRejection(t, err, cause, tc.want, reader)
		})
	}
}

func TestReadRegularLimitedRejectsBeforeOpen(t *testing.T) {
	// Cenário: Recusa metadados inválidos antes de abrir e preserva falhas de abertura

	cause := errors.New("open unavailable")
	for _, tc := range []struct {
		name, path string
		opens      int
		want       error
	}{
		// Cenário: Não abre arquivo ausente
		{"missing", "missing", 0, fs.ErrNotExist},
		// Cenário: Não abre diretório
		{"directory", "dir", 0, nil},
		// Cenário: Não abre arquivo grande
		{"oversized", "large", 0, nil},
		// Cenário: Preserva erro de abertura de arquivo regular
		{"open-failure", "file", 1, cause},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			fsys := readFixtureFS{MapFS: fstest.MapFS{
				"dir":   &fstest.MapFile{Mode: fs.ModeDir},
				"large": &fstest.MapFile{Data: []byte("abcd")},
				"file":  &fstest.MapFile{Data: []byte("abc")},
			}, open: func(string) (fs.File, error) {
				calls++
				return nil, cause
			}}

			got, err := ReadRegularLimited(fsys, tc.path, 3)
			if got != nil || err == nil || calls != tc.opens ||
				(tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("unexpected content, error or open count: %q / %v / %d", got, err, calls)
			}
		})
	}
}

func TestReadRegularLimitedConfinesRoot(t *testing.T) {
	// Cenário: Preserva confinamento de caminhos e permite leitura regular dentro da raiz

	dir, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("inside"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(outside, "file"), []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(filepath.Join(outside, "file"), filepath.Join(dir, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()

	got, err := ReadRegularLimited(root.FS(), "file", 7)
	if err != nil || string(got) != "inside" {
		t.Fatalf("internal file not preserved: %q / %v", got, err)
	}

	got, err = ReadRegularLimited(root.FS(), "link", 7)
	if got != nil || err == nil {
		t.Fatalf("external file must not be returned: %q / %v", got, err)
	}
}

func TestReadRegularLimitedPreservesCloseFailure(t *testing.T) {
	// Cenário: Descarta conteúdo e preserva falhas de leitura e fechamento

	for _, readFails := range []bool{false, true} {
		base := fstest.MapFS{"file": &fstest.MapFile{Data: []byte("abc")}}

		opened, err := base.Open("file")
		if err != nil {
			t.Fatal(err)
		}

		closeErr := errors.New("close failure")
		readErr := errors.New("read failure")

		file := &readFixtureFile{File: opened, stat: opened.Stat, closeErr: closeErr}
		if readFails {
			file.reader = &partialReadFailure{cause: readErr}
		}

		fsys := readFixtureFS{MapFS: base, open: func(string) (fs.File, error) { return file, nil }}

		got, err := ReadRegularLimited(fsys, "file", 3)
		if got != nil || !errors.Is(err, closeErr) || file.closes != 1 || (readFails && !errors.Is(err, readErr)) {
			t.Fatalf("close failure lost: %q / %v / %d", got, err, file.closes)
		}
	}
}

func (f *partialReadFailure) Read(p []byte) (int, error) {
	return copy(p, "a"), f.cause
}

func (f readFixtureFS) Open(name string) (fs.File, error) { return f.open(name) }
func (f *readFixtureFile) Stat() (fs.FileInfo, error)     { return f.stat() }
func (f *readFixtureFile) Read(p []byte) (int, error) {
	f.reads++
	if f.reader != nil {
		return f.reader.Read(p)
	}

	return f.File.Read(p)
}
func (f *readFixtureFile) Close() error {
	f.closes++
	return errors.Join(f.File.Close(), f.closeErr)
}

func assertReadRejection(t *testing.T, err, cause error, want string, reader *strings.Reader) {
	t.Helper()

	if want != "" {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("unexpected diagnostic: %v", err)
		}
	} else if !errors.Is(err, cause) {
		t.Fatalf("original cause lost: %v", err)
	}

	if reader != nil && reader.Len() != 2 {
		t.Fatalf("must consume at most limit plus one byte: remaining=%d", reader.Len())
	}
}

func recheckedStat(base fstest.MapFS, opened fs.File, stage string, cause error) func() (fs.FileInfo, error) {
	return func() (fs.FileInfo, error) {
		switch stage {
		case "stat":
			return nil, cause
		case "directory":
			return base.Stat("dir")
		case "size":
			return base.Stat("large")
		default:
			return opened.Stat()
		}
	}
}
