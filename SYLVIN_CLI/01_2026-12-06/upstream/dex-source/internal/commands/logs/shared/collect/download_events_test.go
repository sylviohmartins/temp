package collect

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

// A descompactação e a filtragem acontecem com bytes e arquivos reais.
// Somente a sondagem de espaço é isolada para o teste não depender de ter
// 5 GiB livres no executor local.
func TestGzipEventDownloadPreservesMatchesOnly(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-001 — Filtra eventos gzip e impede sobrescrita
	// Dado um log gzip com eventos fora e dentro do período selecionado
	// Quando a coleta de eventos for publicada
	// Então deve preservar somente as ocorrências autorizadas com checksum e permissão privada
	// E deve rejeitar uma segunda publicação no mesmo destino

	var packed bytes.Buffer

	writer := gzip.NewWriter(&packed)

	sourceText := "2026-11-18T10:00:00Z ERROR antiga\n" +
		"2026-11-19T10:00:00Z ERROR incidente selecionado\n" +
		"2026-11-19T11:00:00Z INFO normal\n"
	if _, err := writer.Write([]byte(sourceText)); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	source, req := failingEventSource(t)
	filename := "/logs/JVM/SystemOut.log.gz"
	source.files = map[string][]byte{filename: packed.Bytes()}
	source.listings["/logs/JVM"] = []remote.Entry{{
		Name: "SystemOut.log.gz", Path: filename, Size: int64(packed.Len()),
	}}
	req.RemoteFile = filename

	fs := failingPublicationIO(errors.New("não utilizada"), "")

	got, err := downloadEventsWithIO(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20}, fs)
	if err != nil {
		t.Fatalf("arquivo gzip íntegro deve ser processado: %v", err)
	}

	if got.Events != 1 || got.Bytes <= 0 || got.SHA256 == "" || got.LocalFile == "" {
		t.Fatalf("somente a ocorrência selecionada deve ser publicada: %+v", got)
	}

	assertFilteredGzipPublication(t, got)

	_, err = downloadEventsWithIO(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20}, fs)
	if err == nil || !strings.Contains(err.Error(), "destino já existe") {
		t.Fatalf("nova coleta não pode sobrescrever publicação anterior: %v", err)
	}
}

func TestEventDownloadPublishesPrivateChecksummedFile(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-002 — Publica eventos selecionados sem alterar a origem
	// Dado um log com eventos de períodos e níveis diferentes
	// Quando o filtro de eventos for aplicado
	// Então deve publicar somente a ocorrência selecionada e seu checksum em arquivo privado
	// E deve preservar a origem e impedir sobrescrita

	data := []byte("2026-11-18T10:00:00Z ERROR antigo\n2026-11-19T10:00:00Z ERROR selecionado\n2026-11-19T11:00:00Z INFO normal\n2026-11-20T10:00:00Z ERROR futuro\n")
	original := append([]byte(nil), data...)
	source, req := prepareEventDownload(t, "/logs/JVM/SystemOut.log", data)

	got, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}

	if got.Events != 1 || got.Bytes <= 0 || got.SHA256 == "" ||
		got.RemoteFile != req.RemoteFile {
		t.Fatalf("somente o evento selecionado deve ser publicado: %+v", got)
	}

	published := assertFilteredEventPublication(t, got)

	if !bytes.Equal(data, original) {
		t.Fatal("download não pode modificar a origem")
	}

	second, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || !strings.Contains(err.Error(), "destino já existe") || second.LocalFile != "" {
		t.Fatalf("download repetido deve recusar sobrescrita: %+v / %v", second, err)
	}

	after, err := os.ReadFile(got.LocalFile)
	if err != nil || !bytes.Equal(after, published) {
		t.Fatalf("publicação recusada não pode modificar arquivo anterior: %v", err)
	}
}

func TestEventDownloadSkipsEmptyMatches(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-003 — Não publica arquivo quando nenhum evento corresponde
	// Dado um log sem eventos compatíveis com o filtro
	// Quando a coleta for executada
	// Então não deve publicar arquivo vazio nem deixar temporários

	source, req := prepareEventDownload(t, "/logs/app.log",
		[]byte("2026-11-19T10:00:00Z INFO saudável\n"))

	got, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERRO_INEXISTENTE", Level: ""}, MaxOutput: 1 << 20})
	if err != nil || got.Bytes != 0 || got.Events != 0 || got.LocalFile != "" {
		t.Fatalf("sem evento não deve haver artefato no destino: %+v / %v", got, err)
	}

	var count int

	if err := filepath.Walk(req.Workspace, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() {
			count++
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatalf("consulta sem correspondências não pode deixar temporários: %d", count)
	}
}

func TestGzipEventDownloadStreamsFilteredContent(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-004 — Filtra log gzip no fluxo de descompactação
	// Dado um log gzip com evento anterior e evento selecionado
	// Quando os eventos forem extraídos
	// Então deve publicar apenas o conteúdo selecionado sem conservar o log integral

	var zipData bytes.Buffer

	writer := gzip.NewWriter(&zipData)
	if _, err := writer.Write([]byte("2026-11-18T10:00:00Z ERROR anterior\n2026-11-19T10:00:00Z ERROR escolhido\n")); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	source, req := prepareEventDownload(t, "/logs/app.log.gz", zipData.Bytes())

	got, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if err != nil || got.Events != 1 || got.Bytes == 0 {
		t.Fatalf("arquivo gzip deve ser filtrado sem staging do log completo: %+v / %v", got, err)
	}

	payload, err := os.ReadFile(got.LocalFile)
	if err != nil || !bytes.Contains(payload, []byte("ERROR escolhido")) || bytes.Contains(payload, []byte("anterior")) {
		t.Fatalf("saída descompactada deve conter só os eventos selecionados: %s / %v", payload, err)
	}
}

func TestEventDownloadRejectsOutputLimit(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-005 — Respeita limite físico do arquivo de eventos
	// Dado um filtro cuja saída excede o limite permitido
	// Quando a coleta tentar publicar eventos
	// Então deve recusar a saída e remover arquivos parciais

	source, req := prepareEventDownload(t, "/logs/app.log",
		[]byte("2026-11-19T10:00:00Z ERROR caso-grande-de-teste\n"))

	_, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 4})
	if err == nil {
		t.Fatal("limite físico de saída deve impedir publicação")
	}

	var left int

	if walkErr := filepath.Walk(req.Workspace, func(_ string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if !info.IsDir() {
			left++
		}

		return nil
	}); walkErr != nil {
		t.Fatal(walkErr)
	}

	if left != 0 {
		t.Fatalf("saída parcial deve ser removida após falha: %d arquivos", left)
	}
}

func TestEventDownloadCancelsBeforePublication(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-007 — Interrompe coleta de eventos com contexto cancelado
	// Dado um contexto cancelado antes de iniciar a publicação
	// Quando a coleta de eventos for solicitada
	// Então deve preservar context.Canceled

	source, req := prepareEventDownload(t, "/logs/app.log",
		[]byte("2026-11-19T10:00:00Z ERROR evento\n"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := DownloadEvents(ctx, source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento deve interromper operação sem publicação: %v", err)
	}
}

// Esses cenários falham antes de qualquer criação de arquivo: devem permanecer
// independentes do espaço livre da máquina de CI.
func TestEventDownloadValidatesDestinationBeforeRead(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-008 — Recusa destino inválido antes de abrir a origem
	// Dado um destino com workspace, regras ou limites inválidos
	// Quando o download de eventos for solicitado
	// Então deve rejeitar o contrato local sem abrir o log remoto
	// E não deve produzir arquivos no destino

	for _, tc := range []struct {
		name   string
		change func(*DownloadRequest, *int64)
		want   string
	}{
		// Cenário: Recusa destino de eventos sem diretório de trabalho
		{"workspace ausente", func(req *DownloadRequest, _ *int64) { req.Workspace = "" }, "obrigatórios"},
		// Cenário: Recusa limite de leitura de eventos zerado
		{"limite de leitura ausente", func(req *DownloadRequest, _ *int64) { req.MaxBytes = 0 }, "obrigatórios"},
		// Cenário: Recusa reserva de disco inferior a cinco GiB
		{"reserva inferior a cinco GiB", func(req *DownloadRequest, _ *int64) { req.MinFreeGiB = 4 }, "obrigatórios"},
		// Cenário: Recusa limite de saída de eventos zerado
		{"missing output limit", func(_ *DownloadRequest, max *int64) { *max = 0 }, "obrigatórios"},
		// Cenário: Recusa destino de eventos sem organização
		{"missing organization", func(req *DownloadRequest, _ *int64) { req.Org = "" }, "identificador"},
		// Cenário: Recusa identificador de projeto com travessia de diretórios
		{"projeto com travessia", func(req *DownloadRequest, _ *int64) { req.Project = "../private" }, "identificador"},
		// Cenário: Recusa identificador de ambiente com quebra de linha
		{"ambiente com quebra de linha", func(req *DownloadRequest, _ *int64) { req.Environment = "prod\nother" }, "identificador"},
		// Cenário: Recusa identificador de servidor contendo barra
		{"servidor com barra", func(req *DownloadRequest, _ *int64) { req.Server = "host/outro" }, "identificador"},
		// Cenário: Recusa identificador de servidor com travessia de diretórios
		{"server ID traversal", func(req *DownloadRequest, _ *int64) { req.Server = "../outside" }, "identificador"},
		// Cenário: Recusa origem fora das raízes autorizadas
		{"source outside allowed roots", func(req *DownloadRequest, _ *int64) { req.RemoteFile = "/etc/passwd" }, "fora das raízes autorizadas"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, req := testDownloadSource()
			workspace := t.TempDir()
			req.Workspace = workspace
			maxOutput := int64(1 << 20)
			tc.change(&req, &maxOutput)

			source := &failingDownloadSource{fakeRemote: newLogFixture()}

			result, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "", Level: ""}, MaxOutput: maxOutput})
			if err == nil || result.LocalFile != "" || !strings.Contains(err.Error(), tc.want) ||
				source.listCalls != 0 || source.openCalls != 0 {
				t.Fatalf("pré-condição %s não pode consultar o servidor: %+v / %v / list=%d open=%d",
					tc.name, result, err, source.listCalls, source.openCalls)
			}

			if files, readErr := os.ReadDir(workspace); readErr != nil || len(files) != 0 {
				t.Fatalf("invalid options must leave workspace empty: %+v / %v", files, readErr)
			}
		})
	}
}

func TestEventDownloadValidatesMetadataBeforeOpen(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-009 — Valida metadados de eventos antes da abertura remota
	// Dado um log remoto com metadados de listagem inconsistentes
	// Quando o download de eventos for solicitado
	// Então deve rejeitar a origem sem abrir seu conteúdo

	for _, tc := range []struct {
		name   string
		change func(*fakeRemote, *DownloadRequest)
		want   string
	}{
		// Cenário: Informa quando o diretório remoto desaparece antes da leitura
		{"pasta remota desapareceu", func(f *fakeRemote, _ *DownloadRequest) { delete(f.listings, "/logs/Cluster_A") }, "directory not found"},
		// Cenário: Recusa log removido durante a rotação
		{"log removed during rotation", func(f *fakeRemote, _ *DownloadRequest) { f.listings["/logs/Cluster_A"] = nil }, "não encontrado"},
		// Cenário: Recusa link simbólico como origem de eventos
		{"entry is symlink", func(f *fakeRemote, _ *DownloadRequest) { f.listings["/logs/Cluster_A"][0].Link = true }, "não encontrado"},
		// Cenário: Recusa diretório como arquivo de eventos
		{"entry is directory", func(f *fakeRemote, _ *DownloadRequest) { f.listings["/logs/Cluster_A"][0].Directory = true }, "não encontrado"},
		// Cenário: Recusa log de tamanho desconhecido antes de abrir eventos
		{"tamanho desconhecido", func(f *fakeRemote, _ *DownloadRequest) { f.listings["/logs/Cluster_A"][0].Size = -1 }, "não encontrado"},
		// Cenário: Recusa arquivo de eventos acima do orçamento
		{"file exceeds budget", func(_ *fakeRemote, req *DownloadRequest) { req.MaxBytes = 1 }, "--max-file-size"},
		// Cenário: Recusa raiz compacta sem autorização
		{"unauthorized compact layout root", func(_ *fakeRemote, req *DownloadRequest) {
			req.CompactLayout = true
			req.RelativeRoot = "/outra-equipe"
		}, "fora das raízes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newLogFixture()
			_, req := testDownloadSource()
			req.Workspace = t.TempDir()
			tc.change(f, &req)
			source := &failingDownloadSource{fakeRemote: f}

			result, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
			if err == nil || !strings.Contains(err.Error(), tc.want) || result.LocalFile != "" || source.openCalls != 0 {
				t.Fatalf("metadados inconsistentes não podem abrir log: %+v / %v / open=%d", result, err, source.openCalls)
			}

			assertNoEventPublication(t, req)
		})
	}
}

func TestEventDownloadRejectsCorruptGzipHeader(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-010 — Não publica eventos de gzip com cabeçalho corrompido
	// Dado um arquivo remoto com cabeçalho gzip inválido
	// Quando a extração de eventos for iniciada
	// Então deve falhar sem publicar a saída

	source := &failingDownloadSource{fakeRemote: newLogFixture()}
	_, req := testDownloadSource()
	req.Workspace = t.TempDir()
	req.RemoteFile = "/logs/Cluster_A/SystemOut.log.gz"
	source.listings["/logs/Cluster_A"] = []remote.Entry{{
		Name: "SystemOut.log.gz", Path: req.RemoteFile, Size: 16,
	}}
	source.onOpen = func(string, int64) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("isto-nao-eh-gzip")), nil
	}

	result, err := downloadEventsWithIO(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "", Level: ""}, MaxOutput: 1 << 20}, failingPublicationIO(errors.New("não deve ser invocado"), ""))
	if !errors.Is(err, gzip.ErrHeader) || result.LocalFile != "" || source.openCalls != 1 {
		t.Fatalf("log corrompido não pode ser publicado: %+v / %v", result, err)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestEventDownloadRejectsTruncatedSource(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-011 — Recusa log menor que o tamanho anunciado
	// Dado um log que termina antes do tamanho declarado pela origem
	// Quando o filtro tentar ler o conteúdo
	// Então deve abortar a coleta por arquivo encurtado

	source, req := failingEventSource(t)
	entry := source.listings["/logs/JVM"][0]
	entry.Size += 100
	source.listings["/logs/JVM"][0] = entry

	_, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || !strings.Contains(err.Error(), "encurtado durante a coleta") {
		t.Fatalf("tamanho anunciado maior que o real deve abortar transferência: %v", err)
	}

	assertNoEventPublication(t, req)
}

func TestEventDownloadRejectsConcurrentDestination(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-012 — Preserva publicação concorrente durante filtragem
	// Dado um destino criado por outra operação enquanto eventos são filtrados
	// Quando a coleta tentar publicar o resultado
	// Então deve rejeitar a sobrescrita e preservar o arquivo concorrente

	source, req := failingEventSource(t)
	target := filepath.Join(req.Workspace, req.Server, "JVM", "SystemOut.log.events.log")
	original := []byte("arquivo gerado por operação concorrente\n")
	source.onList = func(call int, entries []remote.Entry) ([]remote.Entry, error) {
		if call == 2 {
			if err := os.WriteFile(target, original, 0600); err != nil {
				t.Fatal(err)
			}
		}

		return entries, nil
	}

	_, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || !strings.Contains(err.Error(), "não foi possível publicar sem sobrescrever") {
		t.Fatalf("publicação concorrente deve impedir sobrescrita: %v", err)
	}

	data, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(data, original) {
		t.Fatalf("coleta não pode substituir a publicação vencedora: %q / %v", data, err)
	}

	files, err := os.ReadDir(filepath.Dir(target))
	if err != nil || len(files) != 1 || files[0].Name() != filepath.Base(target) {
		t.Fatalf("somente artefato concorrente deve permanecer: %+v / %v", files, err)
	}
}

func TestEventDownloadPreservesExistingDirectory(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-013 — Recusa destino que já é diretório
	// Dado um diretório preexistente com o nome do arquivo de eventos
	// Quando a coleta tentar usar esse destino
	// Então deve recusar a publicação antes de abrir o log
	// E deve preservar o diretório original

	source, req := failingEventSource(t)

	target := filepath.Join(req.Workspace, req.Server, "JVM", "SystemOut.log.events.log")
	if err := os.MkdirAll(target, 0700); err != nil {
		t.Fatal(err)
	}

	_, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || !strings.Contains(err.Error(), "destino já existe") || source.openCalls != 0 {
		t.Fatalf("diretório preexistente deve impedir abertura remota e sobrescrita: %v", err)
	}

	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		t.Fatalf("destino original deve permanecer diretório: %v", err)
	}
}

func TestEventDownloadChecksSpaceBeforeOpen(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-014 — Protege reserva local antes de ler eventos
	// Dado um workspace sem a margem de espaço requerida
	// Quando a coleta de eventos for solicitada
	// Então deve falhar antes de abrir o log remoto
	// E não deve criar pastas de saída

	source, req := failingEventSource(t)

	free, _, err := storage.Probe(req.Workspace)
	if err != nil {
		t.Fatal(err)
	}

	req.MinFreeGiB = int(free/storage.GiB) + 1

	_, err = DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || !strings.Contains(err.Error(), "espaço local abaixo") ||
		source.openCalls != 0 {
		t.Fatalf("reserva do usuário deve ser preservada antes do download: %v", err)
	}

	files, err := os.ReadDir(req.Workspace)
	if err != nil || len(files) != 0 {
		t.Fatalf("falha de reserva não pode criar pasta da aplicação: %+v / %v", files, err)
	}
}

func TestEventDownloadRejectsInaccessibleWorkspace(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-015 — Recusa workspace sem acesso sem ler origem remota
	// Dado um caminho de saída bloqueado por arquivo existente
	// Quando a coleta de eventos for solicitada
	// Então deve rejeitar o destino e preservar o bloqueador

	source, req := failingEventSource(t)

	blocked := filepath.Join(t.TempDir(), "bloqueio")
	if err := os.WriteFile(blocked, []byte("não é uma pasta"), 0600); err != nil {
		t.Fatal(err)
	}

	req.Workspace = filepath.Join(blocked, "logs")

	_, transferErr := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if transferErr == nil || source.openCalls != 0 {
		t.Fatalf("caminho de saída inacessível não pode iniciar transferência: %v", transferErr)
	}

	data, readErr := os.ReadFile(blocked)
	if readErr != nil || string(data) != "não é uma pasta" {
		t.Fatalf("falha no destino não pode alterar arquivo bloqueador: %v", readErr)
	}
}

func TestEventDownloadRejectsSymlinkDestination(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-018 — Não grava eventos por link simbólico de destino
	// Dado um diretório de publicação representado por link simbólico
	// Quando a coleta de eventos for solicitada
	// Então deve rejeitar o destino sem escrever fora do workspace

	source, req := failingEventSource(t)
	outside := t.TempDir()

	alias := filepath.Join(req.Workspace, req.Server)
	if err := os.Symlink(outside, alias); err != nil {
		t.Skip(err)
	}

	_, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || source.openCalls != 0 {
		t.Fatalf("pasta simbólica não pode receber logs: %v", err)
	}

	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("symlink não pode permitir escrita fora do destino: %v / %+v", err, entries)
	}
}

func TestEventDownloadRejectsRemoteOpenFailure(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-019 — Propaga falha de abertura remota
	// Dado um servidor que recusa abrir o log por falta de permissão
	// Quando a coleta de eventos for solicitada
	// Então deve preservar o erro original após uma tentativa

	source, req := failingEventSource(t)
	reason := errors.New("permissão de leitura revogada pelo servidor")
	source.onOpen = func(string, int64) (io.ReadCloser, error) { return nil, reason }

	_, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if !errors.Is(err, reason) || source.openCalls != 1 {
		t.Fatalf("erro de leitura remota deve ser preservado: %v", err)
	}

	assertNoEventPublication(t, req)
}

func TestEventDownloadCleansUpRotatedSource(t *testing.T) {
	// Cenário: LOG-EVENT-DOWNLOAD-020 — Detecta rotação de log durante coleta de eventos
	// Dado um log cujos metadados mudam entre as verificações
	// Quando a coleta tentar finalizar
	// Então deve rejeitar o arquivo instável sem publicar dados

	for _, tc := range []struct {
		name   string
		change func(int, []remote.Entry) ([]remote.Entry, error)
		want   string
	}{
		// Cenário: Detecta alteração do tamanho do log durante a coleta
		{"tamanho alterado", func(call int, entries []remote.Entry) ([]remote.Entry, error) {
			if call == 2 {
				entries[0].Size++
			}

			return entries, nil
		}, "alterado durante"},
		// Cenário: Detecta desaparecimento do log durante a coleta
		{"arquivo desapareceu", func(call int, entries []remote.Entry) ([]remote.Entry, error) {
			if call == 2 {
				return nil, nil
			}

			return entries, nil
		}, "desapareceu durante"},
		// Cenário: Propaga falha de rede após a leitura do log
		{"network failure after read", func(call int, entries []remote.Entry) ([]remote.Entry, error) {
			if call == 2 {
				return nil, errors.New("link SFTP interrompido")
			}

			return entries, nil
		}, "link SFTP interrompido"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, req := failingEventSource(t)
			source.onList = tc.change

			_, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
			if err == nil || !strings.Contains(err.Error(), tc.want) || source.listCalls != 2 {
				t.Fatalf("arquivo instável não pode ser publicado: %v, listagens=%d", err, source.listCalls)
			}

			assertNoEventPublication(t, req)
		})
	}
}

func TestEventDownloadAvoidsDuplicateTags(t *testing.T) {
	// Cenário: Evita etiquetas duplicadas na coleta de eventos
	result := EventDownload{
		DownloadResult: DownloadResult{
			RemoteFile: "/logs/app.log",
			LocalFile:  "/tmp/app.log.events.log",
			Bytes:      123,
			SHA256:     "abc123",
		},
		Events:       2,
		UnknownDates: 1,
	}

	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Count(string(data), `"bytes":`) != 1 {
		t.Fatalf("campo bytes deve aparecer uma única vez: %s", data)
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}

	for name, expected := range map[string]string{
		"remote_file":   `"/logs/app.log"`,
		"local_file":    `"/tmp/app.log.events.log"`,
		"bytes":         "123",
		"events":        "2",
		"unknown_dates": "1",
		"sha256":        `"abc123"`,
	} {
		if string(fields[name]) != expected {
			t.Errorf("campo %s: esperado %s, recebido %s", name, expected, fields[name])
		}
	}
}

func TestEventDownloadCleansUpReadFailure(t *testing.T) {
	// Cenário: Remove temporários de eventos após falha de leitura
	source, req := failingEventSource(t)
	source.onOpen = func(string, int64) (io.ReadCloser, error) { return &readerWithError{}, nil }

	_, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || !strings.Contains(err.Error(), "fluxo remoto interrompido") {
		t.Fatalf("falha durante leitura não pode resultar em publicação: %v", err)
	}

	assertNoEventPublication(t, req)
}

func assertFilteredGzipPublication(t *testing.T, got EventDownload) {
	t.Helper()

	published, err := os.ReadFile(got.LocalFile)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(published, []byte("ERROR incidente selecionado")) ||
		bytes.Contains(published, []byte("antiga")) ||
		bytes.Contains(published, []byte("normal")) {
		t.Fatalf("período e pesquisa precisam filtrar os bytes descompactados: %q", published)
	}

	sum := sha256.Sum256(published)
	if got.SHA256 != hex.EncodeToString(sum[:]) || got.Bytes != int64(len(published)) {
		t.Fatalf("metadados devem corresponder ao conteúdo publicado: %+v", got)
	}

	if info, err := os.Stat(got.LocalFile); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("arquivo deve ter permissão privada: %v / %v", info, err)
	}
}

func assertFilteredEventPublication(t *testing.T, got EventDownload) []byte {
	t.Helper()

	published, err := os.ReadFile(got.LocalFile)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(published, []byte("ERROR selecionado")) ||
		bytes.Contains(published, []byte("antigo")) ||
		bytes.Contains(published, []byte("normal")) ||
		bytes.Contains(published, []byte("futuro")) {
		t.Fatalf("filtro temporal e textual não foi aplicado ao arquivo: %q", published)
	}

	hash := sha256.Sum256(published)
	if hex.EncodeToString(hash[:]) != got.SHA256 || int64(len(published)) != got.Bytes {
		t.Fatalf("checksum e bytes devem representar o arquivo realmente gravado: %+v", got)
	}

	info, err := os.Stat(got.LocalFile)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("arquivo local deve ser privado: %v / %v", info, err)
	}

	return published
}

func integrationEventPeriod() contract.Period {
	return contract.Period{
		From:  time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}
}

func prepareEventDownload(t *testing.T, filename string, payload []byte) (*memoryReader, DownloadRequest) {
	t.Helper()
	dir := t.TempDir()

	available, _, err := storage.Probe(dir)
	if err != nil {
		t.Fatal(err)
	}

	if available <= 6*storage.GiB {
		t.Skip("integração local exige pelo menos 5 GiB de reserva disponível")
	}

	source := &memoryReader{filename: filename, content: payload}

	return source, DownloadRequest{
		Roots:      []string{"/logs"},
		RemoteFile: filename,
		Workspace:  dir,
		Org:        "acme", Project: "app", Environment: "development", Server: "192.0.2.10",
		MaxBytes: 1 << 20, MinFreeGiB: 5,
	}
}

func failingEventSource(t *testing.T) (*failingDownloadSource, DownloadRequest) {
	t.Helper()

	payload := []byte("2026-11-19T10:00:00Z ERROR autenticacao indisponivel\n2026-11-19T10:01:00Z INFO normal\n")
	filename := "/logs/JVM/SystemOut.log"
	client := &failingDownloadSource{fakeRemote: &fakeRemote{
		files: map[string][]byte{filename: payload},
		listings: map[string][]remote.Entry{
			"/logs/JVM": {{Name: "SystemOut.log", Path: filename, Size: int64(len(payload))}},
		},
	}}
	request := DownloadRequest{
		Roots: []string{"/logs"}, RemoteFile: filename, Workspace: t.TempDir(),
		Org: "acme", Project: "app", Environment: "development", Server: "192.0.2.10",
		MaxBytes: 1 << 20, MinFreeGiB: 5, CompactLayout: true, RelativeRoot: "/logs",
	}

	return client, request
}

func assertNoEventPublication(t *testing.T, req DownloadRequest) {
	t.Helper()

	count := 0

	err := filepath.Walk(req.Workspace, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() {
			count++
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatalf("saída recusada deixou %d arquivo(s) parcial(is)", count)
	}
}
