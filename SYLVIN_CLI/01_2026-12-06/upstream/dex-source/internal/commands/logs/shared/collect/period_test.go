package collect

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
)

type rangeClient struct {
	content []byte
	offsets []int64
	read    int64
}

type countingReader struct {
	io.Reader
	total *int64
}

type cancelOnRead struct {
	io.Reader
	cancel context.CancelFunc
}

type sourceFailingSecondSample struct {
	*rangeClient
	opened int
	cause  error
}

func TestRemoteInspectionFiltersByPeriod(t *testing.T) {
	// Cenário: LOG-PERIOD-001 — Inspeciona extremos do log antes de incluir candidato
	// Dado um log remoto maior que a amostra permitida
	// Quando a inspeção temporal comparar início e fim do conteúdo
	// Então deve selecionar conforme o período sem baixar o log inteiro

	period := contract.Period{
		From:  time.Date(2026, 11, 18, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600)),
		Until: time.Date(2026, 11, 20, 23, 59, 59, 0, time.FixedZone("BRT", -3*3600)),
	}

	for _, tt := range []struct {
		name, first, last string
		match             bool
	}{
		// Cenário: Inclui arquivo cujo intervalo intersecta o período
		{"intersection", "[11/17/26 10:00:00:000 BRT]", "[11/19/26 12:00:00:000 BRT]", true},
		// Cenário: Descarta arquivo inteiramente anterior ao período
		{"before period", "[13/11/26 10:00:00:000 BRT]", "[16/11/26 12:00:00:000 BRT]", false},
		// Cenário: Descarta arquivo inteiramente posterior ao período
		{"after period", "[11/21/26 10:00:00:000 BRT]", "[11/22/26 12:00:00:000 BRT]", false},
		// Cenário: Mantém arquivo quando as datas não são reconhecidas
		{"unrecognized timestamps", "início sem data", "fim sem data", true},
		// Cenário: Mantém arquivo quando só a data inicial é reconhecida
		{"date only at start", "[11/10/26 10:00:00:000 BRT]", "fim sem data", true},
		// Cenário: Mantém arquivo com datas de início e fim inconsistentes
		{"datas inconsistentes", "[11/20/26 10:00:00:000 BRT]", "[11/10/26 12:00:00:000 BRT]", true},
		// Cenário: Interpreta datas ISO com fuso durante a inspeção
		{"ISO com fuso", "2026-11-17T08:00:00-03:00 INFO", "2026-11-20T13:00:00-03:00 ERROR", true},
		// Cenário: Aplica o fuso configurado ao interpretar datas sem fuso
		{"ISO sem fuso com timezone", "2026-11-17 08:00:00 INFO", "2026-11-17 12:00:00 ERROR", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Arquivo grande força duas leituras por deslocamento.
			data := tt.first + "\n" + strings.Repeat("mensagem de aplicação\n", 4500) + tt.last + "\n"
			client := &rangeClient{content: []byte(data)}

			got, err := ProbePeriod(context.Background(), client, remote.Entry{
				Path: "/logs/nodeagent/SystemOut.log", Size: int64(len(data)),
			}, period, time.FixedZone("BRT", -3*3600))
			if err != nil || got != tt.match {
				t.Fatalf("esperado %v; retornou %v (%v)", tt.match, got, err)
			}

			if len(client.offsets) != 2 || client.offsets[0] != 0 || client.offsets[1] <= 0 {
				t.Fatalf("a leitura deve usar início e fim: %v", client.offsets)
			}

			if client.read > 2*edgeBytes {
				t.Fatalf("a inspeção não pode ler todo o log: %d bytes", client.read)
			}
		})
	}
}

func TestFFDCInspectionUsesIncidentDate(t *testing.T) {
	// Cenário: LOG-PERIOD-002 — Filtra FFDC pela data do incidente
	// Dado um registro FFDC com data de incidente
	// Quando a inspeção comparar o período de seleção
	// Então deve aceitar ou rejeitar conforme a data identificada

	period := contract.Period{
		From:  time.Date(2026, 11, 18, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600)),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600)),
	}

	for _, tt := range []struct {
		date  string
		match bool
	}{
		{"11/17/26 12:50:49:561 BRT", false},
		{"11/19/26 12:50:49:561 BRT", true},
	} {
		header := "[" + tt.date + "] FFDC Exception: java.lang.IllegalArgumentException\n"
		data := []byte(header + strings.Repeat("    at com.ibm.example.method\n", 2500))
		client := &rangeClient{content: data}

		got, err := ProbePeriod(context.Background(), client, remote.Entry{
			Path: "/logs/ffdc/Srv01No01CNH-EAI_exception_26.11.17.txt",
			Size: int64(len(data)),
		}, period, time.FixedZone("BRT", -3*3600))
		if err != nil || got != tt.match {
			t.Fatalf("FFDC %s: esperado %v, obtido %v, erro %v", tt.date, tt.match, got, err)
		}
	}
}

func TestInspectionLimitsLargeLogRead(t *testing.T) {
	// Cenário: LOG-PERIOD-003 — Limita bytes na inspeção remota de logs grandes
	// Dado um log remoto muito grande
	// Quando a inspeção temporal procurar datas
	// Então não deve transferir o conteúdo integral

	data := []byte(strings.Repeat("sem informações de data\n", 20000))
	client := &rangeClient{content: data}

	_, err := ProbePeriod(context.Background(), client, remote.Entry{
		Path: "/logs/app/aplicacao.log", Size: int64(len(data)),
	}, contract.Period{From: time.Now().Add(-time.Hour), Until: time.Now()}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if client.read > 64*1024 {
		t.Fatalf("transferência excessiva: %d bytes", client.read)
	}
}

func TestInspectionRecognizesApplicationLogFormat(t *testing.T) {
	// Cenário: LOG-PERIOD-004 — Aplica o fuso do projeto em logs sem timezone
	// Dado um log de aplicação sem fuso explícito
	// Quando a inspeção temporal analisar datas reconhecíveis
	// Então deve interpretar o fuso configurado e manter arquivos incertos como candidatos

	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}

	period := contract.Period{
		From:  time.Date(2026, 8, 20, 0, 0, 0, 0, location),
		Until: time.Date(2026, 8, 21, 0, 0, 0, 0, location),
	}
	data := []byte("2026/08/20 16:54:24 | A Logger instance was created.\n" +
		"2026/08/20 16:55:26 | URI: /aplicacao\n")
	client := &rangeClient{content: data}

	matched, err := ProbePeriod(context.Background(), client, remote.Entry{
		Path: "/logs/app/access-aplicacao.log", Size: int64(len(data)),
	}, period, location)
	if err != nil || !matched {
		t.Fatalf("formato sem fuso deve usar o timezone do projeto: %v %v", matched, err)
	}

	older := contract.Period{From: period.Until.Add(time.Hour), Until: period.Until.Add(2 * time.Hour)}

	matched, err = ProbePeriod(context.Background(), client, remote.Entry{
		Path: "/logs/app/access-aplicacao.log", Size: int64(len(data)),
	}, older, location)
	if err != nil || matched {
		t.Fatalf("log com datas reconhecidas fora do período deve ser excluído: %v %v", matched, err)
	}

	// Sem um fuso confiável, o horário sem offset não pode excluir.
	matched, err = ProbePeriod(context.Background(), client, remote.Entry{
		Path: "/logs/app/access-aplicacao.log", Size: int64(len(data)),
	}, older, nil)
	if err != nil || !matched {
		t.Fatalf("arquivo sem timezone conhecido deve permanecer candidato: %v %v", matched, err)
	}
}

func TestFFDCSummaryUsesEarliestAndLatestDates(t *testing.T) {
	// Cenário: LOG-PERIOD-005 — Calcula intervalo FFDC pelas ocorrências extremas
	// Dado um resumo FFDC com incidentes fora de ordem
	// Quando a inspeção calcular a janela de eventos
	// Então deve considerar menor e maior data identificadas

	var lines []string

	lines = append(lines, " Index Count Time of first Occurrence Time of last Occurrence")
	// A maior ocorrência pode estar antes da última linha do índice.
	lines = append(lines, "0 2 04/09/26 10:05:54:662 BRT 20/11/26 16:54:11:471 BRT java.lang.Exception")
	lines = append(lines, "1 1 14/10/26 10:48:40:687 BRT 14/10/26 10:49:40:176 BRT java.lang.Exception")
	lines = append(lines, "2 1 09/11/26 16:23:34:687 BRT 19/11/26 09:55:30:776 BRT java.lang.Exception")
	data := []byte(strings.Join(lines, "\n"))
	period := contract.Period{
		From:  time.Date(2026, 11, 20, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600)),
		Until: time.Date(2026, 11, 21, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600)),
	}
	client := &rangeClient{content: data}

	matched, err := ProbePeriod(context.Background(), client, remote.Entry{
		Path: "/logs/ffdc/Srv01No01CNH_exception.log", Size: int64(len(data)),
	}, period, nil)
	if err != nil || !matched {
		t.Fatalf("a última linha do índice não define o último incidente: %v %v", matched, err)
	}
}

func TestFFDCSummaryPreservesOverBudgetFiles(t *testing.T) {
	// Cenário: LOG-PERIOD-006 — Mantém FFDC como candidato quando amostra é incompleta
	// Dado um índice FFDC maior que o limite de leitura
	// Quando a inspeção não conseguir identificar todo o período
	// Então não deve excluir o arquivo por evidência incompleta

	data := []byte(strings.Repeat("9/4/26 10:05:54:662 BRT\n", 3000))
	client := &rangeClient{content: data}

	match, err := ProbePeriod(context.Background(), client, remote.Entry{
		Path: "/logs/ffdc/Srv01No01CNH_exception.log", Size: int64(len(data)),
	}, contract.Period{From: time.Now().Add(-time.Hour), Until: time.Now()}, nil)
	if err != nil || !match || client.read != 0 {
		t.Fatalf("índice grande não deve ser tratado como intervalo completo: %v %v %d", match, err, client.read)
	}
}

func TestInspectionExcludesFFDCOutsidePeriod(t *testing.T) {
	// Cenário: LOG-PERIOD-008 — Exclui FFDC comprovadamente fora do período
	// Dado um incidente FFDC reconhecido antes do intervalo escolhido
	// Quando a inspeção temporal avaliar o arquivo
	// Então deve excluir a ocorrência do período de seleção

	period := contract.Period{
		From:  time.Date(2026, 11, 17, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600)),
		Until: time.Date(2026, 11, 20, 23, 59, 59, 0, time.FixedZone("BRT", -3*3600)),
	}
	data := []byte("[13/11/26 06:34:40:148 BRT] FFDC Exception:com.ibm.db2.jcc.am.SqlException\n" +
		strings.Repeat("at com.ibm.ws.rsadapter.jdbc.WSJccPreparedStatement.closeWrapper\n", 30))
	client := &rangeClient{content: data}

	matched, err := ProbePeriod(context.Background(), client, remote.Entry{
		Path: "/logs/ffdc/Srv02No01CNH_605b756b_26.11.13_06.34.40.148142638090579462840.txt",
		Size: int64(len(data)),
	}, period, nil)
	if err != nil || matched {
		t.Fatalf("incidente reconhecido em 13/11 deve ficar fora do intervalo: %v %v", matched, err)
	}
}

func TestInspectionExcludesOldLoggerEntries(t *testing.T) {
	// Cenário: LOG-PERIOD-009 — Exclui log de aplicação com datas antigas reconhecidas
	// Dado um arquivo com datas de aplicação anteriores ao período
	// Quando a inspeção temporal validar as datas
	// Então deve rejeitar o arquivo fora da janela

	zone, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}

	period := contract.Period{
		From:  time.Date(2026, 11, 19, 0, 0, 0, 0, zone),
		Until: time.Date(2026, 11, 20, 23, 59, 59, 0, zone),
	}
	data := []byte(strings.Repeat(
		"Non-deferrable Alarm : 3 2026/09/01 06:57:36 | INFO | Class: connector.pool.ConnectionPool\n", 12))
	client := &rangeClient{content: data}

	matched, err := ProbePeriod(context.Background(), client, remote.Entry{
		Path: "/logs/app/geforCON-Srv02No01CNH.log", Size: int64(len(data)),
	}, period, zone)
	if err != nil || matched {
		t.Fatalf("um log com datas antigas reconhecíveis não deve ser listado: %v %v", matched, err)
	}
}

func TestInspectionRetainsAmbiguousNumericDates(t *testing.T) {
	// Cenário: LOG-PERIOD-010 — Mantém log candidato quando data numérica é ambígua
	// Dado um log com data cujo dia e mês admitem interpretações diferentes
	// Quando a inspeção temporal examinar seu período
	// Então deve evitar exclusão por data incerta

	period := contract.Period{
		From:  time.Date(2026, 11, 19, 0, 0, 0, 0, time.FixedZone("BRT", -3*3600)),
		Until: time.Date(2026, 11, 20, 23, 59, 59, 0, time.FixedZone("BRT", -3*3600)),
	}
	data := []byte("[9/1/26 06:00:00:000 BRT] 00000103 SystemErr R Log de JVM\n" +
		"[9/1/26 07:00:00:000 BRT] 00000104 SystemErr R Outra mensagem\n")
	client := &rangeClient{content: data}

	got, err := ProbePeriod(context.Background(), client, remote.Entry{
		Path: "/logs/Srv02No01CNH-EAI/SystemErr.log", Size: int64(len(data)),
	}, period, nil)
	if err != nil || !got {
		t.Fatalf("dia/mês ambíguo não deve causar falso negativo: %v %v", got, err)
	}

	if !ambiguousNumericDate("9/1/26 06:00:00:000") ||
		ambiguousNumericDate("13/11/26 06:00:00:000") ||
		ambiguousNumericDate("6/23/26 06:00:00:000") {
		t.Fatal("a detecção de datas numéricas ambíguas não corresponde aos exemplos reais")
	}
}

func TestTimeSampleDoesNotRejectAmbiguousDates(t *testing.T) {
	// Cenário: LOG-PERIOD-011 — Distingue data ambígua de evidência temporal confiável
	// Dado um log com data numérica sem perfil regional
	// Quando a amostra temporal for analisada
	// Então deve preservar a incerteza, permitindo interpretação quando o perfil é conhecido

	first, last, uncertain := extractEdgeDatesWithPolicy(
		[]byte("01/02/2026 10:00:00:000 BRT ERROR serviço indisponível\n"),
		false, false,
	)
	if !uncertain || !first.IsZero() || !last.IsZero() {
		t.Fatalf("sem perfil regional, data ambígua deve preservar arquivo candidato: %v %v %t", first, last, uncertain)
	}

	first, last, uncertain = extractEdgeDatesWithPolicy(
		[]byte("01/02/2026 10:00:00:000 BRT ERROR serviço indisponível\n"),
		false, true,
	)
	if uncertain || first.IsZero() || last.IsZero() {
		t.Fatalf("perfil FFDC conhecido deve permitir interpretação brasileira: %v %v %t", first, last, uncertain)
	}
}

func TestTimeFilterRetainsUncertainFiles(t *testing.T) {
	// Cenário: LOG-PERIOD-012 — Conserva arquivos incertos e descarta somente intervalos externos
	// Dado um conjunto de arquivos com datas certas e incertas
	// Quando o filtro temporal avaliar o período
	// Então deve excluir apenas intervalos comprovadamente fora da janela

	start := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	p := contract.Period{From: start, Until: end}
	for _, scenario := range []struct {
		name        string
		first, last time.Time
		filename    string
		want        bool
	}{
		// Cenário: Mantém arquivo sem data inicial comprovada
		{"sem data inicial", time.Time{}, end, "/logs/app.log", true},
		// Cenário: Mantém log comum com somente uma data reconhecida
		{"apenas uma data em log comum", start.Add(-24 * time.Hour), time.Time{}, "/logs/app.log", true},
		// Cenário: Mantém arquivo quando a rotação inverte as datas
		{"timestamps reversed by rotation", end, start, "/logs/app.log", true},
		// Cenário: Descarta arquivo encerrado antes do período
		{"file ended before period", start.Add(-48 * time.Hour), start.Add(-time.Hour), "/logs/app.log", false},
		// Cenário: Descarta arquivo iniciado depois do período
		{"file started after period", end.Add(time.Hour), end.Add(2 * time.Hour), "/logs/app.log", false},
		// Cenário: Mantém arquivo que atravessa o início do período
		{"file spans period start", start.Add(-time.Hour), start.Add(time.Hour), "/logs/app.log", true},
		// Cenário: Mantém arquivo que atravessa o fim do período
		{"arquivo que atravessa o fim", end.Add(-time.Hour), end.Add(time.Hour), "/logs/app.log", true},
		// Cenário: Descarta incidente FFDC anterior ao período
		{"FFDC incident before period", start.Add(-time.Hour), time.Time{}, "/logs/ffdc/JVM_001.txt", false},
		// Cenário: Mantém incidente FFDC dentro do período
		{"FFDC incident within period", start.Add(time.Hour), time.Time{}, "/logs/ffdc/JVM_002.txt", true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			if got := periodMatches(scenario.first, scenario.last, scenario.filename, p); got != scenario.want {
				t.Fatalf("intervalo temporal incorreto: esperado %t, recebido %t", scenario.want, got)
			}
		})
	}
}

func TestRemoteSamplingPropagatesReadErrors(t *testing.T) {
	// Cenário: LOG-PERIOD-013 — Propaga erro de rede durante amostragem temporal
	// Dada uma origem remota que falha ao abrir ou ler amostras
	// Quando a inspeção tentar descobrir o período
	// Então deve devolver a falha sem aceitar amostra parcial como válida

	for _, scenario := range []struct {
		name    string
		reader  io.ReadCloser
		failure error
	}{
		// Cenário: Propaga falha ao abrir amostra remota
		{"falha ao abrir", nil, errors.New("servidor sem permissão")},
		// Cenário: Propaga falha durante a leitura da amostra remota
		{"falha durante leitura", &readerWithError{}, nil},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			src := &failingDownloadSource{fakeRemote: newLogFixture()}
			src.onOpen = func(string, int64) (io.ReadCloser, error) { return scenario.reader, scenario.failure }

			_, err := readRemoteEdge(context.Background(), src, "/logs/Cluster_A/SystemOut.log", 0, 16)
			if err == nil || !strings.Contains(err.Error(), "falha ao") {
				t.Fatalf("leitura parcial não pode ocultar erro de rede: %v", err)
			}
		})
	}
}

func TestSamplingRetainsUndatedGzip(t *testing.T) {
	// Cenário: LOG-PERIOD-014 — Mantém gzip, arquivos vazios e diretórios sem leitura remota
	// Dados logs comprimidos ou vazios e entradas de diretório
	// Quando a amostragem temporal avaliar sua elegibilidade
	// Então deve conservar os candidatos sem abrir conteúdo remoto

	src := newLogFixture()

	p := contract.Period{From: time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC), Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)}
	for _, entry := range []remote.Entry{
		{Name: "vazio.log", Path: "/logs/vazio.log", Size: 0},
		{Name: "arquivo.log.1.gz", Path: "/logs/arquivo.log.1.gz", Size: 100000},
		{Name: "pasta", Path: "/logs/pasta", Directory: true},
	} {
		matched, err := ProbePeriod(context.Background(), src, entry, p, nil)
		if err != nil || !matched || src.opened != 0 {
			t.Fatalf("arquivo sem datas confiáveis deve permanecer candidato sem download: %+v / %v", entry, err)
		}
	}
}

func TestCanceledTimeInspectionSkipsSource(t *testing.T) {
	// Cenário: LOG-PERIOD-015 — Não abre log após cancelamento da inspeção
	// Dado um contexto cancelado antes de consultar origem remota
	// Quando a seleção temporal for executada
	// Então deve preservar context.Canceled e não abrir o arquivo

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	source := &rangeClient{content: []byte("2026-11-19T10:00:00Z ERROR\n")}

	accepted, err := ProbePeriod(ctx, source, remote.Entry{
		Path: "/logs/app/SystemOut.log", Size: int64(len(source.content)),
	}, contract.Period{
		From:  time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}, nil)
	if !errors.Is(err, context.Canceled) || accepted ||
		len(source.offsets) != 0 || source.read != 0 {
		t.Fatalf("cancelamento deve impedir leitura remota e seleção temporal: %v / %v / %+v", accepted, err, source)
	}
}

func TestFFDCSummaryRetainsUnreadableDates(t *testing.T) {
	// Cenário: LOG-PERIOD-016 — Não elimina FFDC por resumo com datas ilegíveis
	// Dado um incidente FFDC real cuja data não pode ser interpretada
	// Quando a inspeção temporal examinar o resumo
	// Então deve manter o arquivo como candidato

	data := []byte("Index Count Time of first Occurrence Time of last Occurrence\n" +
		"0  2  99/99/26 10:00:00:000 BRT  99/99/26 11:00:00:000 BRT java.lang.Exception\n")
	source := &rangeClient{content: data}

	matched, err := ProbePeriod(context.Background(), source, remote.Entry{
		Path: "/logs/ffdc/Srv01No01CNH_exception.log", Size: int64(len(data)),
	}, contract.Period{
		From:  time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}, nil)
	if err != nil || !matched || len(source.offsets) != 1 || source.read != int64(len(data)) {
		t.Fatalf("datas ilegíveis no resumo não justificam excluir incidente: %v / %v / %+v", matched, err, source)
	}

	if !strings.Contains(string(data), "java.lang.Exception") {
		t.Fatal("fixture precisa representar um incidente FFDC")
	}
}

func TestTimeSamplingPropagatesCancellation(t *testing.T) {
	// Cenário: LOG-PERIOD-017 — Descarta amostra temporal interrompida
	// Dado um cancelamento durante a leitura de bytes remotos
	// Quando a amostra temporal for processada
	// Então deve retornar context.Canceled sem aceitar conteúdo parcial

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	source := &failingDownloadSource{fakeRemote: newLogFixture()}
	source.onOpen = func(string, int64) (io.ReadCloser, error) {
		return io.NopCloser(&cancelOnRead{
			Reader: strings.NewReader("2026-11-19T10:00:00Z ERROR falha na aplicação\n"),
			cancel: cancel,
		}), nil
	}

	content, err := readRemoteEdge(ctx, source, "/logs/Cluster_A/SystemOut.log", 0, 128)
	if !errors.Is(err, context.Canceled) || len(content) != 0 ||
		source.openCalls != 1 {
		t.Fatalf("amostra cancelada não pode ser apresentada como resultado válido: %q / %v / aberturas=%d",
			content, err, source.openCalls)
	}
}

func TestTimeFilterPropagatesTailReadFailure(t *testing.T) {
	// Cenário: LOG-PERIOD-018 — Propaga falha ao ler fim do log sem resultado parcial
	// Dado um log cuja leitura da amostra final falha
	// Quando o filtro temporal avaliar início e fim
	// Então deve preservar a causa e não declarar aceitação ou exclusão válida

	cause := errors.New("servidor desconectou antes da leitura do fim do log")
	data := []byte("2026-11-19T10:00:00Z INFO início\n" +
		strings.Repeat("continuação do evento sem data\n", 4000) +
		"2026-11-19T12:00:00Z ERROR falha\n")
	source := &sourceFailingSecondSample{
		rangeClient: &rangeClient{content: data}, cause: cause,
	}
	period := contract.Period{
		From:  time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}

	match, err := ProbePeriod(context.Background(), source, remote.Entry{
		Name: "SystemOut.log", Path: "/logs/JVM/SystemOut.log", Size: int64(len(data)),
	}, period, nil)
	if match || !errors.Is(err, cause) || source.opened != 2 ||
		len(source.offsets) != 1 || source.offsets[0] != 0 {
		t.Fatalf("falha da segunda leitura deve ser propagada sem resultado parcial: match=%t err=%v tentativas=%d offsets=%v",
			match, err, source.opened, source.offsets)
	}
}

func TestProtocolInspectionPropagatesSourceError(t *testing.T) {
	// Cenário: LOG-PERIOD-019 — Não oculta falha de origem durante inspeção por protocolo
	// Dada uma origem remota que falha ao abrir ou tem contexto cancelado
	// Quando a inspeção temporal for executada
	// Então deve propagar a falha sem aceitar o arquivo silenciosamente

	item := remote.Entry{Path: "/logs/inexistente.log", Size: 24}
	period := contract.Period{
		From:  time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}

	for _, protocol := range []string{
		// Cenário: Propaga falha de inspeção na origem SSH
		"ssh",
		// Cenário: Propaga falha de inspeção na origem SFTP
		"sftp",
	} {
		t.Run(protocol, func(t *testing.T) {
			client := &fakeRemote{files: map[string][]byte{}}

			got, err := ProbePeriodForProtocol(context.Background(), client, item,
				protocol, period, nil)
			if got || err == nil || !strings.Contains(err.Error(), "missing file") {
				t.Fatalf("erro de inspeção não pode aceitar silenciosamente arquivo: %t / %v", got, err)
			}
		})
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client := &rangeClient{content: []byte("2026-11-18T12:00:00Z\n")}

	got, err := ProbePeriodForProtocol(ctx, client, item, "sftp", period, nil)
	if got || !errors.Is(err, context.Canceled) || len(client.offsets) != 0 {
		t.Fatalf("cancelamento não pode abrir arquivo remoto: %t / %v / %v", got, err, client.offsets)
	}
}

func TestFFDCInspectionParsesDateRange(t *testing.T) {
	// Cenário: Identifica intervalo de datas no relatório FFDC
	first, last := extractEdgeDates([]byte("0  2  12/11/26 20:30:06:115 BRT  17/11/26 12:50:49:538 BRT java.lang.Exception\n"), false)
	if first.IsZero() || last.IsZero() || last.Sub(first) < 4*24*time.Hour {
		t.Fatalf("resumo de incidentes não identificou as duas datas: %v %v", first, last)
	}
}

func TestWASInspectionParsesBrazilianDates(t *testing.T) {
	// Cenário: Reconhece datas brasileiras ao inspecionar logs WAS
	for _, tc := range []struct {
		value string
		dia   int
		mes   time.Month
	}{
		{"13/11/26 06:34:40:148", 13, time.November},
		{"20/11/26 00:00:01:098", 20, time.November},
		{"02/10/26 08:43:33:982", 2, time.October},
		{"6/23/26 11:52:33:658", 23, time.June}, // log nativo no formato mês/dia
	} {
		got, ok := parseWASDate(tc.value, "BRT")
		if !ok || got.Day() != tc.dia || got.Month() != tc.mes || got.Year() != 2026 {
			t.Errorf("data %q: esperado %02d/%02d/2026, obtido %v (ok=%v)",
				tc.value, tc.dia, tc.mes, got, ok)
		}
	}
}

func TestInspectionRetainsUndatedAndEmptyLogs(t *testing.T) {
	// Cenário: Mantém logs sem data ou vazios durante a inspeção
	p := contract.Period{
		From:  time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}

	for _, contents := range []string{"", "mensagem sem data\nfalha desconhecida\n"} {
		client := &rangeClient{content: []byte(contents)}

		match, err := ProbePeriod(context.Background(), client, remote.Entry{
			Path: "/logs/app/gefor.log", Size: int64(len(contents)),
		}, p, nil)
		if err != nil || !match {
			t.Fatalf("sem datas, o arquivo deve permanecer candidato: %v %v", match, err)
		}
	}
}

// O filtro temporal não pode escolher silenciosamente dia/mês quando o
// timestamp do servidor admite as duas interpretações.
func TestAmbiguousNumericDateRequiresConfidence(t *testing.T) {
	for _, tc := range []struct {
		name, stamp string
		ambiguous   bool
	}{
		// Cenário: Não considera ambígua uma data sem separadores
		{"sem separador de data", "01012026", false},
		// Cenário: Não considera ambíguo formato de data não reconhecido
		{"non-WAS date format", "01-02-2026 12:00:00", false},
		// Cenário: Não considera ambígua uma data com mês inválido
		{"invalid month", "13/02/2026 12:00:00", false},
		// Cenário: Não considera ambígua uma data com dia inválido
		{"invalid day", "02/13/2026 12:00:00", false},
		// Cenário: Não considera ambígua uma data com dia e mês iguais
		{"equal month and day", "02/02/2026 12:00:00", false},
		// Cenário: Identifica ambiguidade entre dia e mês numéricos
		{"ambiguous numeric components", "01/02/2026 12:00:00", true},
		// Cenário: Identifica ambiguidade entre dia e mês no fim do ano
		{"ambiguous year-end timezone", "12/11/2026 23:59:59", true},
		// Cenário: Não considera ambígua uma data com dia não numérico
		{"invalid numeric day", "xx/02/2026 12:00:00", false},
		// Cenário: Não considera ambígua uma data com mês não numérico
		{"invalid numeric month", "01/xx/2026 12:00:00", false},
		// Cenário: Não considera ambígua uma data numérica incompleta
		{"missing numeric component", "01/02 12:00:00", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ambiguousNumericDate(tc.stamp); got != tc.ambiguous {
				t.Fatalf("ambiguidade de %q: esperada %t, obtida %t", tc.stamp, tc.ambiguous, got)
			}
		})
	}
}

func TestFFDCSummaryIgnoresInvalidDates(t *testing.T) {
	// Cenário: Ignora datas inválidas no resumo FFDC
	data := []byte("falha: 31/11/2026 12:30:00:000 UTC\n" +
		"incidente: 19/11/2026 12:10:00:000 BRT\n" +
		"incidente: 19/11/2026 12:20:00:000 BRT\n")

	first, last := summaryFFDCDateRange(data)
	if first.IsZero() || last.IsZero() || last.Sub(first) != 10*time.Minute {
		t.Fatalf("resumo FFDC deve considerar somente horários reconhecíveis: primeiro=%v último=%v", first, last)
	}
}

func TestModificationFilterRetainsUnknownDates(t *testing.T) {
	// Cenário: Preserva arquivos de data desconhecida no filtro por modificação
	day := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	entries := []remote.Entry{
		{Name: "pasta", Directory: true},
		{Name: "sem-data.log"},
		{Name: "antigo.log", Modified: day.Add(-time.Hour)},
		{Name: "permitido.log", Modified: day.Add(time.Hour)},
		{Name: "futuro.log", Modified: day.Add(48 * time.Hour)},
	}

	selected := FilterModified(entries, day, day.Add(24*time.Hour))
	if len(selected) != 2 || selected[0].Name != "pasta" || selected[1].Name != "permitido.log" {
		t.Fatalf("período de mtime não pode considerar arquivos sem data como correspondência: %+v", selected)
	}

	all := FilterModified(entries, time.Time{}, time.Time{})
	if len(all) != len(entries) {
		t.Fatalf("sem período todos os arquivos devem ser preservados: %+v", all)
	}
}

func TestWASDateParserRecognizesTimezones(t *testing.T) {
	for _, scenario := range []struct {
		name, value, zone string
		expect            time.Time
		valid             bool
	}{
		// Cenário: Reconhece data WAS com ano curto e fuso BRT
		{"two-digit BRT year", "19/11/26 10:00:00:125", "BRT", time.Date(2026, 11, 19, 10, 0, 0, 125000000, time.FixedZone("BRT", -3*3600)), true},
		// Cenário: Reconhece data WAS com ano curto e fuso BRST
		{"two-digit BRST year", "19/11/26 10:00:00:000", "BRST", time.Date(2026, 11, 19, 10, 0, 0, 0, time.FixedZone("BRST", -2*3600)), true},
		// Cenário: Reconhece data WAS em UTC com ano completo
		{"UTC com ano completo", "19/11/2026 10:00:00:000", "UTC", time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC), true},
		// Cenário: Reconhece data WAS em GMT com ano completo
		{"GMT com ano completo", "19/11/2026 10:00:00:000", "GMT", time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC), true},
		// Cenário: Reconhece data WAS com mês antes do dia sem ambiguidade
		{"unambiguous month-first date", "11/23/26 10:00:00:000", "UTC", time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC), true},
		// Cenário: Recusa data WAS com fuso desconhecido
		{"fuso desconhecido", "19/11/26 10:00:00:000", "PST", time.Time{}, false},
		// Cenário: Recusa data WAS com valores de data inválidos
		{"invalid date", "40/19/26 10:00:00:000", "UTC", time.Time{}, false},
		// Cenário: Recusa data WAS com horário incompleto
		{"incomplete time", "19/11/26 10:00:00", "BRT", time.Time{}, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			value, ok := parseWASDate(scenario.value, scenario.zone)
			if ok != scenario.valid || ok && !value.Equal(scenario.expect) {
				t.Fatalf("conversão WAS incorreta: %v / %t", value, ok)
			}
		})
	}
}

func TestApplicationDateParserPreservesTimezone(t *testing.T) {
	location := time.FixedZone("BRT", -3*3600)

	for _, scenario := range []struct {
		name, input string
		valid       bool
	}{
		// Cenário: Interpreta data local com barras preservando o fuso
		{"data com barras", "2026/11/19 10:00:00", true},
		// Cenário: Interpreta data local com hífens preservando o fuso
		{"hyphenated date", "2026-11-19 10:00:00", true},
		// Cenário: Interpreta data local com separador T preservando o fuso
		{"data com T", "2026-11-19T10:00:00", true},
		// Cenário: Interpreta frações de segundo com vírgula na data local
		{"comma fractional seconds", "2026/11/19 10:00:00,123", true},
		// Cenário: Interpreta data local com nanossegundos preservando o fuso
		{"data com ponto e nanossegundos", "2026-11-19 10:00:00.123456789", true},
		// Cenário: Recusa data local com dia impossível
		{"impossible day", "2026/11/32 10:00:00", false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			value, ok := parseLocalDate(scenario.input, location)
			if ok != scenario.valid {
				t.Fatalf("data local mal interpretada: %v / %t", value, ok)
			}

			if ok && value.Location().String() != "BRT" {
				t.Fatalf("timezone do projeto perdida: %v", value)
			}
		})
	}
}

func TestISODateParserHandlesOffsetFormats(t *testing.T) {
	for _, scenario := range []struct {
		name, value string
		expected    time.Time
		valid       bool
	}{
		// Cenário: Reconhece data ISO com sufixo Z em UTC
		{"default Z suffix", "2026-11-19T10:00:00Z", time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC), true},
		// Cenário: Converte data ISO com deslocamento contendo dois-pontos
		{"fuso com dois pontos", "2026-11-19T10:00:00-03:00", time.Date(2026, 11, 19, 13, 0, 0, 0, time.UTC), true},
		// Cenário: Converte data ISO com deslocamento sem dois-pontos
		{"fuso sem dois pontos", "2026-11-19T10:00:00-0300", time.Date(2026, 11, 19, 13, 0, 0, 0, time.UTC), true},
		// Cenário: Interpreta frações de segundo com vírgula na data ISO
		{"comma fractional seconds", "2026-11-19 10:00:00,125Z", time.Date(2026, 11, 19, 10, 0, 0, 125000000, time.UTC), true},
		// Cenário: Recusa data ISO com dia impossível
		{"impossible date", "2026-11-31T10:00:00Z", time.Time{}, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			got, ok := parseISODate(scenario.value)
			if ok != scenario.valid || ok && !got.Equal(scenario.expected) {
				t.Fatalf("ISO8601 interpretado incorretamente: %v / %t", got, ok)
			}
		})
	}
}

func TestEmptyRemoteSamplingSkipsConnection(t *testing.T) {
	// Cenário: Evita conexão adicional para amostra remota vazia
	src := newLogFixture()

	content, err := readRemoteEdge(context.Background(), src, "/logs/Cluster_A/SystemOut.log", 0, 0)
	if err != nil || len(content) != 0 || src.opened != 0 {
		t.Fatalf("consulta de zero bytes não deve iniciar leitura remota: %q / %v", content, err)
	}
}

func TestSmallFileSampleAvoidsSecondConnection(t *testing.T) {
	// Cenário: Evita segunda conexão ao amostrar arquivo pequeno
	data := []byte("2026-11-19T10:00:00Z ERROR falha\n")
	source := &rangeClient{content: data}
	period := contract.Period{
		From:  time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 19, 23, 59, 59, 0, time.UTC),
	}

	matched, err := ProbePeriod(context.Background(), source, remote.Entry{
		Name: "SystemOut.log", Path: "/logs/JVM/SystemOut.log", Size: int64(len(data)),
	}, period, nil)
	if err != nil || !matched || len(source.offsets) != 1 || source.offsets[0] != 0 ||
		source.read > int64(len(data)) {
		t.Fatalf("log pequeno deve exigir somente primeira leitura: %t / %v / offsets=%v bytes=%d",
			matched, err, source.offsets, source.read)
	}
}

// Uma descoberta pode consultar metadados em FTP/FTPS, mas só deve abrir
// trechos de conteúdo remoto via SSH/SFTP, tanto em logs list quanto em get.
func TestProtocolInspectionPreservesCandidates(t *testing.T) {
	data := []byte("2026-11-15T12:00:00Z início\n2026-11-15T13:00:00Z fim\n")
	item := remote.Entry{Path: "/logs/app.log", Size: int64(len(data))}
	period := contract.Period{
		From:  time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}

	for _, tc := range []struct {
		protocol string
		eligible bool
		opens    int
	}{
		// Cenário: Inspeciona o período remoto através de SSH
		{"ssh", false, 1},
		// Cenário: Inspeciona o período remoto através de SFTP
		{"sftp", false, 1},
		// Cenário: Mantém candidato FTP sem abrir conteúdo remoto
		{"ftp", true, 0},
		// Cenário: Mantém candidato FTPS sem abrir conteúdo remoto
		{"ftps", true, 0},
		// Cenário: Mantém candidato OpenShift sem abrir conteúdo remoto
		{"openshift", true, 0},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			client := &rangeClient{content: data}

			got, err := ProbePeriodForProtocol(context.Background(), client, item,
				tc.protocol, period, nil)
			if err != nil || got != tc.eligible || len(client.offsets) != tc.opens {
				t.Fatalf("protocolo %s: candidato=%t, aberturas=%d, erro=%v",
					tc.protocol, got, len(client.offsets), err)
			}
		})
	}
}

func (f *rangeClient) List(context.Context, string) ([]remote.Entry, error) {
	return nil, errors.New("a inspeção não deve listar diretórios")
}
func (f *rangeClient) Open(_ context.Context, _ string, offset int64) (io.ReadCloser, error) {
	f.offsets = append(f.offsets, offset)
	if offset < 0 || offset > int64(len(f.content)) {
		return nil, errors.New("deslocamento inválido")
	}

	return io.NopCloser(&countingReader{Reader: bytes.NewReader(f.content[offset:]), total: &f.read}), nil
}
func (*rangeClient) Close() error { return nil }

func (r *countingReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	*r.total += int64(n)

	return n, err
}

func (r *cancelOnRead) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if n > 0 {
		r.cancel()
	}

	return n, err
}

func (s *sourceFailingSecondSample) Open(ctx context.Context, filename string, offset int64) (io.ReadCloser, error) {
	s.opened++
	if s.opened == 2 {
		return nil, s.cause
	}

	return s.rangeClient.Open(ctx, filename, offset)
}
