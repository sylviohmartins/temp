package mutationreport

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strings"

	"dex/internal/tools/reporting"
)

// MutationContext referencia a fonte original por offsets de bytes.
// O conteúdo completo fica armazenado uma única vez por arquivo.
type MutationContext struct {
	Owner       string
	InClosure   bool
	Start       int
	End         int
	Replacement string
	Issue       string
}

type SourceFile struct {
	Content    []byte
	Contexts   []MutationContext
	lineStarts []int
}

type declaration struct {
	start, end int
	name       string
}

type sourceOperator struct {
	token token.Token
	kind  string
}

// attachSources só consulta fontes quando a orquestração confirmou sua identidade.
// A falta de contexto nunca modifica os resultados da mutação.
func (r *Report) attachSources(root string, verified bool) {
	for i := range r.Files {
		file := &r.Files[i]

		file.Source, file.SourceIssue = nil, ""
		if !verified {
			file.SourceIssue = "Identidade das fontes não confirmada."
			continue
		}

		content, err := reporting.ReadSource(root, file.Path)
		if err == nil {
			file.Source, err = contextualize(file.Path, content, file.Mutations)
		}

		if err != nil {
			file.SourceIssue = err.Error()
		}
	}
}

// contextualize interpreta o arquivo uma vez e associa cada mutante à posição
// exata do operador. Não procura um operador aproximado na mesma linha.
func contextualize(name string, content []byte, mutations []Mutation) (*SourceFile, error) {
	fset := token.NewFileSet()

	tree, err := parser.ParseFile(fset, name, content, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("interpretar código Go: %w", err)
	}

	functions, err := reporting.FunctionsFromAST(fset, tree)
	if err != nil {
		return nil, err
	}

	index := reporting.NewSourceIndex(content)
	physical := fset.File(tree.Pos())

	declarations := sourceDeclarations(tree, physical, functions)

	operators, closures := sourceOperators(tree, physical)

	sort.Slice(declarations, func(i, j int) bool { return declarations[i].start < declarations[j].start })

	source := &SourceFile{Content: content, Contexts: make([]MutationContext, len(mutations)), lineStarts: index.Starts}
	for i, mutation := range mutations {
		ctx := &source.Contexts[i]

		offset, err := index.Offset(reporting.Position{Line: mutation.Line, Column: mutation.Column})
		if err != nil || offset >= len(content) {
			ctx.Issue = "Posição incompatível com o código-fonte."
			continue
		}

		*ctx = operatorContext(content, offset, mutation.Operator, operators)
		assignMutationOwner(ctx, offset, declarations, closures)
	}

	return source, nil
}

// operatorContext valida a ocorrência contra os bytes da fonte antes de
// reconstruir a alteração. A declaração é associada independentemente.
func operatorContext(content []byte, offset int, kind string, operators map[int]sourceOperator) MutationContext {
	operator, found := operators[offset]
	if !found {
		return MutationContext{Issue: "Operador não identificado na posição registrada."}
	}

	original := operator.token.String()

	end := offset + len(original)
	if end > len(content) || string(content[offset:end]) != original {
		return MutationContext{Issue: "Operador incompatível com o código-fonte."}
	}

	ctx := MutationContext{Start: offset, End: end, Replacement: replacement(kind, operator)}
	if ctx.Replacement == "" {
		ctx.Issue = "Alteração não reconstruída com segurança."
	}

	return ctx
}

// replacement reproduz somente os operadores documentados e habilitados por
// padrão no Gremlins 0.6.0. A saída é uma inferência, não o código do mutante.
func replacement(kind string, op sourceOperator) string {
	switch kind {
	case "ARITHMETIC_BASE":
		return arithmeticReplacement(op)
	case "CONDITIONALS_NEGATION":
		if op.kind == "binary" {
			return map[token.Token]string{token.EQL: "!=", token.NEQ: "==", token.GTR: "<=", token.LEQ: ">", token.LSS: ">=", token.GEQ: "<"}[op.token]
		}
	case "CONDITIONALS_BOUNDARY":
		if op.kind == "binary" {
			return map[token.Token]string{token.GTR: ">=", token.GEQ: ">", token.LSS: "<=", token.LEQ: "<"}[op.token]
		}
	case "INCREMENT_DECREMENT":
		if op.kind == "incdec" {
			return map[token.Token]string{token.INC: "--", token.DEC: "++"}[op.token]
		}
	case "INVERT_NEGATIVES":
		// O Gremlins 0.6.0 associa ambos os mutadores ao token SUB.
		if (op.kind == "unary" || op.kind == "binary") && op.token == token.SUB {
			return "+"
		}
	}

	return ""
}

func sourceDeclarations(tree *ast.File, physical *token.File, functions []reporting.Function) []declaration {
	var declarations []declaration
	// Os intervalos das funções vêm diretamente dos nós já analisados, sem
	// converter as posições físicas em bytes uma segunda vez.
	functionIndex := 0

	for _, node := range tree.Decls {
		if fn, ok := node.(*ast.FuncDecl); ok && fn.Body != nil {
			function := functions[functionIndex]
			functionIndex++

			label := function.Name + "()"
			if function.Receiver != "" {
				label = "(" + function.Receiver + ")." + label
			}

			declarations = append(declarations, declaration{
				physical.Offset(fn.Pos()), physical.Offset(fn.End()), label,
			})

			continue
		}

		group, ok := node.(*ast.GenDecl)
		if !ok || (group.Tok != token.CONST && group.Tok != token.VAR) {
			continue
		}

		declarations = appendValueDeclarations(declarations, group, physical)
	}

	return declarations
}

func appendValueDeclarations(declarations []declaration, group *ast.GenDecl, physical *token.File) []declaration {
	for _, spec := range group.Specs {
		value := spec.(*ast.ValueSpec)

		names := make([]string, 0, len(value.Names))
		for _, id := range value.Names {
			names = append(names, id.Name)
		}

		label := "Variável "
		if group.Tok == token.CONST {
			label = "Constante "
		}

		declarations = append(declarations, declaration{
			physical.Offset(value.Pos()), physical.Offset(value.End()), label + strings.Join(names, ", "),
		})
	}

	return declarations
}

func sourceOperators(tree *ast.File, physical *token.File) (map[int]sourceOperator, []declaration) {
	var closures []declaration

	operators := make(map[int]sourceOperator)

	ast.Inspect(tree, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.BinaryExpr:
			operators[physical.Offset(n.OpPos)] = sourceOperator{n.Op, "binary"}
		case *ast.UnaryExpr:
			operators[physical.Offset(n.OpPos)] = sourceOperator{n.Op, "unary"}
		case *ast.IncDecStmt:
			operators[physical.Offset(n.TokPos)] = sourceOperator{n.Tok, "incdec"}
		case *ast.FuncLit:
			closures = append(closures, declaration{start: physical.Offset(n.Pos()), end: physical.Offset(n.End())})
		}

		return true
	})

	return operators, closures
}

func assignMutationOwner(ctx *MutationContext, offset int, declarations, closures []declaration) {
	for _, owner := range declarations {
		if offset >= owner.start && offset < owner.end {
			ctx.Owner = owner.name
			break
		}
	}

	for _, closure := range closures {
		if offset >= closure.start && offset < closure.end {
			ctx.InClosure = true
			break
		}
	}
}

func arithmeticReplacement(op sourceOperator) string {
	if op.kind == "unary" && (op.token == token.ADD || op.token == token.SUB) {
		return map[token.Token]string{token.ADD: "-", token.SUB: "+"}[op.token]
	}

	if op.kind == "binary" {
		return map[token.Token]string{token.ADD: "-", token.SUB: "+", token.MUL: "/", token.QUO: "*", token.REM: "*"}[op.token]
	}

	return ""
}
