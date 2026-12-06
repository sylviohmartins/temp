package mutationreport

import (
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContextualizeResolvesExactOperator(t *testing.T) {
	// Cenário: Identifica a mutação pela posição física e pela declaração correspondente
	// Dado um arquivo com operadores repetidos, método, constante e função anônima
	// Quando os registros de mutação forem contextualizados
	// Então cada alteração deve apontar somente para seu operador original
	lines := []string{
		"package example",
		"const maxLineBytes = 8 * 1024 * 1024",
		"var count = 4 + 5",
		"type Options struct{}",
		"//line virtual.go:100",
		"func (o *Options) run() {",
		"\tif count > 0 { count++ }",
		"\t_ = func() int { return -count }()",
		"\t_ = \"ação\" + \"teste\"",
		"}",
	}
	content := []byte(strings.Join(lines, "\r\n") + "\r\n")
	cases := []struct {
		line                  int
		last                  bool
		op, kind, want, owner string
		closure               bool
	}{
		{2, false, "*", "ARITHMETIC_BASE", "/", "Constante maxLineBytes", false},
		{2, true, "*", "ARITHMETIC_BASE", "/", "Constante maxLineBytes", false},
		{3, false, "+", "ARITHMETIC_BASE", "-", "Variável count", false},
		{7, false, ">", "CONDITIONALS_NEGATION", "<=", "(*Options).run()", false},
		{7, false, ">", "CONDITIONALS_BOUNDARY", ">=", "(*Options).run()", false},
		{7, false, "++", "INCREMENT_DECREMENT", "--", "(*Options).run()", false},
		{8, false, "-", "INVERT_NEGATIVES", "+", "(*Options).run()", true},
		{9, false, "+", "ARITHMETIC_BASE", "-", "(*Options).run()", false},
	}

	mutations := make([]Mutation, 0, len(cases))
	for _, tc := range cases {
		column := strings.Index(lines[tc.line-1], tc.op)
		if tc.last {
			column = strings.LastIndex(lines[tc.line-1], tc.op)
		}

		mutations = append(mutations, Mutation{Operator: tc.kind, Status: NotCovered, Line: tc.line, Column: column + 1})
	}

	source, err := contextualize("example.go", content, mutations)
	if err != nil {
		t.Fatal(err)
	}

	if string(source.Content) != string(content) || len(source.Contexts) != len(cases) {
		t.Fatalf("conteúdo ou registros divergentes: %+v", source)
	}

	for i, tc := range cases {
		ctx := source.Contexts[i]
		if ctx.Issue != "" || ctx.Owner != tc.owner || ctx.InClosure != tc.closure ||
			ctx.Replacement != tc.want || ctx.Start >= ctx.End ||
			string(source.Content[ctx.Start:ctx.End]) != tc.op {
			t.Fatalf("mutante %d: contexto divergente: %+v", i, ctx)
		}
	}

	if source.Contexts[0].Start == source.Contexts[1].Start ||
		source.Contexts[3].Start != source.Contexts[4].Start {
		t.Fatal("posições de mutantes distintos ou compartilhados incorretas")
	}
}

func TestContextualizePreservesUnsupportedLocations(t *testing.T) {
	// Cenário: Não inventa substituições quando o operador ou a coordenada divergem
	content := []byte("package example\nfunc Run() { _ = \"é\" + \"x\" }\n")
	line := strings.Split(string(content), "\n")[1]
	column := strings.Index(line, "+") + 1
	mutations := []Mutation{
		{Operator: "FUTURE_OPERATOR", Status: Killed, Line: 2, Column: column},
		{Operator: "CONDITIONALS_NEGATION", Status: NotCovered, Line: 2, Column: column},
		{Operator: "ARITHMETIC_BASE", Status: Killed, Line: 2, Column: column - 1},
		{Operator: "ARITHMETIC_BASE", Status: Killed, Line: 2, Column: strings.Index(line, "é") + 2},
		{Operator: "ARITHMETIC_BASE", Status: Killed, Line: 99, Column: 1},
	}

	source, err := contextualize("example.go", content, mutations)
	if err != nil {
		t.Fatal(err)
	}

	for i, ctx := range source.Contexts {
		if ctx.Issue == "" || ctx.Replacement != "" {
			t.Fatalf("mutante %d não pode ter alteração inferida: %+v", i, ctx)
		}
	}

	if source.Contexts[0].Owner != "Run()" || source.Contexts[0].Start == 0 ||
		source.Contexts[2].Start != 0 || source.Contexts[3].Start != 0 {
		t.Fatalf("contextualização parcial incorreta: %+v", source.Contexts)
	}

	if source, err := contextualize("invalid.go", []byte("package {"), mutations); err == nil || source != nil {
		t.Fatal("AST inválido não pode ser publicado como fonte interpretada")
	}
}

func TestAttachSourcesRequiresVerifiedIdentity(t *testing.T) {
	// Cenário: Preserva os resultados sem carregar fontes de identidade não confirmada
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "valid.go"), []byte("package sample\nconst n = 1 + 2\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "invalid.go"), []byte("package {"), 0600); err != nil {
		t.Fatal(err)
	}

	mutation := Mutation{Operator: "ARITHMETIC_BASE", Status: NotCovered, Line: 2, Column: 13}
	report := Report{Metrics: Metrics{NotCovered: 3}, Files: []FileReport{
		{Path: "valid.go", Metrics: Metrics{NotCovered: 1}, Mutations: []Mutation{mutation}},
		{Path: "missing.go", Metrics: Metrics{NotCovered: 1}, Mutations: []Mutation{mutation}},
		{Path: "invalid.go", Metrics: Metrics{NotCovered: 1}, Mutations: []Mutation{mutation}},
	}}
	report.attachSources(root, true)

	if report.Files[0].Source == nil || report.Files[0].SourceIssue != "" ||
		report.Files[0].Source.Contexts[0].Replacement != "-" {
		t.Fatalf("fonte confirmada não contextualizada: %+v", report.Files[0])
	}

	for _, file := range report.Files[1:] {
		if file.Source != nil || file.SourceIssue == "" {
			t.Fatalf("fonte indisponível não diagnosticada: %+v", file)
		}
	}

	report.attachSources(root, false)

	assertUnverifiedMutationSources(t, report, mutation)
}

func TestContextualizeSharedSubtractionOperator(t *testing.T) {
	// Cenário: Preserva os dois registros reais do Gremlins na mesma subtração.
	content := []byte("package sample\nfunc Index(i int) int { return i-1 }\n")
	line := strings.Split(string(content), "\n")[1]
	column := strings.Index(line, "-") + 1
	mutations := []Mutation{
		{Operator: "ARITHMETIC_BASE", Status: Killed, Line: 2, Column: column},
		{Operator: "INVERT_NEGATIVES", Status: Killed, Line: 2, Column: column},
	}

	source, err := contextualize("sample.go", content, mutations)
	if err != nil {
		t.Fatal(err)
	}

	for _, ctx := range source.Contexts {
		if ctx.Replacement != "+" || ctx.Issue != "" || string(content[ctx.Start:ctx.End]) != "-" {
			t.Fatalf("subtração divergente: %+v", ctx)
		}
	}
}

func TestOperatorContextRejectsDivergentSource(t *testing.T) {
	// Cenário: Recusa uma ocorrência que não corresponde aos bytes do operador.
	operators := map[int]sourceOperator{2: {token.GEQ, "binary"}}
	for _, content := range []string{"x >", "x <="} {
		ctx := operatorContext([]byte(content), 2, "CONDITIONALS_BOUNDARY", operators)
		if ctx.Issue != "Operador incompatível com o código-fonte." || ctx.Replacement != "" || ctx.Start != ctx.End {
			t.Fatalf("operador incompatível aceito: %+v", ctx)
		}
	}

	ctx := operatorContext([]byte("x >="), 2, "CONDITIONALS_BOUNDARY", operators)
	if ctx.Issue != "" || ctx.Start != 2 || ctx.End != 4 || ctx.Replacement != ">" {
		t.Fatalf("operador compatível não localizado: %+v", ctx)
	}
}

func TestReplacementMatchesGremlinsOperators(t *testing.T) {
	// Cenário: Reconstrói somente substituições documentadas para o tipo de nó
	for _, tc := range []struct {
		name, kind, node string
		op               token.Token
		want             string
	}{
		// Cenário: Troca soma por subtração binária
		{"binary add", "ARITHMETIC_BASE", "binary", token.ADD, "-"},
		// Cenário: Troca subtração por soma binária
		{"binary subtract", "ARITHMETIC_BASE", "binary", token.SUB, "+"},
		// Cenário: Troca multiplicação por divisão
		{"binary multiply", "ARITHMETIC_BASE", "binary", token.MUL, "/"},
		// Cenário: Troca divisão por multiplicação
		{"binary divide", "ARITHMETIC_BASE", "binary", token.QUO, "*"},
		// Cenário: Troca resto por multiplicação
		{"binary remainder", "ARITHMETIC_BASE", "binary", token.REM, "*"},
		// Cenário: Inverte sinal negativo pelo operador aritmético
		{"unary subtract", "ARITHMETIC_BASE", "unary", token.SUB, "+"},
		// Cenário: Inverte sinal positivo pelo operador aritmético
		{"unary add", "ARITHMETIC_BASE", "unary", token.ADD, "-"},
		// Cenário: Recusa desreferência como operação aritmética
		{"unary dereference", "ARITHMETIC_BASE", "unary", token.MUL, ""},
		// Cenário: Nega igualdade
		{"negate equality", "CONDITIONALS_NEGATION", "binary", token.EQL, "!="},
		// Cenário: Nega desigualdade
		{"negate inequality", "CONDITIONALS_NEGATION", "binary", token.NEQ, "=="},
		// Cenário: Nega comparação maior que
		{"negate greater", "CONDITIONALS_NEGATION", "binary", token.GTR, "<="},
		// Cenário: Nega comparação menor ou igual
		{"negate less equal", "CONDITIONALS_NEGATION", "binary", token.LEQ, ">"},
		// Cenário: Nega comparação menor que
		{"negate less", "CONDITIONALS_NEGATION", "binary", token.LSS, ">="},
		// Cenário: Nega comparação maior ou igual
		{"negate greater equal", "CONDITIONALS_NEGATION", "binary", token.GEQ, "<"},
		// Cenário: Inclui limite inferior na comparação maior
		{"boundary greater", "CONDITIONALS_BOUNDARY", "binary", token.GTR, ">="},
		// Cenário: Exclui limite inferior na comparação maior ou igual
		{"boundary greater equal", "CONDITIONALS_BOUNDARY", "binary", token.GEQ, ">"},
		// Cenário: Inclui limite superior na comparação menor
		{"boundary less", "CONDITIONALS_BOUNDARY", "binary", token.LSS, "<="},
		// Cenário: Exclui limite superior na comparação menor ou igual
		{"boundary less equal", "CONDITIONALS_BOUNDARY", "binary", token.LEQ, "<"},
		// Cenário: Recusa igualdade como alteração de limite
		{"boundary equality", "CONDITIONALS_BOUNDARY", "binary", token.EQL, ""},
		// Cenário: Troca incremento por decremento
		{"increment", "INCREMENT_DECREMENT", "incdec", token.INC, "--"},
		// Cenário: Troca decremento por incremento
		{"decrement", "INCREMENT_DECREMENT", "incdec", token.DEC, "++"},
		// Cenário: Inverte sinal negativo unário
		{"negative unary", "INVERT_NEGATIVES", "unary", token.SUB, "+"},
		// Cenário: Inverte subtração binária pelo mutador de sinal
		{"negative binary", "INVERT_NEGATIVES", "binary", token.SUB, "+"},
		// Cenário: Recusa sinal positivo no mutador de negativos
		{"negative positive", "INVERT_NEGATIVES", "unary", token.ADD, ""},
		// Cenário: Preserva operador desconhecido sem inferência
		{"unknown", "FUTURE_OPERATOR", "binary", token.ADD, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := replacement(tc.kind, sourceOperator{tc.op, tc.node}); got != tc.want {
				t.Fatalf("substituição divergente: %q, esperada %q", got, tc.want)
			}
		})
	}
}

func TestContextualizeRejectsInvalidReceiver(t *testing.T) {
	// Cenário: Não publica contexto parcial de um método com receivers incompatíveis.
	content := []byte("package sample\ntype Store struct{}\nfunc (a Store, b Store) Run() {}\n")

	source, err := contextualize("sample.go", content, nil)
	if source != nil || err == nil || !strings.Contains(err.Error(), "invalid method receiver") {
		t.Fatalf("receiver inválido aceito: %+v / %v", source, err)
	}
}

func assertUnverifiedMutationSources(t *testing.T, report Report, mutation Mutation) {
	t.Helper()

	for _, file := range report.Files {
		if file.Source != nil || file.SourceIssue != "Identidade das fontes não confirmada." ||
			file.Metrics.NotCovered != 1 || len(file.Mutations) != 1 || file.Mutations[0] != mutation {
			t.Fatalf("identidade não confirmada alterou os resultados: %+v", file)
		}
	}

	if report.Metrics.NotCovered != 3 {
		t.Fatal("contextualização alterou os indicadores")
	}
}
