package collect

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/core/storage"
	"dex/internal/providers/remote"
)

type zipWithoutEntropy struct{ err error }

type zipTempWithSyncError struct {
	*os.File
	cause  error
	closes int
}

// A interface permanece compatível com operações remotas que publicam
// exclusivamente arquivos novos e não tocam nos logs de origem.
var _ remote.WriteClient = (*countedDestination)(nil)

func TestLocalZipFiltersEventsWithoutExtractingFiles(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-001 — Compacta eventos selecionados sem publicar logs avulsos
	// Dado um conjunto de arquivos de log com eventos elegíveis
	// Quando a coleta local produzir um ZIP
	// Então deve publicar pacote íntegro com checksum correspondente

	dir := t.TempDir()

	free, _, err := storage.Probe(dir)
	if err != nil {
		t.Fatal(err)
	}

	if free <= 6*storage.GiB {
		t.Skip("ZIP local exige reserva de 5 GiB")
	}

	source := zipFixture()

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{LocalDir: dir, MaxBytes: 1 << 20, MinFreeGiB: 5})
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Abort()

	for _, entry := range source.listings["/logs/jvm"] {
		got, err := archive.Add(ZIPEntry{Source: source, File: entry, Roots: []string{"/logs"},
			Folder: "10.200.240.29", Mode: "events", Period: zipPeriod(), Search: "ERROR"})
		if err != nil || got.Bytes == 0 || got.Events != 1 || got.SHA256 == "" {
			t.Fatalf("falha ao compactar %s: %+v / %v", entry.Path, got, err)
		}
	}

	result, err := archive.Finish()
	if err != nil || result.Bytes == 0 || result.SHA256 == "" {
		t.Fatalf("ZIP inválido: %+v / %v", result, err)
	}

	assertLocalZIPEventPublication(t, result)

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || filepath.Ext(entries[0].Name()) != ".zip" {
		t.Fatalf("nenhum arquivo textual deve ser publicado: %+v / %v", entries, err)
	}
}

func TestZipSkipsPublicationWithoutMatches(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-002 — Não publica ZIP sem eventos correspondentes
	// Dado um filtro que elimina todas as entradas do pacote
	// Quando a compactação tentar finalizar
	// Então deve descartar pacote vazio e limpar temporários

	dir := t.TempDir()

	free, _, err := storage.Probe(dir)
	if err != nil {
		t.Fatal(err)
	}

	if free <= 5*storage.GiB {
		t.Skip("ZIP local exige reserva de 5 GiB")
	}

	source := zipFixture()

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{LocalDir: dir, MaxBytes: 1 << 20, MinFreeGiB: 5})
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Abort()

	for _, entry := range source.listings["/logs/jvm"] {
		got, err := archive.Add(ZIPEntry{Source: source, File: entry, Roots: []string{"/logs"},
			Folder: "10.200.240.29", Mode: "events", Period: zipPeriod(), Search: "INEXISTENTE"})
		if err != nil || got.Bytes != 0 {
			t.Fatalf("entrada deveria ser ignorada: %+v / %v", got, err)
		}
	}

	if source.opened != len(source.listings["/logs/jvm"]) {
		t.Fatalf("each candidate must be read exactly once: %d", source.opened)
	}

	result, err := archive.Finish()
	if err != nil || result != (ZIPResult{}) {
		t.Fatalf("ZIP vazio foi publicado: %+v / %v", result, err)
	}

	files, err := os.ReadDir(dir)
	if err != nil || len(files) > 0 {
		t.Fatalf("sobraram temporários: %+v / %v", files, err)
	}
}

func TestZipLimitFailureRemovesTemporaryFile(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-003 — Limpa ZIP parcial que ultrapassa limite
	// Dado um arquivo ZIP que excede o tamanho máximo permitido
	// Quando a compactação atingir o limite
	// Então deve recusar a publicação e remover temporários

	dir := t.TempDir()

	free, _, err := storage.Probe(dir)
	if err != nil {
		t.Fatal(err)
	}

	if free <= 5*storage.GiB {
		t.Skip("ZIP local exige reserva de 5 GiB")
	}

	source := zipFixture()

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{LocalDir: dir, MaxBytes: 20, MinFreeGiB: 5})
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range source.listings["/logs/jvm"] {
		if _, err := archive.Add(ZIPEntry{Source: source, File: entry, Roots: []string{"/logs"},
			Folder: "10.200.240.29", Mode: "files"}); err != nil {
			t.Fatalf("entrada deveria ser aceita antes da finalização: %v", err)
		}
	}

	if _, err := archive.Finish(); err == nil {
		t.Fatal("ZIP acima do limite foi aceito")
	}

	archive.Abort()

	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("ZIP parcial permaneceu: %+v / %v", files, err)
	}
}

func TestAbortCheckedReportsCleanupFailuresOnce(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-004 — Propaga falhas de fechamento e remoção sem repetições
	// Dado um ZIP cujo fechamento e descarte falham
	// Quando o descarte for solicitado novamente
	// Então deve preservar as causas originais sem repetir operações destrutivas

	closeFailure := errors.New("fechamento remoto recusado")
	removeFailure := errors.New("remoção remota recusada")
	destination := &countedDestination{
		failingRemoteDestination: &failingRemoteDestination{
			memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}},
			failClose:    closeFailure, failRemove: removeFailure,
		},
	}

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{
		Remote: destination, RemoteDir: "/dados/logs",
		PublishRoots: []string{"/dados/logs"}, MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}

	first := archive.AbortChecked()
	if !errors.Is(first, closeFailure) || !errors.Is(first, removeFailure) ||
		destination.closes != 1 || len(destination.removed) != 1 {
		t.Fatalf("fechamento e limpeza devem ser relatados: %v / closes=%d / remove=%v",
			first, destination.closes, destination.removed)
	}

	archive.Abort() // assinatura legada continua válida e idempotente

	second := archive.AbortChecked()
	if !errors.Is(second, closeFailure) || !errors.Is(second, removeFailure) ||
		destination.closes != 1 || len(destination.removed) != 1 {
		t.Fatalf("segunda limpeza não pode agir sobre outro arquivo nem perder a causa: %v", second)
	}

	if len(destination.files) != 1 {
		t.Fatalf("erro de remoção precisa ser observável, não presumir sucesso: %+v", destination.files)
	}
}

func TestEmptyZipPropagatesRemoteCleanupFailure(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-005 — Não declara sucesso ao falhar descarte de ZIP vazio
	// Dado um ZIP sem entradas cuja limpeza remota falha
	// Quando o pacote for finalizado ou descartado
	// Então deve preservar a falha e não informar publicação

	cause := errors.New("servidor recusou excluir ZIP vazio")
	destination := &failingRemoteDestination{
		memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}},
		failRemove:   cause,
	}

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{
		Remote: destination, RemoteDir: "/dados/logs",
		PublishRoots: []string{"/dados/logs"}, MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := archive.Finish()
	if !errors.Is(err, cause) || result.Path != "" || len(destination.removed) != 1 {
		t.Fatalf("descarte incompleto não pode concluir ZIP vazio: %+v / %v", result, err)
	}

	if !errors.Is(archive.AbortChecked(), cause) || len(destination.removed) != 1 {
		t.Fatalf("erro deve permanecer diagnosticável sem repetir exclusão")
	}
}

func TestZipPreservesReadAndCleanupErrors(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-006 — Preserva erro de origem e de descarte do ZIP
	// Dado um leitor remoto que falha durante compactação e limpeza que também falha
	// Quando a entrada for abortada
	// Então deve preservar ambas as causas sem repetir exclusão

	sourceFailure := errors.New("origem não confirmou fechamento")
	removeFailure := errors.New("destino não removeu pacote parcial")
	destination := &failingRemoteDestination{
		memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}},
		failRemove:   removeFailure,
	}

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{
		Remote: destination, RemoteDir: "/dados/logs",
		PublishRoots: []string{"/dados/logs"}, MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, entry := validZipEntry()
	source := &countedSource{Client: entry.Source, closeErr: sourceFailure}
	entry.Source = source

	_, err = archive.Add(entry)
	if !errors.Is(err, sourceFailure) || !errors.Is(err, removeFailure) ||
		source.closes != 1 || len(destination.removed) != 1 ||
		!archive.aborted {
		t.Fatalf("erro de leitura e descarte devem permanecer identificáveis: %v", err)
	}

	if !errors.Is(archive.AbortChecked(), removeFailure) || len(destination.removed) != 1 {
		t.Fatalf("limpeza posterior não pode executar uma segunda exclusão")
	}
}

func TestZipRejectsAuthorizedRootAsFile(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-008 — Não usa raiz autorizada como entrada ZIP
	// Dado um caminho remoto que corresponde à raiz da coleta
	// Quando o ZIP tentar adicioná-lo
	// Então deve rejeitar a entrada e não publicar pacote parcial

	archive, destination := zipWithControlledDestination(t, 1<<20)
	source, entry := validZipEntry()
	entry.File = remote.Entry{Name: "logs", Path: "/logs", Size: 100}

	added, err := archive.Add(entry)
	if err == nil || added.Bytes != 0 || source.opened != 0 {
		t.Fatalf("raiz autorizada não é entrada de log para ZIP: %+v / %v", added, err)
	}

	archive.Abort()

	if len(destination.files) != 0 {
		t.Fatalf("entrada recusada não pode deixar pacote incompleto: %+v", destination.files)
	}
}

func TestZipGzipEventsPreserveFilters(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-009 — Filtra eventos gzip durante compactação em fluxo
	// Dado um log gzip contendo eventos elegíveis
	// Quando a entrada ZIP for construída
	// Então deve preservar os filtros e publicar pacote com entrada válida

	source := zipFixture()
	filename := "/logs/jvm/SystemOut.log.gz"

	var zipped bytes.Buffer

	gzipWriter := gzip.NewWriter(&zipped)
	if _, err := gzipWriter.Write([]byte(
		"2026-11-19T10:00:00Z ERROR evento selecionado\n" +
			"2026-11-19T10:05:00Z INFO ignorar\n")); err != nil {
		t.Fatal(err)
	}

	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}

	source.files[filename] = zipped.Bytes()
	entry := remote.Entry{Name: "SystemOut.log.gz", Path: filename, Size: int64(zipped.Len())}
	source.listings["/logs/jvm"] = append(source.listings["/logs/jvm"], entry)
	archive, destination := zipWithControlledDestination(t, 1<<20)

	got, err := archive.Add(ZIPEntry{
		Source: source, File: entry, Roots: []string{"/logs"},
		Folder: "192.0.2.10", Mode: "events", Period: zipPeriod(), Search: "ERROR",
	})
	if err != nil || got.Events != 1 || got.Bytes <= 0 ||
		!strings.HasSuffix(got.Name, ".events.log") {
		t.Fatalf("gzip selecionado deve formar uma entrada lógica única: %+v / %v", got, err)
	}

	archiveResult, err := archive.Finish()
	if err != nil || archiveResult.Path == "" || len(destination.files) != 1 {
		t.Fatalf("ZIP com evento gzip válido deve ser publicado: %+v / %v", archiveResult, err)
	}
}

func TestZipEventsRejectTruncatedSource(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-010 — Não publica ZIP se a origem encurtar durante leitura
	// Dado um arquivo remoto cujo conteúdo termina antes do declarado
	// Quando o ZIP consumir a entrada
	// Então deve rejeitar a origem e descartar pacote parcial

	archive, destination := zipWithControlledDestination(t, 1<<20)
	source, entry := validZipEntry()
	entry.Mode = "events"
	entry.Period = zipPeriod()
	entry.File.Size += 25
	source.listings["/logs/jvm"][0].Size = entry.File.Size

	got, err := archive.Add(entry)
	if err == nil || got.Bytes != 0 || !strings.Contains(err.Error(), "encurtado") ||
		source.opened != 1 {
		t.Fatalf("origem truncada durante streaming não pode compor ZIP: %+v / %v", got, err)
	}

	archive.Abort()

	if len(destination.files) != 0 {
		t.Fatalf("pacote com origem truncada não pode ser publicado: %+v", destination.files)
	}
}

func TestZipRejectsInvalidLimitAndCancellation(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-012 — Valida orçamento e cancelamento antes de criar ZIP
	// Dado um pedido de compactação com limite nulo ou contexto cancelado
	// Quando a criação do pacote for solicitada
	// Então deve rejeitar o pedido sem criar arquivo de destino

	for _, tc := range []struct {
		name   string
		max    int64
		cancel bool
		want   error
	}{
		// Cenário: Recusa criação de ZIP com limite de bytes nulo
		{"limite zero", 0, false, nil},
		// Cenário: Preserva cancelamento sem criar ZIP remoto
		{"contexto cancelado", 1024, true, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			destination := &failingRemoteDestination{memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}}}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			if tc.cancel {
				cancel()
			}

			zipper, err := NewZIPArchive(ctx, ZIPOptions{
				Remote: destination, RemoteDir: "/dados/logs", PublishRoots: []string{"/dados/logs"}, MaxBytes: tc.max,
			})
			if err == nil || zipper != nil || len(destination.files) != 0 || len(destination.dirs) != 0 {
				t.Fatalf("pré-condição deve impedir criação de ZIP: %v / %+v", err, destination)
			}

			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("cancelamento não foi preservado: %v", err)
			}
		})
	}
}

func TestZipRejectsDuplicateEntry(t *testing.T) {
	// Cenário: LOG-ZIP-003 — Recusa entrada ZIP duplicada sem reler a origem
	// Dado um pacote ZIP com a primeira entrada já adicionada
	// Quando a mesma entrada for adicionada novamente
	// Então deve recusar a duplicidade sem reabrir a origem
	// E deve finalizar a publicação anterior sem corrompê-la

	archive, destination := zipWithControlledDestination(t, 1<<20)
	source, entry := validZipEntry()

	result, err := archive.Add(entry)
	if err != nil || result.Bytes <= 0 {
		t.Fatalf("primeira entrada deveria ser aceita: %+v / %v", result, err)
	}

	opened := source.opened

	_, err = archive.Add(entry)
	if err == nil || !strings.Contains(err.Error(), "repetido no ZIP") || source.opened != opened {
		t.Fatalf("entradas repetidas não podem duplicar bytes nem reabrir origem: %v / %d", err, source.opened)
	}

	final, err := archive.Finish()
	if err != nil || final.Bytes <= 0 || len(destination.files) != 1 {
		t.Fatalf("o erro de entrada duplicada não pode corromper a primeira publicação: %+v / %v", final, err)
	}

	payload := destination.files[final.Path]
	if payload == nil {
		t.Fatal("published ZIP is missing")
	}

	reader, err := zip.NewReader(bytes.NewReader(payload.Bytes()), int64(payload.Len()))
	if err != nil {
		t.Fatal(err)
	}

	if len(reader.File) != 1 || reader.File[0].Name != result.Name {
		t.Fatalf("unexpected ZIP entries: %+v", reader.File)
	}
}

func TestZipRemoteOpenFailureSkipsPublication(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-013 — Recusa ZIP quando abertura remota falha
	// Dado um arquivo remoto cuja abertura é negada
	// Quando o ZIP tentar adicionar a origem
	// Então deve preservar erro e remover pacote incompleto

	archive, destination := zipWithControlledDestination(t, 1<<20)
	source, entry := validZipEntry()
	broken := &failingDownloadSource{fakeRemote: source, onOpen: func(string, int64) (io.ReadCloser, error) {
		return nil, errors.New("permissão remota alterada após a descoberta")
	}}
	entry.Source = broken

	_, err := archive.Add(entry)
	if err == nil || !strings.Contains(err.Error(), "permissão remota") || broken.openCalls != 1 {
		t.Fatalf("arquivo remoto sem permissão deve interromper ZIP: %v", err)
	}

	archive.Abort()

	if len(destination.files) != 0 {
		t.Fatalf("ZIP parcial não pode permanecer no destino: %+v", destination.files)
	}
}

func TestZipRejectsSourceRotation(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-014 — Recusa log rotacionado antes ou depois da leitura
	// Dado um arquivo cujos metadados mudam entre inspeções
	// Quando o ZIP tentar adicionar a origem
	// Então deve identificar rotação e descartar a publicação
	// Subteste: "antes_da_leitura" — Recusa log rotacionado antes de abrir arquivo
	// Subteste: "depois_da_leitura" — Recusa log rotacionado após leitura e descarta pacote

	for _, stage := range []int{1, 2} {
		t.Run(map[int]string{1: "antes da leitura", 2: "depois da leitura"}[stage], func(t *testing.T) {
			archive, destination := zipWithControlledDestination(t, 1<<20)
			source, entry := validZipEntry()
			broken := &failingDownloadSource{fakeRemote: source}
			broken.onList = func(call int, entries []remote.Entry) ([]remote.Entry, error) {
				if call == stage {
					entries[0].Size++
				}

				return entries, nil
			}
			entry.Source = broken

			_, err := archive.Add(entry)
			if err == nil || !strings.Contains(err.Error(), "alterado durante") {
				t.Fatalf("log rotacionado não pode integrar ZIP: %v", err)
			}

			assertZIPRotationReadCount(t, stage, broken.openCalls)

			archive.Abort()

			if len(destination.files) != 0 {
				t.Fatalf("ZIP parcial não pode permanecer: %+v", destination.files)
			}
		})
	}
}

func TestZipDoesNotOverwriteConcurrentDestination(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-015 — Preserva ZIP anterior na publicação concorrente
	// Dado um arquivo ZIP criado por outra operação no mesmo caminho
	// Quando a compactação tentar confirmar sua saída
	// Então deve recusar sobrescrita e preservar bytes anteriores

	root := t.TempDir()

	free, _, err := storage.Probe(root)
	if err != nil {
		t.Fatal(err)
	}

	if free <= 5*storage.GiB+64*1024*1024 {
		t.Skip("ZIP local exige margem acima da reserva de 5 GiB")
	}

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{LocalDir: root, MaxBytes: 1 << 20, MinFreeGiB: 5})
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Abort()

	_, entry := validZipEntry()
	if _, err := archive.Add(entry); err != nil {
		t.Fatal(err)
	}

	const existing = "pacote anterior inalterado"
	if err := os.WriteFile(archive.target, []byte(existing), 0600); err != nil {
		t.Fatal(err)
	}

	_, err = archive.Finish()
	if err == nil || !strings.Contains(err.Error(), "publicação ZIP sem sobrescrita") {
		t.Fatalf("publicação concorrente deve falhar sem substituir arquivo: %v", err)
	}

	content, err := os.ReadFile(archive.target)
	if err != nil || string(content) != existing {
		t.Fatalf("arquivo original deve permanecer intacto: %q / %v", content, err)
	}

	archive.Abort()

	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(archive.target) {
		t.Fatalf("rollback deve apagar somente temporário da operação: %+v / %v", entries, err)
	}
}

// A falha do gerador de nomes deve impedir a abertura do ZIP. Em particular,
// não pode consumir a reserva local nem criar um arquivo parcial sem nome seguro.
func TestZipRejectsMissingEntropy(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-016 — Não cria nome de ZIP sem fonte de entropia
	// Dado um gerador de nome cuja fonte aleatória falha
	// Quando a criação do pacote for solicitada
	// Então deve preservar a falha sem iniciar arquivo

	dir := t.TempDir()
	cause := errors.New("entropia do sistema indisponível")
	calls := 0

	archive, err := newZIPArchiveWithName(context.Background(), ZIPOptions{
		LocalDir: dir, MaxBytes: 1 << 20, MinFreeGiB: 5,
	}, systemZipLocalIO(), func() (string, error) {
		calls++
		return "", cause
	})
	if !errors.Is(err, cause) || archive != nil || calls != 1 {
		t.Fatalf("falha de entropia deve impedir criação e preservar erro: arquivo=%v chamadas=%d erro=%v", archive, calls, err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("falha antes da criação não pode deixar ZIP parcial: %v / %+v", err, entries)
	}
}

func TestZipNameRejectsMissingEntropy(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-017 — Recusa nome previsível após falha de entropia
	// Dado um identificador de arquivo sem bytes aleatórios suficientes
	// Quando o nome do ZIP for gerado
	// Então deve retornar erro sem nome reutilizável

	failure := errors.New("entropia indisponível")
	for _, tc := range []struct {
		name  string
		input io.Reader
		want  error
	}{
		// Cenário: Recusa gerar nome de ZIP com entropia insuficiente
		{"bytes insuficientes", strings.NewReader("abc"), io.ErrUnexpectedEOF},
		// Cenário: Propaga falha da fonte de entropia sem gerar nome
		{"falha na fonte", zipWithoutEntropy{failure}, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name, err := zipFileNameFrom(tc.input, time.Now())
			if !errors.Is(err, tc.want) || name != "" {
				t.Fatalf("falha de entropia não pode gerar nome de arquivo reutilizável: %q / %v", name, err)
			}
		})
	}
}

func TestLocalZipRejectsUnsafeDestination(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-018 — Recusa pré-condições locais inseguras do ZIP
	// Dado um destino com falha de espaço, diretório, temporário ou permissão
	// Quando a compactação local for iniciada
	// Então deve preservar a causa e não deixar arquivo parcial

	for _, stage := range []string{
		// Cenário: Recusa ZIP quando a sondagem do espaço falha
		"falha de sondagem",
		// Cenário: Recusa ZIP quando não há espaço suficiente
		"espaço insuficiente",
		// Cenário: Recusa ZIP quando o diretório de saída é inacessível
		"diretório de saída inacessível",
		// Cenário: Recusa ZIP quando não consegue criar arquivo temporário
		"criação de temporário indisponível",
		// Cenário: Recusa ZIP quando falha o ajuste de permissões
		"chmod",
	} {
		t.Run(stage, func(t *testing.T) {
			directory := t.TempDir()
			cause := errors.New("dispositivo de publicação indisponível")

			archive, err := newZIPArchiveWithIO(context.Background(), ZIPOptions{
				LocalDir: directory, MaxBytes: 1 << 20, MinFreeGiB: 5,
			}, failingZipIO(cause, stage))
			if archive != nil {
				archive.Abort()
			}

			assertUnsafeZIPDestination(t, archive, err, cause, stage, directory)
		})
	}
}

func TestLocalZipRejectsWriteAndCloseFailures(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-019 — Não publica ZIP após falha de persistência
	// Dado um arquivo ZIP com falha durante gravação, sincronização ou fechamento
	// Quando a finalização tentar confirmar o pacote
	// Então deve rejeitar publicação e limpar artefatos incompletos

	for _, stage := range []string{
		// Cenário: Recusa ZIP quando falha a sondagem durante a escrita
		"falha de sondagem durante escrita",
		// Cenário: Recusa ZIP quando o espaço acaba durante a escrita
		"espaço esgotado durante escrita",
		// Cenário: Recusa ZIP quando falha a sincronização do conteúdo
		"sync",
		// Cenário: Recusa ZIP quando falha o fechamento do arquivo
		"close",
		// Cenário: Recusa ZIP quando o destino rejeita a publicação
		"publicação recusada",
	} {
		t.Run(stage, func(t *testing.T) {
			dir := t.TempDir()
			cause := errors.New("falha persistindo pacote ZIP")

			archive, err := newZIPArchiveWithIO(context.Background(), ZIPOptions{
				LocalDir: dir, MaxBytes: 1 << 20, MinFreeGiB: 5,
			}, failingZipIO(cause, stage))
			if err != nil {
				t.Fatal(err)
			}

			_, entry := validZipEntry()
			added, addErr := archive.Add(entry)

			final, finishErr := ZIPResult{}, error(nil)
			if addErr == nil {
				final, finishErr = archive.Finish()
			}

			archive.Abort()

			assertZIPPersistenceFailure(t, added, final, addErr, finishErr, cause, stage, dir)
		})
	}
}

// Um evento acima do limite do parser pode chegar de um servidor legítimo.
// O pacote não deve ser publicado parcialmente nem perder a causa da falha.
func TestZipRejectsOversizedEventLine(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-020 — Recusa evento maior que o limite de parser no ZIP
	// Dado um log contendo linha maior que o máximo permitido
	// Quando a compactação tentar filtrar eventos
	// Então deve retornar erro de tamanho e descartar o pacote

	source, entry := validZipEntry()
	payload := []byte(strings.Repeat("X", maxEventBytes+1))
	source.files[entry.File.Path] = payload
	entry.File.Size = int64(len(payload))
	source.listings["/logs/jvm"][0].Size = entry.File.Size
	entry.Mode = "events"

	archive, destination := zipWithControlledDestination(t, 1<<20)

	got, err := archive.Add(entry)
	if err == nil || got.Bytes != 0 || got.Events != 0 ||
		!strings.Contains(err.Error(), "linha superior a 8 MiB") ||
		source.opened != 1 {
		t.Fatalf("linha excessiva deve impedir entrada ZIP: %+v / %v / leituras=%d",
			got, err, source.opened)
	}

	archive.Abort()

	if len(destination.files) != 0 {
		t.Fatalf("ZIP com evento ilegível não pode permanecer no destino: %+v", destination.files)
	}
}

func TestLocalZipRejectsFileAsDirectory(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-021 — Não substitui arquivo existente usado como diretório ZIP
	// Dado um caminho de publicação ocupado por arquivo regular
	// Quando a compactação local tentar usá-lo como diretório
	// Então deve recusar a operação e preservar o arquivo

	base := t.TempDir()
	block := filepath.Join(base, "arquivo-de-outro-processo")

	before := []byte("conteúdo original que não deve ser alterado")
	if err := os.WriteFile(block, before, 0600); err != nil {
		t.Fatal(err)
	}

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{
		LocalDir: block, MaxBytes: 4096, MinFreeGiB: 5,
	})
	if archive != nil {
		archive.Abort()
	}

	if err == nil {
		t.Fatal("caminho de saída como arquivo não pode criar pacote ZIP")
	}

	after, err := os.ReadFile(block)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatalf("o bloqueio deve preservar o arquivo original: %q / %v", after, err)
	}
}

func TestZipCanceledEntrySkipsSourceRead(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-022 — Não lê origem depois de cancelar entrada ZIP
	// Dado um pacote aberto cujo contexto foi cancelado
	// Quando uma entrada for adicionada
	// Então deve preservar cancelamento sem abrir origem e descartar o ZIP parcial

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dest := &failingRemoteDestination{memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}}}

	archive, err := NewZIPArchive(ctx, ZIPOptions{
		Remote: dest, RemoteDir: "/dados/logs", PublishRoots: []string{"/dados/logs"}, MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Abort()

	source, entry := validZipEntry()

	cancel()

	result, err := archive.Add(entry)
	if !errors.Is(err, context.Canceled) || result.Bytes != 0 || source.opened != 0 {
		t.Fatalf("cancelamento não pode acessar conteúdo da origem: %+v / %v", result, err)
	}

	archive.Abort()

	if len(dest.files) != 0 {
		t.Fatalf("ZIP parcial não pode permanecer após cancelamento: %+v", dest.files)
	}
}

func TestZipRejectsUnauthorizedServerName(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-023 — Recusa nome de servidor inválido antes de ler origem
	// Dado um identificador remoto inseguro para publicação de ZIP
	// Quando a origem for resolvida
	// Então deve rejeitar o nome sem abrir log nem criar destino

	for _, bad := range []string{"../servidor", "192.0.2.10/nova", "192.0.2.10\\share", ""} {
		archive, dest := zipWithControlledDestination(t, 1<<20)
		source, entry := validZipEntry()
		entry.Folder = bad

		_, err := archive.Add(entry)
		if err == nil || !strings.Contains(err.Error(), "identificação do servidor") || source.opened != 0 {
			t.Fatalf("identificador %q deve falhar antes de leitura remota: %v", bad, err)
		}

		archive.Abort()

		if len(dest.files) != 0 {
			t.Fatalf("nenhum ZIP inválido pode permanecer em destino: %+v", dest.files)
		}
	}
}

func TestZipListingFailureSkipsRemoteOpen(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-024 — Não abre arquivo após falha na listagem remota
	// Dado um servidor que falha ao consultar metadados do log
	// Quando a entrada ZIP for validada
	// Então deve impedir leitura e descartar pacote parcial

	archive, dest := zipWithControlledDestination(t, 1<<20)
	source, entry := validZipEntry()
	delete(source.listings, "/logs/jvm")

	_, err := archive.Add(entry)
	if err == nil || !strings.Contains(err.Error(), "não foi possível verificar") || source.opened != 0 {
		t.Fatalf("falha de metadados deve interromper ZIP antes da leitura: %v", err)
	}

	archive.Abort()

	if len(dest.files) != 0 {
		t.Fatalf("falha de inspeção não pode deixar ZIP parcial: %+v", dest.files)
	}
}

func TestZipRejectsSourceOutsideRoot(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-026 — Não lê entrada ZIP fora da raiz autorizada
	// Dado um arquivo com metadados válidos mas fora das raízes cadastradas
	// Quando o ZIP tentar adicioná-lo
	// Então deve recusar leitura e não criar pacote

	archive, dest := zipWithControlledDestination(t, 1<<20)
	source, entry := validZipEntry()
	entry.File = remote.Entry{Name: "segredo.log", Path: "/outro-projeto/segredo.log", Size: 100}

	_, err := archive.Add(entry)
	if err == nil || source.opened != 0 {
		t.Fatalf("arquivo fora das raízes não deve ser lido: %v", err)
	}

	archive.Abort()

	if len(dest.files) != 0 {
		t.Fatalf("ZIP remoto rejeitado não pode deixar arquivos: %+v", dest.files)
	}
}

// O link exclusivo já publicou um ZIP completo. Falhar ao remover a segunda
// referência (.part) não autoriza desfazer a publicação nem ocultar seu caminho.
func TestLocalZipPreservesPublishedFileOnCleanupFailure(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-027 — Preserva ZIP publicado mesmo com falha de limpeza
	// Dado um ZIP confirmado cuja remoção do temporário falha
	// Quando a publicação terminar
	// Então deve informar a falha de limpeza e preservar o pacote final

	dir := t.TempDir()
	cause := errors.New("sistema de arquivos recusou excluir temporário")
	fs := failingZipIO(errors.New("I/O não deveria falhar"), "")
	removed := 0
	fs.remove = func(filename string) error {
		removed++

		if filepath.Dir(filename) != dir || !strings.HasSuffix(filename, ".zip.part") {
			t.Fatalf("apenas o .part desta operação pode ser removido: %s", filename)
		}

		return cause
	}

	archive, err := newZIPArchiveWithIO(context.Background(), ZIPOptions{
		LocalDir: dir, MaxBytes: 1 << 20, MinFreeGiB: 5,
	}, fs)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Abort()

	temp := archive.temp

	_, entry := validZipEntry()
	if _, err := archive.Add(entry); err != nil {
		t.Fatal(err)
	}

	got, finishErr := archive.Finish()
	assertZIPCleanupResult(t, archive, got, finishErr, cause, temp, removed)
	assertZIPCleanupPublication(t, got, temp)

	if err := archive.AbortChecked(); err != nil || removed != 1 {
		t.Fatalf("AbortChecked não pode remover publicação final nem repetir limpeza: %v", err)
	}

	if _, err := archive.Finish(); err == nil {
		t.Fatal("finalização repetida deve ser recusada mesmo após falha de limpeza")
	}

	if _, err := os.Stat(got.Path); err != nil {
		t.Fatalf("arquivo publicado deve sobreviver ao Abort e a nova tentativa de Finish: %v", err)
	}

	if err := os.Remove(temp); err != nil {
		t.Fatalf("falha simulada foi encerrada; remover temporário do teste: %v", err)
	}
}

// Mesmo se um gerador de nomes evoluir ou retornar valor indevido, a
// validação da publicação remota deve impedir que um ZIP saia da raiz.
func TestRemoteZipRejectsEscapingName(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-028 — Recusa nome ZIP que escapa da raiz de publicação
	// Dado um destino remoto com nome contendo travessia de caminho
	// Quando a compactação tentar criar o pacote
	// Então deve rejeitar o destino sem escrever fora da raiz

	remote := &memoryWriter{files: map[string]*bytes.Buffer{}}

	archive, err := newZIPArchiveWithName(context.Background(), ZIPOptions{
		RemoteDir: "/dados/logs", PublishRoots: []string{"/dados/logs"},
		Remote: remote, MaxBytes: 1 << 20,
	}, systemZipLocalIO(), func() (string, error) {
		return "../fora.zip", nil
	})
	if archive != nil {
		archive.Abort()
		t.Fatalf("nome com travessia de diretório não pode iniciar ZIP: %v", archive)
	}

	if err == nil || !strings.Contains(err.Error(), "caminho") {
		t.Fatalf("ZIP fora da raiz precisa ser recusado: %v", err)
	}

	if len(remote.files) != 0 {
		t.Fatalf("destino fora da raiz não pode ser criado: %+v", remote.files)
	}
}

func TestRemoteZipStreamsWithoutLocalStaging(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-029 — Compacta dois arquivos diretamente no destino remoto
	// Dadas duas origens remotas com eventos elegíveis
	// Quando um ZIP remoto for produzido em fluxo
	// Então deve publicar um pacote com duas entradas e checksum íntegro

	source := zipFixture()

	zipped, target := newRemoteZipForTest(t, 1<<20)
	for _, entry := range source.listings["/logs/jvm"] {
		result, err := zipped.Add(ZIPEntry{Source: source, File: entry,
			Roots: []string{"/logs"}, Folder: "192.0.2.10",
			Mode: "events", Period: zipPeriod(), Search: "ERROR"})
		if err != nil || result.Bytes <= 0 || result.Events != 1 || result.SHA256 == "" {
			t.Fatalf("cada entrada deve selecionar um evento e produzir checksum: %+v / %v", result, err)
		}
	}

	result, err := zipped.Finish()
	if err != nil || result.Bytes == 0 || result.SHA256 == "" ||
		!strings.HasPrefix(result.Path, "/dados/logs/dex-logs-") {
		t.Fatalf("ZIP remoto não publicado corretamente: %+v / %v", result, err)
	}

	payload := target.files[result.Path]
	if payload == nil || int64(payload.Len()) != result.Bytes || len(target.files) != 1 {
		t.Fatalf("destino deve conter somente pacote ZIP em fluxo: %+v", target.files)
	}

	assertRemoteZIPEventPublication(t, result, payload)
}

func TestRemoteZipRejectsUnauthorizedRoot(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-030 — Não cria ZIP remoto fora da raiz autorizada
	// Dado um caminho de publicação externo ao inventário
	// Quando o pacote remoto for criado
	// Então deve rejeitar a raiz sem abrir arquivo

	target := &memoryWriter{files: map[string]*bytes.Buffer{}}

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{
		Remote: target, RemoteDir: "/outro-projeto",
		PublishRoots: []string{"/dados/logs"}, MaxBytes: 1 << 20,
	})
	if archive != nil || err == nil || len(target.files) != 0 || len(target.dirs) != 0 {
		t.Fatalf("pasta não autorizada não pode receber ZIP ou ser criada: %v", err)
	}
}

func TestRemoteZipAbortRemovesPartialFile(t *testing.T) {
	// Cenário: LOG-ZIP-004 — Remove pacote remoto quando a operação é abortada
	// Dado um ZIP remoto com entrada adicionada
	// Quando o pacote for abortado
	// Então não deve restar arquivo parcial no destino

	source := zipFixture()

	zipped, target := newRemoteZipForTest(t, 1<<20)
	if _, err := zipped.Add(ZIPEntry{Source: source, File: source.listings["/logs/jvm"][0],
		Roots: []string{"/logs"}, Folder: "192.0.2.10", Mode: "files"}); err != nil {
		t.Fatal(err)
	}

	zipped.Abort()

	if len(target.files) != 0 {
		t.Fatalf("cancelamento deve remover somente o ZIP parcial: %+v", target.files)
	}

	zipped.Abort() // operação idempotente
}

func TestZipRejectsRemotePublicationWithoutPermission(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-032 — Recusa publicação ZIP remota sem permissão
	// Dado um destino sem autorização de escrita
	// Quando a criação do pacote for solicitada
	// Então deve recusar o destino sem abrir arquivo remoto

	for _, scenario := range []struct {
		name      string
		configure func(*failingRemoteDestination, *ZIPOptions)
	}{
		// Cenário: Recusa destino ZIP fora das raízes autorizadas
		{"path outside allowed roots", func(_ *failingRemoteDestination, opts *ZIPOptions) {
			opts.RemoteDir = "/outros/projeto"
		}},
		// Cenário: Recusa publicação quando criação do diretório remoto falha
		{"directory creation fails", func(d *failingRemoteDestination, _ *ZIPOptions) {
			d.failDir = errors.New("permissão SFTP insuficiente")
		}},
		// Cenário: Recusa publicação quando criação exclusiva do ZIP falha
		{"ZIP creation fails", func(d *failingRemoteDestination, _ *ZIPOptions) {
			d.failOpen = errors.New("erro de criação exclusiva")
		}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			dest := &failingRemoteDestination{memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}}}
			options := ZIPOptions{Remote: dest, RemoteDir: "/dados/logs", PublishRoots: []string{"/dados/logs"}, MaxBytes: 1 << 20}
			scenario.configure(dest, &options)

			archive, err := NewZIPArchive(context.Background(), options)
			if err == nil || archive != nil || len(dest.files) != 0 {
				t.Fatalf("destino não autorizado não deve receber pacote: %v / %+v", err, dest)
			}
		})
	}
}

func TestLocalZipRejectsSymlinkAndInvalidReserve(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-033 — Recusa ZIP local por link simbólico ou reserva inválida
	// Dado um workspace inseguro ou com limite de espaço incompatível
	// Quando a compactação local for solicitada
	// Então deve rejeitar o caminho sem publicar dados

	root := t.TempDir()

	symlink := filepath.Join(t.TempDir(), "saída")
	if err := os.Symlink(root, symlink); err != nil {
		t.Skipf("symlink indisponível: %v", err)
	}

	for _, scenario := range []struct {
		name, dir string
		minGiB    int
	}{
		// Cenário: Recusa ZIP local com reserva mínima inválida
		{"insufficient reserve", root, 4},
		// Cenário: Recusa ZIP local em destino representado por link simbólico
		{"symlink destination", symlink, 5},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			archive, err := NewZIPArchive(context.Background(), ZIPOptions{LocalDir: scenario.dir, MaxBytes: 1024, MinFreeGiB: scenario.minGiB})
			if err == nil || archive != nil {
				t.Fatalf("ZIP não pode escrever em destino inseguro: %v", err)
			}
		})
	}
}

func TestZipRejectsUnsafeEntriesBeforeRead(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-034 — Valida segurança das entradas antes da leitura ZIP
	// Dado um conjunto de arquivos remotos não regulares ou fora da raiz
	// Quando o pacote tentar adicionar essas entradas
	// Então deve rejeitá-las sem abrir conteúdo nem deixar pacote

	for _, scenario := range []struct {
		name   string
		change func(*ZIPEntry)
		want   string
	}{
		// Cenário: Recusa origem ZIP fora das raízes autorizadas
		{"unauthorized root", func(e *ZIPEntry) { e.Roots = []string{"/outra"} }, "fora das raízes autorizadas"},
		// Cenário: Recusa nome de servidor com separador de caminho
		{"server folder contains separator", func(e *ZIPEntry) { e.Folder = "../outro" }, "servidor"},
		// Cenário: Recusa modo de compactação desconhecido
		{"unrecognized archive mode", func(e *ZIPEntry) { e.Mode = "desconhecido" }, "modo"},
		// Cenário: Recusa arquivo remoto de tamanho negativo
		{"negative file size", func(e *ZIPEntry) { e.File.Size = -1 }, "arquivo remoto"},
		// Cenário: Recusa link simbólico como entrada ZIP
		{"symlink", func(e *ZIPEntry) { e.File.Link = true }, "arquivo remoto"},
		// Cenário: Recusa diretório como entrada de arquivo ZIP
		{"directory", func(e *ZIPEntry) { e.File.Directory = true }, "arquivo remoto"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			archive, dest := zipWithControlledDestination(t, 1<<20)
			source, entry := validZipEntry()
			scenario.change(&entry)

			_, err := archive.Add(entry)
			if err == nil || !strings.Contains(err.Error(), scenario.want) {
				t.Fatalf("entrada insegura deve ser rejeitada: %v", err)
			}

			archive.Abort()

			if len(dest.files) != 0 || (scenario.name != "unrecognized archive mode" && source.opened != 0) {
				t.Fatalf("rejeição não pode deixar ZIP parcial ou ler arquivo rejeitado: %+v", dest.files)
			}
		})
	}
}

func TestZipRejectsTruncatedRemoteFile(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-035 — Não publica ZIP se arquivo remoto estiver truncado
	// Dado um fluxo remoto menor que o tamanho anunciado
	// Quando a compactação ler a entrada
	// Então deve informar truncamento e descartar o pacote

	source, entry := validZipEntry()
	entry.File.Size += 10
	source.listings["/logs/jvm"][0].Size = entry.File.Size
	archive, dest := zipWithControlledDestination(t, 1<<20)

	_, err := archive.Add(entry)
	if err == nil || !strings.Contains(err.Error(), "truncado") {
		t.Fatalf("origem com menos bytes que metadados não pode entrar no ZIP: %v", err)
	}

	archive.Abort()

	if len(dest.files) != 0 {
		t.Fatalf("falha deve eliminar pacote parcial: %+v", dest.files)
	}
}

func TestZipRejectsInvalidGzip(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-036 — Descarta ZIP ao encontrar gzip inválido
	// Dado um arquivo de eventos com compressão corrompida
	// Quando a compactação tentar descompactar o log
	// Então deve recusar a origem sem publicar ZIP

	source, entry := validZipEntry()
	newFile := "/logs/jvm/arquivo-corrompido.log.gz"
	source.files[newFile] = []byte("conteúdo que não está em gzip")
	entry.File = remote.Entry{Name: "arquivo-corrompido.log.gz", Path: newFile, Size: int64(len(source.files[newFile]))}
	source.listings["/logs/jvm"] = append(source.listings["/logs/jvm"], entry.File)
	entry.Mode = "events"
	archive, dest := zipWithControlledDestination(t, 1<<20)

	_, err := archive.Add(entry)
	if err == nil {
		t.Fatal("ZIP deve identificar origem gzip corrompida")
	}

	archive.Abort()

	if len(dest.files) != 0 {
		t.Fatalf("falha gzip não pode publicar pacote: %+v", dest.files)
	}
}

func TestRemoteZipWriteFailureRemovesPartialFile(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-037 — Remove ZIP remoto após erro de escrita
	// Dado um destino remoto que falha durante a gravação
	// Quando a compactação tentar confirmar
	// Então deve rejeitar publicação e apagar o arquivo incompleto

	dest := &failingRemoteDestination{memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}}, failWrite: errors.New("destino não consegue gravar ZIP")}

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{
		Remote: dest, RemoteDir: "/dados/logs", PublishRoots: []string{"/dados/logs"}, MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, entry := validZipEntry()
	_, addErr := archive.Add(entry)

	_, finishErr := archive.Finish()
	if addErr == nil && finishErr == nil {
		t.Fatal("falha física de escrita não pode concluir pacote")
	}

	archive.Abort()

	if len(dest.files) != 0 || len(dest.removed) == 0 {
		t.Fatalf("arquivo parcial remoto deve ser removido: %+v", dest)
	}
}

func TestRemoteZipCloseFailureRemovesPartialFile(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-038 — Remove ZIP remoto que falhou ao fechar
	// Dado um escritor remoto que retorna erro na confirmação
	// Quando o pacote tentar ser finalizado
	// Então deve preservar erro e descartar a saída parcial

	dest := &failingRemoteDestination{memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}}, failClose: errors.New("SFTP não confirmou fechamento")}

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{
		Remote: dest, RemoteDir: "/dados/logs", PublishRoots: []string{"/dados/logs"}, MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, entry := validZipEntry()
	if _, err := archive.Add(entry); err != nil {
		t.Fatal(err)
	}

	_, err = archive.Finish()
	if err == nil || !strings.Contains(err.Error(), "fechamento") {
		t.Fatalf("falha ao finalizar arquivo não pode representar ZIP publicado: %v", err)
	}

	archive.Abort()

	if len(dest.files) != 0 || len(dest.removed) == 0 {
		t.Fatalf("ZIP não confirmado deve ser excluído: %+v", dest)
	}
}

func TestCanceledZipSkipsPublication(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-039 — Não publica ZIP após cancelamento
	// Dado um pacote remoto cancelado antes da confirmação
	// Quando a finalização for solicitada
	// Então deve retornar context.Canceled e não manter artefato

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dest := &failingRemoteDestination{memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}}}

	archive, err := NewZIPArchive(ctx, ZIPOptions{Remote: dest, RemoteDir: "/dados/logs",
		PublishRoots: []string{"/dados/logs"}, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Abort()

	_, entry := validZipEntry()
	if _, err := archive.Add(entry); err != nil {
		t.Fatal(err)
	}

	cancel()

	result, err := archive.Finish()
	if !errors.Is(err, context.Canceled) || result != (ZIPResult{}) {
		t.Fatalf("cancelamento antes da publicação deve ser respeitado: %v", err)
	}

	archive.Abort()

	if len(dest.files) != 0 {
		t.Fatalf("ZIP cancelado não deve deixar artefato remoto: %+v", dest.files)
	}
}

func TestLocalZipRejectsInsufficientSpace(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-040 — Exige margem de disco antes de gerar ZIP local
	// Dado um destino com espaço inferior à reserva mínima
	// Quando a compactação local for solicitada
	// Então deve recusar a operação e não criar temporários

	dir := t.TempDir()

	free, _, err := storage.Probe(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Em arquivos locais, pedir uma reserva maior que o espaço livre impede a publicação.
	const impossible = 1024
	if free > impossible*storage.GiB {
		t.Skip("filesystem com mais de 1 TiB livre")
	}

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{LocalDir: dir, MaxBytes: 1024, MinFreeGiB: impossible})
	if err == nil || archive != nil {
		t.Fatalf("reserva inviável deveria impedir ZIP local: %v", err)
	}

	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("ZIP inviável não deve gerar temporários: %+v / %v", files, err)
	}
}

func TestPublishedZipSurvivesLateCleanup(t *testing.T) {
	// Cenário: LOG-ZIP-005 — Preserva ZIP publicado diante de limpeza tardia
	// Dado um pacote ZIP finalizado e publicado
	// Quando uma limpeza for solicitada depois da publicação
	// Então o arquivo publicado deve permanecer no destino
	// E nenhuma remoção da publicação deve ser realizada

	archive, destination := zipWithControlledDestination(t, 1<<20)

	_, entry := validZipEntry()
	if _, err := archive.Add(entry); err != nil {
		t.Fatal(err)
	}

	result, err := archive.Finish()
	if err != nil || result.Path == "" {
		t.Fatalf("ZIP deveria ser publicado: %+v / %v", result, err)
	}

	if err := archive.AbortChecked(); err != nil {
		t.Fatalf("cleanup after publication must succeed: %v", err)
	}

	archive.Abort()

	if len(destination.files) != 1 || len(destination.removed) != 0 {
		t.Fatalf("limpeza tardia não pode apagar publicação íntegra: %+v / %v", destination.files, destination.removed)
	}
}

func TestAbortedZipRejectsFinalizeAndAdd(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-043 — Não reutiliza ZIP descartado para novas entradas
	// Dado um pacote ZIP previamente abortado
	// Quando forem solicitadas novas entradas ou finalização
	// Então deve recusar ambos os procedimentos sem publicar artefato

	archive, destination := zipWithControlledDestination(t, 1<<20)
	_, entry := validZipEntry()

	archive.Abort()

	if _, err := archive.Add(entry); err == nil || !strings.Contains(err.Error(), "finalizado") {
		t.Fatalf("pacote descartado não pode aceitar novas escritas: %v", err)
	}

	if _, err := archive.Finish(); err == nil || !strings.Contains(err.Error(), "finalizado") {
		t.Fatalf("pacote descartado não pode ser finalizado como publicação válida: %v", err)
	}

	if len(destination.files) != 0 {
		t.Fatalf("pacote abortado não pode deixar arquivo remoto: %+v", destination.files)
	}
}

func TestZipSyncFailureClosesDescriptorOnce(t *testing.T) {
	// Cenário: LOG-ZIP-ARCHIVE-044 — Limpa ZIP após falha de sync sem fechar duas vezes
	// Dado um ZIP cujo Sync falha na confirmação
	// Quando a finalização tentar persistir o pacote
	// Então deve preservar o erro, fechar uma vez e remover arquivo incompleto

	dir := t.TempDir()
	cause := errors.New("sincronização do ZIP recusada")
	fs := failingZipIO(errors.New("I/O inesperado"), "")

	var temp *zipTempWithSyncError

	fs.createTemp = func(directory, pattern string) (zipLocalFile, error) {
		file, err := os.CreateTemp(directory, pattern)
		if err != nil {
			return nil, err
		}

		temp = &zipTempWithSyncError{File: file, cause: cause}

		return temp, nil
	}

	archive, err := newZIPArchiveWithIO(context.Background(), ZIPOptions{
		LocalDir: dir, MaxBytes: 1 << 20, MinFreeGiB: 5,
	}, fs)
	if err != nil {
		t.Fatal(err)
	}

	_, entry := validZipEntry()
	if _, err := archive.Add(entry); err != nil {
		t.Fatal(err)
	}

	_, err = archive.Finish()
	if !errors.Is(err, cause) {
		t.Fatalf("falha de Sync precisa impedir publicação: %v", err)
	}

	if err := archive.AbortChecked(); err != nil {
		t.Fatalf("limpeza de ZIP incompleto deve funcionar: %v", err)
	}

	if temp == nil || temp.closes != 1 {
		t.Fatalf("fechamento do temporário não pode ser repetido: %+v", temp)
	}

	contents, err := os.ReadDir(dir)
	if err != nil || len(contents) != 0 {
		t.Fatalf("falha de Sync não pode deixar ZIP parcial ou publicado: %v / %v", contents, err)
	}
}

func TestZipFilesModePreservesOriginalBytes(t *testing.T) {
	// Cenário: Preserva bytes originais no ZIP de arquivos completos
	dir := t.TempDir()

	free, _, err := storage.Probe(dir)
	if err != nil {
		t.Fatal(err)
	}

	if free <= 5*storage.GiB {
		t.Skip("ZIP local exige reserva de 5 GiB")
	}

	source := zipFixture()

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{LocalDir: dir, MaxBytes: 1 << 20, MinFreeGiB: 5})
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Abort()

	entry := source.listings["/logs/jvm"][0]

	got, err := archive.Add(ZIPEntry{Source: source, File: entry, Roots: []string{"/logs"},
		Folder: "10.200.240.29", Mode: "files", Period: zipPeriod()})
	if err != nil || got.Bytes != int64(len(source.files[entry.Path])) || got.Events != 0 {
		t.Fatalf("modo files alterou conteúdo ou contabilizou eventos: %+v / %v", got, err)
	}

	result, err := archive.Finish()
	if err != nil {
		t.Fatal(err)
	}

	reader, err := zip.OpenReader(result.Path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}()

	assertZIPOriginalBytes(t, reader, source.files[entry.Path])
}

func TestAbortCheckedPreservesLocalError(t *testing.T) {
	// Cenário: Preserva erro local ao abortar a operação
	directory := t.TempDir()
	removeFailure := errors.New("dispositivo impediu excluir temporário")
	fs := failingZipIO(errors.New("I/O não esperado"), "")
	removeCalls := 0
	fs.remove = func(string) error {
		removeCalls++
		return removeFailure
	}

	archive, err := newZIPArchiveWithIO(context.Background(), ZIPOptions{
		LocalDir: directory, MaxBytes: 1 << 20, MinFreeGiB: 5,
	}, fs)
	if err != nil {
		t.Fatal(err)
	}

	temp := archive.temp

	first := archive.AbortChecked()
	if !errors.Is(first, removeFailure) || removeCalls != 1 {
		t.Fatalf("remoção local incompleta deve ser reportada: %v / tentativas=%d", first, removeCalls)
	}

	if err := archive.AbortChecked(); !errors.Is(err, removeFailure) || removeCalls != 1 {
		t.Fatalf("repetição deve preservar a falha sem remover outro arquivo: %v", err)
	}

	if _, err := os.Stat(temp); err != nil {
		t.Fatalf("temporário remanescente deve ser identificável para diagnóstico: %v", err)
	}

	if err := os.Remove(temp); err != nil {
		t.Fatal(err)
	}
}

func TestAbortCheckedPreservesCloseError(t *testing.T) {
	// Cenário: Preserva falha no fechamento ao abortar a operação
	directory := t.TempDir()
	closeFailure := errors.New("fechamento local falhou")
	fs := failingZipIO(errors.New("I/O inesperado"), "")

	var closed int

	fs.createTemp = func(directory, pattern string) (zipLocalFile, error) {
		file, err := os.CreateTemp(directory, pattern)
		if err != nil {
			return nil, err
		}

		return &countedTempFile{File: file, closes: &closed, closeErr: closeFailure}, nil
	}

	archive, err := newZIPArchiveWithIO(context.Background(), ZIPOptions{
		LocalDir: directory, MaxBytes: 1 << 20, MinFreeGiB: 5,
	}, fs)
	if err != nil {
		t.Fatal(err)
	}

	if err := archive.AbortChecked(); !errors.Is(err, closeFailure) || closed != 1 {
		t.Fatalf("fechamento temporário não confirmado deve ser observável: %v / fechamentos=%d", err, closed)
	}

	if files, err := os.ReadDir(directory); err != nil || len(files) != 0 {
		t.Fatalf("temporário local deve ser removido mesmo após falha de Close: %+v / %v", files, err)
	}
}

func TestZipNameUsesUTCAndEntropy(t *testing.T) {
	// Cenário: Gera nome de ZIP usando UTC e identificador aleatório
	instant := time.Date(2026, 11, 21, 7, 30, 0, 0, time.FixedZone("BRT", -3*3600))

	name, err := zipFileNameFrom(strings.NewReader("ABCDEF"), instant)
	if err != nil || name != "dex-logs-20261121-103000-414243444546.zip" {
		t.Fatalf("pacote deve ter nome distinto e data UTC, sem sobrescrita: %q / %v", name, err)
	}
}

// Um arquivo temporário já ausente não significa que exista um órfão e
// não pode fazer o comando reportar falha de publicação.
func TestLocalZipAcceptsMissingTemporaryFile(t *testing.T) {
	// Cenário: Aceita ausência do arquivo temporário na limpeza do ZIP
	dir := t.TempDir()
	fs := failingZipIO(errors.New("I/O não deveria falhar"), "")
	removed := 0
	fs.remove = func(filename string) error {
		removed++

		if err := os.Remove(filename); err != nil {
			return err
		}

		return os.ErrNotExist
	}

	archive, err := newZIPArchiveWithIO(context.Background(), ZIPOptions{
		LocalDir: dir, MaxBytes: 1 << 20, MinFreeGiB: 5,
	}, fs)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Abort()

	temp := archive.temp

	_, entry := validZipEntry()
	if _, err := archive.Add(entry); err != nil {
		t.Fatal(err)
	}

	result, err := archive.Finish()
	if err != nil || result.Path == "" || result.CleanupPath != "" || removed != 1 || archive.temp != "" {
		t.Fatalf("arquivo temporário já ausente não pode impedir publicação: %+v / %v", result, err)
	}

	if _, err := os.Stat(temp); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporário removido não pode permanecer no disco: %v", err)
	}

	if _, err := os.Stat(result.Path); err != nil {
		t.Fatalf("ZIP publicado deve existir: %v", err)
	}

	if err := archive.AbortChecked(); err != nil || removed != 1 {
		t.Fatalf("Abort após publicação não pode remover nem repetir limpeza: %v", err)
	}
}

func TestRemoteZipSkipsEmptyPublication(t *testing.T) {
	// Cenário: Evita publicação de ZIP remoto sem conteúdo
	source := zipFixture()

	zipped, target := newRemoteZipForTest(t, 1<<20)
	for _, entry := range source.listings["/logs/jvm"] {
		result, err := zipped.Add(ZIPEntry{Source: source, File: entry, Roots: []string{"/logs"},
			Folder: "192.0.2.10", Mode: "events", Period: zipPeriod(), Search: "NAO_EXISTE"})
		if err != nil || result.Bytes != 0 {
			t.Fatalf("filtro sem correspondência não deve adicionar entrada: %+v / %v", result, err)
		}
	}

	result, err := zipped.Finish()
	if err != nil || result.Path != "" || len(target.files) != 0 {
		t.Fatalf("nenhum ZIP remoto deve ser publicado sem eventos: %+v / %v", result, err)
	}
}

func TestZipSkipsZeroBytePublication(t *testing.T) {
	// Cenário: Evita publicar arquivo ZIP com conteúdo vazio
	source, entry := validZipEntry()
	empty := "/logs/jvm/zero.log"
	source.files[empty] = []byte{}
	entry.File = remote.Entry{Name: "zero.log", Path: empty, Size: 0}
	source.listings["/logs/jvm"] = append(source.listings["/logs/jvm"], entry.File)
	archive, dest := zipWithControlledDestination(t, 1<<20)

	result, err := archive.Add(entry)
	if err != nil || result.Bytes != 0 {
		t.Fatalf("arquivo remoto vazio não deve criar entrada no ZIP: %+v / %v", result, err)
	}

	final, err := archive.Finish()
	if err != nil || final.Path != "" || len(dest.files) != 0 {
		t.Fatalf("pacote sem entradas deve ser descartado: %+v / %v", final, err)
	}
}

func TestFinalizedZipRejectsNewEntries(t *testing.T) {
	// Cenário: Recusa novos arquivos após finalizar ZIP
	archive, dest := zipWithControlledDestination(t, 1<<20)

	_, entry := validZipEntry()
	if _, err := archive.Add(entry); err != nil {
		t.Fatal(err)
	}

	final, err := archive.Finish()
	if err != nil || final.Bytes <= 0 {
		t.Fatalf("ZIP não foi concluído: %+v / %v", final, err)
	}

	if _, err := archive.Add(entry); err == nil || !strings.Contains(err.Error(), "finalizado") {
		t.Fatalf("ZIP publicado não pode receber novas entradas: %v", err)
	}

	if len(dest.files) != 1 {
		t.Fatalf("arquivo publicado deve permanecer íntegro: %+v", dest.files)
	}
}

func TestAbortedZipPreservesSource(t *testing.T) {
	// Cenário: Preserva o arquivo de origem quando a compactação é abortada
	archive, destination := zipWithControlledDestination(t, 1<<20)

	source, entry := validZipEntry()
	if _, err := archive.Add(entry); err != nil {
		t.Fatal(err)
	}

	archive.Abort()

	removed := len(destination.removed)

	archive.Abort()

	if len(destination.removed) != removed || len(destination.files) != 0 {
		t.Fatalf("abortar duas vezes não pode fazer segunda exclusão: %+v", destination.removed)
	}

	raw := source.files[entry.File.Path]
	if len(raw) == 0 || source.opened != 1 {
		t.Fatalf("origem deve permanecer intacta após cancelamento: %d / %d", len(raw), source.opened)
	}
}

func TestPublishedZipRejectsSecondFinalize(t *testing.T) {
	// Cenário: Impede finalizar novamente ZIP já publicado
	archive, destination := zipWithControlledDestination(t, 1<<20)

	_, entry := validZipEntry()
	if _, err := archive.Add(entry); err != nil {
		t.Fatal(err)
	}

	first, err := archive.Finish()
	if err != nil || first.Path == "" {
		t.Fatalf("primeira finalização deve publicar ZIP: %+v / %v", first, err)
	}

	if second, err := archive.Finish(); err == nil || second.Path != "" {
		t.Fatalf("segunda finalização não pode publicar novamente: %+v / %v", second, err)
	}

	if len(destination.files) != 1 {
		t.Fatalf("ZIP finalizado deve permanecer único: %+v", destination.files)
	}
}

func zipFixture() *fakeRemote {
	f := &fakeRemote{
		listings: map[string][]remote.Entry{
			"/logs": {
				{Name: "jvm", Path: "/logs/jvm", Directory: true},
			},
			"/logs/jvm": {
				{Name: "SystemOut.log", Path: "/logs/jvm/SystemOut.log"},
				{Name: "SystemErr.log", Path: "/logs/jvm/SystemErr.log"},
			},
		},
		files: map[string][]byte{
			"/logs/jvm/SystemOut.log": []byte("2026-11-19T10:00:00Z ERROR caso selecionado\n2026-11-20T10:00:00Z INFO fora\n"),
			"/logs/jvm/SystemErr.log": []byte("2026-11-19T10:02:00Z ERROR outra falha\n"),
		},
	}
	for i := range f.listings["/logs/jvm"] {
		entry := &f.listings["/logs/jvm"][i]
		entry.Size = int64(len(f.files[entry.Path]))
	}

	return f
}

func zipPeriod() contract.Period {
	return contract.Period{From: time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 19, 23, 59, 59, 0, time.UTC)}
}

func (r zipWithoutEntropy) Read([]byte) (int, error) { return 0, r.err }

func assertLocalZIPEventPublication(t *testing.T, result ZIPResult) {
	t.Helper()

	stat, err := os.Stat(result.Path)
	if err != nil || stat.Size() != result.Bytes || stat.Mode().Perm() != 0600 {
		t.Fatalf("ZIP não publicado com segurança: %v / %v", stat, err)
	}

	raw, err := os.ReadFile(result.Path)
	if err != nil {
		t.Fatal(err)
	}

	hash := sha256.Sum256(raw)
	if hex.EncodeToString(hash[:]) != result.SHA256 {
		t.Fatal("SHA-256 não corresponde ao ZIP")
	}

	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("ZIP inválido: %v", err)
	}

	if len(reader.File) != 2 {
		t.Fatalf("ZIP deve ter 2 entradas: %d", len(reader.File))
	}

	for _, entry := range reader.File {
		assertLocalZIPEventEntry(t, entry)
	}
}

func assertLocalZIPEventEntry(t *testing.T, entry *zip.File) {
	t.Helper()

	if !strings.HasPrefix(entry.Name, "10.200.240.29/jvm/") || !strings.HasSuffix(entry.Name, ".events.log") {
		t.Fatalf("nome de entrada inesperado: %s", entry.Name)
	}

	r, err := entry.Open()
	if err != nil {
		t.Fatal(err)
	}

	data, err := io.ReadAll(r)
	if closeErr := r.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}

	if err != nil || !bytes.Contains(data, []byte("ERROR")) || bytes.Contains(data, []byte("fora")) {
		t.Fatalf("conteúdo errado em %s: %s / %v", entry.Name, data, err)
	}
}

func assertZIPRotationReadCount(t *testing.T, stage, openCalls int) {
	t.Helper()

	if stage == 1 && openCalls != 0 {
		t.Fatal("instabilidade identificada antes do download não deve abrir arquivo")
	}

	if stage == 2 && openCalls != 1 {
		t.Fatalf("após download, estabilidade deve ser reavaliada: %d", openCalls)
	}
}

func assertUnsafeZIPDestination(t *testing.T, archive *ZIPArchive, err, cause error, stage, directory string) {
	t.Helper()

	if err == nil || archive != nil {
		t.Fatalf("pré-condição local inválida não pode abrir ZIP: %+v / %v", archive, err)
	}

	if stage != "espaço insuficiente" && !errors.Is(err, cause) {
		t.Fatalf("erro real da operação precisa ser preservado: %v", err)
	}

	files, readErr := os.ReadDir(directory)
	if readErr != nil || len(files) != 0 {
		t.Fatalf("falha de criação não pode deixar temporário: %+v / %v", files, readErr)
	}
}

func assertZIPPersistenceFailure(t *testing.T, added ZIPEntryResult, final ZIPResult, addErr, finishErr, cause error, stage, dir string) {
	t.Helper()

	if addErr == nil && finishErr == nil {
		t.Fatalf("pacote não pode ser publicado após falha em %q: %+v / %+v", stage, added, final)
	}

	received := addErr
	if received == nil {
		received = finishErr
	}

	if stage != "espaço esgotado durante escrita" && !errors.Is(received, cause) {
		t.Fatalf("erro de persistência deve preservar sua causa: %v", received)
	}

	if stage == "espaço esgotado durante escrita" &&
		!strings.Contains(received.Error(), "reserva de 5 GiB") {
		t.Fatalf("não exceder reserva local durante ZIP: %v", received)
	}

	files, readErr := os.ReadDir(dir)
	if readErr != nil || len(files) != 0 {
		t.Fatalf("ZIP incompleto não pode deixar artefatos: %+v / %v", files, readErr)
	}
}

func assertZIPCleanupResult(t *testing.T, archive *ZIPArchive, got ZIPResult, finishErr, cause error, temp string, removed int) {
	t.Helper()

	if !errors.Is(finishErr, cause) || got.Path != archive.target ||
		got.Bytes <= 0 || got.SHA256 == "" || got.CleanupPath != temp || !archive.published ||
		removed != 1 || !strings.Contains(finishErr.Error(), temp) ||
		!strings.Contains(finishErr.Error(), got.Path) {
		t.Fatalf("ZIP íntegro deve ser identificável mesmo quando a limpeza falha: %+v / %v", got, finishErr)
	}
}

func assertZIPCleanupPublication(t *testing.T, got ZIPResult, temp string) {
	t.Helper()

	payload, err := os.ReadFile(got.Path)
	if err != nil {
		t.Fatalf("ZIP publicado não pode ser removido pela limpeza: %v", err)
	}

	hash := sha256.Sum256(payload)
	if got.Bytes != int64(len(payload)) || got.SHA256 != hex.EncodeToString(hash[:]) {
		t.Fatalf("tamanho e checksum publicados devem permanecer íntegros: %+v", got)
	}

	opened, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil || len(opened.File) != 1 {
		t.Fatalf("ZIP publicado deve continuar legível após falha de limpeza: %v", err)
	}

	if _, err := os.Stat(temp); err != nil {
		t.Fatalf("a falha de limpeza não pode ser escondida como remoção concluída: %v", err)
	}
}

func assertRemoteZIPEventPublication(t *testing.T, result ZIPResult, payload *bytes.Buffer) {
	t.Helper()

	hash := sha256.Sum256(payload.Bytes())
	if hex.EncodeToString(hash[:]) != result.SHA256 {
		t.Fatal("checksum do ZIP publicado não corresponde aos bytes enviados")
	}

	reader, err := zip.NewReader(bytes.NewReader(payload.Bytes()), int64(payload.Len()))
	if err != nil || len(reader.File) != 2 {
		t.Fatalf("destino deve receber ZIP com duas entradas: %v", err)
	}

	for _, entry := range reader.File {
		assertRemoteZIPEventEntry(t, entry)
	}
}

func assertRemoteZIPEventEntry(t *testing.T, entry *zip.File) {
	t.Helper()

	if !strings.HasPrefix(entry.Name, "192.0.2.10/jvm/") ||
		!strings.HasSuffix(entry.Name, ".events.log") {
		t.Fatalf("layout incorreto no ZIP remoto: %q", entry.Name)
	}

	r, err := entry.Open()
	if err != nil {
		t.Fatal(err)
	}

	data, readErr := io.ReadAll(r)

	closeErr := r.Close()
	if readErr != nil || closeErr != nil || !bytes.Contains(data, []byte("ERROR")) ||
		bytes.Contains(data, []byte("INFO fora")) {
		t.Fatalf("arquivo compactado deve conter somente eventos selecionados: %q / %v", data, readErr)
	}
}

func assertZIPOriginalBytes(t *testing.T, reader *zip.ReadCloser, content []byte) {
	t.Helper()

	if len(reader.File) != 1 || reader.File[0].Name != "10.200.240.29/jvm/SystemOut.log" {
		t.Fatalf("entrada integral incorreta: %+v", reader.File)
	}

	r, err := reader.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}

	payload, err := io.ReadAll(r)
	if closeErr := r.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}

	if err != nil || !bytes.Equal(payload, content) {
		t.Fatalf("conteúdo original alterado: %s / %v", payload, err)
	}
}

func failingZIPProbe(failure error, stage string) func(string) (int64, string, error) {
	probes := 0

	return func(string) (int64, string, error) {
		probes++
		if stage == "falha de sondagem" ||
			stage == "falha de sondagem durante escrita" && probes > 1 {
			return 0, "", failure
		}

		if stage == "espaço insuficiente" ||
			stage == "espaço esgotado durante escrita" && probes > 1 {
			return 5 * storage.GiB, "", nil
		}

		return 10 * storage.GiB, "", nil
	}
}

func failingZipIO(failure error, stage string) zipLocalIO {
	fs := systemZipLocalIO()
	fs.probe = failingZIPProbe(failure, stage)

	if stage == "diretório de saída inacessível" {
		fs.mkdir = func(string) error { return failure }
	}

	if stage == "criação de temporário indisponível" {
		fs.createTemp = func(string, string) (zipLocalFile, error) { return nil, failure }
	}

	if stage == "chmod" || stage == "sync" || stage == "close" {
		fs.createTemp = func(dir, pattern string) (zipLocalFile, error) {
			file, err := os.CreateTemp(dir, pattern)
			if err != nil {
				return nil, err
			}

			return &temporaryFileFailure{
				File: file, cause: failure, failChmod: stage == "chmod",
				failSync: stage == "sync", failClose: stage == "close",
			}, nil
		}
	}

	if stage == "publicação recusada" {
		fs.publish = func(string, string) error { return failure }
	}

	return fs
}

func newRemoteZipForTest(t *testing.T, maxBytes int64) (*ZIPArchive, *memoryWriter) {
	t.Helper()

	target := &memoryWriter{files: map[string]*bytes.Buffer{}}

	zipped, err := NewZIPArchive(context.Background(), ZIPOptions{
		Remote: target, RemoteDir: "/dados/logs",
		PublishRoots: []string{"/dados/logs"}, MaxBytes: maxBytes,
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(zipped.Abort)

	return zipped, target
}

func zipWithControlledDestination(t *testing.T, limit int64) (*ZIPArchive, *failingRemoteDestination) {
	t.Helper()

	destination := &failingRemoteDestination{memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}}}

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{
		Remote: destination, RemoteDir: "/dados/logs", PublishRoots: []string{"/dados/logs"},
		MaxBytes: limit,
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(archive.Abort)

	return archive, destination
}
func validZipEntry() (*fakeRemote, ZIPEntry) {
	source := zipFixture()
	entry := source.listings["/logs/jvm"][0]

	return source, ZIPEntry{
		Source: source, File: entry, Roots: []string{"/logs"},
		Folder: "192.0.2.10", Mode: "files",
	}
}

func (f *zipTempWithSyncError) Sync() error {
	return f.cause
}

func (f *zipTempWithSyncError) Close() error {
	f.closes++
	return f.File.Close()
}
