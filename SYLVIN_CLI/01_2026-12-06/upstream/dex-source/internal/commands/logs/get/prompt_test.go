package get

import (
	"bytes"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	getservice "dex/internal/commands/logs/get/service"
	"dex/internal/core/ui"
)

func TestGetPlanShowsModeWithoutApproval(t *testing.T) {
	// Cenário: LOG-GET-011 — Mostra plano sem anunciar aprovação antecipada
	// Dado um plano com modo e destino de coleta definidos
	// Quando o terminal apresentar a solicitação de aprovação
	// Então deve mostrar os detalhes sem declarar confirmação

	t.Setenv("NO_COLOR", "1")
	t.Setenv("CI", "true")

	var capturedOutput bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&capturedOutput)
	progress := ui.NewProgress(&capturedOutput)
	plan := getservice.CollectionPlan{Files: 2, SourceBytes: 1 << 20}

	request := getservice.Request{
		Mode: "events", Archive: "zip", Last: "1h", MaxTotalBytes: 30 << 20, Output: "/tmp/dex-test",
	}
	if err := confirmCollect(cmd, progress, plan, request, true); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	for _, want := range []string{
		"Plano de coleta", "2 arquivos", "1.0 MiB",
		"Período", "Última hora", "Conteúdo", "Eventos filtrados",
		"Compactação", "ZIP", "Limite", "30.0 MiB",
		"Destino", "/tmp/dex-test",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("campo %q ausente do plano:\n%s", want, got)
		}
	}

	if strings.Contains(got, "Coleta confirmada") {
		t.Fatal("sem confirmação real não se pode registrar autorização do usuário")
	}
}

func TestGetConfirmationRequiresExplicitApproval(t *testing.T) {
	// Cenário: LOG-GET-012 — Exige aprovação explícita antes da coleta
	// Dado um formulário que pode aprovar, negar ou falhar
	// Quando o operador decidir sobre a coleta
	// Então deve autorizar somente a confirmação válida e preservar erros ou recusas

	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")

	original := errors.New("operador interrompeu a confirmação")
	for _, tc := range []struct {
		name   string
		answer bool
		cause  error
		want   string
	}{
		// Cenário: Autoriza a coleta após confirmação explícita
		{"aprovada", true, nil, ""},
		// Cenário: Cancela a coleta quando a confirmação é negada
		{"recusada", false, nil, "coleta cancelada antes da transferência"},
		// Cenário: Propaga erro do formulário sem iniciar coleta
		{"form error", false, original, original.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := &cobra.Command{Use: "dex"}
			root.PersistentFlags().Bool("no-input", false, "")

			cmd := &cobra.Command{Use: "get"}
			root.AddCommand(cmd)

			var output bytes.Buffer
			root.SetOut(&output)
			progress := ui.NewProgress(&output)
			asked := 0
			err := confirmCollectWith(cmd, progress,
				getservice.CollectionPlan{Files: 1, SourceBytes: 512},
				getservice.Request{Mode: "events", Archive: "zip", Last: "1h",
					Output: "/tmp/coleta-autorizada", MaxTotalBytes: 1 << 20},
				true, true, func() (bool, error) {
					asked++
					return tc.answer, tc.cause
				})

			if asked != 1 || !strings.Contains(output.String(), "Plano de coleta") {
				t.Fatalf("plano deve preceder pedido de autorização: perguntou=%d / %s", asked, output.String())
			}

			assertGetConfirmationResult(t, err, tc.cause, tc.want, tc.answer, output.String())
		})
	}
}

func TestGetApprovalRecordsStepOnce(t *testing.T) {
	// Cenário: LOG-GET-013 — Registra aprovação da coleta uma única vez
	// Dado uma confirmação positiva do formulário
	// Quando a aprovação da coleta for registrada
	// Então deve autorizar a operação sem duplicar a etapa

	prompted := 0
	recorded := 0

	var elapsed time.Duration

	err := applyCollectConfirmation(func() (bool, error) {
		prompted++
		return true, nil
	}, func(duration time.Duration) {
		recorded++
		elapsed = duration
	})
	if err != nil || prompted != 1 || recorded != 1 || elapsed < 0 {
		t.Fatalf("aprovação explícita deve autorizar uma única vez: erro=%v prompt=%d registros=%d duração=%v", err, prompted, recorded, elapsed)
	}
}

func TestGetCancellationOmitsSuccess(t *testing.T) {
	// Cenário: LOG-GET-014 — Não registra sucesso após recusa da coleta
	// Dado uma autorização de transferência negada
	// Quando o fluxo de coleta tentar prosseguir
	// Então deve interromper a operação sem registrar aprovação

	recorded := false

	err := applyCollectConfirmation(func() (bool, error) { return false, nil }, func(time.Duration) {
		recorded = true
	})
	if err == nil || !strings.Contains(err.Error(), "coleta cancelada antes da transferência") || recorded {
		t.Fatalf("negação deve impedir o início da transferência: %v / registrada=%v", err, recorded)
	}
}

func TestGetFormFailureDoesNotApprove(t *testing.T) {
	// Cenário: LOG-GET-015 — Preserva erro de formulário sem confirmar coleta
	// Dado um formulário que devolve erro e valor parcial
	// Quando a confirmação for processada
	// Então deve propagar o erro e não tratar a entrada como aprovação

	cause := errors.New("sessão de terminal encerrada durante a aprovação")
	called := false

	err := applyCollectConfirmation(func() (bool, error) { return true, cause }, func(time.Duration) {
		called = true
	})
	if !errors.Is(err, cause) || called {
		t.Fatalf("erro da interação deve prevalecer sobre valor incompleto: %v / %t", err, called)
	}
}

func TestGetConfirmationRequiresTTY(t *testing.T) {
	// Cenário: LOG-GET-016 — Recusa aprovação implícita sem terminal
	// Dado um processo sem terminal para receber confirmação
	// Quando a coleta pedir autorização
	// Então deve recusar a aprovação implícita

	t.Setenv("CI", "true")

	confirmed, err := promptCollectDecision()
	if err == nil || confirmed {
		t.Fatalf("coleta nunca deve ser aprovada por falta de entrada no terminal: %t / %v", confirmed, err)
	}
}

func TestGetAccessibleConfirmationRespectsChoice(t *testing.T) {
	// Cenário: LOG-GET-017 — Preserva decisão explícita no formulário acessível
	// Dado um formulário acessível com escolhas de sim e não
	// Quando o operador confirmar ou recusar a coleta
	// Então deve refletir exatamente a escolha recebida
	// Subteste: "y_" — Confirma coleta pela escolha explícita no formulário acessível
	// Subteste: "n_" — Recusa coleta pela escolha explícita no formulário acessível

	for _, tc := range []struct {
		answer   string
		accepted bool
	}{
		{"y\n", true}, {"n\n", false},
	} {
		t.Run(tc.answer, func(t *testing.T) {
			var (
				confirmed bool
				output    bytes.Buffer
			)

			form := collectDecisionForm(&confirmed).
				WithAccessible(true).
				WithInput(strings.NewReader(tc.answer)).
				WithOutput(&output)
			if err := form.Run(); err != nil {
				t.Fatal(err)
			}

			if confirmed != tc.accepted || !strings.Contains(output.String(), "Confirmar a coleta") {
				t.Fatalf("coleta exige consentimento explícito: confirmado=%t saída=%s", confirmed, output.String())
			}
		})
	}
}

func TestGetPlanUsesNaturalPeriodLabels(t *testing.T) {
	for _, tc := range []struct {
		name string
		req  getservice.Request
		want string
	}{
		// Cenário: Apresenta período de uma hora no singular
		{"hora", getservice.Request{Last: "1h"}, "Última hora"},
		// Cenário: Apresenta período de várias horas no plural
		{"horas", getservice.Request{Last: "2h"}, "Últimas 2 horas"},
		// Cenário: Apresenta período em minutos
		{"minutos", getservice.Request{Last: "30m"}, "Últimos 30 minutos"},
		// Cenário: Apresenta período de um dia no singular
		{"dia", getservice.Request{Last: "1d"}, "Último dia"},
		// Cenário: Apresenta período de vários dias no plural
		{"dias", getservice.Request{Last: "7d"}, "Últimos 7 dias"},
		// Cenário: Apresenta intervalo absoluto com início e fim
		{"absoluto", getservice.Request{Since: "2026-11-20T10:00:00-03:00", Until: "2026-11-20T11:00:00-03:00"}, "De 2026-11-20T10:00:00-03:00 até 2026-11-20T11:00:00-03:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := periodLabel(tc.req); got != tc.want {
				t.Fatalf("período inesperado: %q, esperado %q", got, tc.want)
			}
		})
	}
}

func TestGetConfirmationSkipsDisallowedPrompts(t *testing.T) {
	for _, tc := range []struct {
		name        string
		files       int
		terminal    bool
		interactive bool
		noInput     bool
	}{
		// Cenário: Dispensa confirmação quando não há arquivos candidatos
		{"sem candidatos", 0, true, true, false},
		// Cenário: Não abre confirmação em saída estruturada
		{"saida estruturada", 2, false, true, false},
		// Cenário: Dispensa confirmação quando o modo não permite interação
		{"execucao sem terminal", 2, true, false, false},
		// Cenário: Dispensa confirmação no modo sem interação
		{"no input", 2, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := &cobra.Command{Use: "dex"}
			root.PersistentFlags().Bool("no-input", tc.noInput, "")

			cmd := &cobra.Command{Use: "get"}
			root.AddCommand(cmd)

			var out bytes.Buffer
			root.SetOut(&out)

			asked := false

			err := confirmCollectWith(cmd, ui.NewProgress(&out),
				getservice.CollectionPlan{Files: tc.files, SourceBytes: 512},
				getservice.Request{Last: "1h", MaxTotalBytes: 4096},
				tc.terminal, tc.interactive, func() (bool, error) {
					asked = true
					return true, nil
				})
			if err != nil || asked || strings.Contains(out.String(), "Coleta confirmada") {
				t.Fatalf("sem autorização interativa não pode aceitar coleta: %v / perguntou=%t / %s", err, asked, out.String())
			}
		})
	}
}

func TestGetNoProgressUsesSameApprovalPolicy(t *testing.T) {
	// Cenário: Preserva a política de aprovação com progresso desativado
	if err := applyCollectConfirmation(func() (bool, error) { return true, nil }, nil); err != nil {
		t.Fatalf("coleta autorizada deve funcionar sem spinner: %v", err)
	}
}

func TestGetNonInteractivePlanShowsTemporaryCopy(t *testing.T) {
	// Cenário: Apresenta cópia temporária no plano sem interação
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")

	var buffer bytes.Buffer

	command := &cobra.Command{Use: "get"}
	command.SetOut(&buffer)
	progress := ui.NewProgress(&buffer)
	req := getservice.Request{
		Mode: "files", Archive: "raw", Since: "2026-11-19T00:00:00-03:00",
		MaxTotalBytes: 1 << 20,
	}
	plan := getservice.CollectionPlan{Files: 1, SourceBytes: 1024}

	err := confirmCollect(command, progress, plan, req, true)
	if err != nil {
		t.Fatal(err)
	}

	for _, value := range []string{
		"1 arquivo", "Arquivos completos", "Nenhuma (arquivos individuais)",
		"Pasta temporária privada", "Desde 2026-11-19T00:00:00-03:00",
	} {
		if !strings.Contains(buffer.String(), value) {
			t.Fatalf("plano antes da operação deve explicar %q: %s", value, buffer.String())
		}
	}

	if strings.Contains(buffer.String(), "Coleta confirmada") {
		t.Fatal("modo CI não pode inventar confirmação interativa")
	}
}

func TestGetEmptyPlanOmitsTransfers(t *testing.T) {
	// Cenário: Omite transferências quando o plano não contém arquivos
	t.Setenv("CI", "true")

	var buffer bytes.Buffer

	command := &cobra.Command{Use: "get"}
	command.SetOut(&buffer)

	plan := getservice.CollectionPlan{}

	err := confirmCollect(command, ui.NewProgress(&buffer), plan,
		getservice.Request{Mode: "events", Archive: "zip", Last: "90s", MaxTotalBytes: 1024}, true)
	if err != nil || !strings.Contains(buffer.String(), "0 arquivos") ||
		!strings.Contains(buffer.String(), "Últimos 90s") {
		t.Fatalf("prévia vazia não pode alegar arquivos existentes: %v / %s", err, buffer.String())
	}
}

func TestGetConfirmationKeepsJSONClean(t *testing.T) {
	// Cenário: Mantém saída JSON sem mensagens interativas de confirmação
	t.Setenv("CI", "true")

	var buffer bytes.Buffer

	command := &cobra.Command{Use: "get"}
	command.SetOut(&buffer)

	err := confirmCollect(command, ui.NewProgress(&buffer),
		getservice.CollectionPlan{Files: 2, SourceBytes: 1024},
		getservice.Request{Mode: "files", Archive: "raw", MaxTotalBytes: 1024}, false)
	if err != nil || buffer.Len() != 0 {
		t.Fatalf("modo estruturado não pode contaminar JSON, CSV ou Markdown: %v / %q", err, buffer.String())
	}
}

func TestGetPeriodLabelsHandleInvalidInputs(t *testing.T) {
	for _, scenario := range []struct {
		name    string
		request getservice.Request
		want    string
	}{
		// Cenário: Apresenta período relativo de um minuto
		{"um minuto", getservice.Request{Last: "1m"}, "Último minuto"},
		// Cenário: Apresenta período relativo de vários minutos
		{"muitos minutos", getservice.Request{Last: "15m"}, "Últimos 15 minutos"},
		// Cenário: Apresenta período relativo de um dia
		{"um dia", getservice.Request{Last: "1d"}, "Último dia"},
		// Cenário: Apresenta trinta dias sem converter em meses
		{"month expressed in days", getservice.Request{Last: "30d"}, "Últimos 30 dias"},
		// Cenário: Apresenta período apenas com data inicial
		{"without relative period", getservice.Request{Since: "2026-11-19T01:00:00Z"}, "Desde 2026-11-19T01:00:00Z"},
		// Cenário: Preserva duração não convencional sem inventar unidade
		{"nonstandard duration", getservice.Request{Last: "90s"}, "Últimos 90s"},
		// Cenário: Preserva valor inválido sem interpretar o período
		{"invalid duration", getservice.Request{Last: "nunca"}, "nunca"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			if got := periodLabel(scenario.request); got != scenario.want {
				t.Fatalf("período deve ser apresentado sem transformar filtro: %q, esperado %q", got, scenario.want)
			}
		})
	}
}

func TestGetMandatoryConfirmationRejectsHeadlessPlan(t *testing.T) {
	// Cenário: Recusa plano com confirmação obrigatória quando não é possível perguntar
	for _, tc := range []struct {
		name                           string
		terminal, interactive, noInput bool
	}{
		// Cenário: Bloqueia confirmação obrigatória em JSON
		{"structured", false, true, false},
		// Cenário: Bloqueia confirmação obrigatória sem terminal
		{"headless", true, false, false},
		// Cenário: Bloqueia confirmação obrigatória com interação desativada
		{"no-input", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NO_COLOR", "1")

			cmd := &cobra.Command{Use: "get"}
			cmd.PersistentFlags().Bool("no-input", tc.noInput, "")

			var out bytes.Buffer
			cmd.SetOut(&out)

			err := confirmCollectWith(cmd, ui.NewProgress(&out),
				getservice.CollectionPlan{Files: 1, RequireConfirmation: true},
				getservice.Request{Last: "1h"}, tc.terminal, tc.interactive, func() (bool, error) {
					t.Fatal("não deve solicitar confirmação indisponível")
					return false, nil
				})
			if err == nil || !strings.Contains(err.Error(), "política v5 exige confirmação interativa") ||
				strings.Contains(out.String(), "Coleta confirmada") || (!tc.terminal && out.Len() != 0) {
				t.Fatalf("confirmação obrigatória não pode ser omitida: %s / %v", out.String(), err)
			}
		})
	}
}

func TestGetPlanWriteFailurePreventsConfirmation(t *testing.T) {
	// Cenário: Bloqueia confirmação quando o plano não pode ser apresentado
	// Dado um plano com arquivos candidatos e saída indisponível
	// Quando for necessário confirmar a coleta
	// Então não deve solicitar aprovação sem apresentar o plano

	t.Setenv("NO_COLOR", "1")

	cause := errors.New("stdout indisponível")
	cmd := &cobra.Command{Use: "get"}
	cmd.SetOut(failingJSONWriter{cause: cause})
	cmd.PersistentFlags().Bool("no-input", false, "")

	var progressOutput bytes.Buffer

	err := confirmCollectWith(cmd, ui.NewProgress(&progressOutput),
		getservice.CollectionPlan{Files: 1, RequireConfirmation: true},
		getservice.Request{Last: "1h"}, true, true, func() (bool, error) {
			t.Fatal("não deve solicitar aprovação de plano indisponível")
			return false, nil
		})
	if !errors.Is(err, cause) {
		t.Fatalf("falha de apresentação não propagada: %v", err)
	}
}

func TestGetProgressFailureBlocksApproval(t *testing.T) {
	// Cenário: Impede confirmação quando a apresentação do progresso falhou

	cmd := &cobra.Command{Use: "get"}
	writer := &terminalfixture.RejectedOutput{Fragment: ""}
	cmd.SetOut(writer)
	progress := ui.NewProgress(writer)
	progress.Start("Preparando plano")
	progress.Success("Plano preparado")

	asked := false

	err := confirmCollectWith(cmd, progress, getservice.CollectionPlan{Files: 1, RequireConfirmation: true}, getservice.Request{}, true, true, func() (bool, error) {
		asked = true
		return true, nil
	})
	if !errors.Is(err, io.ErrClosedPipe) || asked {
		t.Fatalf("falha de apresentação deve bloquear confirmação: %v / %t", err, asked)
	}
}

func assertGetConfirmationResult(t *testing.T, err, cause error, want string, answer bool, output string) {
	t.Helper()

	if cause != nil && !errors.Is(err, cause) {
		t.Fatalf("falha do formulário não pode ser substituída: %v", err)
	}

	if want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
		t.Fatalf("recusa ou erro precisa interromper a coleta: %v", err)
	}

	if want == "" && err != nil {
		t.Fatal(err)
	}

	confirmed := strings.Contains(output, "Coleta confirmada")
	if confirmed != (answer && cause == nil) {
		t.Fatalf("sucesso só pode aparecer após confirmação verdadeira: %s", output)
	}
}
