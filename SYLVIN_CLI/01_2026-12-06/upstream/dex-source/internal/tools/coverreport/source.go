package coverreport

import (
	"fmt"
	"strings"

	"dex/internal/tools/reporting"
)

type Function = reporting.Function

type SourceFile struct {
	Path      string
	Content   []byte
	Functions []Function
}

// loadSource reads only Go files identified by the selected module's profile
// paths. os.Root confines reads even when a symlink points outside the root.
func loadSource(root, module, profilePath string) (SourceFile, error) {
	relative, err := sourcePath(module, profilePath)
	if err != nil {
		return SourceFile{}, err
	}

	content, err := reporting.ReadSource(root, relative)
	if err != nil {
		return SourceFile{}, err
	}

	functions, err := reporting.ExtractFunctions(relative, content)
	if err != nil {
		return SourceFile{}, fmt.Errorf("parse source %s: %w", relative, err)
	}

	return SourceFile{Path: relative, Content: content, Functions: functions}, nil
}

func sourcePath(module, profilePath string) (string, error) {
	relative, ok := strings.CutPrefix(profilePath, module+"/")
	if module == "" || !ok || !strings.HasSuffix(relative, ".go") {
		return "", fmt.Errorf("unsupported module source path: %q", profilePath)
	}

	if !reporting.PortableSourcePath(relative) {
		return "", fmt.Errorf("unsafe module source path: %q", profilePath)
	}

	return relative, nil
}

// functionForBlock assigns a block only to a single enclosing declaration.
// Closures remain within their outer function; top-level initializers have
// no named owner and are retained separately in the file's metrics.
func functionForBlock(functions []Function, block Block) int {
	if positionBefore(block.Range.End, block.Range.Start) {
		return -1
	}

	owner := -1

	for i, function := range functions {
		if positionBefore(block.Range.Start, function.Range.Start) ||
			positionBefore(function.Range.End, block.Range.End) ||
			!positionBefore(block.Range.Start, function.Range.End) {
			continue
		}

		if owner != -1 {
			return -1
		}

		owner = i
	}

	return owner
}

func positionBefore(a, b Position) bool {
	return a.Line < b.Line || (a.Line == b.Line && a.Column < b.Column)
}
