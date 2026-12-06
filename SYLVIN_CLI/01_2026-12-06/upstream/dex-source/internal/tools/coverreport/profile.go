package coverreport

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"dex/internal/tools/reporting"

	"golang.org/x/tools/cover"

	"dex/internal/core/files"
)

type Position = reporting.Position
type SourceRange = reporting.SourceRange

type Block struct {
	Range      SourceRange
	Statements int64
	Count      int64
}

type FileProfile struct {
	Path   string
	Blocks []Block
}

type Profile struct {
	Mode  string
	Files []FileProfile
}

// readProfile loads the official Go coverprofile format without accessing source files.
func readProfile(path string) (result Profile, retErr error) {
	file, err := os.Open(path)
	if err != nil {
		return Profile{}, fmt.Errorf("open coverage profile: %w", err)
	}

	defer func() { retErr = files.JoinClose(retErr, file) }()

	profile, err := parseProfile(file)
	if err != nil {
		return Profile{}, fmt.Errorf("read coverage profile: %w", err)
	}

	return profile, nil
}

// parseProfile validates the mode even when no blocks were instrumented.
// The Go parser sorts files and merges duplicate block locations.
func parseProfile(reader io.Reader) (Profile, error) {
	buffer := bufio.NewReader(reader)

	header, err := buffer.ReadString('\n')
	if err != nil && err != io.EOF {
		return Profile{}, fmt.Errorf("read coverage mode: %w", err)
	}

	mode := strings.TrimSuffix(strings.TrimSuffix(header, "\n"), "\r")
	switch mode {
	case "mode: set", "mode: count", "mode: atomic":
	default:
		return Profile{}, fmt.Errorf("invalid coverage mode: %q", mode)
	}

	result := Profile{Mode: strings.TrimPrefix(mode, "mode: ")}

	profiles, err := cover.ParseProfilesFromReader(io.MultiReader(strings.NewReader(header), buffer))
	if err != nil {
		return Profile{}, fmt.Errorf("parse Go coverage: %w", err)
	}

	for _, file := range profiles {
		item := FileProfile{Path: file.FileName, Blocks: make([]Block, 0, len(file.Blocks))}
		for _, raw := range file.Blocks {
			block := Block{
				Range: SourceRange{
					Start: Position{Line: raw.StartLine, Column: raw.StartCol},
					End:   Position{Line: raw.EndLine, Column: raw.EndCol},
				},
				Statements: int64(raw.NumStmt),
				Count:      int64(raw.Count),
			}
			if err := validateBlock(result.Mode, block); err != nil {
				return Profile{}, fmt.Errorf("%s:%d.%d: %w", item.Path, raw.StartLine, raw.StartCol, err)
			}

			item.Blocks = append(item.Blocks, block)
		}

		result.Files = append(result.Files, item)
	}

	return result, nil
}

func validateBlock(mode string, block Block) error {
	start, end := block.Range.Start, block.Range.End
	if start.Line < 1 || start.Column < 1 || end.Line < 1 || end.Column < 1 ||
		end.Line < start.Line || (end.Line == start.Line && end.Column < start.Column) {
		return fmt.Errorf("invalid source range")
	}

	if block.Statements < 0 || block.Count < 0 || (mode == "set" && block.Count > 1) {
		return fmt.Errorf("invalid statement or execution count")
	}

	return nil
}
