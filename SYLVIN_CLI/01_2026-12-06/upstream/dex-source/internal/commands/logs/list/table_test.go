package list

import (
	"bytes"
	"strings"
	"testing"
)

func TestListEmptyTableShowsFiltersWithoutSources(t *testing.T) {
	// Cenário: LOG-LIST-102 — Não inventa servidor ou arquivos na tabela vazia
	// Dado uma listagem sem fontes e com filtro informado
	// Quando a tabela for apresentada
	// Então deve explicar a ausência de resultados sem atribuir servidor fictício

	t.Setenv("NO_COLOR", "1")

	var output bytes.Buffer
	if err := renderTable(&output, nil, "nome:erro", "filtro-sem-separador"); err != nil {
		t.Fatal(err)
	}

	result := output.String()
	if !strings.Contains(result, "nome:") ||
		!strings.Contains(result, "erro") ||
		!strings.Contains(result, "Nenhum arquivo ou diretório corresponde aos filtros") ||
		strings.Contains(result, "filtro-sem-separador") ||
		strings.Contains(result, "servidor:") {
		t.Fatalf("consulta sem ocorrências não pode apresentar linhas fictícias: %s", result)
	}
}

func TestListTableShowsLongNamesAndEntryTypes(t *testing.T) {
	// Cenário: Exibe nomes longos e tipos de entrada na tabela
	t.Setenv("NO_COLOR", "1")

	const root = "/var/log/servidor"

	longName := strings.Repeat("arquivo-de-diagnostico-", 5) + "SystemOut.log"
	entries := []Entry{
		{
			Server: "servidor-01", address: "192.0.2.10", root: root,
			Path: root + "/" + longName, Type: "arquivo", Bytes: 2 << 20,
			Modified: "2026-11-19T10:30:00Z",
		},
		{
			Server: "servidor-01", address: "192.0.2.10", root: root,
			Path: root + "/arquivo-atual.log", Type: "link",
		},
		{
			Server: "servidor-01", address: "192.0.2.10", root: root,
			Path: root + "/jvm", Type: "diretório",
		},
	}

	var output bytes.Buffer
	if err := renderTable(&output, entries, "nome:SystemOut", "período:últimos 7d"); err != nil {
		t.Fatal(err)
	}

	got := output.String()
	for _, expected := range []string{
		"arquivo-atual.log ↗", "jvm/", "2.0 MiB", "…",
		"nome:", "SystemOut", "período:", "últimos 7d",
	} {
		if !strings.Contains(got, expected) {
			t.Fatalf("tabela deve preservar metadados de arquivos longos sem omitir %q: %s", expected, got)
		}
	}

	if strings.Contains(got, longName) ||
		strings.Contains(got, root+"/"+longName) ||
		strings.Count(got, "ARQUIVO / CAMINHO") != 1 {
		t.Fatalf("caminho longo precisa ser limitado à coluna, com somente um cabeçalho: %s", got)
	}

	if entries[0].Path != root+"/"+longName {
		t.Fatal("a apresentação não pode modificar os caminhos usados em transferências")
	}
}
