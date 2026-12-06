package collect

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
)

type interruptedReader struct {
	emitted bool
	cause   error
}

type rejectingWriter struct{ cause error }

type shortEventWriter struct{ written bytes.Buffer }

type failingEventWriter struct{ cause error }

type countedInput struct {
	io.ReadCloser
	count    *int
	closeErr error
}

type countedSource struct {
	remote.Client
	closes   int
	closeErr error
}

type countedOutput struct {
	io.WriteCloser
	count   *int
	onClose func()
}

type countedDestination struct {
	*failingRemoteDestination
	closes  int
	onClose func()
}

type countedTempFile struct {
	*os.File
	closes   *int
	onClose  func()
	closeErr error
	chmodErr error
}

func TestCopyEventsPreservesStackTracesWithinPeriod(t *testing.T) {
	// Cenário: LOG-EVENTS-001 — Mantém stack trace sem incluir eventos fora do período
	// Dado um log com eventos de dias distintos e stack trace multiline
	// Quando os eventos do período e termo selecionados forem copiados
	// Então deve preservar o evento e seu stack trace completo
	// E deve excluir eventos fora do período e contabilizar um evento

	data := strings.Join([]string{
		"[18/11/26 10:00:00:000 BRT] 00000001 Service E   EVENTO-ANTIGO",
		"[19/11/26 11:00:00:000 BRT] 00000001 Service E   falha de acesso",
		"java.sql.SQLException: CAUSA-RAIZ",
		"\tat exemplo.Service.metodo(Service.java:10)",
		"[20/11/26 09:00:00:000 BRT] 00000001 Service W   EVENTO-FUTURO",
		"",
	}, "\n")
	period := contract.Period{From: time.Date(2026, 11, 19, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600)),
		Until: time.Date(2026, 11, 19, 23, 59, 59, 0, time.FixedZone("BRT", -3*3600))}

	var out bytes.Buffer

	stats, err := CopyEvents(context.Background(), strings.NewReader(data), &out, EventFilter{Period: period, Location: nil, Search: "causa-raiz", Level: "error"})
	if err != nil {
		t.Fatal(err)
	}

	if stats.Events != 1 || stats.Bytes != int64(out.Len()) {
		t.Fatalf("estatísticas incoerentes: %+v", stats)
	}

	if !strings.Contains(out.String(), "falha de acesso") || !strings.Contains(out.String(), "java.sql.SQLException") {
		t.Fatalf("stack trace incompleto: %q", out.String())
	}

	if strings.Contains(out.String(), "ANTIGO") || strings.Contains(out.String(), "FUTURO") {
		t.Fatalf("evento fora do período: %q", out.String())
	}
}

func TestCopyEventsUsesProjectTimezone(t *testing.T) {
	// Cenário: LOG-STREAM-001 — Aplica fuso do projeto sem eliminar data desconhecida
	// Dado um fluxo com evento sem data e outro fora do período
	// Quando o filtro temporal copiar as ocorrências
	// Então deve preservar o evento incerto sem incluir o evento comprovadamente fora

	loc := time.FixedZone("BRT", -3*3600)
	period := contract.Period{From: time.Date(2026, 11, 19, 0, 0, 0, 0, loc), Until: time.Date(2026, 11, 19, 23, 59, 59, 0, loc)}
	content := "sem timestamp confiável\n2026/11/19 10:00:00 | acerto\n2026/11/20 10:00:00 | fora\n"

	var out bytes.Buffer

	stats, err := CopyEvents(context.Background(), strings.NewReader(content), &out, EventFilter{Period: period, Location: loc, Search: "", Level: ""})
	if err != nil {
		t.Fatal(err)
	}

	if stats.Events != 2 || stats.UnknownDates != 1 {
		t.Fatalf("esperava um evento sem data: %+v", stats)
	}

	if strings.Contains(out.String(), "fora") {
		t.Fatal("evento fora do período transferido")
	}
}

func TestCopyEventsRespectsCancellation(t *testing.T) {
	// Cenário: LOG-EVENTS-002 — Interrompe cópia de eventos antes da escrita
	// Dado um contexto de execução já cancelado
	// Quando a cópia dos eventos for iniciada
	// Então deve retornar o erro de cancelamento
	// E não deve gravar conteúdo no destino

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var out bytes.Buffer

	_, err := CopyEvents(ctx, strings.NewReader("texto\n"), &out, EventFilter{Period: contract.Period{}, Location: nil, Search: "", Level: ""})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento ignorado: %v", err)
	}

	if out.Len() != 0 {
		t.Fatal("dados gravados após cancelamento")
	}
}

func TestCopyEventsRetainsFFDCSpanningPeriod(t *testing.T) {
	// Cenário: LOG-STREAM-002 — Mantém FFDC cujas ocorrências atravessam o período
	// Dado um índice de incidentes FFDC que cobre a janela selecionada
	// Quando os eventos forem copiados
	// Então deve preservar as ocorrências compatíveis com o período

	data := "    12     2   04/11/26 13:23:36:335 BRT   19/11/26 08:04:55:620 BRT java.lang.NullPointerException\n"
	period := contract.Period{From: time.Date(2026, 11, 19, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600)),
		Until: time.Date(2026, 11, 19, 23, 59, 59, 0, time.FixedZone("BRT", -3*3600))}

	var out bytes.Buffer

	stats, err := CopyEvents(context.Background(), strings.NewReader(data), &out, EventFilter{Period: period, Location: nil, Search: "NullPointerException", Level: ""})
	if err != nil || stats.Events != 1 || out.Len() == 0 {
		t.Fatalf("índice FFDC descartado: %+v %v", stats, err)
	}
}

func TestCopyEventsDoesNotInheritAmbiguousDates(t *testing.T) {
	// Cenário: LOG-STREAM-003 — Não herda período anterior para evento com data ambígua
	// Dado um fluxo com linhas de datas ambíguas e eventos fora do período
	// Quando o filtro temporal avaliar as fronteiras
	// Então deve manter o evento ambíguo e excluir o evento externo

	data := "[18/11/26 10:00:00:000 BRT] 00000001 Service E   fora\n" +
		"[04/11/26 10:00:00:000 BRT] 00000001 Service E   data ambígua\n"
	period := contract.Period{From: time.Date(2026, 11, 19, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600)),
		Until: time.Date(2026, 11, 19, 23, 59, 59, 0, time.FixedZone("BRT", -3*3600))}

	var out bytes.Buffer

	stats, err := CopyEvents(context.Background(), strings.NewReader(data), &out, EventFilter{Period: period, Location: nil, Search: "", Level: ""})
	if err != nil {
		t.Fatal(err)
	}

	if stats.Events != 1 || stats.UnknownDates != 1 {
		t.Fatalf("evento ambíguo perdido: %+v", stats)
	}

	if strings.Contains(out.String(), "fora") || !strings.Contains(out.String(), "data ambígua") {
		t.Fatalf("conteúdo incorreto: %q", out.String())
	}
}

func TestSeverityFilterExcludesInfoEvents(t *testing.T) {
	// Cenário: LOG-STREAM-004 — Aplica filtro de severidade sem misturar níveis
	// Dado um fluxo com eventos INFO e ERROR
	// Quando a coleta solicitar somente ERROR
	// Então deve selecionar apenas os eventos com severidade correspondente

	var writer strings.Builder

	stats, err := CopyEvents(context.Background(), strings.NewReader("2026-11-19T10:00:00Z INFO operação normal\n"), &writer, EventFilter{Period: streamFailurePeriod(), Location: nil, Search: "", Level: "error"})
	if err != nil || stats.Events != 0 || stats.Bytes != 0 || writer.Len() != 0 {
		t.Fatalf("severidade INFO não pode compor coleta ERROR: %+v / %v", stats, err)
	}
}

func TestEventCopyStopsOnDestinationFailure(t *testing.T) {
	// Cenário: LOG-STREAM-005 — Interrompe cópia de eventos ao falhar o destino
	// Dado um destino que falha na transição entre eventos
	// Quando a coleta tentar escrever o próximo evento
	// Então deve preservar o erro sem contabilizar evento concluído

	cause := errors.New("o destino recusou escrita")
	source := strings.NewReader("2026-11-19T10:00:00Z ERROR primeira falha\n" +
		"2026-11-19T11:00:00Z ERROR segunda falha\n")

	stats, err := CopyEvents(context.Background(), source, rejectingWriter{cause}, EventFilter{Period: streamFailurePeriod(), Location: nil, Search: "", Level: ""})
	if !errors.Is(err, cause) || stats.Bytes != 0 || stats.Events != 0 {
		t.Fatalf("a primeira falha de escrita deve interromper antes do segundo evento: %+v / %v", stats, err)
	}
}

func TestStreamReadErrorPreventsEventPublication(t *testing.T) {
	// Cenário: LOG-STREAM-006 — Não publica evento interrompido por erro de leitura
	// Dado um leitor que falha antes de completar o evento
	// Quando o fluxo de logs for processado
	// Então deve preservar o erro sem emitir bytes nem evento parcial

	cause := errors.New("stream SSH interrompido")

	var writer strings.Builder

	stats, err := CopyEvents(context.Background(), &interruptedReader{cause: cause}, &writer, EventFilter{Period: streamFailurePeriod(), Location: nil, Search: "", Level: ""})
	if !errors.Is(err, cause) || stats.Events != 0 || writer.Len() != 0 {
		t.Fatalf("erro de leitura não pode promover evento parcial a arquivo publicado: %+v / %v", stats, err)
	}
}

func TestMultilineEventRejectsOversizedContent(t *testing.T) {
	// Cenário: LOG-STREAM-007 — Recusa evento multilinha acima do limite
	// Dado um stack trace cujo conteúdo excede oito MiB
	// Quando o coletor ler o evento
	// Então deve recusar o registro sem truncá-lo silenciosamente

	const line = "  at modulo.metodo(Arquivo.java:100)\n"

	payload := "2026-11-19T10:00:00Z ERROR exceção\n" + strings.Repeat(line, 300000)

	var writer strings.Builder

	stats, err := CopyEvents(context.Background(), strings.NewReader(payload), &writer, EventFilter{Period: streamFailurePeriod(), Location: nil, Search: "", Level: ""})
	if err == nil || !strings.Contains(err.Error(), "evento excede 8 MiB") ||
		stats.Events != 0 || writer.Len() != 0 {
		t.Fatalf("limite por evento deve bloquear stack trace sem perda silenciosa: %+v / %v", stats, err)
	}
}

func TestEventCopyRejectsWriteFailures(t *testing.T) {
	// Cenário: LOG-STREAM-008 — Identifica escrita parcial ou falha de destino
	// Dado um escritor que aceita somente parte dos bytes ou retorna erro
	// Quando os eventos forem copiados
	// Então deve preservar io.ErrShortWrite ou a falha original
	// E deve contabilizar apenas os bytes efetivamente gravados

	log := "2026-11-19T10:00:00Z ERROR incidente crítico\n"
	p := integrationEventPeriod()

	t.Run("short write", func(t *testing.T) {
		// Cenário: Detecta escrita parcial e contabiliza somente bytes gravados
		out := &shortEventWriter{}

		stats, err := CopyEvents(context.Background(), strings.NewReader(log), out, EventFilter{Period: p, Location: nil, Search: "ERROR", Level: ""})
		if !errors.Is(err, io.ErrShortWrite) || stats.Events != 0 || stats.Bytes <= 0 || stats.Bytes >= int64(len(log)) ||
			stats.Bytes != int64(out.written.Len()) {
			t.Fatalf("o coletor deve detectar escrita parcial e contabilizar somente bytes produzidos: %+v / %v", stats, err)
		}
	})
	t.Run("unavailable destination", func(t *testing.T) {
		// Cenário: Propaga falha de destino sem contabilizar eventos
		cause := errors.New("volume do destino removido")

		stats, err := CopyEvents(context.Background(), strings.NewReader(log), failingEventWriter{cause}, EventFilter{Period: p, Location: nil, Search: "ERROR", Level: ""})
		if !errors.Is(err, cause) || stats.Events != 0 || stats.Bytes != 0 {
			t.Fatalf("erro de gravação não pode virar sucesso: %+v / %v", stats, err)
		}
	})
}

func TestOversizedEventIsNotTruncated(t *testing.T) {
	// Cenário: LOG-STREAM-009 — Não publica registro acima do limite de evento
	// Dado um evento superior ao tamanho máximo permitido
	// Quando o fluxo for processado
	// Então deve retornar erro sem emitir evento truncado

	data := strings.Repeat("X", maxEventBytes+1) + "\n"

	var out bytes.Buffer

	stats, err := CopyEvents(context.Background(), strings.NewReader(data), &out, EventFilter{Period: contract.Period{}, Location: nil, Search: "", Level: ""})
	if err == nil || !strings.Contains(err.Error(), "8 MiB") || stats.Events != 0 || out.Len() != 0 {
		t.Fatalf("evento muito grande não pode ser publicado parcialmente: %+v / %v", stats, err)
	}
}

func TestMultilineEventsPreserveSeverityBoundaries(t *testing.T) {
	// Cenário: LOG-STREAM-010 — Preserva fronteiras de stack trace no filtro de eventos
	// Dado um fluxo com ocorrência ERROR multilinha e outros níveis
	// Quando os eventos forem filtrados
	// Então deve manter as linhas do incidente sem incluir eventos fora do filtro

	period := contract.Period{From: time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC), Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)}
	log := strings.Join([]string{
		"2026-11-19T10:00:00Z WARN antes do incidente",
		"2026-11-19T10:01:00Z ERROR timeout no upstream",
		"java.lang.IllegalStateException: causa real",
		"  at br.com.app.Service.call(Service.java:20)",
		"2026-11-19T10:02:00Z INFO recuperado",
		"",
	}, "\n")

	var out bytes.Buffer

	result, err := CopyEvents(context.Background(), strings.NewReader(log), &out, EventFilter{Period: period, Location: nil, Search: "timeout", Level: "error"})
	if err != nil || result.Events != 1 || result.UnknownDates != 0 || !strings.Contains(out.String(), "causa real") ||
		strings.Contains(out.String(), "recuperado") || strings.Contains(out.String(), "antes do incidente") {
		t.Fatalf("eventos com stack trace devem manter fronteiras e filtros: %+v / %v / %s", result, err, out.String())
	}
}

func TestGzipReaderRejectsInvalidFormat(t *testing.T) {
	// Cenário: LOG-STREAM-011 — Rejeita gzip inválido sem alterar fluxo comum
	// Dado um arquivo .gz com bytes inválidos e um arquivo textual válido
	// Quando os streams forem abertos
	// Então deve rejeitar a compressão inválida e preservar o texto sem gzip

	_, closer, err := OpenLogStream("/logs/falha.log.gz", bytes.NewReader([]byte("não é gzip")))
	if err == nil || closer != nil {
		t.Fatalf("arquivo .gz com conteúdo inválido precisa ser rejeitado: %v", err)
	}

	data := []byte("sem compressão")

	reader, closer, err := OpenLogStream("/logs/falha.log", bytes.NewReader(data))
	if err != nil || closer != nil {
		t.Fatalf("arquivo textual não deve exigir descompressão: %v", err)
	}

	received, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(received, data) {
		t.Fatalf("stream sem compressão deve ser preservado: %q / %v", received, err)
	}
}

func TestRemoteCopyClosesStreamsOnce(t *testing.T) {
	// Cenário: LOG-STREAM-012 — Fecha streams uma vez ao copiar e publicar
	// Dado um leitor e escritor remotos com rastreamento de fechamento
	// Quando a cópia direta for concluída
	// Então deve fechar ambos exatamente uma vez e preservar a publicação

	for _, tc := range []struct {
		name, mode, filter string
		files, removed     int
	}{
		// Cenário: Fecha ambos os streams uma vez e mantém arquivo publicado
		{"arquivo completo", "files", "", 1, 0},
		// Cenário: Fecha ambos os streams uma vez e remove saída sem eventos
		{"nenhum evento correspondente", "events", "TERMO_INEXISTENTE", 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, entry, dest := testStreamCopySources()

			result, err := CopyToRemote(context.Background(), src, dest, RemoteCopyOptions{Entry: entry, SourceRoots: []string{"/logs"}, PublishRoots: []string{"/dados/logs"}, DestinationDir: "/dados/logs", Folder: "192.0.2.10", Mode: tc.mode, Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: tc.filter, Level: ""}, MaxOutput: 1 << 20})
			if err != nil || src.closes != 1 || dest.closes != 1 ||
				len(dest.files) != tc.files || len(dest.removed) != tc.removed {
				t.Fatalf("streams devem fechar uma vez e preservar publicação correta: %+v / %v / leitura=%d escrita=%d remoção=%v",
					result, err, src.closes, dest.closes, dest.removed)
			}
		})
	}
}

func TestRemoteCopyRejectsCloseFailures(t *testing.T) {
	// Cenário: LOG-STREAM-013 — Recusa publicação com fechamento remoto não confirmado
	// Dado um stream de origem ou destino que falha ao fechar
	// Quando a cópia remota finalizar
	// Então deve preservar o erro sem informar destino publicado

	for _, tc := range []struct {
		name   string
		source bool
	}{
		// Cenário: Recusa publicação se o fechamento da origem falhar
		{"falha ao fechar origem", true},
		// Cenário: Recusa publicação se o fechamento do destino falhar
		{"falha ao confirmar destino", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, entry, dest := testStreamCopySources()

			cause := errors.New("fechamento remoto não confirmado")
			if tc.source {
				src.closeErr = cause
			} else {
				dest.failClose = cause
			}

			diagnostic := "falha ao fechar destino"
			if tc.source {
				diagnostic = "falha ao fechar origem"
			}

			result, err := copyRemoteForTest(t, context.Background(), src, entry, dest, "files", 1<<20)
			if !errors.Is(err, cause) || !strings.Contains(err.Error(), diagnostic) || result.Path != "" ||
				src.closes != 1 || dest.closes != 1 || len(dest.files) != 0 ||
				len(dest.removed) != 1 {
				t.Fatalf("fechamento não confirmado não pode publicar: %+v / %v / origem=%d destino=%d remoção=%v",
					result, err, src.closes, dest.closes, dest.removed)
			}
		})
	}
}

func TestRemoteCopyPreservesWriteAndCleanupErrors(t *testing.T) {
	// Cenário: LOG-STREAM-014 — Preserva falhas combinadas de escrita e limpeza remota
	// Dado um destino remoto que falha ao escrever, fechar e remover
	// Quando a cópia tentar ser abortada
	// Então deve conservar todas as causas e não repetir fechamentos

	src, entry, dest := testStreamCopySources()
	writeFailure := errors.New("escrita SFTP falhou")
	closeFailure := errors.New("destino não fechou")
	removeFailure := errors.New("remoção SFTP falhou")
	dest.failWrite, dest.failClose, dest.failRemove = writeFailure, closeFailure, removeFailure

	result, err := copyRemoteForTest(t, context.Background(), src, entry, dest, "files", 1<<20)
	if !errors.Is(err, writeFailure) || !errors.Is(err, closeFailure) || !errors.Is(err, removeFailure) ||
		result.Path != "" || result.Bytes != 0 || src.closes != 1 || dest.closes != 1 ||
		len(dest.removed) != 1 {
		t.Fatalf("falhas acumuladas devem ser diagnosticáveis sem segundo Close: %+v / %v / leitura=%d escrita=%d remoção=%v",
			result, err, src.closes, dest.closes, dest.removed)
	}
}

func TestRemoteCopyPropagatesSourceCloseFailure(t *testing.T) {
	// Cenário: LOG-STREAM-015 — Preserva erro de fechamento após falha ao abrir destino
	// Dado um destino que falha na criação e uma origem que falha ao fechar
	// Quando a cópia remota tentar iniciar
	// Então deve preservar as duas causas sem apresentar publicação

	src, entry, dest := testStreamCopySources()
	openFailure := errors.New("destino recusou criação")
	closeFailure := errors.New("origem recusou fechamento")
	dest.failOpen, src.closeErr = openFailure, closeFailure

	result, err := copyRemoteForTest(t, context.Background(), src, entry, dest, "files", 1<<20)
	if !errors.Is(err, openFailure) || !errors.Is(err, closeFailure) ||
		src.closes != 1 || dest.closes != 0 || len(dest.removed) != 0 || result.Path != "" {
		t.Fatalf("falha ao abrir destino e fechar origem devem ser preservadas: %+v / %v", result, err)
	}
}

func TestCanceledRemoteCopyRemovesPublication(t *testing.T) {
	// Cenário: LOG-STREAM-016 — Não confirma destino após cancelamento remoto
	// Dado um contexto cancelado durante a confirmação de publicação
	// Quando a cópia remota tentar finalizar
	// Então deve preservar context.Canceled sem devolver arquivo publicado

	src, entry, dest := testStreamCopySources()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dest.onClose = cancel

	result, err := copyRemoteForTest(t, ctx, src, entry, dest, "files", 1<<20)
	if !errors.Is(err, context.Canceled) || result.Path != "" ||
		len(dest.files) != 0 || len(dest.removed) != 1 || src.closes != 1 || dest.closes != 1 {
		t.Fatalf("cancelamento ao confirmar arquivo não pode publicar: %+v / %v", result, err)
	}
}

func TestPeriodInspectionRequiresSuccessfulClose(t *testing.T) {
	// Cenário: LOG-STREAM-017 — Não aceita amostra temporal cujo fechamento falhou
	// Dada uma leitura de trecho remoto com erro ao fechar a origem
	// Quando a inspeção temporal tentar usar o conteúdo
	// Então deve propagar o erro sem tratar a amostra como válida

	cause := errors.New("erro ao fechar leitura parcial")
	client := &countedSource{
		Client:   &rangeClient{content: []byte("2026-11-19T10:00:00Z ERROR\n")},
		closeErr: cause,
	}

	data, err := readRemoteEdge(context.Background(), client, "/logs/app.log", 0, 20)
	if !errors.Is(err, cause) || len(data) != 0 || client.closes != 1 {
		t.Fatalf("amostra não confirmada não pode ser usada para descartar arquivo: %q / %v / fechamentos=%d",
			data, err, client.closes)
	}
}

func TestZipDiscardsSourceCloseFailure(t *testing.T) {
	// Cenário: LOG-STREAM-018 — Descarta entrada ZIP após falha ao fechar origem
	// Dada uma origem de compactação que falha ao encerrar leitura
	// Quando o ZIP tentar finalizar a entrada
	// Então deve recusar pacote publicável e preservar o erro

	archive, destination := zipWithControlledDestination(t, 1<<20)
	_, entry := validZipEntry()
	cause := errors.New("origem do ZIP não confirmou fechamento")
	src := &countedSource{Client: entry.Source, closeErr: cause}
	entry.Source = src

	result, err := archive.Add(entry)
	if !errors.Is(err, cause) || result.Name != "" || result.Bytes != 0 ||
		src.closes != 1 || !archive.aborted || len(destination.files) != 0 ||
		len(destination.removed) != 1 {
		t.Fatalf("erro de fechamento de entrada não pode gerar pacote publicável: %+v / %v / encerramentos=%d",
			result, err, src.closes)
	}
}

func TestLocalDownloadRejectsSourceCloseFailure(t *testing.T) {
	// Cenário: LOG-STREAM-019 — Não publica download local com fechamento remoto falho
	// Dada uma origem remota cujo Close retorna erro
	// Quando o download local tentar concluir
	// Então deve preservar a falha sem devolver arquivo publicado

	cause := errors.New("origem remota não confirmou fechamento")
	req := privateWorkspaceDownloadRequest(t)
	source := &countedSource{Client: newLogFixture(), closeErr: cause}

	result, err := downloadWithIO(context.Background(), source, req,
		failingPublicationIO(errors.New("I/O não deveria falhar"), ""))
	if !errors.Is(err, cause) || result.LocalFile != "" || source.closes != 1 {
		t.Fatalf("download sem fechamento confirmado não pode publicar: %+v / %v / fechamentos=%d",
			result, err, source.closes)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestEventDownloadRejectsSourceCloseFailure(t *testing.T) {
	// Cenário: LOG-STREAM-020 — Não publica eventos quando origem remota falha ao fechar
	// Dada uma leitura remota de eventos cujo Close falha
	// Quando o download tentar concluir
	// Então deve preservar o erro sem publicar eventos

	cause := errors.New("origem remota de eventos não confirmou fechamento")
	req := privateWorkspaceDownloadRequest(t)
	req.MaxBytes = 1 << 20
	source := &countedSource{Client: newLogFixture(), closeErr: cause}

	result, err := downloadEventsWithIO(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20}, failingPublicationIO(errors.New("I/O não deveria falhar"), ""))
	if !errors.Is(err, cause) || result.LocalFile != "" || source.closes != 1 {
		t.Fatalf("eventos sem fechamento confirmado não podem publicar: %+v / %v / fechamentos=%d",
			result, err, source.closes)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestLocalDownloadPreservesSourceCloseFailure(t *testing.T) {
	// Cenário: LOG-STREAM-021 — Preserva falhas simultâneas ao criar temporário e fechar origem
	// Dado um destino sem possibilidade de criar temporário e origem com Close falho
	// Quando o download local tentar iniciar
	// Então deve preservar ambas as causas de erro

	req := privateWorkspaceDownloadRequest(t)
	sourceFailure := errors.New("não foi possível fechar origem")
	tempFailure := errors.New("não foi possível criar arquivo temporário")
	source := &countedSource{Client: newLogFixture(), closeErr: sourceFailure}

	result, err := downloadWithIO(context.Background(), source, req,
		failingPublicationIO(tempFailure, "sem arquivo temporário"))
	if !errors.Is(err, sourceFailure) || !errors.Is(err, tempFailure) ||
		source.closes != 1 || result.LocalFile != "" {
		t.Fatalf("falha ao criar temporário deve manter erro de fechamento remoto: %+v / %v", result, err)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestEventDownloadPreservesSourceCloseFailure(t *testing.T) {
	// Cenário: LOG-STREAM-022 — Preserva falhas de temporário e origem no download de eventos
	// Dado um destino que recusa temporário e origem que falha ao fechar
	// Quando a coleta de eventos tentar iniciar
	// Então deve preservar as duas falhas

	req := privateWorkspaceDownloadRequest(t)
	req.MaxBytes = 1 << 20
	sourceFailure := errors.New("não foi possível fechar origem")
	tempFailure := errors.New("não foi possível criar arquivo temporário")
	source := &countedSource{Client: newLogFixture(), closeErr: sourceFailure}

	result, err := downloadEventsWithIO(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20}, failingPublicationIO(tempFailure, "sem arquivo temporário"))
	if !errors.Is(err, sourceFailure) || !errors.Is(err, tempFailure) ||
		source.closes != 1 || result.LocalFile != "" {
		t.Fatalf("falha ao criar temporário deve manter erro de fechamento remoto: %+v / %v", result, err)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestEventDownloadPreservesTemporaryCloseErrors(t *testing.T) {
	// Cenário: LOG-STREAM-023 — Não oculta erro de fechamento após falha de permissão
	// Dado um temporário que falha ao ajustar permissão e fechar
	// Quando a publicação de eventos tentar confirmar o arquivo
	// Então deve preservar ambas as causas de erro

	req := privateWorkspaceDownloadRequest(t)
	req.MaxBytes = 1 << 20
	chmodFailure := errors.New("chmod falhou")
	closeFailure := errors.New("close do temporário falhou")
	source := &countedSource{Client: newLogFixture()}
	closed := 0
	fs := failingPublicationIO(errors.New("outra falha"), "")
	fs.createTemp = func(directory, pattern string) (downloadTemp, error) {
		file, err := os.CreateTemp(directory, pattern)
		if err != nil {
			return nil, err
		}

		return &countedTempFile{File: file, closes: &closed,
			chmodErr: chmodFailure, closeErr: closeFailure}, nil
	}

	result, err := downloadEventsWithIO(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20}, fs)
	if !errors.Is(err, chmodFailure) || !errors.Is(err, closeFailure) ||
		closed != 1 || source.closes != 1 || result.LocalFile != "" {
		t.Fatalf("erro de permissão não pode ocultar falha ao fechar temporário: %+v / %v / fechamentos=%d", result, err, closed)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestCanceledDownloadsSkipPublicationOnClose(t *testing.T) {
	// Cenário: LOG-STREAM-024 — Não publica arquivos após cancelamento no fechamento local
	// Dado um cancelamento durante o fechamento do temporário
	// Quando downloads integrais ou de eventos tentarem publicar
	// Então devem preservar o cancelamento e impedir a publicação
	// Subteste: "arquivos" — Impede publicação de arquivo integral após cancelamento no fechamento
	// Subteste: "eventos" — Impede publicação de eventos após cancelamento no fechamento

	for _, events := range []bool{false, true} {
		name := "arquivos"
		if events {
			name = "eventos"
		}

		t.Run(name, func(t *testing.T) {
			req := privateWorkspaceDownloadRequest(t)
			req.MaxBytes = 1 << 20

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			source := &countedSource{Client: newLogFixture()}
			closed := 0
			fs := failingPublicationIO(errors.New("I/O inesperado"), "")
			fs.createTemp = func(directory, pattern string) (downloadTemp, error) {
				file, err := os.CreateTemp(directory, pattern)
				if err != nil {
					return nil, err
				}

				return &countedTempFile{File: file, closes: &closed, onClose: cancel}, nil
			}

			var (
				published string
				err       error
			)

			if events {
				var result EventDownload

				result, err = downloadEventsWithIO(ctx, source, req, EventDownloadOptions{Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20}, fs)
				published = result.LocalFile
			} else {
				var result DownloadResult

				result, err = downloadWithIO(ctx, source, req, fs)
				published = result.LocalFile
			}

			if !errors.Is(err, context.Canceled) || published != "" ||
				closed != 1 || source.closes != 1 {
				t.Fatalf("cancelamento após fechamento local não pode publicar: %s / %v / temporário=%d origem=%d",
					published, err, closed, source.closes)
			}

			assertNoPublishedFiles(t, req.Workspace)
		})
	}
}

func TestZipCloseFailureDoesNotCloseTwice(t *testing.T) {
	// Cenário: LOG-STREAM-025 — Não fecha ZIP duas vezes após falha de confirmação
	// Dado um destino ZIP cujo Close falha
	// Quando o pacote for finalizado e descartado
	// Então deve preservar o erro e fechar o escritor uma única vez

	dest := &countedDestination{failingRemoteDestination: &failingRemoteDestination{
		memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}},
		failClose:    errors.New("confirmacao ZIP não recebida"),
	}}

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{
		Remote: dest, RemoteDir: "/dados/logs",
		PublishRoots: []string{"/dados/logs"}, MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, entry := validZipEntry()
	if _, err := archive.Add(entry); err != nil {
		t.Fatal(err)
	}

	_, err = archive.Finish()
	archive.Abort()

	if !errors.Is(err, dest.failClose) || dest.closes != 1 ||
		len(dest.files) != 0 || len(dest.removed) != 1 {
		t.Fatalf("ZIP não confirmado deve ser removido sem fechamento duplicado: %v / fechamentos=%d / arquivos=%v",
			err, dest.closes, dest.files)
	}
}

func TestOpenLogStreamDecompressesGzip(t *testing.T) {
	// Cenário: Descompacta conteúdo GZIP ao abrir fluxo de log
	var compressed bytes.Buffer

	z := gzip.NewWriter(&compressed)
	if _, err := z.Write([]byte("2026-11-19T10:00:00Z INFO ok\n")); err != nil {
		t.Fatal(err)
	}

	if err := z.Close(); err != nil {
		t.Fatal(err)
	}

	reader, closer, err := OpenLogStream("/logs/test.log.gz", &compressed)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := closer.Close(); err != nil {
			t.Error(err)
		}
	}()

	var out bytes.Buffer

	period := contract.Period{From: time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC), Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)}

	stats, err := CopyEvents(context.Background(), reader, &out, EventFilter{Period: period, Location: nil, Search: "", Level: ""})
	if err != nil || stats.Events != 1 || !strings.Contains(out.String(), "INFO ok") {
		t.Fatalf("gzip em fluxo: %+v %v", stats, err)
	}
}

func TestEmptyLogProducesNoEventsOrBytes(t *testing.T) {
	// Cenário: Não gera eventos ou bytes a partir de log vazio
	var writer strings.Builder

	stats, err := CopyEvents(context.Background(), strings.NewReader(""), &writer, EventFilter{Period: streamFailurePeriod(), Location: nil, Search: "", Level: ""})
	if err != nil || stats.Events != 0 || stats.Bytes != 0 || stats.UnknownDates != 0 || writer.Len() != 0 {
		t.Fatalf("fluxo vazio não pode anunciar evento: %+v / %v", stats, err)
	}
}

func TestTimeParserRespectsHeaderWindow(t *testing.T) {
	// Cenário: Limita inspeção temporal à janela do cabeçalho
	for _, offset := range []int{97, 128, 550} {
		line := []byte(strings.Repeat("x", offset) + "2026-11-19T10:00:00Z ERROR")
		if BeginsWithUnknownDate(line) {
			t.Fatalf("timestamp at offset %d must not define an event boundary", offset)
		}

		if _, ok := EventTime(line, nil); ok {
			t.Fatalf("timestamp at offset %d must not define an event date", offset)
		}
	}
}

func TestTimeParserPreservesTimestampInLongLine(t *testing.T) {
	// Cenário: Reconhece data mesmo quando a linha de log é extensa
	line := []byte("2026-11-19T10:00:00Z ERROR " + strings.Repeat("detalhe ", 120))

	value, ok := EventTime(line, nil)
	if !ok || value.Year() != 2026 || value.Month() != time.November || value.Day() != 19 {
		t.Fatalf("timestamp inicial válido não pode ser perdido por conteúdo longo: %v / %t", value, ok)
	}
}

func TestWASParserRejectsMissingMillisecondSeparator(t *testing.T) {
	// Cenário: Recusa data WAS sem separador de milissegundos
	if value, ok := parseWASDate("texto-sem-horario", "UTC"); ok || !value.IsZero() {
		t.Fatalf("registro WAS sem horário não pode receber data artificial: %v", value)
	}
}

func TestLogLevelsRecognizeCommonFormats(t *testing.T) {
	for _, tc := range []struct{ name, line, expect string }{
		// Cenário: Classifica nível E do WAS como erro
		{"erro WAS", "[19/11/26 10:00:00:000 BRT] 00000001 Service E   Erro", "error"},
		// Cenário: Classifica nível F do WAS como erro
		{"fatal WAS", "[19/11/26 10:00:00:000 BRT] 00000001 Service F   Falha", "error"},
		// Cenário: Classifica nível W do WAS como aviso
		{"aviso WAS", "[19/11/26 10:00:00:000 BRT] 00000001 Service W   Lento", "warn"},
		// Cenário: Classifica nível I do WAS como informação
		{"info WAS", "[19/11/26 10:00:00:000 BRT] 00000001 Service I   Ligado", "info"},
		// Cenário: Classifica nível A do WAS como informação
		{"audit WAS", "[19/11/26 10:00:00:000 BRT] 00000001 Service A   Audit", "info"},
		// Cenário: Classifica nível D do WAS como depuração
		{"debug WAS", "[19/11/26 10:00:00:000 BRT] 00000001 Service D   Debug", "debug"},
		// Cenário: Classifica nível FATAL como erro
		{"fatal comum", "2026-11-19 FATAL servidor caiu", "error"},
		// Cenário: Classifica nível WARNING como aviso
		{"warning comum", "2026-11-19 WARNING resposta lenta", "warn"},
		// Cenário: Reconhece nível TRACE
		{"trace comum", "2026-11-19 TRACE tracing request", "trace"},
		// Cenário: Não atribui nível a mensagem sem severidade
		{"without log level", "2026-11-19 mensagem simples", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if actual := eventLevel([]byte(tc.line)); actual != tc.expect {
				t.Fatalf("nível incorreto: %q; esperado %q", actual, tc.expect)
			}
		})
	}
}

func TestEventDownloadClosesTemporaryFileOnce(t *testing.T) {
	// Cenário: Fecha arquivo temporário uma única vez durante a coleta de eventos
	req := privateWorkspaceDownloadRequest(t)
	req.MaxBytes = 1 << 20
	source := &countedSource{Client: newLogFixture()}
	closed := 0
	fs := failingPublicationIO(errors.New("I/O não deveria falhar"), "")
	fs.createTemp = func(directory, pattern string) (downloadTemp, error) {
		file, err := os.CreateTemp(directory, pattern)
		if err != nil {
			return nil, err
		}

		return &countedTempFile{File: file, closes: &closed}, nil
	}

	result, err := downloadEventsWithIO(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20}, fs)
	if err != nil || result.LocalFile == "" || closed != 1 || source.closes != 1 {
		t.Fatalf("eventos devem fechar origem e temporário uma vez: %+v / %v / temporário=%d origem=%d",
			result, err, closed, source.closes)
	}

	if _, err := os.Stat(result.LocalFile); err != nil {
		t.Fatalf("arquivo publicado deve permanecer íntegro após fechar: %v", err)
	}
}

func (r *interruptedReader) Read(p []byte) (int, error) {
	if !r.emitted {
		r.emitted = true
		return copy(p, "2026-11-19T10:00:00Z ERROR incompleto\n"), nil
	}

	return 0, r.cause
}

func (w rejectingWriter) Write([]byte) (int, error) { return 0, w.cause }

func streamFailurePeriod() contract.Period {
	return contract.Period{
		From:  time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}
}

func (w *shortEventWriter) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}

	return w.written.Write(data[:len(data)-1])
}

func (w failingEventWriter) Write([]byte) (int, error) { return 0, w.cause }

func (r *countedInput) Close() error {
	*r.count++
	return errors.Join(r.ReadCloser.Close(), r.closeErr)
}

func (s *countedSource) Open(ctx context.Context, filename string, offset int64) (io.ReadCloser, error) {
	r, err := s.Client.Open(ctx, filename, offset)
	if err != nil {
		return nil, err
	}

	return &countedInput{ReadCloser: r, count: &s.closes, closeErr: s.closeErr}, nil
}

func (w *countedOutput) Close() error {
	*w.count++
	if w.onClose != nil {
		w.onClose()
	}

	return w.WriteCloser.Close()
}

func (d *countedDestination) OpenCreate(ctx context.Context, filename string) (io.WriteCloser, error) {
	w, err := d.failingRemoteDestination.OpenCreate(ctx, filename)
	if err != nil {
		return nil, err
	}

	return &countedOutput{WriteCloser: w, count: &d.closes, onClose: d.onClose}, nil
}

func testStreamCopySources() (*countedSource, remote.Entry, *countedDestination) {
	src, entry, dest := remoteCopyTestFixture()
	return &countedSource{Client: src}, entry, &countedDestination{failingRemoteDestination: dest}
}

func (f *countedTempFile) Chmod(mode os.FileMode) error {
	if f.chmodErr != nil {
		return f.chmodErr
	}

	return f.File.Chmod(mode)
}

func (f *countedTempFile) Close() error {
	*f.closes++

	err := f.File.Close()
	if f.onClose != nil {
		f.onClose()
	}

	return errors.Join(err, f.closeErr)
}
