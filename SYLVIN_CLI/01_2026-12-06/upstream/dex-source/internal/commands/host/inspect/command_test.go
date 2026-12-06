package inspect

import (
	"bytes"
	"context"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"dex/internal/commands/host/inspect/service"
	"dex/internal/commands/host/shared"
)

type failingWriter struct{}

type failingConclusionWriter struct {
	bytes.Buffer
}

var errWrite = errors.New("falha de escrita")

func TestRunReportsRealStages(t *testing.T) {
	// Cenário: HOST-COMMAND-001 — Apresenta etapas e resultados observados
	// Dado coleta controlada concluída
	// Quando inspect for executado
	// Então as etapas e a tabela devem ser exibidas em ordem

	t.Setenv("NO_COLOR", "1")

	cmd, out := testCommand(false)

	err := run(cmd, func(_ context.Context, report func(service.Stage, bool)) (shared.Inspection, error) {
		report(service.StageHost, true)
		report(service.StageSystem, true)
		time.Sleep(20 * time.Millisecond)
		report(service.StageResources, true)

		return fixture(), nil
	})
	if err != nil {
		t.Fatal(err)
	}

	remaining := out.String()
	for _, part := range []string{"Inspecionando host · local", "Host identificado", "Sistema consultado", "Recursos medidos", "Armazenamento", "Processos · Top 10 por CPU", "└", "✓ Inspeção concluída com sucesso"} {
		index := strings.Index(remaining, part)
		if index < 0 {
			t.Fatalf("etapa ausente ou fora de ordem: %q / %s", part, out.String())
		}

		remaining = remaining[index+len(part):]
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if !regexp.MustCompile(`^  ✓ Inspeção concluída com sucesso  (([2-9][0-9]|[1-9][0-9]{2,})ms|[0-9]+\.[0-9]s)$`).MatchString(lines[len(lines)-1]) {
		t.Fatalf("conclusão deve incluir duração total: %q", lines[len(lines)-1])
	}
}

func TestRunReturnsStructuredPartialResult(t *testing.T) {
	// Cenário: HOST-COMMAND-002 — Preserva JSON em inspeção parcial
	// Dado falha parcial e informações válidas
	// Quando o modo JSON for utilizado
	// Então deve emitir somente o contrato estruturado e retornar erro

	cmd, out := testCommand(true)

	err := run(cmd, func(_ context.Context, report func(service.Stage, bool)) (shared.Inspection, error) {
		if report != nil {
			t.Fatal("modo JSON não deve emitir progresso")
		}

		value := fixture()
		value.CPU.UsagePercent = shared.Unavailable[float64]()
		value.Failures = []shared.Failure{{Section: "cpu", Message: "CPU indisponível"}}

		return value, nil
	})

	if !errors.Is(err, errPartial) {
		t.Fatalf("falha parcial não preservada: %v", err)
	}

	var value map[string]any
	if err := json.Unmarshal(out.Bytes(), &value); err != nil {
		t.Fatalf("JSON inválido: %v / %s", err, out.String())
	}

	if value["target"] != "local" || !strings.Contains(out.String(), "\"state\":") || !strings.Contains(out.String(), "unavailable") {
		t.Fatal(out.String())
	}
}

func TestRunPreservesCancellation(t *testing.T) {
	// Cenário: HOST-COMMAND-003 — Não anuncia sucesso após interrupção
	// Dado uma coleta cancelada durante a execução
	// Quando inspect for executado
	// Então deve preservar a causa e não apresentar resultados fictícios

	t.Setenv("NO_COLOR", "1")

	cmd, out := testCommand(false)

	err := run(cmd, func(context.Context, func(service.Stage, bool)) (shared.Inspection, error) {
		return shared.Inspection{}, context.Canceled
	})

	if !errors.Is(err, context.Canceled) || strings.Contains(out.String(), "Recursos medidos") || strings.Contains(out.String(), "Inspeção concluída") {
		t.Fatalf("cancelamento incorreto: %v / %s", err, out.String())
	}
}

func TestCommandRejectsRemoteAndAdditionalOptions(t *testing.T) {
	// Cenário: HOST-COMMAND-004 — Limita a interface às capacidades disponíveis
	// Dado argumentos e opções não suportados pelo inspect local
	// Quando a CLI for executada
	// Então deve rejeitar a entrada antes da coleta

	for _, args := range [][]string{{"inspect", "remote"}, {"inspect", "--host", "web-01"}, {"inspect", "--limit", "5"}, {"inspect", "--sort", "memory"}} {
		root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
		root.AddCommand(New())
		root.SetArgs(args)
		root.SetOut(&bytes.Buffer{})
		root.SetErr(&bytes.Buffer{})

		if err := root.Execute(); err == nil {
			t.Errorf("entrada inválida aceita: %v", args)
		}
	}
}

func TestRunPreservesErrorsAndPartialTerminal(t *testing.T) {
	// Cenário: Identifica falhas parciais e preserva cancelamento

	t.Setenv("NO_COLOR", "1")

	cmd, out := testCommand(false)
	cmd.SetContext(nil) //nolint:staticcheck // Exercita intencionalmente a ausência de contexto no comando (SA1012).

	err := run(cmd, func(ctx context.Context, report func(service.Stage, bool)) (shared.Inspection, error) {
		if ctx == nil {
			t.Fatal("contexto ausente")
		}

		report(service.StageHost, false)
		report(service.StageSystem, true)
		report(service.StageResources, false)

		result := fixture()
		result.Failures = []shared.Failure{{Section: "cpu", Message: "CPU indisponível"}}

		return result, nil
	})
	if !errors.Is(err, errPartial) || !strings.Contains(out.String(), "Identificação incompleta") || !strings.Contains(out.String(), "Recursos parcialmente medidos") || !strings.Contains(out.String(), "CPU indisponível") || !strings.Contains(out.String(), "! Inspeção concluída com alertas") || strings.Contains(out.String(), "Inspeção concluída com sucesso") {
		t.Fatalf("parcialidade não preservada: %v / %s", err, out.String())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd.SetContext(ctx)

	if err := run(cmd, func(context.Context, func(service.Stage, bool)) (shared.Inspection, error) {
		t.Fatal("contexto cancelado não deve iniciar coleta")
		return shared.Inspection{}, nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento não preservado: %v", err)
	}
}

func TestRunPreservesCollectionAndWriterErrors(t *testing.T) {
	// Cenário: Preserva falhas de coleta e escrita

	for _, structured := range []bool{true, false} {
		cmd, _ := testCommand(structured)
		cmd.SetOut(failingWriter{})

		err := run(cmd, func(context.Context, func(service.Stage, bool)) (shared.Inspection, error) {
			return fixture(), nil
		})
		if !errors.Is(err, errWrite) {
			t.Errorf("erro de escrita não preservado (JSON=%v): %v", structured, err)
		}
	}

	cmd, _ := testCommand(true)

	err := run(cmd, func(context.Context, func(service.Stage, bool)) (shared.Inspection, error) {
		return shared.Inspection{}, context.DeadlineExceeded
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("erro de coleta não preservado: %v", err)
	}
}

func TestRunPreservesConclusionWriteFailure(t *testing.T) {
	// Cenário: Preserva falha de escrita do rodapé sem ocultar parcialidade

	for _, partial := range []bool{false, true} {
		cmd, _ := testCommand(false)
		writer := &failingConclusionWriter{}
		cmd.SetOut(writer)

		err := run(cmd, func(context.Context, func(service.Stage, bool)) (shared.Inspection, error) {
			result := fixture()
			if partial {
				result.Failures = []shared.Failure{{Section: "cpu", Message: "CPU indisponível"}}
			}

			return result, nil
		})
		if !errors.Is(err, errWrite) || errors.Is(err, errPartial) != partial {
			t.Fatalf("causas de falha não preservadas: %v", err)
		}

		if strings.Contains(writer.String(), "Inspeção concluída") {
			t.Fatal("não deve anunciar conclusão quando a escrita falha")
		}
	}
}

func TestRunDoesNotConcludeAfterLateCancellation(t *testing.T) {
	// Cenário: Preserva interrupção mesmo após a coleta retornar dados

	cmd, out := testCommand(false)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cmd.SetContext(ctx)

	err := run(cmd, func(context.Context, func(service.Stage, bool)) (shared.Inspection, error) {
		cancel()

		return fixture(), nil
	})
	if !errors.Is(err, context.Canceled) || strings.Contains(out.String(), "Inspeção concluída") {
		t.Fatalf("cancelamento incorreto: %v / %s", err, out.String())
	}
}

func TestNewRunsLocalInspection(t *testing.T) {
	// Cenário: Executa a inspeção local pelo comando público

	t.Setenv("DEX_CONFIG", t.TempDir()+"/invalid.yaml")

	cmd, out := testCommand(true)

	err := cmd.RunE(cmd, nil)
	if err != nil && !errors.Is(err, errPartial) {
		t.Fatal(err)
	}

	var result map[string]any
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result["target"] != "local" {
		t.Fatalf("resultado local inválido: %v / %s", err, out.String())
	}
}

func TestRunPreservesProgressAndTableFailures(t *testing.T) {
	// Cenário: Não anuncia inspeção concluída após falha do progresso ou da tabela
	// Subteste: "Inspecionando_host" — Não anuncia conclusão após falha no progresso da inspeção
	// Subteste: "Host" — Não anuncia conclusão após falha na tabela do host

	t.Setenv("NO_COLOR", "1")

	for _, fragment := range []string{"Inspecionando host", "Host"} {
		t.Run(fragment, func(t *testing.T) {
			cmd, _ := testCommand(false)
			writer := &terminalfixture.RejectedOutput{Fragment: fragment}
			cmd.SetOut(writer)

			err := run(cmd, func(context.Context, func(service.Stage, bool)) (shared.Inspection, error) {
				return fixture(), nil
			})
			if !errors.Is(err, io.ErrClosedPipe) || !writer.Failed || writer.AfterFailure != 0 {
				t.Fatalf("falha de apresentação não preservada: %v", err)
			}
		})
	}
}

func TestRunPreservesCollectionAndProgressFailures(t *testing.T) {
	// Cenário: Mantém causa operacional quando o progresso também falha

	cmd, _ := testCommand(false)
	cmd.SetOut(failingWriter{})

	err := run(cmd, func(context.Context, func(service.Stage, bool)) (shared.Inspection, error) {
		return shared.Inspection{}, context.Canceled
	})
	if !errors.Is(err, context.Canceled) || !errors.Is(err, errWrite) {
		t.Fatalf("causas não preservadas: %v", err)
	}
}

func testCommand(structured bool) (*cobra.Command, *bytes.Buffer) {
	root := &cobra.Command{Use: "dex"}
	root.PersistentFlags().Bool("json", structured, "")

	cmd := New()
	root.AddCommand(cmd)

	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetContext(context.Background())

	return cmd, &out
}

func (failingWriter) Write([]byte) (int, error) { return 0, errWrite }

func (w *failingConclusionWriter) Write(value []byte) (int, error) {
	if bytes.Contains(value, []byte("Inspeção concluída")) {
		return 0, errWrite
	}

	return w.Buffer.Write(value)
}
