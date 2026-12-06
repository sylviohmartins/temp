package testreport

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

// loadParameterizedSubtests associates editorial titles only when a static value
// is demonstrably the name passed to t.Run. Go identifiers remain unchanged.
func loadParameterizedSubtests(body *ast.BlockStmt, parent string, comments []*ast.CommentGroup, fset *token.FileSet, source string, found map[string]scenario) {
	labels := make(map[string]scenario)
	counts := make(map[string]int)

	ast.Inspect(body, func(node ast.Node) bool {
		if _, ok := node.(*ast.FuncLit); ok {
			return false // Static nested t.Run callbacks have a separate parent path.
		}

		loop, ok := node.(*ast.RangeStmt)
		if !ok {
			return true
		}

		keys, titles := rangeTableLabels(body, loop, comments, fset, source)

		for _, key := range keys {
			counts[key]++ // Even an unannotated duplicate makes the association ambiguous.
		}

		for key, title := range titles {
			labels[key] = title
		}

		return true
	})

	for name, data := range labels {
		if counts[name] != 1 {
			continue
		}

		path := parent + "/" + name
		if _, exists := found[path]; !exists {
			found[path] = data
		}
	}
}

// loadExplicitSubtests reads exact runtime paths relative to the owning Test*
// from its introductory comment block. No expressions or fixtures are evaluated.
func loadExplicitSubtests(body *ast.BlockStmt, parent string, comments []*ast.CommentGroup, source string, found map[string]scenario) {
	end := introductoryCommentEnd(body)

	labels := make(map[string]scenario)
	counts := make(map[string]int)

	for _, group := range comments {
		if group.Pos() < body.Lbrace || group.End() > end {
			continue
		}

		collectExplicitSubtestLabels(group, parent, source, labels, counts)
	}

	for path, data := range labels {
		if counts[path] != 1 {
			continue
		}

		if _, exists := found[path]; !exists {
			found[path] = data
		}
	}
}

func tableLiteral(body *ast.BlockStmt, loop *ast.RangeStmt) *ast.CompositeLit {
	if direct, ok := loop.X.(*ast.CompositeLit); ok {
		return direct
	}

	variable, ok := loop.X.(*ast.Ident)
	if !ok {
		return nil
	}

	var literal *ast.CompositeLit

	found := 0

	ast.Inspect(body, func(node ast.Node) bool {
		if node == nil {
			return false
		}

		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}

		if node.Pos() >= loop.Pos() {
			return false
		}

		count, candidate := tableAssignment(node, variable.Name)

		found += count
		if count == 1 {
			literal = candidate
		}

		return true
	})

	if found != 1 {
		return nil // Origem desconhecida ou reatribuída: preserva o nome Go.
	}

	return literal
}

// A supported dynamic name is either a literal string from []string or
// a literal string field of a table row (e.g. tc.name, tc.protocol).
func subtestNameField(body *ast.BlockStmt, variable string) (string, bool) {
	field := ""
	count := 0
	valid := true

	ast.Inspect(body, func(node ast.Node) bool {
		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}

		call, ok := subtestRunCall(node)
		if !ok {
			return true
		}

		count++

		if len(call.Args) != 2 {
			valid = false
			return true
		}

		var argumentValid bool

		field, argumentValid = subtestArgumentField(call.Args[0], variable, field)
		valid = valid && argumentValid

		return true
	})

	return field, valid && count == 1
}

func tableLabels(table *ast.CompositeLit, field string, comments []*ast.CommentGroup, fset *token.FileSet, source string) ([]string, map[string]scenario) {
	var keys []string

	labels := make(map[string]scenario)
	isStrings, firstField := tableLabelShape(table, field)

	if field == "" && !isStrings {
		return nil, labels // Do not infer a title from a non-string range value.
	}

	for _, element := range table.Elts {
		name := tableElementName(element, field, isStrings, firstField)

		if name == "" || strings.ContainsAny(name, "/\r\n\t") {
			continue
		}

		key := strings.ReplaceAll(name, " ", "_")
		keys = append(keys, key)

		if title := tableElementTitle(table, element, comments, fset); title != "" {
			labels[key] = scenario{Title: title, Source: source}
		}
	}

	return keys, labels
}

func tableRowString(row *ast.CompositeLit, field string, firstField bool) string {
	for i, element := range row.Elts {
		switch entry := element.(type) {
		case *ast.KeyValueExpr:
			key, ok := entry.Key.(*ast.Ident)
			if !ok || key.Name != field {
				continue
			}

			if literal, ok := entry.Value.(*ast.BasicLit); ok && literal.Kind == token.STRING {
				return literalString(literal.Value)
			}
		case *ast.BasicLit:
			if i == 0 && firstField && entry.Kind == token.STRING {
				return literalString(entry.Value)
			}
		}
	}

	return ""
}

// literalString recusa uma representação inválida em vez de inferir um nome.
func literalString(value string) string {
	name, err := strconv.Unquote(value)
	if err != nil {
		return ""
	}

	return name
}

func rangeTableLabels(body *ast.BlockStmt, loop *ast.RangeStmt, comments []*ast.CommentGroup, fset *token.FileSet, source string) ([]string, map[string]scenario) {
	item, ok := loop.Value.(*ast.Ident)
	if !ok || item.Name == "_" || item.Name == "" {
		return nil, nil
	}

	field, ok := subtestNameField(loop.Body, item.Name)
	if !ok {
		return nil, nil
	}

	table := tableLiteral(body, loop)
	if table == nil {
		return nil, nil
	}

	return tableLabels(table, field, comments, fset, source)
}

func collectExplicitSubtestLabels(group *ast.CommentGroup, parent, source string, labels map[string]scenario, counts map[string]int) {
	for _, line := range strings.Split(group.Text(), "\n") {
		name, quoted, rest := explicitSubtestName(line)
		if name == "" {
			continue
		}

		path := parent + "/" + name
		counts[path]++

		title := explicitSubtestTitle(rest, quoted)
		if title == "" {
			continue
		}

		labels[path] = scenario{Title: title, Source: source}
	}
}

func explicitSubtestName(line string) (string, string, string) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "Subteste:") {
		return "", "", ""
	}

	rest := strings.TrimSpace(strings.TrimPrefix(line, "Subteste:"))

	quoted, err := strconv.QuotedPrefix(rest)
	if err != nil || !strings.HasPrefix(quoted, "\"") {
		return "", "", ""
	}

	name, err := strconv.Unquote(quoted)
	if err != nil || name == "" || strings.ContainsAny(name, "\r\n\t") {
		return "", "", ""
	}

	return name, quoted, rest
}

func explicitSubtestTitle(rest, quoted string) string {
	suffix := strings.TrimSpace(strings.TrimPrefix(rest, quoted))
	if !strings.HasPrefix(suffix, "—") {
		return ""
	}

	title := strings.TrimSpace(strings.TrimPrefix(suffix, "—"))
	if title == "" || scenarioIDPattern.MatchString(title) {
		return ""
	}

	return title
}

func tableAssignment(node ast.Node, variable string) (int, *ast.CompositeLit) {
	switch d := node.(type) {
	case *ast.AssignStmt:
		count := 0

		var literal *ast.CompositeLit

		for _, lhs := range d.Lhs {
			name, ok := lhs.(*ast.Ident)
			if !ok || name.Name != variable {
				continue
			}

			count++

			if len(d.Lhs) == 1 && len(d.Rhs) == 1 {
				literal, _ = d.Rhs[0].(*ast.CompositeLit)
			}
		}

		return count, literal
	case *ast.ValueSpec:
		return tableValueSpec(d, variable)
	}

	return 0, nil
}

func tableValueSpec(d *ast.ValueSpec, variable string) (int, *ast.CompositeLit) {
	count := 0

	var literal *ast.CompositeLit

	for _, name := range d.Names {
		if name.Name != variable {
			continue
		}

		count++

		if len(d.Names) == 1 && len(d.Values) == 1 {
			literal, _ = d.Values[0].(*ast.CompositeLit)
		}
	}

	return count, literal
}

func subtestRunCall(node ast.Node) (*ast.CallExpr, bool) {
	call, ok := node.(*ast.CallExpr)
	if !ok {
		return nil, false
	}

	fn, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || fn.Sel.Name != "Run" {
		return nil, false
	}

	receiver, ok := fn.X.(*ast.Ident)
	if !ok || receiver.Name != "t" {
		return nil, false
	}

	return call, true
}

func subtestArgumentField(arg ast.Expr, variable, field string) (string, bool) {
	switch arg := arg.(type) {
	case *ast.Ident:
		return field, arg.Name == variable
	case *ast.SelectorExpr:
		owner, ok := arg.X.(*ast.Ident)
		if !ok || owner.Name != variable {
			return field, false
		}

		return arg.Sel.Name, true
	default:
		return field, false
	}
}

func tableLabelShape(table *ast.CompositeLit, field string) (bool, bool) {
	isStrings := false
	firstField := false

	if list, ok := table.Type.(*ast.ArrayType); ok {
		switch typ := list.Elt.(type) {
		case *ast.Ident:
			isStrings = typ.Name == "string" && field == ""
		case *ast.StructType:
			if field != "" && len(typ.Fields.List) > 0 {
				names := typ.Fields.List[0].Names
				firstField = len(names) > 0 && names[0].Name == field
			}
		}
	}

	return isStrings, firstField
}

func tableElementName(element ast.Expr, field string, isStrings, firstField bool) string {
	name := ""

	switch row := element.(type) {
	case *ast.BasicLit:
		if isStrings && row.Kind == token.STRING {
			name = literalString(row.Value)
		}
	case *ast.CompositeLit:
		if field != "" {
			name = tableRowString(row, field, firstField)
		}
	}

	return name
}

func tableElementTitle(table *ast.CompositeLit, element ast.Expr, comments []*ast.CommentGroup, fset *token.FileSet) string {
	for _, group := range comments {
		if fset.Position(group.End()).Line != fset.Position(element.Pos()).Line-1 ||
			fset.Position(group.Pos()).Column > fset.Position(element.Pos()).Column ||
			group.Pos() >= element.Pos() || group.End() <= table.Lbrace {
			continue
		}

		line := strings.TrimSpace(group.Text())
		if strings.Contains(line, "\n") || !strings.HasPrefix(line, "Cenário:") {
			continue
		}

		title := strings.TrimSpace(strings.TrimPrefix(line, "Cenário:"))
		if title == "" || scenarioIDPattern.MatchString(title) {
			continue // Table labels are editorial, not new BDD identities.
		}

		return title
	}

	return ""
}
