package reporting

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReadSourceRejectsUnsafePath(t *testing.T) {
	// Cenário: Recusa caminhos externos e arquivos que não são fontes Go
	for _, path := range []string{"../outside.go", "/tmp/outside.go", "readme.txt"} {
		if _, err := ReadSource(t.TempDir(), path); err == nil {
			t.Fatalf("caminho inválido aceito: %s", path)
		}
	}
}

func TestReadSourcePreservesBytes(t *testing.T) {
	// Cenário: Preserva os bytes da fonte confinada à raiz
	root := t.TempDir()

	want := "package sample\r\n// ação\r\n"
	if err := os.WriteFile(filepath.Join(root, "sample.go"), []byte(want), 0600); err != nil {
		t.Fatal(err)
	}

	got, err := ReadSource(root, "sample.go")
	if err != nil || string(got) != want {
		t.Fatalf("fonte divergente: %q / %v", got, err)
	}
}

func TestExtractFunctions(t *testing.T) {
	// Cenário: Identifica funções e métodos sem duplicar closures ou declarações externas

	content := []byte(strings.Join([]string{
		"package sample",
		"type Store[T any] struct{}",
		"type Other struct{}",
		"var initialized = func() int { return 1 }()",
		"func Public() { func() {}() }",
		"func private[T any](value T) T { return value }",
		"func (s *Store[T]) Run() {}",
		"func (o Other) Run() {}",
		"func init() {}",
		"func init() {}",
		"func external()",
	}, "\n"))

	functions, err := ExtractFunctions("sample.go", content)
	if err != nil {
		t.Fatal(err)
	}

	var (
		names, receivers []string
		lines            []int
	)

	for _, function := range functions {
		names = append(names, function.Name)
		receivers = append(receivers, function.Receiver)
		lines = append(lines, function.Range.Start.Line)
	}

	if !reflect.DeepEqual(names, []string{"Public", "private", "Run", "Run", "init", "init"}) ||
		!reflect.DeepEqual(receivers, []string{"", "", "*Store[T]", "Other", "", ""}) ||
		!reflect.DeepEqual(lines, []int{5, 6, 7, 8, 9, 10}) {
		t.Fatalf("unexpected functions: %+v", functions)
	}

	index := NewSourceIndex(content)
	for _, function := range functions {
		start, end, err := index.Offsets(function.Range)
		if err != nil || !strings.HasPrefix(string(content[start:end]), "func ") ||
			!strings.HasSuffix(string(content[start:end]), "}") {
			t.Fatalf("unexpected declaration range: %+v, %v", function, err)
		}
	}
}

func TestExtractFunctionsRejectsMultipleReceivers(t *testing.T) {
	// Cenário: Recusa método com múltiplos receivers sem devolver funções parciais

	content := []byte("package sample\ntype Store struct{}\nfunc Good() {}\nfunc (a Store, b Store) Run() {}\n")

	functions, err := ExtractFunctions("sample.go", content)
	if functions != nil || err == nil || !strings.Contains(err.Error(), "invalid method receiver for Run") {
		t.Fatalf("declaração incompatível não pode produzir funções parciais: %+v / %v", functions, err)
	}
}

func TestFunctionsFromASTRejectsMissingReceiverType(t *testing.T) {
	// Cenário: Recusa receiver incompleto sem retornar funções parcialmente interpretadas

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, "sample.go", "package sample\nfunc Good() {}\nfunc (s Store) Run() {}\n", parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}

	// Uma AST editada pode não conter o tipo do receiver; a extração
	// não deve publicar as funções processadas antes dessa inconsistência.
	file.Decls[1].(*ast.FuncDecl).Recv.List[0].Type = nil

	functions, err := FunctionsFromAST(fset, file)
	if functions != nil || err == nil || !strings.Contains(err.Error(), "format method receiver") {
		t.Fatalf("incomplete receiver must not produce partial functions: %+v / %v", functions, err)
	}
}

func TestExtractFunctionsUsesPhysicalPositions(t *testing.T) {
	// Cenário: Preserva as posições físicas mesmo com diretiva de linha

	functions, err := ExtractFunctions("sample.go", []byte("package sample\n//line virtual.go:100\nfunc Run() {}\n"))
	if err != nil || len(functions) != 1 ||
		functions[0].Range != (SourceRange{Start: Position{3, 1}, End: Position{3, 14}}) {
		t.Fatalf("unexpected physical range: %+v, %v", functions, err)
	}
}

func TestSourceOffsets(t *testing.T) {
	// Cenário: Resolve posições por bytes preservando Unicode, tabulação e finais de linha

	content := []byte("aé\r\n\t中x\nlast")
	index := NewSourceIndex(content)

	cases := []struct {
		name string
		span SourceRange
		want string
	}{
		// Cenário: Preserva caractere UTF-8 de dois bytes
		{"accent", SourceRange{Position{1, 2}, Position{1, 4}}, "é"},
		// Cenário: Preserva caractere UTF-8 de três bytes
		{"multibyte", SourceRange{Position{2, 2}, Position{2, 5}}, "中"},
		// Cenário: Preserva tabulação original
		{"tab", SourceRange{Position{2, 1}, Position{2, 2}}, "\t"},
		// Cenário: Preserva finais de linha CRLF e LF
		{"multiple lines", SourceRange{Position{1, 4}, Position{3, 1}}, "\r\n\t中x\n"},
		// Cenário: Aceita limite exclusivo no fim do arquivo
		{"eof", SourceRange{Position{3, 1}, Position{3, 5}}, "last"},
		// Cenário: Aceita bloco de tamanho zero
		{"empty", SourceRange{Position{2, 1}, Position{2, 1}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, end, err := index.Offsets(tc.span)
			if err != nil {
				t.Fatal(err)
			}

			if got := string(content[start:end]); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSourceOffsetsRejectInvalidPositions(t *testing.T) {
	// Cenário: Recusa intervalos incompatíveis com o código sem corrigir coordenadas

	index := NewSourceIndex([]byte("é\nx"))

	cases := []struct {
		name string
		span SourceRange
	}{
		// Cenário: Recusa linha inicial igual a zero
		{"zero line", SourceRange{Position{0, 1}, Position{1, 1}}},
		// Cenário: Recusa coluna inicial igual a zero
		{"zero column", SourceRange{Position{1, 0}, Position{1, 1}}},
		// Cenário: Recusa posição no interior de caractere Unicode
		{"split character", SourceRange{Position{1, 2}, Position{1, 3}}},
		// Cenário: Recusa coluna que invade a linha seguinte
		{"outside line", SourceRange{Position{1, 4}, Position{2, 1}}},
		// Cenário: Recusa linha final inexistente
		{"outside file", SourceRange{Position{1, 1}, Position{3, 1}}},
		// Cenário: Recusa intervalo com início posterior ao fim
		{"reversed", SourceRange{Position{2, 1}, Position{1, 1}}},
		// Cenário: Recusa limite final que divide caractere Unicode
		{"split end", SourceRange{Position{1, 1}, Position{1, 2}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := index.Offsets(tc.span); err == nil {
				t.Fatalf("invalid range accepted: %+v", tc.span)
			}
		})
	}
}

func TestSourceOffsetsEmptyAndTrailingLine(t *testing.T) {
	// Cenário: Reconhece fim de arquivo vazio ou terminado por quebra de linha

	for _, tc := range []struct {
		content string
		pos     Position
	}{
		{"", Position{1, 1}},
		{"a\n", Position{2, 1}},
	} {
		index := NewSourceIndex([]byte(tc.content))

		got, err := index.Offset(tc.pos)
		if err != nil || got != len(tc.content) {
			t.Fatalf("unexpected EOF offset: %d, %v", got, err)
		}
	}
}

func TestReadSourceRejectsMissingRootAndFile(t *testing.T) {
	// Cenário: Recusa fonte ausente e raiz inexistente sem escapar do diretório informado.
	root := t.TempDir()
	if _, err := ReadSource(filepath.Join(root, "missing"), "sample.go"); err == nil || !strings.Contains(err.Error(), "open source root") {
		t.Fatalf("raiz inexistente: %v", err)
	}

	if _, err := ReadSource(root, "sample.go"); err == nil || !strings.Contains(err.Error(), "read source") {
		t.Fatalf("fonte inexistente: %v", err)
	}
}

func TestExtractFunctionsRejectsMalformedSource(t *testing.T) {
	// Cenário: Recusa código Go malformado sem retornar funções parciais.
	if functions, err := ExtractFunctions("sample.go", []byte("package sample\nfunc Broken(")); err == nil || functions != nil {
		t.Fatalf("fonte inválida: %+v / %v", functions, err)
	}
}
