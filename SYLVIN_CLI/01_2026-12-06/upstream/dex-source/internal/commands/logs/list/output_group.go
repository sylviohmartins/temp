package list

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"

	"dex/internal/core/output"
	"dex/internal/core/ui"
)

// groupKey identifica um conjunto de arquivos por servidor e raiz.
type groupKey struct{ server, root string }

// renderGroupedServersTable apresenta uma tabela por diretório raiz.
// Como os servidores de um ambiente compartilham a raiz, normalmente há
// uma única tabela: o diretório aparece acima, e só o servidor dentro dela.
// Raízes diferentes são separadas para nunca apresentar caminhos ambíguos.
func renderGroupedServersTable(w io.Writer, entries, checkedRoots []Entry, filters ...string) error {
	roots := make(map[string]bool)
	for _, entry := range checkedRoots {
		roots[entry.root] = true
	}

	for _, entry := range entries {
		roots[entry.root] = true
	}

	if len(roots) > 1 {
		var ordered []string
		for root := range roots {
			ordered = append(ordered, root)
		}

		sort.Strings(ordered)

		for _, root := range ordered {
			files := entriesForRoot(entries, root)
			consulted := entriesForRoot(checkedRoots, root)

			if err := renderGroupedServersTable(w, files, consulted, filters...); err != nil {
				return err
			}
		}

		return nil
	}

	return renderGroupedRoot(w, entries, checkedRoots, filters...)
}

// groupedEntries consolida arquivos e fontes consultadas em ordem determinística.
func groupedEntries(entries, checkedRoots []Entry) (map[groupKey][]Entry, map[groupKey]Entry, []groupKey) {
	groups := make(map[groupKey][]Entry)
	metadata := make(map[groupKey]Entry)

	for _, source := range checkedRoots {
		key := groupKey{source.Server, source.root}

		metadata[key] = source
		if _, exists := groups[key]; !exists {
			groups[key] = nil
		}
	}

	for _, entry := range sortedEntries(entries) {
		key := groupKey{entry.Server, entry.root}

		groups[key] = append(groups[key], entry)
		if _, exists := metadata[key]; !exists {
			metadata[key] = entry
		}
	}

	var keys []groupKey
	for key := range groups {
		keys = append(keys, key)
	}

	sort.Slice(keys, func(i, j int) bool {
		a, b := metadata[keys[i]], metadata[keys[j]]

		first, second := strings.ToLower(a.address), strings.ToLower(b.address)
		if first == "" {
			first = strings.ToLower(keys[i].server)
		}

		if second == "" {
			second = strings.ToLower(keys[j].server)
		}

		if first != second {
			return first < second
		}

		return keys[i].root < keys[j].root
	})

	return groups, metadata, keys
}

// renderGroupedRoot apresenta servidores que compartilham uma mesma raiz.
func renderGroupedRoot(destination io.Writer, entries, checkedRoots []Entry, filters ...string) error {
	groups, metadata, keys := groupedEntries(entries, checkedRoots)
	if len(groups) == 0 {
		return renderTable(destination, nil, filters...)
	}

	w := output.NewPrinter(destination)

	pathWidth := groupedPathWidth(entries)
	widths := []int{pathWidth, 12, 16}
	// Espaços internos de cada célula e duas separações verticais.
	innerWidth := pathWidth + 12 + 16 + 8
	indent := "    "

	border := func(left, middle, right string) {
		writeTableBorder(w, widths, left, middle, right)
	}
	cells := func(values []string) {
		writeTableCells(w, widths, values)
	}
	groupLine := func(label string) {
		clean := limitText(label, innerWidth-2)
		w.Println(indent + ui.Muted("│") + " " + clean +
			strings.Repeat(" ", innerWidth-utf8.RuneCountInString(clean)-1) + ui.Muted("│"))
	}

	renderGroupedHeader(w, indent, keys[0], metadata[keys[0]], filters)
	w.Println()
	border("┌", "┬", "┐")
	cells([]string{"ARQUIVO / CAMINHO", "TAMANHO", "MODIFICADO"})
	border("├", "┼", "┤")

	for i, key := range keys {
		if i > 0 {
			w.Println(indent + ui.Muted("├"+strings.Repeat("─", innerWidth)+"┤"))
		}

		renderGroupedServer(key, metadata[key], groups[key], groupLine, border, cells)
	}

	border("└", "┴", "┘")

	return w.Err()
}

func entriesForRoot(entries []Entry, root string) []Entry {
	var selected []Entry

	for _, entry := range entries {
		if entry.root == root {
			selected = append(selected, entry)
		}
	}

	return selected
}

func groupedPathWidth(entries []Entry) int {
	pathWidth := len("ARQUIVO / CAMINHO")

	for _, entry := range entries {
		size := utf8.RuneCountInString(relativeEntryPath(entry))
		if entry.Type == "diretório" {
			size++
		}

		if size > pathWidth {
			pathWidth = size
		}
	}

	return max(40, min(64, pathWidth))
}

func renderGroupedHeader(w *output.Printer, indent string, key groupKey, info Entry, filters []string) {
	w.Println()

	if environment := info.environment; environment != "" {
		w.Println(indent + ui.Muted(fmt.Sprintf("%-12s", "ambiente:")) + limitText(environment, 160))
	}

	if root := key.root; root != "" {
		w.Println(indent + ui.Muted(fmt.Sprintf("%-12s", "diretório:")) + limitText(root, 1024))
	}

	renderTableFilters(w, filters)
}

func renderGroupedServer(key groupKey, info Entry, entries []Entry, groupLine func(string), border func(string, string, string), cells func([]string)) {
	groupLine("servidor:  " + tableServerLabel(key, info))
	border("├", "┼", "┤")

	if len(entries) == 0 {
		groupLine("Nenhum arquivo corresponde aos filtros")
		return
	}

	for _, entry := range entries {
		cells(tableEntryCells(entry))
	}
}
