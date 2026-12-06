package collect

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"path"
	"strings"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
)

type memoryReader struct {
	filename string
	content  []byte
}

type memoryWriter struct {
	files map[string]*bytes.Buffer
	dirs  []string
}

type nopWriteCloser struct{ io.Writer }

type failingRemoteDestination struct {
	*memoryWriter
	failDir    error
	failOpen   error
	failClose  error
	failWrite  error
	failRemove error
	removed    []string
}

type failingRemoteWriter struct {
	*bytes.Buffer
	errWrite error
	errClose error
}

func TestRemoteCopyFiltersEventsWithoutLocalFiles(t *testing.T) {
	// Cenário: LOG-TRANSFER-004 — Filtra eventos na publicação remota sem alterar a origem
	// Dado um arquivo com eventos de períodos diferentes
	// Quando a cópia remota por eventos for executada
	// Então deve publicar apenas o evento selecionado
	// E deve preservar os bytes da origem e recusar sobrescrita do destino

	content := []byte("2026/11/18 10:00:00 | fora\n2026/11/19 11:00:00 | ERROR selecionado\n")
	source := &memoryReader{filename: "/logs/JVM/SystemOut.log", content: content}
	target := &memoryWriter{files: make(map[string]*bytes.Buffer)}
	loc := time.FixedZone("BRT", -3*3600)
	period := contract.Period{From: time.Date(2026, 11, 19, 0, 0, 0, 0, loc), Until: time.Date(2026, 11, 19, 23, 59, 59, 0, loc)}

	got, err := CopyToRemote(context.Background(), source, target, RemoteCopyOptions{Entry: remote.Entry{
		Name: "SystemOut.log", Path: source.filename, Size: int64(len(content)),
	}, SourceRoots: []string{"/logs"}, PublishRoots: []string{"/dados/logs"}, DestinationDir: "/dados/logs", Folder: "10.200.240.29", Mode: "events", Filter: EventFilter{Period: period, Location: loc, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}

	if got.Events != 1 || got.Bytes == 0 || got.SHA256 == "" || got.Path != "/dados/logs/10.200.240.29/JVM/SystemOut.log.events.log" {
		t.Fatalf("coleta remota incorreta: %+v", got)
	}

	if !strings.Contains(target.files[got.Path].String(), "ERROR selecionado") ||
		strings.Contains(target.files[got.Path].String(), "fora") {
		t.Fatalf("evento remoto não foi filtrado: %q", target.files[got.Path].String())
	}

	if !bytes.Equal(source.content, content) {
		t.Fatal("origem foi modificada")
	}

	if _, err := CopyToRemote(context.Background(), source, target, RemoteCopyOptions{Entry: remote.Entry{
		Name: "SystemOut.log", Path: source.filename, Size: int64(len(content)),
	}, SourceRoots: []string{"/logs"}, PublishRoots: []string{"/dados/logs"}, DestinationDir: "/dados/logs", Folder: "10.200.240.29", Mode: "events", Filter: EventFilter{Period: period, Location: loc, Search: "", Level: ""}, MaxOutput: 1 << 20}); err == nil {
		t.Fatal("cópia remota sobrescreveu destino")
	}
}

func TestRemoteCopyRemovesEmptyDestination(t *testing.T) {
	// Cenário: LOG-TRANSFER-005 — Remove publicação remota sem eventos correspondentes
	// Dado um log que não contém o termo pesquisado
	// Quando a cópia remota por eventos for executada
	// Então deve retornar zero bytes
	// E não deve deixar arquivo publicado no destino

	content := []byte("2026-11-19T12:00:00Z INFO sem termo\n")
	source := &memoryReader{filename: "/logs/app.log", content: content}
	target := &memoryWriter{files: make(map[string]*bytes.Buffer)}
	p := contract.Period{From: time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)}

	got, err := CopyToRemote(context.Background(), source, target, RemoteCopyOptions{Entry: remote.Entry{
		Name: "app.log", Path: source.filename, Size: int64(len(content)),
	}, SourceRoots: []string{"/logs"}, PublishRoots: []string{"/dados/logs"}, DestinationDir: "/dados/logs", Folder: "10.200.240.29", Mode: "events", Filter: EventFilter{Period: p, Location: nil, Search: "INEXISTENTE", Level: ""}, MaxOutput: 1 << 20})
	if err != nil || got.Bytes != 0 || len(target.files) != 0 {
		t.Fatalf("arquivo vazio permaneceu: %+v %v", got, err)
	}
}

func TestRemoteEventCopyRejectsTruncatedSource(t *testing.T) {
	// Cenário: LOG-REMOTE-COPY-001 — Não publica eventos de log remoto encurtado
	// Dado um arquivo remoto cujo conteúdo termina antes do tamanho esperado
	// Quando a cópia direta de eventos for executada
	// Então deve recusar a origem e retirar a publicação incompleta

	src, entry, dest := remoteCopyTestFixture()
	// O servidor anunciou 100 bytes adicionais, mas encerrou o fluxo antes.
	entry.Size += 100
	period := zipPeriod()

	got, err := CopyToRemote(context.Background(), src, dest, RemoteCopyOptions{Entry: entry, SourceRoots: []string{"/logs"}, PublishRoots: []string{"/dados/logs"}, DestinationDir: "/dados/logs", Folder: "192.0.2.10", Mode: "events", Filter: EventFilter{Period: period, Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || !strings.Contains(err.Error(), "encurtado") || got.Path != "" ||
		len(dest.removed) == 0 || len(dest.files) != 0 {
		t.Fatalf("log rotacionado ou encurtado não pode ser publicado: %+v / %v / %+v", got, err, dest.files)
	}
}

func TestRemoteEventCopyDiscardsCorruptEvents(t *testing.T) {
	// Cenário: LOG-REMOTE-COPY-002 — Descarta destino de eventos gzip corrompidos
	// Dado um fluxo de eventos comprimido inválido
	// Quando a cópia remota tentar produzir a saída
	// Então deve falhar sem manter arquivo parcial

	src := &memoryReader{filename: "/logs/JVM/SystemOut.log.gz", content: []byte("dados remotos não são gzip")}
	entry := remote.Entry{Name: "SystemOut.log.gz", Path: src.filename, Size: int64(len(src.content))}
	dest := &failingRemoteDestination{memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}}}

	got, err := CopyToRemote(context.Background(), src, dest, RemoteCopyOptions{Entry: entry, SourceRoots: []string{"/logs"}, PublishRoots: []string{"/dados/logs"}, DestinationDir: "/dados/logs", Folder: "192.0.2.10", Mode: "events", Filter: EventFilter{Period: zipPeriod(), Location: nil, Search: "", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || got.Bytes != 0 || len(dest.removed) == 0 || len(dest.files) != 0 {
		t.Fatalf("gzip inválido não pode deixar artefato parcial: %+v / %v / %+v", got, err, dest.files)
	}
}

func TestRemoteCopyPropagatesEmptyCleanupFailure(t *testing.T) {
	// Cenário: LOG-REMOTE-COPY-003 — Propaga erro de limpeza após cópia sem ocorrências
	// Dado um filtro sem eventos e uma remoção remota que falha
	// Quando a cópia tentar descartar o destino vazio
	// Então deve preservar a falha sem relatar publicação concluída

	src, entry, dest := remoteCopyTestFixture()
	dest.failRemove = context.DeadlineExceeded

	got, err := CopyToRemote(context.Background(), src, dest, RemoteCopyOptions{Entry: entry, SourceRoots: []string{"/logs"}, PublishRoots: []string{"/dados/logs"}, DestinationDir: "/dados/logs", Folder: "192.0.2.10", Mode: "events", Filter: EventFilter{Period: zipPeriod(), Location: nil, Search: "EVENTO_INEXISTENTE", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || got.Path != "" || got.Bytes != 0 || len(dest.removed) == 0 {
		t.Fatalf("sem eventos e com falha de remoção não pode reportar publicação concluída: %+v / %v", got, err)
	}

	if !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("erro real da limpeza remota deve ser preservado: %v", err)
	}
}

func TestRemoteEventCopyRejectsInsufficientBudget(t *testing.T) {
	// Cenário: LOG-REMOTE-COPY-004 — Recusa evento que excede orçamento de cópia direta
	// Dado um filtro de eventos maior que o limite de saída
	// Quando a cópia direta consumir o orçamento
	// Então deve interromper e não publicar arquivo truncado

	src, entry, dest := remoteCopyTestFixture()

	got, err := CopyToRemote(context.Background(), src, dest, RemoteCopyOptions{Entry: entry, SourceRoots: []string{"/logs"}, PublishRoots: []string{"/dados/logs"}, DestinationDir: "/dados/logs", Folder: "192.0.2.10", Mode: "events", Filter: EventFilter{Period: contract.Period{From: zipPeriod().From, Until: zipPeriod().Until}, Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 8})
	if err == nil || got.Path != "" || len(dest.removed) == 0 || len(dest.files) != 0 {
		t.Fatalf("limite de saída não pode publicar evento cortado: %+v / %v / %+v", got, err, dest.files)
	}
}

func TestRemoteCopyRejectsRootAsFile(t *testing.T) {
	// Cenário: LOG-REMOTE-COPY-005 — Não publica diretório raiz como arquivo
	// Dado um pedido cuja origem coincide com raiz de logs
	// Quando a cópia direta for solicitada
	// Então deve rejeitar o caminho em vez de criar pacote indevido

	source := &memoryReader{filename: "/logs", content: []byte("sem nome de arquivo")}
	dest := &memoryWriter{files: map[string]*bytes.Buffer{}}

	got, err := CopyToRemote(context.Background(), source, dest, RemoteCopyOptions{Entry: remote.Entry{
		Name: "logs", Path: "/logs", Size: int64(len(source.content)),
	}, SourceRoots: []string{"/logs"}, PublishRoots: []string{"/dados/logs"}, DestinationDir: "/dados/logs", Folder: "192.0.2.10", Mode: "files", Filter: EventFilter{Period: zipPeriod(), Location: nil, Search: "", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || got.Path != "" || len(dest.files) != 0 || len(dest.dirs) != 0 {
		t.Fatalf("caminho igual à raiz não pode criar pacote de outro diretório: %+v / %v", got, err)
	}
}

func TestRemoteCopyHandlesDisappearedSource(t *testing.T) {
	// Cenário: LOG-REMOTE-COPY-006 — Não cria publicação após origem desaparecer
	// Dado um log removido depois da preparação do destino
	// Quando a cópia remota revalidar a origem
	// Então deve abortar sem registrar arquivo publicado

	source := &memoryReader{filename: "/logs/arquivo-original.log", content: []byte("ERROR")}
	dest := &memoryWriter{files: map[string]*bytes.Buffer{}}

	got, err := CopyToRemote(context.Background(), source, dest, RemoteCopyOptions{Entry: remote.Entry{
		Name: "rotacionado.log", Path: "/logs/rotacionado.log", Size: 5,
	}, SourceRoots: []string{"/logs"}, PublishRoots: []string{"/dados/logs"}, DestinationDir: "/dados/logs", Folder: "192.0.2.10", Mode: "files", Filter: EventFilter{Period: zipPeriod(), Location: nil, Search: "", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || !strings.Contains(err.Error(), "arquivo inesperado") ||
		got.Path != "" || len(dest.files) != 0 || len(dest.dirs) != 1 {
		t.Fatalf("arquivo removido após preparar destino não pode ser publicado: %+v / %v / dirs=%v", got, err, dest.dirs)
	}
}

func TestRemoteCopyDecompressesEventsInStream(t *testing.T) {
	// Cenário: LOG-REMOTE-COPY-007 — Filtra eventos gzip entre servidores
	// Dado um log gzip remoto com eventos dentro e fora do filtro
	// Quando a cópia entre servidores for executada
	// Então deve publicar somente a ocorrência selecionada e preservar bytes da origem

	var compressed bytes.Buffer

	zipWriter := gzip.NewWriter(&compressed)
	if _, err := zipWriter.Write([]byte(
		"2026-11-19T10:00:00Z ERROR evento selecionado\n" +
			"2026-11-19T11:00:00Z INFO ignorar\n")); err != nil {
		t.Fatal(err)
	}

	if err := zipWriter.Close(); err != nil {
		t.Fatal(err)
	}

	original := append([]byte(nil), compressed.Bytes()...)
	source := &memoryReader{filename: "/logs/sistema.log.gz", content: original}
	dest := &memoryWriter{files: map[string]*bytes.Buffer{}}

	got, err := CopyToRemote(context.Background(), source, dest, RemoteCopyOptions{Entry: remote.Entry{
		Name: "sistema.log.gz", Path: source.filename, Size: int64(len(original)),
	}, SourceRoots: []string{"/logs"}, PublishRoots: []string{"/dados/logs"}, DestinationDir: "/dados/logs", Folder: "192.0.2.10", Mode: "events", Filter: EventFilter{Period: zipPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if err != nil || got.Path == "" || got.Events != 1 || got.Bytes <= 0 || got.SHA256 == "" ||
		!strings.HasSuffix(got.Path, ".events.log") || len(dest.files) != 1 {
		t.Fatalf("filtragem remota gzip deve resultar em um único arquivo de eventos: %+v / %v", got, err)
	}

	payload := dest.files[got.Path].String()
	if !strings.Contains(payload, "ERROR evento selecionado") || strings.Contains(payload, "INFO ignorar") {
		t.Fatalf("cópia gzip não pode publicar eventos fora do filtro: %q", payload)
	}

	if !bytes.Equal(source.content, original) {
		t.Fatal("fonte GZIP não deve ser modificada")
	}
}

func TestRemoteCopyPreservesWholeFileChecksum(t *testing.T) {
	// Cenário: LOG-REMOTE-COPY-008 — Mantém integridade de cópia integral entre servidores
	// Dada uma origem remota e um destino autorizado
	// Quando a cópia integral for executada
	// Então deve preservar bytes e hash no destino sem remover a origem

	src, entry, dest := remoteCopyTestFixture()

	got, err := copyRemoteForTest(t, context.Background(), src, entry, dest, "files", 1<<20)
	if err != nil {
		t.Fatal(err)
	}

	want := "/dados/logs/192.0.2.10/JVM/SystemOut.log"
	if got.Path != want || got.Bytes != entry.Size || got.Events != 0 || got.SHA256 == "" {
		t.Fatalf("transferência entre servidores deve preservar bytes exatos: %+v", got)
	}

	data := dest.files[want]
	if data == nil || !bytes.Equal(data.Bytes(), src.content) || len(dest.removed) != 0 {
		t.Fatalf("publicação deve manter arquivo íntegro somente no destino remoto: %+v", dest.files)
	}
}

func TestRemoteCopyRejectsUnauthorizedPaths(t *testing.T) {
	// Cenário: LOG-TRANSFER-006 — Recusa opções inseguras antes de modificar o destino
	// Dado um conjunto de origens ou destinos não autorizados
	// Quando cada cópia remota inválida for solicitada
	// Então deve devolver erro em cada tentativa
	// E não deve criar diretórios ou arquivos no destino

	for _, scenario := range []struct {
		name    string
		roots   []string
		publish []string
		base    string
		folder  string
		mutate  func(*remote.Entry)
		limit   int64
	}{
		// Cenário: Recusa cópia remota sem orçamento de transferência
		{"missing budget", []string{"/logs"}, []string{"/dados/logs"}, "/dados/logs", "192.0.2.10", nil, 0},
		// Cenário: Recusa cópia remota fora da raiz de leitura
		{"raiz de leitura errada", []string{"/outros"}, []string{"/dados/logs"}, "/dados/logs", "192.0.2.10", nil, 1024},
		// Cenário: Recusa cópia remota fora da raiz de publicação
		{"incorrect publication root", []string{"/logs"}, []string{"/outros"}, "/dados/logs", "192.0.2.10", nil, 1024},
		// Cenário: Recusa identificador remoto com travessia de diretórios
		{"identificador inseguro", []string{"/logs"}, []string{"/dados/logs"}, "/dados/logs", "../outro", nil, 1024},
		// Cenário: Recusa diretório como origem de cópia remota
		{"directory instead of file", []string{"/logs"}, []string{"/dados/logs"}, "/dados/logs", "192.0.2.10", func(e *remote.Entry) { e.Directory = true }, 1024},
		// Cenário: Recusa link simbólico como origem de cópia remota
		{"link em vez de arquivo", []string{"/logs"}, []string{"/dados/logs"}, "/dados/logs", "192.0.2.10", func(e *remote.Entry) { e.Link = true }, 1024},
		// Cenário: Recusa cópia remota quando o tamanho é desconhecido
		{"tamanho desconhecido", []string{"/logs"}, []string{"/dados/logs"}, "/dados/logs", "192.0.2.10", func(e *remote.Entry) { e.Size = -1 }, 1024},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			src, entry, dest := remoteCopyTestFixture()
			if scenario.mutate != nil {
				scenario.mutate(&entry)
			}

			_, err := CopyToRemote(context.Background(), src, dest, RemoteCopyOptions{Entry: entry, SourceRoots: scenario.roots, PublishRoots: scenario.publish, DestinationDir: scenario.base, Folder: scenario.folder, Mode: "files", Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "", Level: ""}, MaxOutput: scenario.limit})
			if err == nil || len(dest.dirs) != 0 || len(dest.files) != 0 {
				t.Fatalf("operação não autorizada deve falhar antes de alterar destino: %v / %+v", err, dest)
			}
		})
	}
}

func TestRemoteCopyCleansUpWriteFailures(t *testing.T) {
	// Cenário: LOG-REMOTE-COPY-009 — Limpa publicação remota após falha de escrita
	// Dado um destino que retorna erro por falta de espaço durante gravação
	// Quando a cópia remota tentar confirmar
	// Então deve propagar o erro e remover o arquivo parcial

	src, entry, dest := remoteCopyTestFixture()
	dest.failWrite = errors.New("destino SFTP sem espaço")

	_, err := copyRemoteForTest(t, context.Background(), src, entry, dest, "files", 1<<20)
	if err == nil || !strings.Contains(err.Error(), "sem espaço") || len(dest.removed) == 0 || len(dest.files) != 0 {
		t.Fatalf("escrita falha deve remover arquivo parcial: %v / %+v", err, dest)
	}
}

func TestRemoteCopyEnforcesCumulativeLimit(t *testing.T) {
	// Cenário: LOG-REMOTE-COPY-011 — Aplica limite cumulativo de saída entre servidores
	// Dado um download cujo total ultrapassa o orçamento permitido
	// Quando a cópia remota atingir esse limite
	// Então deve abortar e excluir o arquivo parcial

	src, entry, dest := remoteCopyTestFixture()

	_, err := copyRemoteForTest(t, context.Background(), src, entry, dest, "files", 8)
	if err == nil || !strings.Contains(err.Error(), "limite acumulado") || len(dest.removed) == 0 || len(dest.files) != 0 {
		t.Fatalf("limite de saída não pode gerar arquivo truncado publicado: %v / %+v", err, dest)
	}
}

func TestRemoteCopyDetectsSourceChanges(t *testing.T) {
	// Cenário: LOG-REMOTE-COPY-012 — Recusa origem instável antes de publicar remotamente
	// Dado um log remoto cujo tamanho muda ou desaparece após leitura
	// Quando a cópia revalidar o arquivo
	// Então deve rejeitar a publicação e eliminar o destino parcial

	for _, scenario := range []struct {
		name     string
		listings func(int, []remote.Entry) ([]remote.Entry, error)
		want     string
	}{
		// Cenário: Recusa publicação quando o conteúdo da origem muda
		{"content size changed", func(n int, entries []remote.Entry) ([]remote.Entry, error) {
			if n == 1 {
				entries[0].Size++
			}

			return entries, nil
		}, "alterado durante"},
		// Cenário: Recusa publicação após desaparecimento da origem
		{"arquivo sumiu", func(n int, entries []remote.Entry) ([]remote.Entry, error) {
			if n == 1 {
				return nil, nil
			}

			return entries, nil
		}, "desapareceu durante"},
		// Cenário: Propaga desconexão da origem antes de publicar
		{"servidor desconectou", func(n int, entries []remote.Entry) ([]remote.Entry, error) {
			if n == 1 {
				return nil, errors.New("comunicação perdida")
			}

			return entries, nil
		}, "comunicação perdida"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			_, entry, dest := remoteCopyTestFixture()
			f := &failingDownloadSource{fakeRemote: &fakeRemote{
				listings: map[string][]remote.Entry{"/logs/JVM": {entry}},
				files:    map[string][]byte{entry.Path: []byte("2026-11-19T10:00:00Z ERROR atendimento indisponível\n")},
			}, onList: scenario.listings}

			_, err := copyRemoteForTest(t, context.Background(), f, entry, dest, "files", 1<<20)
			if err == nil || !strings.Contains(err.Error(), scenario.want) || len(dest.removed) == 0 || len(dest.files) != 0 {
				t.Fatalf("origem instável não pode ser publicada: %v / %+v", err, dest)
			}
		})
	}
}

func TestRemoteCopyRejectsDestinationCreationErrors(t *testing.T) {
	for _, scenario := range []struct {
		name  string
		setup func(*failingRemoteDestination)
		want  string
	}{
		// Cenário: Recusa publicação quando falha a criação do diretório remoto
		{"remote directory creation fails", func(d *failingRemoteDestination) { d.failDir = errors.New("diretório de destino bloqueado") }, "diretório de destino bloqueado"},
		// Cenário: Recusa sobrescrever arquivo já presente no destino
		{"destination file exists", func(d *failingRemoteDestination) {
			d.files["/dados/logs/192.0.2.10/JVM/SystemOut.log"] = bytes.NewBufferString("conteúdo existente")
		}, "arquivo já existe"},
		// Cenário: Propaga erro de abertura do destino para escrita
		{"falha de abertura de escrita", func(d *failingRemoteDestination) { d.failOpen = errors.New("sem permissão para publicar") }, "sem permissão"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			src, entry, dest := remoteCopyTestFixture()
			scenario.setup(dest)

			_, err := copyRemoteForTest(t, context.Background(), src, entry, dest, "files", 1<<20)
			if err == nil || !strings.Contains(err.Error(), scenario.want) {
				t.Fatalf("falha de criação deve ser repassada: %v", err)
			}
		})
	}
}

func TestRemoteCopyCleansUpUnknownMode(t *testing.T) {
	// Cenário: Limpa temporários após modo inválido de cópia remota
	src, entry, dest := remoteCopyTestFixture()

	_, err := copyRemoteForTest(t, context.Background(), src, entry, dest, "unknown", 1<<20)
	if err == nil || !strings.Contains(err.Error(), "modo") || len(dest.removed) == 0 || len(dest.files) != 0 {
		t.Fatalf("modo desconhecido deve apagar destino parcial: %v / %+v", err, dest)
	}
}

func TestRemoteCopySkipsCanceledDestination(t *testing.T) {
	// Cenário: Não publica cópia remota quando o destino foi cancelado
	src, entry, dest := remoteCopyTestFixture()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := copyRemoteForTest(t, ctx, src, entry, dest, "files", 1<<20)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento deve encerrar cópia remota: %v", err)
	}

	if len(dest.files) != 0 {
		t.Fatalf("cancelamento não pode publicar dados: %+v", dest.files)
	}
}

func (r *memoryReader) List(_ context.Context, dir string) ([]remote.Entry, error) {
	return []remote.Entry{{Name: path.Base(r.filename), Path: r.filename, Size: int64(len(r.content))}}, nil
}
func (r *memoryReader) Open(_ context.Context, name string, offset int64) (io.ReadCloser, error) {
	if name != r.filename {
		return nil, errors.New("arquivo inesperado")
	}

	return io.NopCloser(bytes.NewReader(r.content[offset:])), nil
}
func (*memoryReader) Close() error { return nil }

func (w *memoryWriter) MkdirAll(_ context.Context, dir string) error {
	w.dirs = append(w.dirs, dir)
	return nil
}
func (w *memoryWriter) OpenCreate(_ context.Context, name string) (io.WriteCloser, error) {
	if _, ok := w.files[name]; ok {
		return nil, errors.New("arquivo já existe")
	}

	b := new(bytes.Buffer)
	w.files[name] = b

	return nopWriteCloser{b}, nil
}
func (w *memoryWriter) Remove(_ context.Context, name string) error {
	delete(w.files, name)
	return nil
}

func (nopWriteCloser) Close() error { return nil }

func (w *failingRemoteDestination) MkdirAll(ctx context.Context, dir string) error {
	if w.failDir != nil {
		return w.failDir
	}

	return w.memoryWriter.MkdirAll(ctx, dir)
}
func (w *failingRemoteDestination) OpenCreate(ctx context.Context, name string) (io.WriteCloser, error) {
	if w.failOpen != nil {
		return nil, w.failOpen
	}

	_, err := w.memoryWriter.OpenCreate(ctx, name)
	if err != nil {
		return nil, err
	}

	return &failingRemoteWriter{Buffer: w.files[name], errWrite: w.failWrite, errClose: w.failClose}, nil
}
func (w *failingRemoteDestination) Remove(ctx context.Context, name string) error {
	w.removed = append(w.removed, name)
	if w.failRemove != nil {
		return w.failRemove
	}

	return w.memoryWriter.Remove(ctx, name)
}

func (w *failingRemoteWriter) Write(p []byte) (int, error) {
	if w.errWrite != nil {
		return 0, w.errWrite
	}

	return w.Buffer.Write(p)
}
func (w *failingRemoteWriter) Close() error { return w.errClose }

func remoteCopyTestFixture() (*memoryReader, remote.Entry, *failingRemoteDestination) {
	source := &memoryReader{filename: "/logs/JVM/SystemOut.log", content: []byte("2026-11-19T10:00:00Z ERROR atendimento indisponível\n")}
	entry := remote.Entry{Name: "SystemOut.log", Path: source.filename, Size: int64(len(source.content))}
	destination := &failingRemoteDestination{memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}}}

	return source, entry, destination
}
func copyRemoteForTest(t *testing.T, ctx context.Context, src remote.Client, entry remote.Entry, dest remote.WriteClient, mode string, limit int64) (RemoteCopyResult, error) {
	t.Helper()
	return CopyToRemote(ctx, src, dest, RemoteCopyOptions{Entry: entry, SourceRoots: []string{"/logs"}, PublishRoots: []string{"/dados/logs"}, DestinationDir: "/dados/logs", Folder: "192.0.2.10", Mode: mode, Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "", Level: ""}, MaxOutput: limit})
}
