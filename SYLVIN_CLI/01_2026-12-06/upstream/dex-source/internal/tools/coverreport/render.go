package coverreport

import (
	"fmt"
	"sort"
	"strings"

	"dex/internal/tools/reporting"
)

type gapRow struct {
	Block
	Owner string
}

type sourceSegment struct {
	Text  string
	State string
}

type sourceLine struct {
	Number   int
	Segments []sourceSegment
}

type coverageDelta struct {
	covered int
	missed  int
}

// gapRows reuses the existing function partition rather than inferring an owner
// from a name or from the start line alone. The source order remains unchanged.
func gapRows(file FileCoverage) []gapRow {
	owners := make(map[Block]string)

	for _, function := range file.Functions {
		for _, gap := range function.Gaps {
			owners[gap] = functionName(function.Function)
		}
	}

	rows := make([]gapRow, 0, len(file.Gaps))
	for _, gap := range file.Gaps {
		owner := owners[gap]
		if owner == "" {
			if file.Source == nil {
				owner = "Não disponível"
			} else {
				owner = "Sem função associada"
			}
		}

		rows = append(rows, gapRow{Block: gap, Owner: owner})
	}

	return rows
}

// Coverage marks a line that contains measured text. A missed interval takes
// priority even when other intervals on that line were executed.
func (line sourceLine) Coverage() string {
	state := "neutral"

	for _, segment := range line.Segments {
		switch segment.State {
		case "uncovered", "mixed":
			return "uncovered"
		case "covered":
			state = "covered"
		}
	}

	return state
}

// sourceLines sweeps the exact byte intervals. Overlapping executed and
// unexecuted blocks remain distinguishable, without inferring branch coverage.
func sourceLines(file FileCoverage) ([]sourceLine, error) {
	if file.Source == nil {
		return nil, fmt.Errorf("source unavailable")
	}

	content := file.Source.Content
	index := reporting.NewSourceIndex(content)

	events, boundaries, err := sourceCoverageEvents(file, index, len(content))
	if err != nil {
		return nil, err
	}

	lines := make([]sourceLine, len(index.Starts))
	for i := range lines {
		lines[i].Number = i + 1
	}

	line, covered, missed := 0, 0, 0
	for i, start := range boundaries[:len(boundaries)-1] {
		covered += events[start].covered

		missed += events[start].missed
		for line+1 < len(index.Starts) && start >= index.Starts[line+1] {
			line++
		}

		end := boundaries[i+1]

		value := sourceSegmentText(content, start, end)
		if value == "" {
			continue
		}

		state := sourceCoverageState(covered, missed)

		lines[line].Segments = append(lines[line].Segments, sourceSegment{Text: value, State: state})
	}

	return lines, nil
}

func sourceCoverageEvents(file FileCoverage, index reporting.SourceIndex, contentLength int) (map[int]coverageDelta, []int, error) {
	events := map[int]coverageDelta{0: {}, contentLength: {}}

	for _, block := range file.Blocks {
		start, end, err := index.Offsets(block.Range)
		if err != nil {
			return nil, nil, err
		}

		a, b := events[start], events[end]
		if start == end {
			continue
		}

		if block.Count > 0 {
			a.covered++
			b.covered--
		} else {
			a.missed++
			b.missed--
		}

		events[start], events[end] = a, b
	}

	for _, start := range index.Starts {
		if _, exists := events[start]; !exists {
			events[start] = coverageDelta{}
		}
	}

	boundaries := make([]int, 0, len(events))
	for offset := range events {
		boundaries = append(boundaries, offset)
	}

	sort.Ints(boundaries)

	return events, boundaries, nil
}

func sourceSegmentText(content []byte, start, end int) string {
	value := strings.TrimSuffix(string(content[start:end]), "\n")
	if end > start && content[end-1] == '\n' {
		value = strings.TrimSuffix(value, "\r")
	}

	return value
}

func sourceCoverageState(covered, missed int) string {
	state := "neutral"

	switch {
	case covered > 0 && missed > 0:
		state = "mixed"
	case covered > 0:
		state = "covered"
	case missed > 0:
		state = "uncovered"
	}

	return state
}
