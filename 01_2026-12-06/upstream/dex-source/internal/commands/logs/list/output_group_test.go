package list

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestListGroupsServersInSingleTable(t *testing.T) {
	// Cenário: LOG-LIST-019 — Agrupa fontes sem revelar identificadores internos
	// Dado múltiplos servidores consultados na mesma raiz
	// Quando a tabela agrupada for renderizada
	// Então deve ordenar os grupos, manter cabeçalhos únicos e omitir IDs internos

	t.Setenv("NO_COLOR", "1")

	entries := []Entry{
		{Server: "dev-b", address: "192.0.2.20", kind: "ibm-was", environment: "development",
			root: "/var/log/app", Path: "/var/log/app/z.log", Type: "arquivo", Bytes: 2000},
		{Server: "dev-a", address: "192.0.2.10", kind: "ibm-was", environment: "development",
			root: "/var/log/app", Path: "/var/log/app/b.log", Type: "arquivo", Bytes: 1000},
		{Server: "dev-a", address: "192.0.2.10", kind: "ibm-was", environment: "development",
			root: "/var/log/app", Path: "/var/log/app/a.log", Type: "arquivo", Bytes: 100},
	}

	var capturedOutput bytes.Buffer
	if err := renderGroupedServersTable(&capturedOutput, entries, nil, "categoria:app"); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	for _, fragment := range []string{
		"ambiente:   development", "192.0.2.10 · WAS", "192.0.2.20 · WAS",
		"/var/log/app", "a.log", "b.log", "z.log",
	} {
		if !strings.Contains(got, fragment) {
			t.Errorf("saída sem %q:\n%s", fragment, got)
		}
	}

	assertGroupedListHeaders(t, got)

	if strings.Contains(got, "dev-a") || strings.Contains(got, "dev-b") {
		t.Fatalf("identificadores internos não devem aparecer na tabela: %s", got)
	}

	assertGroupedListOrdering(t, got)
}

func TestListGroupsIncludeEmptyServers(t *testing.T) {
	// Cenário: LOG-LIST-020 — Mantém servidores consultados sem correspondências
	// Dado servidores com e sem arquivos correspondentes aos filtros
	// Quando os resultados forem agrupados
	// Então deve exibir também os servidores vazios em ordem determinística

	t.Setenv("NO_COLOR", "1")

	checked := []Entry{
		{Server: "dev-a", address: "192.0.2.10", environment: "staging", root: "/var/log"},
		{Server: "dev-b", address: "192.0.2.20", environment: "staging", root: "/var/log"},
	}
	entries := []Entry{
		{Server: "dev-b", address: "192.0.2.20", environment: "staging", root: "/var/log",
			Path: "/var/log/error.log", Type: "arquivo", Bytes: 4096},
	}

	var capturedOutput bytes.Buffer
	if err := renderGroupedServersTable(&capturedOutput, entries, checked, "nome:error"); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	if strings.Count(got, "servidor:") != 2 || strings.Count(got, "ambiente:") != 1 ||
		strings.Count(got, "diretório:") != 1 ||
		!strings.Contains(got, "Nenhum arquivo corresponde aos filtros") ||
		!strings.Contains(got, "error.log") {
		t.Fatalf("todos os servidores consultados devem aparecer, inclusive sem arquivos: %s", got)
	}

	if strings.Index(got, "192.0.2.10") >= strings.Index(got, "192.0.2.20") {
		t.Fatalf("os grupos devem seguir a ordem dos endereços: %s", got)
	}
}

func TestListSeparatesTablesByRoot(t *testing.T) {
	// Cenário: LOG-LIST-021 — Separa tabelas por raiz consultada
	// Dado múltiplas raízes de logs e servidores
	// Quando as tabelas forem renderizadas
	// Então deve apresentar cada raiz fora de sua tabela correspondente

	t.Setenv("NO_COLOR", "1")

	entries := []Entry{
		{Server: "dev-01", address: "192.0.2.10", root: "/var/log",
			Path: "/var/log/a.log", Type: "arquivo", Bytes: 1000},
		{Server: "dev-02", address: "192.0.2.20", root: "/opt/logs",
			Path: "/opt/logs/b.log", Type: "arquivo", Bytes: 2000},
	}

	var capturedOutput bytes.Buffer
	if err := renderGroupedServersTable(&capturedOutput, entries, nil); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	if strings.Count(got, "diretório:") != 2 || strings.Count(got, "ARQUIVO / CAMINHO") != 2 {
		t.Fatalf("raízes diferentes precisam de tabelas distintas: %s", got)
	}

	for _, root := range []string{"/opt/logs", "/var/log"} {
		position := strings.Index(got, root)

		table := strings.Index(got[position:], "┌")
		if position < 0 || table < 0 {
			t.Fatalf("a raiz deve aparecer antes de sua própria tabela: %s", got)
		}
	}

	if strings.Contains(got, "│ diretório:") {
		t.Fatalf("nenhum grupo dentro das tabelas deve repetir diretório: %s", got)
	}
}

func TestListGroupsSortServersAndEmptyRoots(t *testing.T) {
	// Cenário: LOG-LIST-022 — Preserva raízes vazias durante a ordenação
	// Dado servidores com raízes consultadas sem arquivos
	// Quando os grupos forem classificados
	// Então deve conservar as raízes sem resultados e ordenar as identidades

	checked := []Entry{
		{Server: "b", address: "192.0.2.20", root: "/logs"},
		{Server: "a", address: "192.0.2.10", root: "/logs"},
	}

	groups, _, keys := groupedEntries([]Entry{{Server: "b", root: "/logs", Path: "/logs/app.log"}}, checked)
	if len(keys) != 2 || keys[0].server != "a" || keys[1].server != "b" {
		t.Fatalf("ordem inesperada: %+v", keys)
	}

	if len(groups[keys[0]]) != 0 || len(groups[keys[1]]) != 1 {
		t.Fatalf("raízes consultadas sem ocorrência não foram preservadas: %+v", groups)
	}
}

func TestListGroupsSameIPByDirectory(t *testing.T) {
	// Cenário: LOG-LIST-023 — Distingue raízes do mesmo servidor
	// Dado um host com o mesmo IP associado a duas raízes
	// Quando os grupos forem ordenados
	// Então deve usar o diretório como desempate sem perder a identidade da origem

	checked := []Entry{
		{Server: "app-01", address: "192.0.2.10", root: "/logs/z"},
		{Server: "app-01", address: "192.0.2.10", root: "/logs/a"},
	}

	_, metadata, keys := groupedEntries(nil, checked)
	if len(keys) != 2 || keys[0].root != "/logs/a" || keys[1].root != "/logs/z" {
		t.Fatalf("mesmo IP em duas raízes precisa usar desempate determinístico: %+v", keys)
	}

	for _, key := range keys {
		if metadata[key].Server != "app-01" {
			t.Fatalf("agrupamento não pode perder identidade de servidor: %+v", metadata)
		}
	}
}

func TestListGroupsPreserveServerWithoutRootMetadata(t *testing.T) {
	// Cenário: LOG-LIST-024 — Mantém identidade do servidor sem metadados de raiz
	// Dado um arquivo descoberto sem metadados completos da raiz consultada
	// Quando os resultados forem agrupados e exibidos
	// Então deve preservar a identidade do servidor e o nome do arquivo

	result := []Entry{{Server: "app-02", root: "/logs", Path: "/logs/a.log", Type: "arquivo", Bytes: 100}}

	groups, meta, keys := groupedEntries(result, nil)
	if len(keys) != 1 || len(groups[keys[0]]) != 1 ||
		meta[keys[0]].Server != "app-02" {
		t.Fatalf("arquivo descoberto sem metadados de raiz deve conservar identidade: %+v / %+v / %+v", groups, meta, keys)
	}

	// A apresentação deve aceitar o mesmo resultado sem depender da descoberta de raízes.
	var out bytes.Buffer
	if err := renderGroupedRoot(&out, result, nil); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), "app-02") || !strings.Contains(out.String(), "a.log") {
		t.Fatalf("resultado sem raiz consultada precisa continuar legível: %s", out.String())
	}
}

func TestListEmptyGroupsShowQueriedSources(t *testing.T) {
	// Cenário: Exibe origens consultadas mesmo quando não há resultados
	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer
	if err := renderGroupedServersTable(&capturedOutput, nil, []Entry{
		{Server: "server-1", address: "192.0.2.10", environment: "development", root: "/var/log"},
		{Server: "server-2", address: "192.0.2.11", environment: "development", root: "/var/log"},
	}, "período:últimos 7d"); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	if strings.Count(got, "Nenhum arquivo corresponde") != 2 ||
		strings.Count(got, "período:") != 1 ||
		strings.Count(got, "ARQUIVO / CAMINHO") != 1 {
		t.Fatalf("nenhum servidor deve desaparecer da tabela: %s", got)
	}
}

func TestListMultipleServersUseGroupedTable(t *testing.T) {
	// Cenário: Agrupa a listagem por servidor quando há várias origens
	t.Setenv("NO_COLOR", "1")

	result := Result{
		Status: "success", RemoteChecked: true, multiServer: true,
		Servers: 2, Files: 1, TotalBytes: 1500,
		checkedRoots: []Entry{
			{Server: "dev-01", address: "192.0.2.10", environment: "development", root: "/var/log/app"},
			{Server: "dev-02", address: "192.0.2.20", environment: "development", root: "/var/log/app"},
		},
		Entries: []Entry{{
			Server: "dev-01", address: "192.0.2.10", environment: "development",
			root: "/var/log/app", Path: "/var/log/app/SystemOut.log",
			Type: "arquivo", Bytes: 1500,
		}},
	}

	var capturedOutput bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&capturedOutput)

	if err := (&Options{Format: "table"}).output(cmd, result); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	if strings.Count(got, "ambiente:") != 1 || strings.Count(got, "ARQUIVO / CAMINHO") != 1 ||
		strings.Count(got, "servidor:") != 2 || strings.Count(got, "diretório:") != 1 ||
		!strings.Contains(got, "Nenhum arquivo corresponde") ||
		!strings.Contains(got, "Listagem concluída") {
		t.Fatalf("saída integrada deve conter uma tabela com dois servidores: %s", got)
	}
}

func TestListRejectsOutputFormatBeforeSources(t *testing.T) {
	// Cenário: Recusa formato de saída inválido antes de acessar origens
	opts := &Options{Format: "html", MaxResults: 10}
	if err := opts.validate(); err == nil || !strings.Contains(err.Error(), "--format") {
		t.Fatalf("formato desconhecido deve ser recusado sem iniciar consulta: %v", err)
	}
}

func TestListTableFitsReadableFilenames(t *testing.T) {
	// Cenário: Mantém nomes de arquivos legíveis na largura da tabela
	t.Setenv("NO_COLOR", "1")

	name := "SystemOut-rotacionado-20261121.log"
	entry := Entry{
		Server: "app-01", address: "192.0.2.10", root: "/logs",
		Path: "/logs/" + name, Type: "arquivo", Bytes: 1024,
	}

	var out bytes.Buffer
	if err := renderGroupedRoot(&out, []Entry{entry}, []Entry{{Server: "app-01", root: "/logs"}}); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), name) || !strings.Contains(out.String(), "1.0 KiB") {
		t.Fatalf("tabela deve preservar nome e tamanho sem truncamento desnecessário: %s", out.String())
	}
}

func TestListEmptyTableShowsNoResults(t *testing.T) {
	// Cenário: Informa ausência de resultados na tabela vazia
	t.Setenv("NO_COLOR", "1")

	var out bytes.Buffer
	if err := renderGroupedRoot(&out, nil, nil, "nome:ERROR"); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), "Nenhum arquivo ou diretório corresponde aos filtros") ||
		!strings.Contains(out.String(), "ERROR") {
		t.Fatalf("sem fontes, o terminal deve apresentar resultado vazio e filtros: %s", out.String())
	}
}

func assertGroupedListHeaders(t *testing.T, got string) {
	t.Helper()

	if strings.Count(got, "ambiente:") != 1 ||
		strings.Count(got, "categoria:") != 1 ||
		strings.Count(got, "ARQUIVO / CAMINHO") != 1 ||
		strings.Count(got, "┌") != 1 || strings.Count(got, "└") != 1 ||
		strings.Count(got, "diretório:") != 1 {
		t.Fatalf("os metadados e cabeçalhos devem ser exibidos uma só vez: %s", got)
	}
}

func assertGroupedListOrdering(t *testing.T, got string) {
	t.Helper()

	idxA, idxB := strings.Index(got, "192.0.2.10"), strings.Index(got, "192.0.2.20")
	if idxA < 0 || idxB <= idxA ||
		strings.Index(got, "a.log") > strings.Index(got, "b.log") ||
		strings.Index(got, "b.log") > idxB {
		t.Fatalf("servidores e arquivos devem estar ordenados por grupo: %s", got)
	}

	// A raiz aparece uma vez acima da tabela e nunca é repetida nos grupos.
	if strings.Index(got, "diretório:") > strings.Index(got, "┌") {
		t.Fatalf("a raiz deve aparecer antes da tabela: %s", got)
	}

	// Os arquivos exibidos não repetem o caminho absoluto.
	if strings.Contains(got, "/var/log/app/a.log") || strings.Contains(got, "/var/log/app/z.log") {
		t.Fatalf("arquivos devem usar caminho relativo à raiz: %s", got)
	}
}
