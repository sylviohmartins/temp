package testorder

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const disorderedSource = `//go:build linux

package sample

import "testing"

// helperComment must stay with its helper.
func helperComment() {}

// A technical regression test.
func TestTechnical(t *testing.T) {}

// BDD belongs at the beginning of the test section.
func TestBehavior(t *testing.T) {
	// Cenário: SAMPLE-ORDER-001 — Preserva a ordem de leitura
	// Dado um arquivo com declarações fora de ordem
	// Quando a organização for corrigida
	// Então deve manter as verificações
	t.Helper()
}

type fixture struct{}

var first = initial("first")
var second = initial("second")
`

func TestKeepsTechnicalTitlesAfterBDDTests(t *testing.T) {
	// Cenário: TOOL-ORDER-004 — Mantém testes técnicos com título após BDD
	// Dado um teste técnico com descrição sem ID antes de um teste BDD
	// Quando as declarações forem reorganizadas
	// Então somente o teste com identificador BDD deve aparecer primeiro

	source := []byte(`package sample
import "testing"
func TestTechnical(t *testing.T) {
    // Cenário: Preserva o formulário preenchido
    t.Helper()
}
func TestBDD(t *testing.T) {
    // Cenário: SAMPLE-ORDER-005 — Recusa entrada inválida
    // Dado uma entrada inválida
    // Quando o comando for executado
    // Então deve ser recusado
    t.Helper()
}
`)

	output, issues, err := Reorder("sample_test.go", source)
	if err != nil || len(issues) == 0 {
		t.Fatalf("expected reordered tests: issues=%v err=%v", issues, err)
	}

	ordered := string(output)
	if strings.Index(ordered, "func TestBDD") > strings.Index(ordered, "func TestTechnical") ||
		!strings.Contains(ordered, "// Cenário: Preserva o formulário preenchido") {
		t.Fatalf("plain editorial title must remain with technical test: %s", ordered)
	}

	_, remaining, err := Reorder("sample_test.go", output)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("reordering is not idempotent: issues=%v err=%v", remaining, err)
	}
}

func TestReorderPreservesDeclarationsAndBDD(t *testing.T) {
	// Cenário: Preserva declarações e cenários BDD ao reorganizar arquivos
	output, issues, err := Reorder("sample_test.go", []byte(disorderedSource))
	if err != nil || len(issues) == 0 {
		t.Fatalf("expected an unordered file: issues=%v err=%v", issues, err)
	}

	text := string(output)
	if !strings.HasPrefix(text, "//go:build linux\n") {
		t.Fatal("build constraint was not preserved")
	}

	markers := []string{
		"type fixture struct",
		"var first = initial",
		"var second = initial",
		"func TestBehavior",
		"func TestTechnical",
		"func helperComment",
	}
	last := -1

	for _, marker := range markers {
		position := strings.Index(text, marker)
		if position <= last {
			t.Fatalf("%q is out of order or missing in:\n%s", marker, text)
		}

		last = position
	}

	if !strings.Contains(text, "// Cenário: SAMPLE-ORDER-001") ||
		!strings.Contains(text, "// helperComment must stay with its helper.") {
		t.Fatal("comments or BDD identity were lost")
	}

	if _, err := parser.ParseFile(token.NewFileSet(), "sample_test.go", output, parser.ParseComments); err != nil {
		t.Fatalf("rewritten Go source is invalid: %v", err)
	}

	again, remaining, err := Reorder("sample_test.go", output)
	if err != nil || len(remaining) != 0 || string(again) != text {
		t.Fatalf("reordering must be idempotent: issues=%v err=%v", remaining, err)
	}
}

func TestReorderPreservesTrailingComments(t *testing.T) {
	// Cenário: Mantém comentários finais com suas declarações e preserva cabeçalho e rodapé

	for _, tc := range []struct {
		name, source string
		markers      []string
	}{
		// Cenário: Mantém comentário de linha do helper sem absorver a documentação do teste
		{"line-comment", "package sample\nimport \"testing\"\nfunc helper() {} // helper tail\n// TestBehavior documents the test.\nfunc TestBehavior(t *testing.T) { t.Helper() }\n", []string{
			"// TestBehavior documents the test.\nfunc TestBehavior", "func helper()",
		}},
		// Cenário: Mantém comentário final da importação no cabeçalho
		{"import-comment", "package sample\nimport \"testing\" // import tail\nfunc helper() {}\nfunc TestBehavior(t *testing.T) { t.Helper() }\n", []string{
			"import \"testing\"", "// import tail", "func TestBehavior", "func helper",
		}},
		// Cenário: Mantém comentário da declaração do pacote sem importações
		{"package-comment", "package sample // package tail\nfunc helper() {}\nvar value = 1\n", []string{
			"package sample // package tail", "var value = 1", "func helper",
		}},
		// Cenário: Mantém sequência de comentários de bloco e de linha
		{"block-and-line", "package sample\nfunc helper() {} /* helper block */ /* another block */ // helper tail\nvar value = 1\n", []string{
			"var value = 1", "func helper() {} /* helper block */ /* another block */ // helper tail",
		}},
		// Cenário: Mantém comentário de bloco multilinha com a declaração original em CRLF
		{"multiline-crlf", "package sample\r\nfunc helper() {} /* helper block\r\nend block */\r\nvar value = 1\r\n", []string{
			"var value = 1", "func helper() {} /* helper block\nend block */",
		}},
		// Cenário: Mantém comentário de linha no fim do arquivo quando a declaração é movida
		{"end-of-file", "package sample\nfunc helper() {}\nvar value = 1 // value tail", []string{
			"var value = 1 // value tail", "func helper",
		}},
		// Cenário: Preserva documentação, diretiva e BDD com o teste reorganizado
		{"directive-and-bdd", "package sample\nimport \"testing\"\nfunc helper() {} // helper tail\n\n// TestBehavior documents the test.\n//go:noinline\nfunc TestBehavior(t *testing.T) {\n// Cenário: SAMPLE-ORDER-006 — Preserva diretiva\nt.Helper()\n}\n\n// file footer\n", []string{
			"// TestBehavior documents the test.", "//go:noinline\nfunc TestBehavior", "// Cenário: SAMPLE-ORDER-006 — Preserva diretiva", "func helper() {} // helper tail", "// file footer",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output, issues, err := Reorder("sample_test.go", []byte(tc.source))
			if err != nil || len(issues) == 0 {
				t.Fatalf("expected reordered source: %v / %v", issues, err)
			}

			text := string(output)

			assertReorderedMarkers(t, text, tc.markers)

			assertTrailingCommentPlacement(t, text, tc.source, tc.name)

			again, remaining, err := Reorder("sample_test.go", output)
			if err != nil || len(remaining) != 0 || string(again) != text {
				t.Fatalf("reordered source must be idempotent: %v / %v", remaining, err)
			}
		})
	}
}

func TestReorderAllowsLocalTypesAndTechnicalTests(t *testing.T) {
	// Cenário: Preserva tipos locais e testes técnicos durante a ordenação
	input := []byte(`package sample
import "testing"
func TestLocalFixture(t *testing.T) {
	type localFixture struct { name string }
	_ = localFixture{name: "value"}
}
`)

	output, issues, err := Reorder("sample_test.go", input)
	if err != nil || len(issues) != 0 || string(output) != string(input) {
		t.Fatalf("local fixtures are permitted: issues=%v err=%v", issues, err)
	}
}

func TestReorderDoesNotTreatLateScenarioAsBDD(t *testing.T) {
	// Cenário: Não classifica como BDD comentário localizado após a preparação
	input := []byte(`package sample
import "testing"
func TestTechnical(t *testing.T) { t.Helper()
// Cenário: SAMPLE-ORDER-002 — Comentário incidental
}
func TestBDD(t *testing.T) {
// Cenário: SAMPLE-ORDER-003 — Cenário no início
t.Helper()
}
`)

	output, issues, err := Reorder("sample_test.go", input)
	if err != nil || len(issues) == 0 ||
		strings.Index(string(output), "func TestBDD") > strings.Index(string(output), "func TestTechnical") {
		t.Fatalf("only initial BDD comments classify a test: issues=%v err=%v", issues, err)
	}
}

func TestReorderRejectsInvalidGoSource(t *testing.T) {
	// Cenário: Recusa código Go inválido sem gerar resultado parcial
	_, _, err := Reorder("broken_test.go", []byte("package sample\nfunc TestBroken("))
	if err == nil || !strings.Contains(err.Error(), "parse:") {
		t.Fatalf("invalid Go must fail clearly: %v", err)
	}
}

func TestReorderRejectsLateImport(t *testing.T) {
	// Cenário: Recusa importação após declaração sem disponibilizar reescrita parcial

	input := []byte("package sample\nfunc helper() {}\nimport \"testing\"\n")

	output, issues, err := Reorder("late_import_test.go", input)
	if err == nil || !strings.Contains(err.Error(), "imports must appear before other declarations") ||
		output != nil || issues != nil {
		t.Fatalf("late import must fail without a rewrite: issues=%v err=%v", issues, err)
	}
}

func TestReorderDeclarationsRejectsInconsistentAST(t *testing.T) {
	// Cenário: Recusa intervalos e ordem de importações incompatíveis com a fonte

	const code = "package sample\nimport \"testing\"\nfunc helper() {}\nvar value = 1\n"

	for _, tc := range []struct {
		name, want string
		alter      func(*ast.File, []byte) []byte
	}{
		// Cenário: Recusa AST com importação deslocada para depois de uma função
		{"late-import", "import after another declaration", func(file *ast.File, input []byte) []byte {
			file.Decls[0], file.Decls[1] = file.Decls[1], file.Decls[0]
			return input
		}},
		// Cenário: Recusa cabeçalho fora dos limites do conteúdo
		{"short-header", "invalid declaration positions", func(_ *ast.File, input []byte) []byte {
			return input[:1]
		}},
		// Cenário: Recusa declaração cujo intervalo ultrapassa o conteúdo disponível
		{"short-declaration", "invalid declaration positions", func(_ *ast.File, input []byte) []byte {
			return input[:len(input)-2]
		}},
		// Cenário: Recusa intervalos de declarações sobrepostos
		{"overlap", "invalid declaration positions", func(file *ast.File, input []byte) []byte {
			file.Decls[2].(*ast.GenDecl).TokPos = file.Decls[1].Pos()
			return input
		}},
		// Cenário: Não retorna reescrita parcial quando o conteúdo reorganizado é inválido
		{"invalid-rewrite", "reordered source", func(_ *ast.File, input []byte) []byte {
			return append(input[:len(input)-1], []byte(" /*")...)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := []byte(code)
			fset := token.NewFileSet()

			file, err := parser.ParseFile(fset, "sample_test.go", input, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}

			input = tc.alter(file, input)

			got, issues, err := reorderDeclarations("sample_test.go", input, fset, file)
			if got != nil || issues != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("inconsistent source must not return a rewrite: %q / %+v / %v", got, issues, err)
			}
		})
	}
}

func TestReorderReportsPhysicalLine(t *testing.T) {
	// Cenário: Indica linha física do arquivo mesmo com diretiva de linha Go

	input := []byte("package sample\nfunc helper() {}\n//line virtual.go:100\nvar value = 1\n")

	output, issues, err := Reorder("sample_test.go", input)
	if err != nil || len(issues) != 1 || issues[0] != (Issue{File: "sample_test.go", Line: 4, Name: "var value"}) {
		t.Fatalf("diagnostic must point to the physical file: %+v / %v", issues, err)
	}

	if !strings.Contains(string(output), "//line virtual.go:100") || strings.Index(string(output), "var value") > strings.Index(string(output), "func helper") {
		t.Fatalf("reordering must preserve directive and declaration: %s", output)
	}
}

func TestDeclarationNameHandlesIncompleteAST(t *testing.T) {
	// Cenário: Mantém diagnóstico compreensível para declarações incompletas da AST

	for _, tc := range []struct {
		name string
		decl ast.Decl
		want string
	}{
		// Cenário: Identifica variável sem nome pelo tipo de declaração
		{"unnamed-variable", &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{&ast.ValueSpec{}}}, "var"},
		// Cenário: Identifica constante sem nome pelo tipo de declaração
		{"unnamed-constant", &ast.GenDecl{Tok: token.CONST, Specs: []ast.Spec{&ast.ValueSpec{}}}, "const"},
		// Cenário: Usa diagnóstico genérico para declaração inválida
		{"bad-declaration", &ast.BadDecl{}, "declaration"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := declarationName(tc.decl); got != tc.want {
				t.Fatalf("declaration diagnostic = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReorderWorksWithoutImports(t *testing.T) {
	// Cenário: Reordena testes mesmo quando não há importações
	input := []byte("package sample\n\nfunc helper() {}\n\ntype fixture struct{}\n")

	output, issues, err := Reorder("sample_test.go", input)
	if err != nil || len(issues) == 0 ||
		strings.Index(string(output), "type fixture") > strings.Index(string(output), "func helper") {
		t.Fatalf("type must precede helper without imports: issues=%v err=%v", issues, err)
	}
}

func TestCheckIgnoresFixtureTestdata(t *testing.T) {
	// Cenário: Ignora arquivos de fixture no diretório testdata
	root := t.TempDir()
	for _, dir := range []string{"cmd", "internal", "schemas", "tests", "internal/testdata"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}

	fixture := filepath.Join(root, "internal", "testdata", "invalid_test.go")
	if err := os.WriteFile(fixture, []byte("not Go"), 0600); err != nil {
		t.Fatal(err)
	}

	report, err := Check(root, false)
	if err != nil || len(report.Issues) != 0 || report.Files != 0 {
		t.Fatalf("fixtures must not enter test audit: report=%+v err=%v", report, err)
	}
}

func TestCheckRejectsMissingDirectory(t *testing.T) {
	// Cenário: Recusa diretório inexistente durante a verificação
	root := t.TempDir()

	_, err := Check(root, false)
	if err == nil {
		t.Fatal("missing Go package directory must fail clearly")
	}
}

func TestWriteAtomicallyRejectsDirectoriesWithoutLeakingTemps(t *testing.T) {
	// Cenário: Recusa gravação em diretório sem deixar arquivos temporários
	root := t.TempDir()

	target := filepath.Join(root, "existing")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}

	if err := writeAtomically(target, []byte("new file")); err == nil {
		t.Fatal("an existing directory must not be replaced")
	}

	if err := writeAtomically(filepath.Join(root, "missing"), []byte("new file")); err == nil {
		t.Fatal("a missing file must not be created")
	}

	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != "existing" {
		t.Fatalf("temporary files leaked: %v / %v", entries, err)
	}
}

func TestCheckFindsAndFixesOutOfOrderTests(t *testing.T) {
	// Cenário: Detecta e corrige declarações de testes fora de ordem
	root := t.TempDir()
	for _, dir := range []string{"cmd", "internal", "schemas", "tests"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}

	path := filepath.Join(root, "internal", "sample_test.go")
	if err := os.WriteFile(path, []byte(disorderedSource), 0600); err != nil {
		t.Fatal(err)
	}

	before, err := Check(root, false)
	if err != nil || len(before.Issues) == 0 || before.Changed != 0 {
		t.Fatalf("check must not modify files: report=%+v err=%v", before, err)
	}

	fixed, err := Check(root, true)
	if err != nil || fixed.Changed != 1 {
		t.Fatalf("fix must rewrite one file: report=%+v err=%v", fixed, err)
	}

	after, err := Check(root, false)
	if err != nil || len(after.Issues) != 0 {
		t.Fatalf("reordered file must pass: report=%+v err=%v", after, err)
	}

	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("file permissions changed: info=%v err=%v", info, err)
	}
}

func TestReorderClassifiesMethodsAndEmptyGroups(t *testing.T) {
	// Cenário: Mantém métodos auxiliares após testes e identifica declarações vazias

	input := []byte("package sample\nimport \"testing\"\n" +
		"func (fixture) TestMethod() {}\nfunc TestExternal(t *testing.T)\n" +
		"var ()\nconst ()\ntype fixture struct{}\n")

	output, issues, err := Reorder("sample_test.go", input)
	if err != nil || len(issues) != 4 {
		t.Fatalf("declarações fora de ordem: %+v / %v", issues, err)
	}

	for i, want := range []string{"TestExternal", "var", "const", "type fixture"} {
		if issues[i].Name != want || issues[i].File != "sample_test.go" || issues[i].Line != i+4 {
			t.Fatalf("diagnóstico incorreto: %+v; esperado %s", issues[i], want)
		}
	}

	ordered := string(output)
	last := -1

	for _, marker := range []string{"var (", "const (", "type fixture", "func TestExternal", "func (fixture) TestMethod"} {
		pos := strings.Index(ordered, marker)
		if pos <= last {
			t.Fatalf("declaração ausente ou fora de ordem: %q em %s", marker, ordered)
		}

		last = pos
	}

	again, remaining, err := Reorder("sample_test.go", output)
	if err != nil || len(remaining) != 0 || string(again) != ordered {
		t.Fatalf("reorganização deve ser idempotente: %+v / %v", remaining, err)
	}
}

func TestReorderPreservesHeaderOnly(t *testing.T) {
	// Cenário: Preserva arquivos sem declarações além do cabeçalho

	for _, tc := range []struct {
		name string
		code string
	}{
		// Cenário: Preserva arquivo que contém apenas a declaração do pacote
		{"package-only", "package sample\n"},
		// Cenário: Preserva importações e comentários sem testes declarados
		{"imports-only", "package sample\nimport \"testing\"\n// comentário final\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, issues, err := Reorder("sample_test.go", []byte(tc.code))
			if err != nil || len(issues) != 0 || string(got) != tc.code {
				t.Fatalf("cabeçalho não deve ser alterado: %q / %+v / %v", got, issues, err)
			}
		})
	}
}

func TestCheckRejectsMissingRoot(t *testing.T) {
	// Cenário: Preserva causa da ausência da raiz sem iniciar reorganização
	root := filepath.Join(t.TempDir(), "missing")

	report, err := Check(root, true)
	if !errors.Is(err, os.ErrNotExist) || report.Files != 0 || report.Changed != 0 || len(report.Issues) != 0 {
		t.Fatalf("raiz ausente deve impedir reorganização: %+v / %v", report, err)
	}
}

func TestCheckRejectsInvalidRootTest(t *testing.T) {
	// Cenário: Detecta teste inválido na raiz e não modifica seu conteúdo
	root := t.TempDir()
	for _, dir := range []string{"cmd", "internal", "schemas", "tests"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}

	path := filepath.Join(root, "broken_test.go")

	content := "package sample\nfunc TestBroken("
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	report, err := Check(root, true)
	if err == nil || !strings.Contains(err.Error(), "broken_test.go: parse:") ||
		report.Files != 1 || report.Changed != 0 {
		t.Fatalf("teste inválido deve ser diagnosticado sem reescrita: %+v / %v", report, err)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != content {
		t.Fatalf("fonte inválida não pode ser modificada: %q / %v", got, err)
	}
}

func TestCheckPreservesUnreadableTest(t *testing.T) {
	// Cenário: Propaga falha de leitura sem alterar arquivo de teste
	root := t.TempDir()
	for _, dir := range []string{"cmd", "internal", "schemas", "tests"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}

	path := filepath.Join(root, "blocked_test.go")
	if err := os.WriteFile(path, []byte(disorderedSource), 0000); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(path, 0600); err != nil {
			t.Error(err)
		}
	})

	if _, err := os.ReadFile(path); err == nil {
		t.Skip("ambiente permite leitura mesmo sem permissão")
	} else if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}

	report, err := Check(root, true)
	if !errors.Is(err, os.ErrPermission) || report.Files != 1 || report.Changed != 0 {
		t.Fatalf("falha de leitura deve ser preservada: %+v / %v", report, err)
	}

	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != disorderedSource {
		t.Fatalf("fonte anterior alterada: %q / %v", got, err)
	}
}

func TestCheckPreservesTestOnWriteFailure(t *testing.T) {
	// Cenário: Preserva fonte original quando não pode criar arquivo temporário
	root := t.TempDir()
	for _, dir := range []string{"cmd", "internal", "schemas", "tests"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}

	dir := filepath.Join(root, "internal")

	path := filepath.Join(dir, "sample_test.go")
	if err := os.WriteFile(path, []byte(disorderedSource), 0600); err != nil {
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

	requireUnwritableTestDirectory(t, dir)

	report, err := Check(root, true)
	if !errors.Is(err, os.ErrPermission) || report.Files != 1 || report.Changed != 0 || len(report.Issues) == 0 {
		t.Fatalf("falha de gravação deve preservar diagnóstico e contagem: %+v / %v", report, err)
	}

	if got, err := os.ReadFile(path); err != nil || string(got) != disorderedSource {
		t.Fatalf("fonte anterior alterada: %q / %v", got, err)
	}

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "sample_test.go" {
		t.Fatalf("arquivo temporário não removido: %v / %v", entries, err)
	}
}

func assertReorderedMarkers(t *testing.T, text string, markers []string) {
	t.Helper()

	offset := 0
	for _, marker := range markers {
		index := strings.Index(text[offset:], marker)
		if index < 0 || strings.Count(text, marker) != 1 {
			t.Fatalf("missing, misplaced or duplicated comment/declaration %q:\n%s", marker, text)
		}

		offset += index + len(marker)
	}
}

func assertTrailingCommentPlacement(t *testing.T, text, source, name string) {
	t.Helper()

	if strings.Contains(source, "// helper tail") && name != "block-and-line" &&
		!regexp.MustCompile(`(?m)^func helper\(\)[ \t]*\{\}[ \t]*// helper tail$`).MatchString(text) {
		t.Fatalf("helper comment must remain on its declaration: %s", text)
	}

	if name == "import-comment" && !regexp.MustCompile("(?m)^import \"testing\"[ \t]*// import tail$").MatchString(text) {
		t.Fatalf("import comment must remain in the header: %s", text)
	}
}

func requireUnwritableTestDirectory(t *testing.T, dir string) {
	t.Helper()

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
}
