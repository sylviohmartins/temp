// Package testorder validates the reading order of Go test declarations.
package testorder

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"dex/internal/core/files"
)

// Issue reports a declaration that appears after a later reading group.
type Issue struct {
	File string
	Line int
	Name string
}

// Report summarizes the files inspected and modified.
type Report struct {
	Files   int
	Changed int
	Issues  []Issue
}

type declaration struct {
	text string
	rank int
}

var bddScenarioPattern = regexp.MustCompile(`^Cenário:\s+[A-Z][A-Z0-9]*(?:-[A-Z0-9]+){2,}\s+[—-]\s+\S`)

// Reorder plans the layout of one test file without changing its declarations.
func Reorder(path string, input []byte) ([]byte, []Issue, error) {
	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, path, input, parser.ParseComments)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: parse: %w", path, err)
	}

	return reorderDeclarations(path, input, fset, file)
}

// Check walks Go test files. In fix mode, it applies safe atomic rewrites.
func Check(root string, fix bool) (Report, error) {
	paths, err := testPaths(root)
	if err != nil {
		return Report{}, err
	}

	report := Report{Files: len(paths)}
	for _, path := range paths {
		source, err := os.ReadFile(path)
		if err != nil {
			return report, err
		}

		reordered, issues, err := Reorder(path, source)
		if err != nil {
			return report, err
		}

		report.Issues = append(report.Issues, issues...)

		if !fix || bytes.Equal(source, reordered) {
			continue
		}

		if err := writeAtomically(path, reordered); err != nil {
			return report, err
		}

		report.Changed++
	}

	return report, nil
}

// reorderDeclarations organiza os intervalos físicos das declarações analisadas.
func reorderDeclarations(path string, input []byte, fset *token.FileSet, file *ast.File) ([]byte, []Issue, error) {
	headerEnd, firstNonImport, err := declarationHeader(path, input, fset, file)
	if err != nil {
		return nil, nil, err
	}

	if firstNonImport == len(file.Decls) {
		return input, nil, nil
	}

	headerEnd = trailingCommentEnd(input, headerEnd)

	chunks, issues, previous, err := collectDeclarations(path, input, fset, file, firstNonImport, headerEnd)
	if err != nil {
		return nil, nil, err
	}

	if len(issues) == 0 {
		return input, nil, nil
	}

	// Stable order retains the original ordering within each declaration group.
	slices.SortStableFunc(chunks, func(a, b declaration) int { return a.rank - b.rank })

	var output strings.Builder
	output.Grow(len(input))
	output.Write(input[:headerEnd])

	for _, chunk := range chunks {
		output.WriteString(chunk.text)
	}

	output.Write(input[previous:])

	formatted, err := format.Source([]byte(output.String()))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: reordered source: %w", path, err)
	}

	return formatted, issues, nil
}

// trailingCommentEnd inclui comentários iniciados na linha de encerramento
// da declaração. Mantém quebras de linha e comentários independentes no
// próximo intervalo. Usa os bytes originais para respeitar inclusive CRLF.
func trailingCommentEnd(input []byte, end int) int {
	for {
		rest := bytes.TrimLeft(input[end:], " \t\r")

		start := len(input) - len(rest)
		switch {
		case bytes.HasPrefix(rest, []byte("//")):
			if newline := bytes.IndexByte(rest, '\n'); newline >= 0 {
				return start + newline
			}

			return len(input)
		case bytes.HasPrefix(rest, []byte("/*")) && !bytes.HasPrefix(rest, []byte("/*line ")):
			close := bytes.Index(rest[2:], []byte("*/"))
			if close < 0 {
				return end
			}

			end = start + 2 + close + 2
		default:
			return end
		}
	}
}

func declarationRank(decl ast.Decl, comments []*ast.CommentGroup) int {
	fn, ok := decl.(*ast.FuncDecl)
	if !ok {
		return 0 // types, constants and variables
	}

	if fn.Recv != nil {
		return 3 // fake methods and other helpers
	}

	name := fn.Name.Name
	if !strings.HasPrefix(name, "Test") && !strings.HasPrefix(name, "Example") &&
		!strings.HasPrefix(name, "Benchmark") && !strings.HasPrefix(name, "Fuzz") {
		return 3
	}

	if strings.HasPrefix(name, "Test") && hasInitialScenario(fn, comments) {
		return 1
	}

	return 2
}

func hasInitialScenario(fn *ast.FuncDecl, comments []*ast.CommentGroup) bool {
	if fn.Body == nil {
		return false
	}

	end := fn.Body.Rbrace
	if len(fn.Body.List) > 0 {
		end = fn.Body.List[0].Pos()
	}

	for _, group := range comments {
		if group.Pos() <= fn.Body.Lbrace || group.End() > end {
			continue
		}

		firstLine := strings.SplitN(strings.TrimSpace(group.Text()), "\n", 2)[0]
		if bddScenarioPattern.MatchString(firstLine) {
			return true
		}
	}

	return false
}

func declarationName(decl ast.Decl) string {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return d.Name.Name
	case *ast.GenDecl:
		if len(d.Specs) == 0 {
			return d.Tok.String()
		}

		switch s := d.Specs[0].(type) {
		case *ast.TypeSpec:
			return "type " + s.Name.Name
		case *ast.ValueSpec:
			if len(s.Names) > 0 {
				return d.Tok.String() + " " + s.Names[0].Name
			}
		}

		return d.Tok.String()
	}

	return "declaration"
}

func testPaths(root string) ([]string, error) {
	var paths []string

	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), "_test.go") {
			paths = append(paths, filepath.Join(root, entry.Name()))
		}
	}

	for _, name := range []string{"cmd", "internal", "schemas", "tests"} {
		dir := filepath.Join(root, name)

		err := appendTestPaths(dir, &paths)
		if err != nil {
			return nil, err
		}
	}

	slices.Sort(paths)

	return paths, nil
}

func declarationHeader(path string, input []byte, fset *token.FileSet, file *ast.File) (int, int, error) {
	headerEnd := fset.PositionFor(file.Name.End(), false).Offset
	firstNonImport := 0

	for i, decl := range file.Decls {
		g, ok := decl.(*ast.GenDecl)
		if !ok || g.Tok != token.IMPORT {
			break
		}

		firstNonImport = i + 1
		headerEnd = fset.PositionFor(decl.End(), false).Offset
	}

	for _, decl := range file.Decls[firstNonImport:] {
		if g, ok := decl.(*ast.GenDecl); ok && g.Tok == token.IMPORT {
			return 0, 0, fmt.Errorf("%s: import after another declaration", path)
		}
	}

	if headerEnd < 0 || headerEnd > len(input) {
		return 0, 0, fmt.Errorf("%s: invalid declaration positions", path)
	}

	return headerEnd, firstNonImport, nil
}

func collectDeclarations(path string, input []byte, fset *token.FileSet, file *ast.File, firstNonImport, headerEnd int) ([]declaration, []Issue, int, error) {
	chunks := make([]declaration, 0, len(file.Decls)-firstNonImport)
	previous := headerEnd
	peak := 0

	var issues []Issue

	for _, decl := range file.Decls[firstNonImport:] {
		end := fset.PositionFor(decl.End(), false).Offset

		start := fset.PositionFor(decl.Pos(), false).Offset
		if start < previous || end < start || end > len(input) {
			return nil, nil, 0, fmt.Errorf("%s: invalid declaration positions", path)
		}

		end = trailingCommentEnd(input, end)

		rank := declarationRank(decl, file.Comments)
		if rank < peak {
			issues = append(issues, Issue{
				File: path,
				Line: fset.PositionFor(decl.Pos(), false).Line,
				Name: declarationName(decl),
			})
		}

		if rank > peak {
			peak = rank
		}

		chunks = append(chunks, declaration{text: string(input[previous:end]), rank: rank})
		previous = end
	}

	return chunks, issues, previous, nil
}

func appendTestPaths(dir string, paths *[]string) error {
	return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() {
			if entry.Name() == "testdata" || entry.Name() == "vendor" ||
				(strings.HasPrefix(entry.Name(), ".") && path != dir) {
				return filepath.SkipDir
			}

			return nil
		}

		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), "_test.go") {
			*paths = append(*paths, path)
		}

		return nil
	})
}

func writeAtomically(path string, data []byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}

	mode := info.Mode().Perm()

	return files.ReplaceAtomic(path, files.AtomicOptions{
		Pattern: ".testorder-*", Label: "test source", Mode: &mode, Sync: true,
	}, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
