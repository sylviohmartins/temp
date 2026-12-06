// Package output produz relatórios tabulares sem depender do estilo do terminal.
package output

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

type Column struct {
	Key   string
	Title string
}
type Row map[string]string

func Write(w io.Writer, format string, columns []Column, rows []Row, separator rune) error {
	if len(columns) == 0 {
		return errors.New("nenhuma coluna de saída informada")
	}

	switch format {
	case "json":
		return writeJSON(w, columns, rows)
	case "csv":
		return writeCSV(w, columns, rows, separator)
	case "md", "markdown":
		return writeMarkdown(w, columns, rows)
	case "table", "text":
		return writeTable(w, columns, rows)
	default:
		return fmt.Errorf("formato de saída %q não suportado (table,csv,md,json)", format)
	}
}
func safeText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\r' || r == '\n' {
			return ' '
		}

		if r < 32 || (r >= 127 && r < 160) {
			return -1
		}

		return r
	}, s)
}
func safeCSV(s string) string {
	s = safeText(s)

	t := strings.TrimLeft(s, " \t")
	if t != "" && strings.ContainsRune("=+-@", rune(t[0])) {
		return "'" + s
	}

	return s
}
func escapeMD(s string) string {
	s = safeText(s)
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")

	return s
}

func writeJSON(w io.Writer, columns []Column, rows []Row) error {
	records := make([]map[string]string, 0, len(rows))
	for _, r := range rows {
		m := make(map[string]string, len(columns))
		for _, c := range columns {
			m[c.Key] = r[c.Key]
		}

		records = append(records, m)
	}

	e := json.NewEncoder(w)
	e.SetIndent("", "  ")

	return e.Encode(records)
}

func writeCSV(w io.Writer, columns []Column, rows []Row, separator rune) error {
	if separator == 0 {
		separator = ','
	}

	if separator == '\n' || separator == '\r' || separator == '"' {
		return errors.New("separador CSV inválido")
	}

	c := csv.NewWriter(w)
	c.Comma = separator

	headers := make([]string, len(columns))
	for i, col := range columns {
		headers[i] = col.Title
	}

	if err := c.Write(headers); err != nil {
		return err
	}

	for _, r := range rows {
		values := make([]string, len(columns))
		for i, col := range columns {
			values[i] = safeCSV(r[col.Key])
		}

		if err := c.Write(values); err != nil {
			return err
		}
	}

	c.Flush()

	return c.Error()
}

func writeMarkdown(w io.Writer, columns []Column, rows []Row) error {
	heading := make([]string, len(columns))

	sep := make([]string, len(columns))
	for i, col := range columns {
		heading[i] = escapeMD(col.Title)
		sep[i] = "---"
	}

	if _, err := fmt.Fprintf(w, "| %s |\n| %s |\n", strings.Join(heading, " | "), strings.Join(sep, " | ")); err != nil {
		return err
	}

	for _, r := range rows {
		values := make([]string, len(columns))
		for i, col := range columns {
			values[i] = escapeMD(r[col.Key])
		}

		if _, err := fmt.Fprintf(w, "| %s |\n", strings.Join(values, " | ")); err != nil {
			return err
		}
	}

	return nil
}

func writeTable(w io.Writer, columns []Column, rows []Row) error {
	widths := tableWidths(columns, rows)

	values := make([]string, len(columns))
	for i, c := range columns {
		values[i] = fmt.Sprintf("%-*s", widths[i], c.Title)
	}

	if _, err := fmt.Fprintln(w, "  "+strings.Join(values, "  ")); err != nil {
		return err
	}

	for _, r := range rows {
		for i, c := range columns {
			values[i] = fmt.Sprintf("%-*s", widths[i], safeText(r[c.Key]))
		}

		if _, err := fmt.Fprintln(w, "  "+strings.Join(values, "  ")); err != nil {
			return err
		}
	}

	return nil
}

func tableWidths(columns []Column, rows []Row) []int {
	widths := make([]int, len(columns))
	for i, c := range columns {
		widths[i] = utf8.RuneCountInString(c.Title)
	}

	for _, r := range rows {
		for i, c := range columns {
			if n := utf8.RuneCountInString(r[c.Key]); n > widths[i] {
				widths[i] = n
			}
		}
	}

	return widths
}
