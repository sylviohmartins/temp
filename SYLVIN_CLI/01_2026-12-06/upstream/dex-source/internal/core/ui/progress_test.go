package ui

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"dex/internal/core/output"
)

type frameWriter struct {
	output bytes.Buffer
	next   chan struct{}
}

func TestProgressShowsFinalStatusWithoutTTY(t *testing.T) {
	// Cenário: CORE-UI-002 — Evita estados provisórios e ANSI em saída redirecionada
	// Dado um progresso exibido sem terminal interativo
	// Quando a etapa for concluída
	// Então deve mostrar apenas o estado final sem controles ANSI

	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer

	progressView := NewProgress(&capturedOutput)
	progressView.Start("Conectando ao servidor")
	progressView.Success("Conectado ao servidor")

	renderedText := capturedOutput.String()
	if strings.Contains(renderedText, "Conectando ao servidor") || !strings.Contains(renderedText, "✓ Conectado ao servidor") {
		t.Fatalf("saída não deve duplicar a etapa: %q", renderedText)
	}

	if strings.Contains(renderedText, "\x1b[") {
		t.Fatalf("saída redirecionada não deve conter sequências ANSI: %q", renderedText)
	}
}

func TestProgressShowsFailureReasonOnce(t *testing.T) {
	// Cenário: CORE-UI-003 — Apresenta falha uma única vez com causa
	// Dado uma etapa que termina com erro conhecido
	// Quando o progresso renderizar a falha
	// Então deve exibir estado e motivo sem repetir o diagnóstico

	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer

	progressView := NewProgress(&capturedOutput)
	progressView.Start("Conectando ao servidor")
	progressView.Failure("Conexão não concluída", "Chave SSH desconhecida")

	renderedText := capturedOutput.String()
	if strings.Count(renderedText, "✕") != 1 ||
		!strings.Contains(renderedText, "Conexão não concluída") ||
		!strings.Contains(renderedText, "Chave SSH desconhecida") {
		t.Fatalf("falha sem causa ou repetida: %q", renderedText)
	}
}

func TestProgressDoesNotReportSuccessOnInterrupt(t *testing.T) {
	// Cenário: CORE-UI-004 — Não informa sucesso ao interromper progresso
	// Dado um progresso interrompido antes da conclusão
	// Quando o terminal renderizar o encerramento
	// Então não deve apresentar conclusão bem-sucedida

	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer

	progressView := NewProgress(&capturedOutput)
	progressView.Start("Consultando arquivos")
	progressView.Stop()

	if capturedOutput.Len() != 0 {
		t.Fatalf("etapa interrompida não pode fingir conclusão: %q", capturedOutput.String())
	}
}

func TestDisplayedErrorPreservesCause(t *testing.T) {
	// Cenário: CORE-UI-005 — Preserva causa em erro já apresentado
	// Dado um erro técnico previamente exibido pela interface
	// Quando o chamador receber o erro anotado
	// Então deve permitir recuperar a causa original com errors.Is

	cause := errors.New("erro de acesso")

	err := &ReportedError{Err: cause}
	if !errors.Is(err, cause) {
		t.Fatalf("a causa original deve permanecer recuperável: %v", err)
	}
}

func TestTopicStripsControlCharacters(t *testing.T) {
	// Cenário: CORE-UI-006 — Remove caracteres de controle do contexto de progresso
	// Dado um rótulo de contexto contendo escapes e quebras de linha
	// Quando o cabeçalho for renderizado
	// Então deve neutralizar caracteres de controle sem alterar o fluxo do terminal

	got := safeProgressText("gefor\x1b[31m / development\n")
	if strings.ContainsAny(got, "\x1b\n\r") {
		t.Fatalf("caracteres de controle não podem entrar no terminal: %q", got)
	}
}

func TestProgressVerbosePreservesTechnicalReason(t *testing.T) {
	// Cenário: CORE-UI-007 — Mantém causa completa em progresso detalhado
	// Dado um erro SSH longo com detalhes técnicos
	// Quando o progresso for exibido em modo verbose
	// Então deve preservar toda a causa com recuo e sem ANSI na saída redirecionada

	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer

	progressView := NewProgress(&capturedOutput)
	progressView.Start("Conectando ao servidor dev-29")

	failureReason := "servidor dev-29: falha ao conectar: SSH handshake or host key verification failed: " +
		"ssh: handshake failed: ssh: no common algorithm for client to server cipher"
	progressView.Failure("Conexão com dev-29 não concluída", failureReason)

	renderedText := capturedOutput.String()
	if !strings.Contains(renderedText, "no common algorithm for client to server cipher") {
		t.Fatalf("a causa completa deve aparecer, sem truncamento em 80 caracteres: %q", renderedText)
	}

	for _, line := range strings.Split(renderedText, "\n") {
		if strings.Contains(line, "handshake") && !strings.HasPrefix(line, "      ") {
			t.Fatalf("detalhes devem manter o recuo visual: %q", line)
		}
	}

	if strings.Contains(renderedText, "\x1b[") {
		t.Fatalf("a saída redirecionada não deve conter códigos ANSI: %q", renderedText)
	}
}

func TestProgressDetailStripsControlsWithoutTruncatingError(t *testing.T) {
	// Cenário: CORE-UI-008 — Sanitiza detalhes longos sem perder o final da causa
	// Dado um erro longo contendo códigos ANSI e controles
	// Quando os detalhes de progresso forem formatados
	// Então deve remover controles preservando o conteúdo técnico relevante

	reason := "falha SSH\x1b[31m\r\npor incompatibilidade de algoritmos no servidor"
	lines := progressDetailLines(reason)

	detail := strings.Join(lines, " ")
	if strings.ContainsAny(detail, "\x1b\r\n") ||
		!strings.Contains(detail, "incompatibilidade de algoritmos no servidor") {
		t.Fatalf("detalhe inesperado: %q", detail)
	}

	for _, line := range lines {
		if len([]rune(line)) > 100 {
			t.Fatalf("line excede a largura de leitura: %q", line)
		}
	}
}

func TestProgressRecordsConfirmationWithoutSpinner(t *testing.T) {
	// Cenário: CORE-UI-009 — Registra decisão do operador sem progresso fictício
	// Dado uma confirmação explícita de operação
	// Quando o progresso apresentar a decisão
	// Então deve conservar o tempo efetivo sem criar spinner de espera

	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer

	progressView := NewProgress(&capturedOutput)
	progressView.RecordSuccessDuration("Coleta confirmada", 3*time.Second)

	got := capturedOutput.String()
	if !strings.Contains(got, "    ✓ Coleta confirmada  3.0s") {
		t.Fatalf("a decisão confirmada e sua duração devem ser registradas: %q", got)
	}

	if strings.Contains(got, "Aguardando") || strings.Contains(got, "\x1b[") {
		t.Fatalf("a confirmação não pode gerar spinner fictício: %q", got)
	}
}

func TestFailureShowsCurrentStageAndCause(t *testing.T) {
	// Cenário: CORE-UI-010 — Relaciona falha à etapa real sem duplicar aviso
	// Dado um erro ocorrido em uma etapa identificada
	// Quando o progresso reportar o estado
	// Então deve mostrar etapa e causa uma única vez

	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer

	progressView := NewProgress(&capturedOutput)
	progressView.Start("Compactando SystemOut.log · dev-29")
	progressView.FailureCurrent("Coleta não concluída", "servidor encerrou a conexão")

	got := capturedOutput.String()
	for _, want := range []string{"Compactando SystemOut.log", "Coleta não concluída", "servidor encerrou a conexão"} {
		if !strings.Contains(got, want) {
			t.Fatalf("etapa, estado ou causa ausente (%q): %q", want, got)
		}
	}

	if strings.Count(got, "✕") != 1 {
		t.Fatalf("falha deve aparecer uma única vez: %q", got)
	}
}

func TestInteractiveProgressSwitchesStagesWithoutFalseSuccess(t *testing.T) {
	// Cenário: CORE-UI-011 — Não confirma etapa anterior ao trocar animação
	// Dado um progresso interativo que muda de etapa
	// Quando o terminal atualizar o spinner
	// Então deve concluir somente as etapas efetivamente terminadas

	t.Setenv("NO_COLOR", "1")

	progress, output := newSimulatedTerminalProgress()
	progress.Heading("Coletando logs", "api / development")
	progress.Start("Abrindo conexão")
	progress.Start("Validando origem")
	progress.Success("Origem validada")
	progress.Finish()

	got := output.String()
	if strings.Contains(got, "✓ Abrindo conexão") || strings.Count(got, "✓") != 1 ||
		progress.active || progress.lines != 1 {
		t.Fatalf("troca de etapa não pode registrar sucesso fictício: %q", got)
	}
}

func TestInteractiveProgressStopsSpinnerOnFailure(t *testing.T) {
	// Cenário: CORE-UI-001 — Interrompe progresso em falha sem simular sucesso
	// Dado um progresso interativo ativo com erro de conexão
	// Quando a etapa atual for marcada como falha
	// Então deve interromper o spinner e mostrar a causa completa
	// E não deve emitir indicador de sucesso

	t.Setenv("NO_COLOR", "1")

	progress, output := newSimulatedTerminalProgress()
	progress.Heading("Coletando logs", "api / production")
	progress.Start("Abrindo servidor SFTP")
	progress.FailureCurrent("Coleta não concluída", "ssh: erro de handshake\nsem chave conhecida")

	if progress.active || strings.Count(output.String(), "✕") != 1 ||
		strings.Contains(output.String(), "✓") ||
		!strings.Contains(output.String(), "sem chave conhecida") {
		t.Fatalf("a falha deve preservar causa e não produzir sucesso: %q", output.String())
	}
}

func TestInteractiveProgressSupportsInterruptWithoutResult(t *testing.T) {
	// Cenário: CORE-UI-012 — Permite interromper spinner sem resultado falso
	// Dado um progresso interativo ativo
	// Quando sua animação for interrompida
	// Então deve encerrar sem marcar sucesso ou falha operacional fictícia

	t.Setenv("NO_COLOR", "1")

	progress, output := newSimulatedTerminalProgress()
	progress.Heading("Buscando eventos", "api / development")
	progress.Start("Abrindo arquivos")
	progress.Stop()
	progress.Stop()

	if progress.active || strings.Contains(output.String(), "✓") || strings.Contains(output.String(), "✕") {
		t.Fatalf("cancelamento não equivale a sucesso nem erro operacional inventado: %q", output.String())
	}
}

func TestProgressWithoutStageDoesNotReportSuccess(t *testing.T) {
	// Cenário: CORE-UI-013 — Não registra sucesso de etapa inexistente
	// Dado um progresso sem etapa ativa
	// Quando a confirmação de conclusão for solicitada
	// Então deve evitar saída que informe sucesso fictício

	t.Setenv("NO_COLOR", "1")

	progress, output := newSimulatedTerminalProgress()
	progress.Success("Nada foi consultado")
	progress.SuccessDuration("Nada foi transferido", time.Second)

	if output.Len() != 0 {
		t.Fatalf("conclusão sem etapa não pode existir: %q", output.String())
	}
}

func TestProgressErrorPreservesTechnicalCause(t *testing.T) {
	// Cenário: CORE-UI-014 — Preserva causa SSH original após apresentação
	// Dado uma falha de identidade SSH exibida no progresso
	// Quando o erro for encaminhado ao chamador
	// Então deve preservar a causa original e seu diagnóstico

	cause := errors.New("host key mismatch")

	wrapped := &ReportedError{Err: cause}
	if !errors.Is(wrapped, cause) || !strings.Contains(wrapped.Error(), "host key mismatch") {
		t.Fatalf("apresentação não pode descartar o erro técnico original: %v", wrapped)
	}
}

func TestProgressDiscardsControlOnlyDetail(t *testing.T) {
	// Cenário: CORE-UI-015 — Descarta detalhe sem conteúdo legível após sanitização
	// Dado um detalhe composto exclusivamente por códigos de controle
	// Quando o progresso higienizar o texto
	// Então deve descartar o diagnóstico vazio

	for _, detail := range []string{
		"\x1b\x7f",
		"\u202e\u2066\u2069",
		" \r\n\t ",
	} {
		lines := progressDetailLines(detail)
		if len(lines) != 0 {
			t.Fatalf("caracteres de controle isolados não podem virar diagnóstico: %q / %+v", detail, lines)
		}
	}
}

func TestProgressOmitsEmptyDetailLine(t *testing.T) {
	// Cenário: CORE-UI-016 — Não emite linha vazia para detalhe ilegível
	// Dado uma mensagem de erro sem texto útil depois da sanitização
	// Quando o progresso for renderizado
	// Então não deve criar linha adicional desnecessária

	t.Setenv("NO_COLOR", "1")

	var output bytes.Buffer

	p := NewProgress(&output)
	p.Failure("Conexão não concluída", "\x1b\u202e\u2066")

	if strings.Count(output.String(), "\n") != 1 {
		t.Fatalf("detalhe vazio após sanitização não pode criar linhas inúteis: %q", output.String())
	}
}

func TestTopicRendersSingleLineWithoutSubtitle(t *testing.T) {
	// Cenário: Apresenta o título com contexto em uma linha sem espaços extras
	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer

	progressView := NewProgress(&capturedOutput)
	progressView.Heading("Listando logs", "gefor / development")
	progressView.Start("Validando parâmetros")
	progressView.Success("Parâmetros validados")
	progressView.Finish()

	got := capturedOutput.String()
	if !strings.HasPrefix(got, "  ● Listando logs · gefor / development\n    ✓ Parâmetros validados") {
		t.Fatalf("título ou etapas não seguem o padrão enxuto:\n%s", got)
	}

	if strings.Contains(got, "\n\n") {
		t.Fatalf("o título não deve adicionar linhas vazias:\n%s", got)
	}
}

func TestAnimatedHeaderUpdatesWithoutNewline(t *testing.T) {
	// Cenário: Atualiza o cabeçalho animado sem inserir novas linhas
	var capturedOutput bytes.Buffer

	progressView := &Progress{
		writer: output.NewPrinter(&capturedOutput), interactive: true,
		heading: "Listando logs", context: "gefor / development", lines: 2,
		title: "Consultando arquivos",
	}
	progressView.drawFrame(0)
	progressView.drawFrame(6)

	got := capturedOutput.String()
	if !strings.Contains(got, "\x1b[3A") || !strings.Contains(got, "\x1b[3B") {
		t.Fatalf("a animação deve restaurar a posição após duas etapas:\n%q", got)
	}

	if strings.Contains(got, "\n") {
		t.Fatalf("a animação não deve gerar novas linhas: %q", got)
	}

	if strings.Count(got, "● Listando logs") != 2 {
		t.Fatalf("o cabeçalho deve ser redesenhado durante os frames: %q", got)
	}
}

func TestProgressDemoPreservesMeasuredDuration(t *testing.T) {
	// Cenário: Mantém duração medida na demonstração do progresso
	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer

	progressView := NewProgress(&capturedOutput)
	progressView.Start("Validando parâmetros")
	progressView.SuccessDuration("Parâmetros validados", 2*time.Millisecond)

	renderedText := capturedOutput.String()
	if !strings.Contains(renderedText, "    ✓ Parâmetros validados") || !strings.Contains(renderedText, "2ms") {
		t.Fatalf("tempo da validação deve permanecer real: %q", renderedText)
	}
}

func TestProgressHeaderTruncatesLongLabels(t *testing.T) {
	// Cenário: Limita títulos longos a oitenta caracteres Unicode
	const limit = 80

	long := strings.Repeat("ç", limit+30)

	got := safeProgressText(long)
	if len([]rune(got)) != limit {
		t.Fatalf("título extenso deve respeitar 80 caracteres Unicode: %d", len([]rune(got)))
	}

	if strings.Contains(got, "\x1b") || strings.Contains(got, "\n") {
		t.Fatalf("truncamento não pode introduzir controle de terminal: %q", got)
	}
}

func TestProgressWrapsLongUnspacedDetails(t *testing.T) {
	// Cenário: Quebra detalhes extensos sem espaços sem perder conteúdo
	technical := strings.Repeat("X", 240)

	lines := progressDetailLines(technical)
	if len(lines) != 3 || strings.Join(lines, "") != technical {
		t.Fatalf("erro técnico longo sem espaços não pode desaparecer: %+v", lines)
	}

	for _, line := range lines {
		if len([]rune(line)) > 100 {
			t.Fatalf("line de erro excedeu limite editorial: %q", line)
		}
	}
}

func TestInteractiveProgressCompletesStagesInTTY(t *testing.T) {
	// Cenário: Conclui as etapas do progresso em terminal interativo
	t.Setenv("NO_COLOR", "1")

	progress, output := newSimulatedTerminalProgress()
	progress.Heading("Listando logs", "api / development")
	progress.Start("Validando parâmetros")

	if !progress.active || progress.done == nil || progress.stopped == nil {
		t.Fatal("etapa interativa deve iniciar a animação com sinal de encerramento")
	}

	progress.SuccessDuration("Parâmetros validados", time.Millisecond)

	if progress.active || progress.lines != 1 {
		t.Fatalf("sucesso deve encerrar animação e registrar uma etapa: %+v", progress)
	}

	progress.Start("Consultando metadados")
	progress.Success("Arquivos consultados")
	progress.Finish()

	got := output.String()
	if strings.Count(got, "✓") != 2 || !strings.Contains(got, "1ms") ||
		!strings.Contains(got, "Consultando metadados") ||
		!strings.Contains(got, "\x1b[2K") {
		t.Fatalf("terminal interativo deve atualizar spinner e concluir etapas reais: %q", got)
	}
}

func TestInteractiveProgressUpdatesContextWhenIdle(t *testing.T) {
	// Cenário: Atualiza contexto no cabeçalho sem reescrever etapa concluída
	t.Setenv("NO_COLOR", "1")

	progress, output := newSimulatedTerminalProgress()
	progress.Heading("Listando logs", "api / development")
	progress.Start("Verificando acesso")
	progress.Success("Acesso verificado")
	progress.SetContext("api / production · 192.0.2.10")

	got := output.String()
	if progress.context != "api / production · 192.0.2.10" ||
		!strings.Contains(got, "192.0.2.10") ||
		!strings.Contains(got, "\x1b[2A") {
		t.Fatalf("identificador do contexto deve ser redesenhado sem criar outra line: %q", got)
	}

	progress.FreezeHeading()

	before := output.Len()

	progress.Finish()

	if output.Len() != before {
		t.Fatalf("cabeçalho congelado não deve ser reescrito após formulário: %q", output.String()[before:])
	}
}

func TestProgressMarksTruncatedDetails(t *testing.T) {
	// Cenário: Indica quando detalhes técnicos extensos são truncados
	value := "SSH: " + strings.Repeat("erro de negociação com servidor desconhecido ", 180)

	lines := progressDetailLines(value)
	if len(lines) < 2 || !strings.Contains(strings.Join(lines, " "), "detalhes limitados") {
		t.Fatalf("um detalhe extenso não pode ser truncado sem aviso: %+v", lines)
	}

	for _, line := range lines {
		if len([]rune(line)) > 100 {
			t.Fatalf("line excede limite editorial: %q", line)
		}
	}
}

func TestProgressDetectsOutputCapabilities(t *testing.T) {
	// Cenário: Anima somente saída de dispositivo de caracteres com terminal habilitado
	file, err := os.CreateTemp(t.TempDir(), "progress")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})

	device, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := device.Close(); err != nil {
			t.Error(err)
		}
	})

	closed, err := os.CreateTemp(t.TempDir(), "closed")
	if err != nil {
		t.Fatal(err)
	}

	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, term, noColor string
		writer              *os.File
		want                bool
	}{
		// Cenário: Não anima arquivo redirecionado
		{"regular-file", "xterm", "", file, false},
		// Cenário: Reconhece dispositivo de caracteres
		{"character-device", "xterm", "", device, true},
		// Cenário: Desabilita animação com terminal dumb
		{"dumb-terminal", "dumb", "", device, false},
		// Cenário: Respeita desativação explícita de cores
		{"no-color", "xterm", "1", device, false},
		// Cenário: Não anima saída cujo descritor está fechado
		{"closed-file", "xterm", "", closed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TERM", tc.term)
			t.Setenv("NO_COLOR", tc.noColor)

			if got := NewProgress(tc.writer).Animated(); got != tc.want {
				t.Fatalf("animação = %t; esperado %t", got, tc.want)
			}
		})
	}
}

func TestProgressAdvancesFramesAndStops(t *testing.T) {
	// Cenário: Atualiza o spinner após o primeiro quadro e interrompe sem sucesso fictício
	t.Setenv("NO_COLOR", "1")

	var captured frameWriter

	p := &Progress{writer: output.NewPrinter(&captured), interactive: true}
	captured.next = make(chan struct{}, 1)

	p.Start("Consultando arquivos")
	t.Cleanup(p.Stop)

	select {
	case <-captured.next:
	case <-time.After(3 * time.Second):
		t.Fatal("spinner não avançou para outro quadro")
	}

	p.Stop()

	got := captured.output.String()
	if !strings.Contains(got, "⠋") || !strings.Contains(got, "⠙") ||
		strings.Contains(got, "✓") || p.active {
		t.Fatalf("quadros ou encerramento inesperados: %q", got)
	}
}

func (w *frameWriter) Write(data []byte) (int, error) {
	n, err := w.output.Write(data)
	if bytes.Contains(data, []byte("⠙")) {
		select {
		case w.next <- struct{}{}:
		default:
		}
	}

	return n, err
}

func newSimulatedTerminalProgress() (*Progress, *bytes.Buffer) {
	var captured bytes.Buffer

	progress := &Progress{writer: output.NewPrinter(&captured), interactive: true}

	return progress, &captured
}
