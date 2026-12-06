package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
)

// BorderedTable apresenta uma coleção compacta com divisórias discretas.
func BorderedTable(headers []string, rows [][]string) string {
	cell := lipgloss.NewStyle().Padding(0, 2)
	header := cell
	border := lipgloss.NewStyle()

	if ColorEnabled() {
		border = border.Foreground(lipgloss.Color(strings.TrimPrefix(DefaultPalette.Border, "38;5;")))
		header = header.Foreground(lipgloss.Color(strings.TrimPrefix(DefaultPalette.Muted, "38;5;")))
	}

	value := table.New().
		Border(lipgloss.NormalBorder()).
		BorderStyle(border).
		BorderColumn(true).
		BorderHeader(true).
		BorderRow(false).
		StyleFunc(func(row, _ int) lipgloss.Style {
			if row == table.HeaderRow {
				return header
			}

			return cell
		}).
		Headers(headers...).
		Rows(rows...).
		String()

	return "    " + strings.ReplaceAll(value, "\n", "\n    ")
}
