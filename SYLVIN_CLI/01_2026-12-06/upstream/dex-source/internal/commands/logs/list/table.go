package list

import (
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"dex/internal/core/output"
	"dex/internal/core/ui"
)

func relativeEntryPath(entry Entry) string {
	root := path.Clean(entry.root)

	full := path.Clean(entry.Path)
	if entry.root == "" || !strings.HasPrefix(full, "/") {
		return entry.Path
	}

	if full == root {
		return "."
	}

	prefix := root + "/"
	if root == "/" {
		prefix = "/"
	}

	if strings.HasPrefix(full, prefix) {
		return strings.TrimPrefix(full, prefix)
	}

	// Um caminho inesperado não deve ser apresentado como filho de outra raiz.
	return entry.Path
}

// sortedEntries organiza os itens por servidor, raiz e nome relativo, ignorando
// diferenças de maiúsculas e minúsculas, com desempate determinístico.
func sortedEntries(entries []Entry) []Entry {
	ordered := append([]Entry(nil), entries...)
	less := func(a, b string) int {
		x, y := strings.ToLower(a), strings.ToLower(b)
		if x < y {
			return -1
		}

		if x > y {
			return 1
		}

		if a < b {
			return -1
		}

		if a > b {
			return 1
		}

		return 0
	}

	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if order := less(a.Server, b.Server); order != 0 {
			return order < 0
		}

		if order := less(a.root, b.root); order != 0 {
			return order < 0
		}

		if order := less(relativeEntryPath(a), relativeEntryPath(b)); order != 0 {
			return order < 0
		}

		return less(a.Path, b.Path) < 0
	})

	return ordered
}

// renderTable agrupa os resultados por servidor e raiz, exibindo nomes relativos.
func renderTable(destination io.Writer, entries []Entry, filters ...string) error {
	w := output.NewPrinter(destination)

	if len(entries) == 0 {
		w.Println()
		renderTableFilters(w, filters)
		w.Println("    Nenhum arquivo ou diretório corresponde aos filtros.")

		return w.Err()
	}

	groups, keys := tableGroups(entries)
	for _, key := range keys {
		renderTableGroup(w, key, groups[key], filters)
	}

	return w.Err()
}

func tableGroups(entries []Entry) (map[groupKey][]Entry, []groupKey) {
	var keys []groupKey

	groups := make(map[groupKey][]Entry)

	for _, entry := range sortedEntries(entries) {
		key := groupKey{server: entry.Server, root: entry.root}
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}

		groups[key] = append(groups[key], entry)
	}

	return groups, keys
}

func tablePathWidth(entries []Entry) int {
	pathWidth := len("ARQUIVO / CAMINHO")

	for _, entry := range entries {
		if size := utf8.RuneCountInString(tableEntryName(entry)); size > pathWidth {
			pathWidth = size
		}
	}

	return max(18, min(64, pathWidth))
}

func renderTableGroup(w *output.Printer, key groupKey, items []Entry, filters []string) {
	widths := []int{tablePathWidth(items), 12, 16}

	renderTableHeader(w, key, items[0], filters)
	w.Println()
	writeTableBorder(w, widths, "┌", "┬", "┐")
	writeTableCells(w, widths, []string{"ARQUIVO / CAMINHO", "TAMANHO", "MODIFICADO"})
	writeTableBorder(w, widths, "├", "┼", "┤")

	for _, entry := range items {
		writeTableCells(w, widths, tableEntryCells(entry))
	}

	writeTableBorder(w, widths, "└", "┴", "┘")
}

func renderTableHeader(w *output.Printer, key groupKey, info Entry, filters []string) {
	w.Println()
	// O inventário fornece os detalhes; cada campo aparece uma única vez.
	if info.environment != "" {
		w.Println("    " + ui.Muted(fmt.Sprintf("%-12s", "ambiente:")) + limitText(info.environment, 160))
	}

	w.Println("    " + ui.Muted(fmt.Sprintf("%-12s", "servidor:")) + limitText(tableServerLabel(key, info), 160))

	if key.root != "" {
		w.Println("    " + ui.Muted(fmt.Sprintf("%-12s", "diretório:")) + limitText(key.root, 1024))
	}

	renderTableFilters(w, filters)
}

func tableServerLabel(key groupKey, info Entry) string {
	server := key.server
	if info.address != "" {
		server = info.address
	}

	if kind := serverKindLabel(info.kind); kind != "" {
		server += " · " + kind
	}

	return server
}

func renderTableFilters(w *output.Printer, filters []string) {
	for _, filter := range filters {
		label, value, found := strings.Cut(filter, ":")
		if found {
			w.Println("    " + ui.Muted(fmt.Sprintf("%-12s", label+":")) + limitText(strings.TrimSpace(value), 180))
		}
	}
}

func tableEntryName(entry Entry) string {
	filename := relativeEntryPath(entry)
	switch entry.Type {
	case "diretório":
		filename += "/"
	case "link":
		filename += " ↗"
	}

	return filename
}

func tableEntryCells(entry Entry) []string {
	filename := tableEntryName(entry)

	size := "—"
	if entry.Type == "arquivo" {
		size = bytesLabel(entry.Bytes)
	}

	return []string{filename, size, displayModified(entry.Modified)}
}

func writeTableBorder(w *output.Printer, widths []int, left, middle, right string) {
	parts := make([]string, 0, len(widths))
	for _, width := range widths {
		parts = append(parts, strings.Repeat("─", width+2))
	}

	w.Println("    " + ui.Muted(left+strings.Join(parts, middle)+right))
}

func writeTableCells(w *output.Printer, widths []int, values []string) {
	cells := make([]string, len(values))
	for i, value := range values {
		clean := limitText(value, widths[i])
		cells[i] = " " + clean + strings.Repeat(" ", widths[i]-utf8.RuneCountInString(clean)+1)
	}

	w.Println("    " + ui.Muted("│") + strings.Join(cells, ui.Muted("│")) + ui.Muted("│"))
}

// displayModified conserva a mesma apresentação temporal em tabelas simples
// e agrupadas, sem alterar o timestamp estruturado.
