package service

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func TestSearchPlainTextAndInvalidBytes(t *testing.T) {
	// Cenário: LOG-SEARCH-005 — Conta correspondências sem expor bytes UTF-8 inválidos
	// Dado um log com duas correspondências e bytes inválidos
	// Quando a pesquisa textual for executada
	// Então deve retornar duas correspondências
	// E não deve reproduzir o byte inválido no texto do resultado

	dir := t.TempDir()

	content := append([]byte("info ready\nerror id=31764866876\n"), 0xff, 0xfe)

	content = append(content, []byte(" error id=31764866876\n")...)
	if err := os.WriteFile(filepath.Join(dir, "app.log"), content, 0600); err != nil {
		t.Fatal(err)
	}

	matches := []Match{}

	result, err := Search(context.Background(), Options{Path: dir, Query: "31764866876", MaxResults: 100}, func(m Match) error { matches = append(matches, m); return nil })
	if err != nil {
		t.Fatal(err)
	}

	if result.Matches != 2 || len(matches) != 2 {
		t.Fatalf("expected 2 matches, got %+v", result)
	}

	if strings.Contains(matches[1].Text, "\xff") {
		t.Fatal("invalid UTF8 byte leaked")
	}
}
func TestSearchGzipAndRegex(t *testing.T) {
	// Cenário: LOG-SEARCH-006 — Pesquisa arquivo gzip por regex respeitando limite
	// Dado um log gzip com linhas que correspondem à expressão
	// Quando a busca regex com limite de um resultado for executada
	// Então deve retornar uma correspondência e indicar o limite atingido

	path := filepath.Join(t.TempDir(), "app.log.gz")

	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	z := gzip.NewWriter(f)

	_, err = z.Write([]byte("WARN count=45\nerror count=46\n"))
	if err := errors.Join(err, z.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}

	result, err := Search(context.Background(), Options{Path: path, Query: "count=[0-9]+", Regex: true, IgnoreCase: true, MaxResults: 1}, func(Match) error { return nil })
	if err != nil {
		t.Fatal(err)
	}

	if !result.Limited || result.Matches != 1 {
		t.Fatalf("unexpected result %+v", result)
	}
}
func TestSearchRejectsSymlink(t *testing.T) {
	// Cenário: LOG-SEARCH-019 — Rejeita link simbólico como arquivo de pesquisa
	// Dado um link simbólico para um arquivo de log existente
	// Quando o serviço de pesquisa receber o caminho do link
	// Então deve rejeitar a origem com erro

	dir := t.TempDir()

	target := filepath.Join(dir, "a.log")
	if err := os.WriteFile(target, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}

	_, err := Search(context.Background(), Options{Path: link, Query: "secret", MaxResults: 10}, func(Match) error { return nil })
	if err == nil {
		t.Fatal("expected symlink rejection")
	}
}

func TestSearchSkipsFIFOAndSpecialFiles(t *testing.T) {
	// Cenário: LOG-SEARCH-020 — Recusa FIFO sem tratá-lo como arquivo regular
	// Dado um named pipe no caminho do log
	// Quando a pesquisa tentar ler essa origem
	// Então deve rejeitar o tipo de arquivo e não emitir ocorrências
	// E não deve contabilizar o pipe como arquivo processado nem alterar seu tipo

	fifo := filepath.Join(t.TempDir(), "fluxo-pendente.log")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Skipf("sistema não oferece named pipes para testar arquivos especiais: %v", err)
	}

	hits := 0

	result, err := Search(context.Background(),
		Options{Path: fifo, Query: "ERROR", MaxResults: 20},
		func(Match) error { hits++; return nil })
	if err == nil || !strings.Contains(err.Error(), "arquivo comum ou um diretório") ||
		hits != 0 || result.Files != 0 || result.Matches != 0 {
		t.Fatalf("FIFO não pode bloquear scanner nem ser contado como arquivo lido: %+v / %v", result, err)
	}

	stat, err := os.Lstat(fifo)
	if err != nil || stat.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("busca não pode alterar o tipo do arquivo: %v / %v", stat, err)
	}
}

func TestSearchRejectsSymlinkAncestor(t *testing.T) {
	// Cenário: LOG-SEARCH-011 — Rejeita caminhos com ancestrais simbólicos
	// Dado um link simbólico para pasta com log protegido
	// Quando a busca for solicitada pelo link ou por um arquivo dentro dele
	// Então deve rejeitar os caminhos simbólicos
	// E não deve entregar conteúdo ao consumidor

	base := t.TempDir()

	folder := filepath.Join(base, "logs")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(folder, "protegido.log"), []byte("ERROR segredo\n"), 0600); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(base, "atalho")
	if err := os.Symlink(folder, link); err != nil {
		t.Skipf("symlink indisponível: %v", err)
	}

	for _, filename := range []string{filepath.Join(link, "protegido.log"), link} {
		_, err := Search(context.Background(), Options{Path: filename, Query: "segredo", MaxResults: 10}, func(Match) error {
			t.Fatal("links simbólicos não podem disponibilizar dados")
			return nil
		})
		if err == nil || !strings.Contains(err.Error(), "simbólico") {
			t.Fatalf("caminho simbólico não pode ser pesquisado: %s / %v", filename, err)
		}
	}
}

func TestSearchDirectorySkipsLinksAndNonRegularFiles(t *testing.T) {
	// Cenário: LOG-SEARCH-021 — Ignora links internos sem duplicar resultados
	// Dado um diretório com um arquivo de log e um link que aponta para ele
	// Quando a pesquisa varrer o diretório
	// Então deve contar somente o arquivo regular
	// E deve emitir a ocorrência uma única vez

	dir := t.TempDir()

	original := filepath.Join(dir, "ok.log")
	if err := os.WriteFile(original, []byte("ERROR autorizado\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(original, filepath.Join(dir, "atalho.log")); err != nil {
		t.Skipf("symlink indisponível: %v", err)
	}

	matches := 0

	got, err := Search(context.Background(), Options{Path: dir, Query: "ERROR", MaxResults: 10}, func(Match) error { matches++; return nil })
	if err != nil || got.Files != 1 || got.Matches != 1 || matches != 1 {
		t.Fatalf("link interno não pode duplicar dados de logs: %+v / %v", got, err)
	}
}

func TestSearchCorruptGzipReturnsError(t *testing.T) {
	// Cenário: LOG-SEARCH-009 — Informa falha de formato em arquivo gzip inválido
	// Dado um arquivo com extensão gzip e conteúdo corrompido
	// Quando a pesquisa desse arquivo for executada
	// Então deve retornar erro contendo o caminho da origem
	// E não deve contabilizar o arquivo como pesquisado com sucesso

	filename := createSearchLog(t, "corrompido.log.gz", "não é um gzip válido")

	got, err := Search(context.Background(), Options{Path: filename, Query: "ERROR", MaxResults: 10}, func(Match) error { return nil })
	if err == nil || !strings.Contains(err.Error(), filename) || got.Files != 0 {
		t.Fatalf("gzip inválido deve falhar indicando arquivo: %+v / %v", got, err)
	}
}

func TestSearchOutputFailurePreservesEarlierMatches(t *testing.T) {
	// Cenário: LOG-SEARCH-022 — Propaga erro do consumidor durante a emissão
	// Dado um arquivo com duas ocorrências e um consumidor que falha na segunda
	// Quando o serviço entregar os resultados
	// Então deve preservar a causa da falha
	// E deve contabilizar as ocorrências já encontradas sem marcar limite artificial

	filename := createSearchLog(t, "aplicacao.log", "ERROR primeiro\nERROR segundo\n")
	failure := errors.New("consumidor da pesquisa indisponível")
	calls := 0

	result, err := Search(context.Background(), Options{Path: filename, Query: "ERROR", MaxResults: 10}, func(Match) error {
		calls++
		if calls == 2 {
			return failure
		}

		return nil
	})
	if !errors.Is(err, failure) || calls != 2 || result.Files != 1 || result.Matches != 2 || result.Limited {
		t.Fatalf("erro do emissor deve ser propagado sem alegar conclusão: %+v / %v", result, err)
	}
}

func TestSearchCancellationOmitsCompletion(t *testing.T) {
	// Cenário: LOG-SEARCH-007 — Não emite resultados quando o contexto já está cancelado
	// Dado um log com múltiplas linhas e um contexto cancelado
	// Quando a busca for iniciada
	// Então deve devolver o erro de cancelamento
	// E não deve emitir correspondências nem acionar o consumidor de resultados

	filename := createSearchLog(t, "aplicacao.log", strings.Repeat("2026-11-19 INFO heartbeat\n", 400))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := Search(ctx, Options{Path: filename, Query: "heartbeat", MaxResults: 1000}, func(Match) error {
		t.Fatal("contexto cancelado não pode emitir logs")
		return nil
	})
	if !errors.Is(err, context.Canceled) || result.Matches != 0 {
		t.Fatalf("cancelamento deve impedir leitura efetiva: %+v / %v", result, err)
	}
}

func TestSearchCancellationStopsLongScan(t *testing.T) {
	// Cenário: LOG-SEARCH-023 — Respeita cancelamento após emitir primeira ocorrência
	// Dado um arquivo longo e um consumidor que cancela o contexto na primeira ocorrência
	// Quando a varredura prosseguir após a emissão
	// Então deve retornar context.Canceled
	// E não deve contabilizar ocorrências adicionais

	filename := createSearchLog(t, "aplicacao.log", strings.Repeat("INFO sem correspondencia\n", 300)+"ERROR interromper\n"+strings.Repeat("INFO texto\n", 300))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	result, err := Search(ctx, Options{Path: filename, Query: "ERROR", MaxResults: 100}, func(Match) error {
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) || result.Matches != 1 {
		t.Fatalf("cancelamento no meio do fluxo deve interromper proxima verificação: %+v / %v", result, err)
	}
}

func TestSearchRejectsOversizedLineWithLimit(t *testing.T) {
	// Cenário: LOG-SEARCH-024 — Rejeita linha de log acima do tamanho permitido
	// Dado um arquivo com linha maior que maxLineBytes
	// Quando a pesquisa tentar analisá-la
	// Então deve retornar erro de linha muito longa
	// E deve reconhecer que um arquivo foi aberto para inspeção

	filename := createSearchLog(t, "linha-invalida.log", strings.Repeat("X", maxLineBytes+1)+"\n")

	result, err := Search(context.Background(), Options{Path: filename, Query: "ERROR", MaxResults: 10}, func(Match) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "linha muito longa") || result.Files != 1 {
		t.Fatalf("linha acima do limite deve indicar erro sem carregar arquivo inteiro: %+v / %v", result, err)
	}
}

func TestSearchGlobalLimitStopsAcrossFiles(t *testing.T) {
	// Cenário: LOG-SEARCH-008 — Aplica limite global entre vários arquivos
	// Dados três logs com ocorrências e limite global de três resultados
	// Quando a busca por diretório for executada
	// Então deve emitir exatamente três correspondências
	// E deve contabilizar apenas dois arquivos pesquisados e indicar o limite

	dir := t.TempDir()
	for _, name := range []string{"a.log", "b.log", "c.log"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("ERROR um\nERROR dois\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	calls := 0

	result, err := Search(context.Background(), Options{Path: dir, Query: "ERROR", MaxResults: 3}, func(Match) error {
		calls++
		return nil
	})
	if err != nil || !result.Limited || result.Matches != 3 || result.Files != 2 || calls != 3 {
		t.Fatalf("limite de ocorrências deve valer para a operação inteira: %+v / %v", result, err)
	}
}

// Mesmo depois de emitir correspondências válidas, uma pasta posterior sem
// permissão deve marcar a pesquisa como incompleta em vez de concluir sucesso.
func TestSearchPartialResultsDoNotHideInaccessibleDirectory(t *testing.T) {
	// Cenário: LOG-SEARCH-010 — Preserva resultados parciais diante de pasta inacessível
	// Dado um diretório com correspondência inicial e uma pasta posterior sem permissão
	// Quando a busca for executada com permissões POSIX restritas
	// Então deve preservar a ocorrência já emitida
	// E deve propagar o erro de acesso em vez de informar sucesso

	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		t.Skip("teste exige permissões POSIX de usuário não privilegiado")
	}

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a-log.log"), []byte("ERROR falha validada\n"), 0600); err != nil {
		t.Fatal(err)
	}

	inaccessible := filepath.Join(root, "z-protegido")
	if err := os.Mkdir(inaccessible, 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(inaccessible, "log.log"), []byte("ERROR oculto\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(inaccessible, 0000); err != nil {
		t.Skipf("não foi possível revogar o acesso: %v", err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(inaccessible, 0700); err != nil {
			t.Error(err)
		}
	})

	matches := 0

	result, err := Search(context.Background(), Options{
		Path: root, Query: "ERROR", MaxResults: 10,
	}, func(Match) error {
		matches++
		return nil
	})
	if !errors.Is(err, os.ErrPermission) || matches != 1 || result.Matches != 1 {
		t.Fatalf("resultados parciais devem acompanhar erro claro, nunca sucesso: %+v / %v / emitidos=%d", result, err, matches)
	}
}

// Uma pesquisa por diretório não pode ignorar silenciosamente uma pasta de
// logs cuja leitura foi revogada: o resultado seria parcial e enganoso.
func TestSearchDeniedSubdirectoryPropagates(t *testing.T) {
	// Cenário: LOG-SEARCH-025 — Propaga permissão negada em subdiretório de logs
	// Dado um diretório de logs com subpasta sem permissão de acesso
	// Quando a busca percorrer a estrutura
	// Então deve propagar os.ErrPermission
	// E não deve emitir ocorrências da pasta bloqueada

	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		t.Skip("teste exige permissões POSIX de usuário não privilegiado")
	}

	root := t.TempDir()

	child := filepath.Join(root, "logs-protegidos")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(child, "SystemOut.log"), []byte("ERROR incidente\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(child, 0000); err != nil {
		t.Skipf("não foi possível revogar o acesso: %v", err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(child, 0700); err != nil {
			t.Error(err)
		}
	})

	emitted := 0

	result, err := Search(context.Background(), Options{
		Path: root, Query: "ERROR", MaxResults: 10,
	}, func(Match) error {
		emitted++
		return nil
	})
	if !errors.Is(err, os.ErrPermission) || emitted != 0 || result.Matches != 0 {
		t.Fatalf("a pesquisa precisa informar que há logs inacessíveis, sem inventar resultado completo: %+v / %v", result, err)
	}
}
func TestSearchRequiresPositiveLimit(t *testing.T) {
	// Cenário: Exige limite positivo de resultados para a busca
	_, err := Search(context.Background(), Options{Path: ".", Query: "x"}, func(Match) error { return nil })
	if err == nil {
		t.Fatal("expected limit validation")
	}
}

func TestSearchRejectsInvalidOptionsBeforeDisk(t *testing.T) {
	for _, tc := range []struct {
		name    string
		opts    Options
		message string
	}{
		// Cenário: Recusa caminho em branco antes de consultar disco
		{"caminho ausente", Options{Path: " ", Query: "error", MaxResults: 10}, "--path"},
		// Cenário: Recusa expressão de pesquisa vazia
		{"expressao vazia", Options{Path: "arquivo-ausente", Query: "", MaxResults: 10}, "--query"},
		// Cenário: Recusa limite de resultados igual a zero
		{"limite zero", Options{Path: "arquivo-ausente", Query: "error", MaxResults: 0}, "--max-results"},
		// Cenário: Recusa limite acima do máximo de resultados
		{"limite excessivo", Options{Path: "arquivo-ausente", Query: "error", MaxResults: 100001}, "--max-results"},
		// Cenário: Recusa expressão regular malformada antes da pesquisa
		{"regex malformada", Options{Path: "arquivo-ausente", Query: "[", Regex: true, MaxResults: 10}, "error parsing regexp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Search(context.Background(), tc.opts, func(Match) error {
				t.Fatal("parâmetros inválidos não podem chegar ao emissor")
				return nil
			})
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("entrada inválida deve falhar sem pesquisa: %v", err)
			}
		})
	}
}

func TestSearchMissingFilePreservesCause(t *testing.T) {
	// Cenário: Preserva a causa de erro quando o arquivo está ausente
	path := filepath.Join(t.TempDir(), "ausente.log")

	_, err := Search(context.Background(), Options{Path: path, Query: "ERROR", MaxResults: 10}, func(Match) error { return nil })
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("arquivo inexistente deve propagar os.ErrNotExist: %v", err)
	}
}

func TestSearchRemovedFilePreservesError(t *testing.T) {
	// Cenário: Propaga erro quando o arquivo desaparece durante a busca
	name := filepath.Join(t.TempDir(), "rotacionado.log")
	s := scanner{ctx: context.Background()}

	err := s.file(name)
	if !errors.Is(err, os.ErrNotExist) || s.result.Files != 0 {
		t.Fatalf("log rotacionado antes de abrir não pode ser considerado consultado: %+v / %v", s.result, err)
	}
}

func TestSearchLateCancellationStopsProcessing(t *testing.T) {
	// Cenário: Interrompe processamento após cancelamento tardio
	var body strings.Builder
	body.WriteString("ERROR primeira falha\n")

	for i := 1; i < 600; i++ {
		body.WriteString("INFO nada a investigar\n")
	}

	filename := filepath.Join(t.TempDir(), "sistema.log")
	if err := os.WriteFile(filename, []byte(body.String()), 0600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	matches := 0

	got, err := Search(ctx, Options{Path: filename, Query: "ERROR", MaxResults: 100}, func(Match) error {
		matches++

		cancel()

		return nil
	})
	if !errors.Is(err, context.Canceled) || matches != 1 || got.Matches != 1 || got.Files != 1 {
		t.Fatalf("cancelamento entre inspeções periódicas deve parar no mesmo arquivo: %+v / %v", got, err)
	}
}

func TestSearchDoesNotIgnoreSubdirectoryPermissionError(t *testing.T) {
	// Cenário: Propaga falha de permissão ao percorrer subdiretório
	if os.Geteuid() == 0 {
		t.Skip("root pode ignorar permissões POSIX de diretórios")
	}

	root := t.TempDir()

	blocked := filepath.Join(root, "protegido")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(blocked, "sistema.log"), []byte("ERROR secreto\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(blocked, 0000); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(blocked, 0700); err != nil {
			t.Error(err)
		}
	})

	emitted := 0

	_, err := Search(context.Background(), Options{Path: root, Query: "ERROR", MaxResults: 100}, func(Match) error { emitted++; return nil })
	if !errors.Is(err, os.ErrPermission) || emitted != 0 {
		t.Fatalf("subpasta sem acesso deve interromper varredura e não expor dados: %v / %d", err, emitted)
	}
}

func TestSearchRejectsUnresolvableAncestor(t *testing.T) {
	// Cenário: Preserva falha de resolução de ancestral ainda acessível por descritor
	if runtime.GOOS != "linux" {
		t.Skip("teste utiliza descritores de diretórios do procfs")
	}

	dir := filepath.Join(t.TempDir(), "rotated")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}

	handle, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := handle.Close(); err != nil {
			t.Error(err)
		}
	})
	// O descritor mantém o diretório acessível ao kernel após sua remoção,
	// mas o caminho nominal retornado pelo procfs deixa de existir.
	descriptor := fmt.Sprintf("/proc/self/fd/%d/.", handle.Fd())
	if _, err := os.Lstat(descriptor); err != nil {
		t.Skipf("procfs indisponível: %v", err)
	}

	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}

	info, err := os.Lstat(descriptor)
	if err != nil || !info.IsDir() {
		t.Fatalf("descritor deve preservar acesso ao diretório removido: %v / %v", info, err)
	}

	_, cause := filepath.EvalSymlinks(descriptor)
	if !errors.Is(cause, os.ErrNotExist) {
		t.Fatalf("resolução nominal deve falhar após remoção: %v", cause)
	}

	result, err := Search(context.Background(), Options{Path: descriptor, Query: "ERROR", MaxResults: 10}, func(Match) error {
		t.Fatal("origem não resolvida não pode emitir conteúdo")
		return nil
	})

	var pathErr *os.PathError
	if !errors.Is(err, os.ErrNotExist) || !errors.As(err, &pathErr) || result != (Result{}) {
		t.Fatalf("falha de resolução deve ser preservada sem resultados: %+v / %v", result, err)
	}
}

func createSearchLog(t *testing.T, filename, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), filename)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	return path
}
