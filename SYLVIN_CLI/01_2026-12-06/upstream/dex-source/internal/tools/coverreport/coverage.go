package coverreport

import (
	"fmt"
	"math"
	"sort"
)

type CoverageState string

// Metrics counts distinct profile blocks and the statements they represent.
type Metrics struct {
	Statements        int64
	CoveredStatements int64
	Blocks            int64
	CoveredBlocks     int64
}

const (
	CoverageComplete        CoverageState = "complete"
	CoveragePartial         CoverageState = "partial"
	CoverageZero            CoverageState = "zero"
	CoverageNotInstrumented CoverageState = "not-instrumented"
)

func (m Metrics) Percentage() (float64, bool) {
	if m.Statements == 0 {
		return 0, false
	}

	return 100 * float64(m.CoveredStatements) / float64(m.Statements), true
}

func (m Metrics) UncoveredStatements() int64 {
	return m.Statements - m.CoveredStatements
}

func (m Metrics) UncoveredBlocks() int64 {
	return m.Blocks - m.CoveredBlocks
}

func (m Metrics) State() CoverageState {
	switch {
	case m.Statements == 0:
		return CoverageNotInstrumented
	case m.CoveredStatements == m.Statements:
		return CoverageComplete
	case m.CoveredStatements == 0:
		return CoverageZero
	default:
		return CoveragePartial
	}
}

func calculateMetrics(blocks []Block) (Metrics, error) {
	var result Metrics

	for _, block := range blocks {
		item := Metrics{Statements: block.Statements, Blocks: 1}
		if block.Count > 0 {
			item.CoveredStatements = block.Statements
			item.CoveredBlocks = 1
		}

		var err error

		result, err = mergeMetrics(result, item)
		if err != nil {
			return Metrics{}, err
		}
	}

	return result, nil
}

// mergeMetrics sums disjoint children, never averages their percentages.
func mergeMetrics(items ...Metrics) (Metrics, error) {
	var total Metrics

	for _, item := range items {
		if item.Statements < 0 || item.CoveredStatements < 0 ||
			item.Blocks < 0 || item.CoveredBlocks < 0 ||
			item.CoveredStatements > item.Statements || item.CoveredBlocks > item.Blocks {
			return Metrics{}, fmt.Errorf("invalid coverage metrics")
		}

		if item.Statements > math.MaxInt64-total.Statements ||
			item.Blocks > math.MaxInt64-total.Blocks {
			return Metrics{}, fmt.Errorf("coverage metrics overflow")
		}

		total.Statements += item.Statements
		total.CoveredStatements += item.CoveredStatements
		total.Blocks += item.Blocks
		total.CoveredBlocks += item.CoveredBlocks
	}

	return total, nil
}

// uncoveredBlocks keeps every unexecuted block, even if it has zero statements.
// The source order is independent of the input slice and suitable for navigation.
func uncoveredBlocks(blocks []Block) []Block {
	var gaps []Block

	for _, block := range blocks {
		if block.Count == 0 {
			gaps = append(gaps, block)
		}
	}

	sort.Slice(gaps, func(i, j int) bool {
		a, b := gaps[i].Range, gaps[j].Range
		if a.Start != b.Start {
			return positionBefore(a.Start, b.Start)
		}

		return positionBefore(a.End, b.End)
	})

	return gaps
}
