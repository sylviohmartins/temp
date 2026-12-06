package collect

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"dex/internal/providers/remote"
)

type sourceLister struct {
	entries map[string][]remote.Entry
	visited []string
}

func TestDiscoveryFiltersAuthorizedPaths(t *testing.T) {
	// Cenário: LOG-DISCOVER-001 — Conta resultados somente após aplicar filtros
	// Dada uma árvore remota com pastas autorizadas e arquivos descartados
	// Quando a descoberta aplicar filtros e limite de resultados
	// Então deve consultar apenas caminhos permitidos e contar correspondências reais

	source := &sourceLister{entries: map[string][]remote.Entry{
		"/logs": {
			{Name: "00-cache", Path: "/logs/00-cache", Directory: true},
			{Name: "00-link", Path: "/logs/00-link", Directory: true, Link: true},
			{Name: "app", Path: "/logs/app", Directory: true},
			{Name: "raiz.log", Path: "/logs/raiz.log", Size: 12},
		},
		"/logs/app": {
			{Name: "a.pid", Path: "/logs/app/a.pid"},
			{Name: "b.owner", Path: "/logs/app/b.owner"},
			{Name: "SystemOut.log", Path: "/logs/app/SystemOut.log", Size: 30},
			{Name: "SystemErr.log", Path: "/logs/app/SystemErr.log", Size: 40},
		},
	}}

	result, err := DiscoverMatching(context.Background(), source, DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: 2, MaxEntries: 2, Include: func(_ context.Context, entry remote.Entry) (bool, error) {
		return !entry.Directory && !entry.Link && strings.HasSuffix(entry.Name, ".log"), nil
	}, Descend: func(entry remote.Entry) bool { return entry.Name != "00-cache" }})
	if err != nil || !result.Truncated || len(result.Entries) != 2 ||
		result.Entries[0].Path != "/logs/raiz.log" || result.Entries[1].Path != "/logs/app/SystemErr.log" {
		t.Fatalf("filtro deve consumir limite apenas após correspondência e ignorar cache: %+v / %v", result, err)
	}

	if len(source.visited) != 2 || source.visited[0] != "/logs" || source.visited[1] != "/logs/app" {
		t.Fatalf("unexpected directories visited: %v", source.visited)
	}
}

func TestDiscoveryRejectsInvalidLimitsBeforeNetwork(t *testing.T) {
	// Cenário: LOG-DISCOVER-002 — Valida limite e profundidade antes de consultar a origem
	// Dada uma profundidade ou capacidade inválida
	// Quando a descoberta de arquivos for solicitada
	// Então deve rejeitar os parâmetros sem consultar a origem remota

	source := discoveryTestFixture()

	for _, tc := range []struct {
		name         string
		depth, limit int
		want         string
	}{
		// Cenário: Recusa profundidade negativa na descoberta
		{"profundidade negativa", -1, 20, "profundidade"},
		// Cenário: Recusa profundidade acima do limite na descoberta
		{"profundidade excessiva", 4, 20, "profundidade"},
		// Cenário: Recusa quantidade máxima de resultados zerada
		{"limite nulo", 1, 0, "limite"},
		// Cenário: Recusa quantidade máxima de resultados acima do limite
		{"limite excessivo", 1, 2001, "limite"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DiscoverMatching(context.Background(), source, DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: tc.depth, MaxEntries: tc.limit})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("pré-condição inválida não pode alcançar fonte remota: %v", err)
			}
		})
	}
}

func TestDiscoveryRejectsRootsOutsideInventory(t *testing.T) {
	// Cenário: LOG-DISCOVER-003 — Rejeita descoberta fora das raízes autorizadas
	// Dada uma raiz de logs definida no inventário
	// Quando a descoberta tentar usar um diretório externo
	// Então deve recusar a consulta fora do escopo

	source := discoveryTestFixture()

	_, err := DiscoverMatching(context.Background(), source, DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/outros", MaxDepth: 1, MaxEntries: 20})
	if err == nil || !strings.Contains(err.Error(), "fora das raízes autorizadas") {
		t.Fatalf("raiz fora do inventário deve ser rejeitada: %v", err)
	}
}

func TestDiscoveryCancellationDiscardsPartialResults(t *testing.T) {
	// Cenário: LOG-DISCOVER-004 — Respeita cancelamento antes da descoberta
	// Dado um contexto cancelado antes de listar os arquivos
	// Quando a descoberta for solicitada
	// Então deve preservar context.Canceled

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := DiscoverMatching(ctx, discoveryTestFixture(), DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: 1, MaxEntries: 20})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento deve preservar erro original: %v", err)
	}
}

func TestDiscoveryPropagatesListingErrors(t *testing.T) {
	// Cenário: LOG-DISCOVER-005 — Propaga falha ao listar subdiretório remoto
	// Dada uma árvore remota cujo subdiretório não pode ser listado
	// Quando a descoberta percorrer esse caminho
	// Então deve devolver o erro de listagem sem apresentar sucesso

	source := discoveryTestFixture()
	delete(source.listings, "/logs/app")

	_, err := DiscoverMatching(context.Background(), source, DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: 1, MaxEntries: 20})
	if err == nil || !strings.Contains(err.Error(), "falha ao listar diretório /logs/app") {
		t.Fatalf("falha em subdiretório deve interromper descoberta: %v", err)
	}
}

func TestDiscoveryRejectsUnsafeRemoteNames(t *testing.T) {
	// Cenário: LOG-DISCOVER-006 — Ignora metadados remotos que escapam da raiz
	// Dada uma listagem com nomes maliciosos e caminhos externos
	// Quando os candidatos forem descobertos
	// Então deve aceitar somente entradas contidas na raiz autorizada

	source := &failingDownloadSource{fakeRemote: newLogFixture()}
	source.listings["/logs"] = []remote.Entry{
		{Name: "../fora", Path: "/logs/../fora", Size: 20},
		{Name: "arquivo-externo.log", Path: "/etc/shadow", Size: 20},
		{Name: "SystemOut.log", Path: "/logs/SystemOut.log", Size: 20},
	}

	result, err := DiscoverMatching(context.Background(), source, DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: 0, MaxEntries: 100})
	if err != nil || len(result.Entries) != 1 ||
		result.Entries[0].Path != "/logs/SystemOut.log" ||
		result.Truncated || source.listCalls != 1 {
		t.Fatalf("metadados remotos não confiáveis não podem escapar da raiz: %+v / %v / consultas=%d", result, err, source.listCalls)
	}
}

func TestDiscoverySkipsDuplicateDirectories(t *testing.T) {
	// Cenário: LOG-DISCOVER-007 — Evita visitar duas vezes o mesmo diretório remoto
	// Dada uma listagem remota com entradas duplicadas de diretório
	// Quando a descoberta percorrer a árvore
	// Então deve consultar a pasta e registrar seus arquivos apenas uma vez

	source := &failingDownloadSource{fakeRemote: newLogFixture()}
	source.listings["/logs"] = []remote.Entry{
		{Name: "jvm", Path: "/logs/jvm", Directory: true},
		{Name: "jvm", Path: "/logs/jvm", Directory: true},
	}
	source.listings["/logs/jvm"] = []remote.Entry{{
		Name: "SystemOut.log", Path: "/logs/jvm/SystemOut.log", Size: 100,
	}}

	result, err := DiscoverMatching(context.Background(), source, DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: 2, MaxEntries: 100})
	if err != nil || source.listCalls != 2 {
		t.Fatalf("duplicidade de metadados não pode consultar mesma pasta duas vezes: %+v / %v / chamadas=%d", result, err, source.listCalls)
	}

	count := 0

	for _, entry := range result.Entries {
		if entry.Path == "/logs/jvm/SystemOut.log" {
			count++
		}
	}

	if count != 1 {
		t.Fatalf("arquivo dentro do diretório repetido deve ser descoberto uma única vez: %+v", result.Entries)
	}
}

func TestDiscoveryRespectsDepthLimit(t *testing.T) {
	// Cenário: LOG-DISCOVER-008 — Respeita a política de descida nas pastas
	// Dado um diretório remoto cuja descida foi negada pelo filtro
	// Quando a descoberta examinar os subdiretórios
	// Então não deve consultar a pasta proibida

	source := &failingDownloadSource{fakeRemote: newLogFixture()}
	source.listings["/logs"] = []remote.Entry{{
		Name: "jvm", Path: "/logs/jvm", Directory: true,
	}}
	called := 0

	result, err := DiscoverMatching(context.Background(), source, DiscoveryOptions{
		Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: 2, MaxEntries: 100,
		Include: func(_ context.Context, entry remote.Entry) (bool, error) {
			called++
			return !entry.Directory, nil
		},
		Descend: func(entry remote.Entry) bool { return false },
	})
	if err != nil || len(result.Entries) != 0 || source.listCalls != 1 || called != 1 {
		t.Fatalf("pasta desautorizada pelo predicado não pode ser lida: %+v / %v / consultas=%d", result, err, source.listCalls)
	}
}

func TestDiscoveryStopsAfterCancellation(t *testing.T) {
	// Cenário: LOG-DISCOVER-009 — Não consulta próxima pasta após cancelamento
	// Dado um cancelamento disparado depois da primeira listagem
	// Quando a descoberta tentar continuar
	// Então deve devolver context.Canceled sem consultar a próxima pasta

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	source := &failingDownloadSource{fakeRemote: newLogFixture()}
	source.listings["/logs"] = []remote.Entry{{Name: "jvm", Path: "/logs/jvm", Directory: true}}
	source.onList = func(call int, entries []remote.Entry) ([]remote.Entry, error) {
		if call == 1 {
			cancel()
		}

		return entries, nil
	}

	_, err := DiscoverMatching(ctx, source, DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: 2, MaxEntries: 100})
	if !errors.Is(err, context.Canceled) || source.listCalls != 1 {
		t.Fatalf("cancelamento entre listagens deve impedir consulta posterior: %v / %d", err, source.listCalls)
	}
}

func TestDiscoveryPropagatesFileValidationFailure(t *testing.T) {
	// Cenário: LOG-DISCOVER-010 — Descarta candidatos após falha de verificação remota
	// Dado um arquivo remoto que falha na validação de segurança
	// Quando a descoberta avaliar os candidatos
	// Então deve propagar a causa e não devolver entradas parciais

	source := &failingDownloadSource{fakeRemote: newLogFixture()}
	source.listings["/logs"] = []remote.Entry{{Name: "SystemOut.log", Path: "/logs/SystemOut.log", Size: 20}}
	cause := errors.New("verificação de segurança da origem falhou")

	result, err := DiscoverMatching(context.Background(), source, DiscoveryOptions{
		Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: 0, MaxEntries: 100,
		Include: func(context.Context, remote.Entry) (bool, error) { return false, cause },
	})
	if !errors.Is(err, cause) || len(result.Entries) != 0 ||
		!strings.Contains(err.Error(), "falha ao verificar arquivo") {
		t.Fatalf("erro de verificação deve cancelar a descoberta sem publicar candidatos: %+v / %v", result, err)
	}
}

func TestDiscoverHonorsEntryCapAndBlocksTraversal(t *testing.T) {
	// Cenário: LOG-DISCOVER-011 — Limita resultados sem permitir travessia de diretórios
	// Dada uma árvore de logs maior que o máximo autorizado
	// Quando a descoberta aplicar limite e raiz
	// Então deve informar truncamento e manter o resultado dentro da raiz

	f := newLogFixture()

	result, err := DiscoverMatching(context.Background(), f, DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: 1, MaxEntries: 1})
	if err != nil || !result.Truncated || len(result.Entries) != 1 {
		t.Fatalf("unexpected cap: %+v %v", result, err)
	}

	if _, err := DiscoverMatching(context.Background(), f, DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/etc", MaxDepth: 0, MaxEntries: 20}); err == nil {
		t.Fatal("escaped allowed root")
	}
}

func TestDiscoveryPreservesStableOrdering(t *testing.T) {
	// Cenário: Mantém ordenação estável dos arquivos descobertos
	source := discoveryTestFixture()

	result, err := DiscoverMatching(context.Background(), source, DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: 1, MaxEntries: 20})
	if err != nil || result.Truncated || result.Directory != "/logs" || len(result.Entries) != 7 {
		t.Fatalf("descoberta deve percorrer somente raiz e um nível de subpastas, sem links: %+v / %v", result, err)
	}

	var got []string
	for _, entry := range result.Entries {
		got = append(got, entry.Path)
	}

	want := []string{"/logs/app", "/logs/atalho", "/logs/cache", "/logs/raiz.log",
		"/logs/app/SystemErr.log", "/logs/app/SystemOut.log", "/logs/cache/cache.log"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("descoberta deve preservar ordem determinística: %v", got)
	}
}

func TestDiscoveryNoMatchesAreNotTruncated(t *testing.T) {
	// Cenário: Não marca descoberta vazia como truncada
	client := &sourceLister{entries: map[string][]remote.Entry{
		"/logs": {{Name: "pid", Path: "/logs/pid"}},
	}}

	got, err := DiscoverMatching(context.Background(), client, DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: 0, MaxEntries: 1, Include: func(_ context.Context, entry remote.Entry) (bool, error) {
		return (func(e remote.Entry) bool { return strings.HasSuffix(e.Name, ".log") })(entry), nil
	}})
	if err != nil {
		t.Fatal(err)
	}

	if got.Truncated || len(got.Entries) != 0 {
		t.Fatalf("sem logs, não há motivo para truncar: %+v", got)
	}
}

func TestDiscoverListsRealWebSphereStructureWithoutFollowingLinks(t *testing.T) {
	// Cenário: Descobre estrutura WebSphere sem seguir links simbólicos
	f := newLogFixture()

	result, err := DiscoverMatching(context.Background(), f, DiscoveryOptions{Roots: []string{"/logs"}, Directory: "/logs", MaxDepth: 1, MaxEntries: 100})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Entries) != 3 {
		t.Fatalf("expected 3 entries, got %+v", result.Entries)
	}

	if result.Truncated {
		t.Fatal("unexpected truncation")
	}
}

func TestFilterByModificationDoesNotPretendToFilterLogLines(t *testing.T) {
	// Cenário: Não apresenta filtro por modificação como filtro de linhas do log
	entries := []remote.Entry{{Name: "old", Modified: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)}, {Name: "new", Modified: time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)}}

	filtered := FilterModified(entries, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Time{})
	if len(filtered) != 1 || filtered[0].Name != "new" {
		t.Fatalf("unexpected modified filter %+v", filtered)
	}
}

func discoveryTestFixture() *fakeRemote {
	return &fakeRemote{files: map[string][]byte{}, listings: map[string][]remote.Entry{
		"/logs": {
			{Name: "app", Path: "/logs/app", Directory: true},
			{Name: "cache", Path: "/logs/cache", Directory: true},
			{Name: "atalho", Path: "/logs/atalho", Directory: true, Link: true},
			{Name: "raiz.log", Path: "/logs/raiz.log", Size: 12},
		},
		"/logs/app": {
			{Name: "SystemOut.log", Path: "/logs/app/SystemOut.log", Size: 30},
			{Name: "SystemErr.log", Path: "/logs/app/SystemErr.log", Size: 40},
		},
		"/logs/cache": {
			{Name: "cache.log", Path: "/logs/cache/cache.log", Size: 50},
		},
	}}
}

func (f *sourceLister) List(_ context.Context, name string) ([]remote.Entry, error) {
	f.visited = append(f.visited, name)

	entries, ok := f.entries[name]
	if !ok {
		return nil, errors.New("diretório não encontrado")
	}

	return entries, nil
}
func (*sourceLister) Open(context.Context, string, int64) (io.ReadCloser, error) {
	return nil, errors.New("a listagem não deve abrir arquivos")
}
func (*sourceLister) Close() error { return nil }
