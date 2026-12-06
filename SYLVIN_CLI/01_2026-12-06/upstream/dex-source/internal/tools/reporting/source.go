package reporting

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"unicode/utf8"

	"dex/internal/core/files"
)

type Position struct {
	Line   int
	Column int
}

type SourceRange struct {
	Start Position
	End   Position
}

type Function struct {
	Name     string
	Receiver string
	Range    SourceRange
}

// SourceIndex resolve colunas físicas em bytes, sem normalizar a fonte.
type SourceIndex struct {
	content []byte
	Starts  []int
}

// ReadSource confina a leitura de um arquivo Go à raiz informada.
func ReadSource(root, relative string) (result []byte, retErr error) {
	if !PortableSourcePath(relative) || !strings.HasSuffix(relative, ".go") {
		return nil, fmt.Errorf("caminho de fonte inválido: %q", relative)
	}

	directory, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open source root: %w", err)
	}

	defer func() { retErr = files.JoinClose(retErr, directory) }()

	content, err := files.ReadRegularLimited(directory.FS(), relative, MaxSourceBytes)
	if err != nil {
		return nil, fmt.Errorf("read source %s: %w", relative, err)
	}

	return content, nil
}

func ExtractFunctions(filename string, source []byte) ([]Function, error) {
	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, filename, source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}

	return FunctionsFromAST(fset, file)
}

// FunctionsFromAST interpreta declarações já analisadas, preservando posições físicas.
func FunctionsFromAST(fset *token.FileSet, file *ast.File) ([]Function, error) {
	var functions []Function

	for _, declaration := range file.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}

		function := Function{
			Name: fn.Name.Name,
			Range: SourceRange{
				Start: PhysicalPosition(fset, fn.Pos()),
				End:   PhysicalPosition(fset, fn.End()),
			},
		}
		if fn.Recv != nil {
			if len(fn.Recv.List) != 1 {
				return nil, fmt.Errorf("invalid method receiver for %s", fn.Name.Name)
			}

			var receiver bytes.Buffer
			if err := format.Node(&receiver, fset, fn.Recv.List[0].Type); err != nil {
				return nil, fmt.Errorf("format method receiver: %w", err)
			}

			function.Receiver = receiver.String()
		}

		functions = append(functions, function)
	}

	return functions, nil
}

func PhysicalPosition(fset *token.FileSet, pos token.Pos) Position {
	location := fset.PositionFor(pos, false)
	return Position{Line: location.Line, Column: location.Column}
}

func NewSourceIndex(content []byte) SourceIndex {
	index := SourceIndex{content: content, Starts: []int{0}}
	for i, b := range content {
		if b == '\n' {
			index.Starts = append(index.Starts, i+1)
		}
	}

	return index
}

func (index SourceIndex) Offsets(span SourceRange) (int, int, error) {
	start, err := index.Offset(span.Start)
	if err != nil {
		return 0, 0, err
	}

	end, err := index.Offset(span.End)
	if err != nil {
		return 0, 0, err
	}

	if end < start {
		return 0, 0, fmt.Errorf("reversed source range")
	}

	return start, end, nil
}

func (index SourceIndex) Offset(position Position) (int, error) {
	if position.Line < 1 || position.Line > len(index.Starts) || position.Column < 1 {
		return 0, fmt.Errorf("invalid source position: %d.%d", position.Line, position.Column)
	}

	start := index.Starts[position.Line-1]

	limit := len(index.content)
	if position.Line < len(index.Starts) {
		limit = index.Starts[position.Line] - 1
	}

	// Check the column before adding it to avoid integer overflow.
	if position.Column-1 > limit-start {
		return 0, fmt.Errorf("source column out of bounds: %d.%d", position.Line, position.Column)
	}

	offset := start + position.Column - 1
	if offset < len(index.content) && !utf8.RuneStart(index.content[offset]) {
		return 0, fmt.Errorf("source position splits a UTF-8 character: %d.%d", position.Line, position.Column)
	}

	return offset, nil
}
