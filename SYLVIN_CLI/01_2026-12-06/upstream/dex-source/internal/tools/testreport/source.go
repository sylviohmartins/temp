package testreport

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"dex/internal/core/files"
	"dex/internal/tools/reporting"
)

type sourceRoot interface {
	FS() fs.FS
	Close() error
}

type scenario struct {
	ID     string
	Title  string
	Steps  []string
	Source string
}

var scenarioIDPattern = regexp.MustCompile(`^([A-Z][A-Z0-9]*(?:-[A-Z0-9]+){2,})\s+[—-]\s+(.+)$`)

func readModule(root string) (string, error) {
	return reporting.ReadModule(root)
}

func loadScenarios(root, module, packageName string) (map[string]scenario, []string) {
	return loadScenariosWith(root, module, packageName, func(name string) (sourceRoot, error) {
		return os.OpenRoot(name)
	})
}

func loadScenariosWith(root, module, packageName string, openRoot func(string) (sourceRoot, error)) (result map[string]scenario, notices []string) {
	found := make(map[string]scenario)

	prefix := module + "/"
	if packageName != module && !strings.HasPrefix(packageName, prefix) {
		return found, nil
	}

	relative := strings.TrimPrefix(packageName, prefix)
	if packageName == module {
		relative = "."
	} else if !reporting.PortableSourcePath(relative) {
		return found, []string{fmt.Sprintf("%s: unsafe module source path", packageName)}
	}

	directory, err := openRoot(root)
	if err != nil {
		return found, []string{fmt.Sprintf("%s: source unavailable: %v", packageName, err)}
	}

	defer func() {
		if err := directory.Close(); err != nil {
			notices = append(notices, fmt.Sprintf("%s: source close failed: %v", packageName, err))
		}
	}()

	entries, err := fs.ReadDir(directory.FS(), relative)
	if err != nil {
		return found, []string{fmt.Sprintf("%s: source unavailable: %v", packageName, err)}
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}

		if notice := loadScenarioFile(root, relative, directory, entry, found); notice != "" {
			notices = append(notices, notice)
		}
	}

	return found, notices
}

func commentInBlock(body *ast.BlockStmt, comments []*ast.CommentGroup, source string) (scenario, bool) {
	end := introductoryCommentEnd(body)

	for _, group := range comments {
		if group.Pos() < body.Lbrace || group.End() > end {
			continue
		}

		if data, ok := parseScenarioComment(group, source); ok {
			return data, true
		}
	}

	return scenario{}, false
}

func loadStaticSubtests(body *ast.BlockStmt, parent string, comments []*ast.CommentGroup, fset *token.FileSet, source string, found map[string]scenario) {
	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := subtestRunCall(node)
		if !ok || len(call.Args) != 2 {
			return true
		}

		nameNode, nameOK := call.Args[0].(*ast.BasicLit)

		callback, callbackOK := call.Args[1].(*ast.FuncLit)
		if !nameOK || nameNode.Kind != token.STRING || !callbackOK {
			return true
		}

		name, err := strconv.Unquote(nameNode.Value)
		if err != nil {
			return true
		}

		// O nome executado pelo Go normaliza espaços nos subtestes.
		path := parent + "/" + strings.ReplaceAll(name, " ", "_")
		if data, ok := commentInBlock(callback.Body, comments, source); ok {
			found[path] = data
		}

		loadStaticSubtests(callback.Body, path, comments, fset, source, found)
		loadParameterizedSubtests(callback.Body, path, comments, fset, source, found)

		return false
	})
}

func introductoryCommentEnd(body *ast.BlockStmt) token.Pos {
	end := body.Rbrace
	if len(body.List) > 0 {
		end = body.List[0].Pos()
	}

	return end
}

func loadScenarioFile(root, relative string, directory sourceRoot, entry fs.DirEntry, found map[string]scenario) string {
	relPath := path.Join(relative, entry.Name())

	name := filepath.Join(root, filepath.FromSlash(relPath))
	if !reporting.PortableSourcePath(relPath) {
		return fmt.Sprintf("%s: unsafe module source path", relPath)
	}

	if !entry.Type().IsRegular() {
		return fmt.Sprintf("%s: source unavailable: not a regular Go file", name)
	}

	content, err := files.ReadRegularLimited(directory.FS(), relPath, reporting.MaxSourceBytes)
	if err != nil {
		return fmt.Sprintf("%s: source unavailable: %v", name, err)
	}

	fset := token.NewFileSet()

	source, err := parser.ParseFile(fset, name, content, parser.ParseComments)
	if err != nil {
		return fmt.Sprintf("%s: cannot parse BDD comments: %v", name, err)
	}

	loadFileScenarios(source, fset, relPath, found)

	return ""
}

func loadFileScenarios(source *ast.File, fset *token.FileSet, relPath string, found map[string]scenario) {
	for _, declaration := range source.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") {
			continue
		}

		if data, ok := commentInBlock(fn.Body, source.Comments, relPath); ok {
			found[fn.Name.Name] = data
		}

		loadStaticSubtests(fn.Body, fn.Name.Name, source.Comments, fset, relPath, found)
		loadParameterizedSubtests(fn.Body, fn.Name.Name, source.Comments, fset, relPath, found)
		loadExplicitSubtests(fn.Body, fn.Name.Name, source.Comments, relPath, found)
	}
}

func parseScenarioComment(group *ast.CommentGroup, source string) (scenario, bool) {
	lines := strings.Split(strings.TrimSpace(group.Text()), "\n")

	title := strings.TrimSpace(strings.TrimPrefix(lines[0], "Cenário:"))
	if title == lines[0] {
		return scenario{}, false
	}

	if title == "" {
		return scenario{}, false
	}

	matches := scenarioIDPattern.FindStringSubmatch(title)
	if len(matches) != 3 {
		// Testes técnicos podem ter apenas uma descrição editorial, sem ID nem BDD.
		return scenario{Title: title, Source: source}, true
	}

	data := scenario{ID: matches[1], Title: matches[2], Source: source}

	data.Steps = scenarioSteps(lines[1:])

	return data, true
}

func scenarioSteps(lines []string) []string {
	var steps []string

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Dado ") || strings.HasPrefix(line, "Dada ") ||
			strings.HasPrefix(line, "Dados ") || strings.HasPrefix(line, "Dadas ") || strings.HasPrefix(line, "E ") ||
			strings.HasPrefix(line, "Quando ") || strings.HasPrefix(line, "Então ") {
			steps = append(steps, line)
		}
	}

	return steps
}
