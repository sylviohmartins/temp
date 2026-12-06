package coverreport

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dex/internal/tools/reporting"
)

func TestLoadSource(t *testing.T) {
	// Cenário: Carrega código Go preservando conteúdo e caminho relativo ao módulo

	root := t.TempDir()
	content := "package example\n\nfunc Run() { println(\"ação\") }\n"
	writeSourceFixture(t, root, "internal/example/run.go", content)

	source, err := loadSource(root, "example.org/dex", "example.org/dex/internal/example/run.go")
	if err != nil {
		t.Fatal(err)
	}

	if source.Path != "internal/example/run.go" || string(source.Content) != content ||
		len(source.Functions) != 1 || source.Functions[0].Name != "Run" {
		t.Fatalf("unexpected source: %+v", source)
	}
}

func TestLoadSourceRejectsUnsafePaths(t *testing.T) {
	// Cenário: Recusa caminhos de cobertura fora da estrutura autorizada

	root := t.TempDir()
	writeSourceFixture(t, root, "file.go", "package example\n")

	cases := []struct {
		name   string
		module string
		path   string
	}{
		// Cenário: Recusa arquivo de outro módulo
		{"external module", "dex", "dex-extra/file.go"},
		// Cenário: Recusa caminho absoluto
		{"absolute", "dex", filepath.Join(root, "file.go")},
		// Cenário: Recusa caminho relativo sem identificação do módulo
		{"unqualified", "dex", "file.go"},
		// Cenário: Recusa travessia para fora do módulo
		{"parent traversal", "dex", "dex/../file.go"},
		// Cenário: Recusa travessia intermediária
		{"nested traversal", "dex", "dex/internal/../file.go"},
		// Cenário: Recusa componente de diretório corrente
		{"current directory", "dex", "dex/./file.go"},
		// Cenário: Recusa separadores duplicados
		{"empty component", "dex", "dex//file.go"},
		// Cenário: Recusa separador invertido
		{"backslash", "dex", "dex/..\\file.go"},
		// Cenário: Recusa caminho de unidade Windows
		{"drive", "dex", "dex/C:/file.go"},
		// Cenário: Recusa arquivo que não é código Go
		{"extension", "dex", "dex/secret.txt"},
		// Cenário: Recusa byte nulo no caminho
		{"nul", "dex", "dex/file\x00.go"},
		// Cenário: Recusa caminho com quebra de linha
		{"newline", "dex", "dex/file\n.go"},
		// Cenário: Recusa leitura sem identificação do módulo
		{"missing module", "", "dex/file.go"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source, err := loadSource(root, tc.module, tc.path)
			if err == nil || len(source.Content) != 0 {
				t.Fatalf("unsafe path accepted: %q, %v", tc.path, err)
			}
		})
	}
}

func TestSourcePathRejectsReservedNames(t *testing.T) {
	// Cenário: Recusa dispositivos reservados do Windows em qualquer plataforma

	for _, profilePath := range []string{"dex/NUL.go", "dex/CON.go", "dex/aux/file.go"} {
		got, err := sourcePath("dex", profilePath)
		if got != "" || err == nil || !strings.Contains(err.Error(), "unsafe module source path") {
			t.Fatalf("reserved device path must be rejected: %q / %v", got, err)
		}
	}

	got, err := sourcePath("dex", "dex/internal/source.go")
	if err != nil || got != "internal/source.go" {
		t.Fatalf("ordinary module path must remain valid: %q / %v", got, err)
	}
}

func TestLoadSourceRejectsExternalSymlink(t *testing.T) {
	// Cenário: Impede leitura de arquivo externo por link simbólico

	root, outside := t.TempDir(), t.TempDir()
	writeSourceFixture(t, outside, "secret.go", "package secret\n")

	if err := os.Symlink(filepath.Join(outside, "secret.go"), filepath.Join(root, "link.go")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	source, err := loadSource(root, "dex", "dex/link.go")
	if err == nil || len(source.Content) != 0 {
		t.Fatalf("external source was exposed: %+v, %v", source, err)
	}
}

func TestLoadSourceRejectsExternalDirectorySymlink(t *testing.T) {
	// Cenário: Impede leitura através de diretório vinculado fora da raiz

	root, outside := t.TempDir(), t.TempDir()
	writeSourceFixture(t, outside, "secret.go", "package secret\n")

	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	source, err := loadSource(root, "dex", "dex/linked/secret.go")
	if err == nil || len(source.Content) != 0 {
		t.Fatalf("external directory was exposed: %+v, %v", source, err)
	}
}

func TestLoadSourceAllowsInternalSymlink(t *testing.T) {
	// Cenário: Permite link simbólico relativo que permanece dentro da raiz

	root := t.TempDir()
	content := "package example\n"
	writeSourceFixture(t, root, "original.go", content)

	if err := os.Symlink("original.go", filepath.Join(root, "link.go")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	source, err := loadSource(root, "dex", "dex/link.go")
	if err != nil || string(source.Content) != content || source.Path != "link.go" {
		t.Fatalf("unexpected source: %+v, %v", source, err)
	}
}

func TestLoadMissingSource(t *testing.T) {
	// Cenário: Informa ausência do código-fonte sem retornar conteúdo inventado

	source, err := loadSource(t.TempDir(), "dex", "dex/missing.go")
	if !errors.Is(err, os.ErrNotExist) || len(source.Content) != 0 {
		t.Fatalf("expected missing source, got %+v, %v", source, err)
	}
}

func TestLoadMissingRoot(t *testing.T) {
	// Cenário: Informa ausência da raiz autorizada

	_, err := loadSource(filepath.Join(t.TempDir(), "missing"), "dex", "dex/file.go")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing root, got %v", err)
	}
}

func TestLoadSourceRejectsDirectory(t *testing.T) {
	// Cenário: Recusa diretório com extensão de arquivo Go

	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "folder.go"), 0700); err != nil {
		t.Fatal(err)
	}

	if _, err := loadSource(root, "dex", "dex/folder.go"); err == nil {
		t.Fatal("directory accepted as source")
	}
}

func TestLoadSourceRejectsOversizedFile(t *testing.T) {
	// Cenário: Limita a leitura de arquivos excessivamente grandes

	root := t.TempDir()
	path := filepath.Join(root, "large.go")

	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	err = file.Truncate(reporting.MaxSourceBytes + 1)

	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("prepare source: %v, %v", err, closeErr)
	}

	if _, err := loadSource(root, "dex", "dex/large.go"); err == nil {
		t.Fatal("oversized source accepted")
	}
}

func TestLoadSourceRejectsInvalidGo(t *testing.T) {
	// Cenário: Informa erro de sintaxe sem retornar funções parciais

	root := t.TempDir()
	writeSourceFixture(t, root, "invalid.go", "package example\nfunc Good() {}\nfunc Broken(")

	source, err := loadSource(root, "dex", "dex/invalid.go")
	if err == nil || len(source.Functions) != 0 {
		t.Fatalf("unexpected partial source: %+v, %v", source, err)
	}
}

func TestFunctionForBlock(t *testing.T) {
	// Cenário: Associa bloco somente à declaração que contém todo o intervalo

	functions := []Function{
		{Name: "first", Range: SourceRange{Start: Position{Line: 3, Column: 1}, End: Position{Line: 6, Column: 2}}},
		{Name: "second", Range: SourceRange{Start: Position{Line: 7, Column: 1}, End: Position{Line: 9, Column: 2}}},
	}

	cases := []struct {
		name string
		span SourceRange
		want int
	}{
		// Cenário: Associa bloco interno à primeira função
		{"first", SourceRange{Start: Position{Line: 3, Column: 15}, End: Position{Line: 5, Column: 2}}, 0},
		// Cenário: Associa closure ao contexto da função externa
		{"closure", SourceRange{Start: Position{Line: 4, Column: 8}, End: Position{Line: 4, Column: 20}}, 0},
		// Cenário: Aceita intervalo até o limite exclusivo da função
		{"end boundary", SourceRange{Start: Position{Line: 8, Column: 1}, End: Position{Line: 9, Column: 2}}, 1},
		// Cenário: Mantém inicializador global sem função associada
		{"global initializer", SourceRange{Start: Position{Line: 2, Column: 1}, End: Position{Line: 2, Column: 20}}, -1},
		// Cenário: Não associa bloco que cruza duas declarações
		{"cross boundary", SourceRange{Start: Position{Line: 6, Column: 1}, End: Position{Line: 7, Column: 5}}, -1},
		// Cenário: Não associa bloco vazio no limite final da função
		{"outside end", SourceRange{Start: Position{Line: 6, Column: 2}, End: Position{Line: 6, Column: 2}}, -1},
		// Cenário: Não associa intervalo invertido
		{"reversed", SourceRange{Start: Position{Line: 5, Column: 2}, End: Position{Line: 4, Column: 1}}, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := functionForBlock(functions, Block{Range: tc.span}); got != tc.want {
				t.Fatalf("owner: got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestFunctionForBlockRejectsAmbiguity(t *testing.T) {
	// Cenário: Mantém bloco sem associação quando mais de uma função o contém

	span := SourceRange{Start: Position{Line: 1, Column: 1}, End: Position{Line: 2, Column: 2}}

	functions := []Function{{Name: "first", Range: span}, {Name: "second", Range: span}}
	if got := functionForBlock(functions, Block{Range: span}); got != -1 {
		t.Fatalf("ambiguous owner: %d", got)
	}
}

func TestLoadSourceRejectsUnreadableFile(t *testing.T) {
	// Cenário: Preserva erro de permissão ao abrir fonte regular
	root := t.TempDir()

	name := filepath.Join(root, "blocked.go")
	if err := os.WriteFile(name, []byte("package sample\n"), 0000); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(name, 0600); err != nil {
			t.Error(err)
		}
	})

	if _, err := os.ReadFile(name); err == nil {
		t.Skip("ambiente permite leitura mesmo sem permissão")
	} else if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}

	got, err := loadSource(root, "dex", "dex/blocked.go")
	if !errors.Is(err, os.ErrPermission) || len(got.Content) != 0 || len(got.Functions) != 0 || got.Path != "" {
		t.Fatalf("fonte sem acesso não pode produzir conteúdo: %+v / %v", got, err)
	}
}

func TestLoadSourceAcceptsExactSizeLimit(t *testing.T) {
	// Cenário: Aceita código válido com tamanho exatamente no limite permitido
	root := t.TempDir()
	prefix := "package sample\n// "
	content := prefix + strings.Repeat("a", reporting.MaxSourceBytes-len(prefix)-1) + "\n"
	writeSourceFixture(t, root, "boundary.go", content)

	got, err := loadSource(root, "dex", "dex/boundary.go")
	if err != nil || got.Path != "boundary.go" || len(got.Content) != reporting.MaxSourceBytes || string(got.Content) != content || len(got.Functions) != 0 {
		t.Fatalf("limite exato rejeitado ou conteúdo modificado: %d / %v", len(got.Content), err)
	}
}

func writeSourceFixture(t *testing.T, root, relative, content string) {
	t.Helper()

	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}
