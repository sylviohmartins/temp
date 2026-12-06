package list

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"dex/internal/core/ui"
)

func TestListDemoCancellationOmitsSuccess(t *testing.T) {
	// Cenário: LOG-LIST-050 — Não conclui progresso demonstrativo após cancelamento
	// Dado um progresso de demonstração interrompido
	// Quando a etapa tentar terminar
	// Então deve retornar context.Canceled sem sinalizar sucesso

	progress := testAnimatedProgress(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cmd := &cobra.Command{Use: "list"}
	cmd.SetContext(ctx)
	stage := &listStages{cmd: cmd, progress: progress, terminal: true, demo: true}
	stage.start("Procurando logs remotos")
	cancel()

	if err := stage.done("Consulta encerrada"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento não pode ser transformado em sucesso: %v", err)
	}

	progress.Stop()
}

func TestListNonTTYProgressPreservesCause(t *testing.T) {
	// Cenário: LOG-LIST-051 — Preserva causa do erro em etapa não interativa
	// Dado um progresso sem terminal e uma causa de falha original
	// Quando a etapa registrar o erro
	// Então deve devolver a causa recebida sem alterá-la

	reason := errors.New("servidor recusou leitura")

	stage := &listStages{terminal: false}
	if err := stage.fail("Conexão", reason); !errors.Is(err, reason) {
		t.Fatalf("sem terminal, erro deve permanecer intacto: %v", err)
	}
}

func TestListTerminalProgressKeepsOriginalError(t *testing.T) {
	// Cenário: LOG-LIST-052 — Mantém causa técnica ao orientar falha no terminal
	// Dado uma falha de conexão com orientação para o usuário
	// Quando o progresso mostrar o erro
	// Então deve preservar a causa técnica original para diagnóstico

	progress := testAnimatedProgress(t)
	cmd := &cobra.Command{Use: "list"}
	stage := &listStages{cmd: cmd, progress: progress, terminal: true}
	stage.start("Conectando")

	reason := errors.New("dial tcp 192.0.2.10:22: connection refused")

	err := stage.fail("Conexão SFTP", reason)
	if !errors.Is(err, reason) || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("apresentação terminal não pode perder causa de erro: %v", err)
	}
}

func TestListDemoProgressWaitsForCompletion(t *testing.T) {
	// Cenário: Conclui etapas reais antes de encerrar progresso de demonstração
	progress := testAnimatedProgress(t)
	cmd := &cobra.Command{Use: "list"}
	cmd.SetContext(context.Background())
	stage := &listStages{cmd: cmd, progress: progress, terminal: true, demo: true}
	stage.start("Consultando servidor de QA")

	before := time.Now()

	if err := stage.done("Consulta encerrada"); err != nil {
		t.Fatal(err)
	}

	if elapsed := time.Since(before); elapsed < 650*time.Millisecond {
		t.Fatalf("demonstração animada deveria preservar intervalo visual: %v", elapsed)
	}
}

func TestListNonTTYProgressSkipsAnimation(t *testing.T) {
	// Cenário: Evita animação de progresso sem terminal interativo
	stage := &listStages{terminal: false, demo: true}
	stage.start("Validação em CI")

	if err := stage.done("Validação concluída"); err != nil {
		t.Fatalf("em CI, progresso deve ser silencioso: %v", err)
	}
}

func TestListProgressPreservesOperationalAndWriteFailures(t *testing.T) {
	// Cenário: Preserva a causa de listagem quando a apresentação da falha também falha

	cause := errors.New("servidor indisponível")
	writer := &terminalfixture.RejectedOutput{Fragment: "não concluída"}
	stage := &listStages{terminal: true, progress: ui.NewProgress(writer)}
	stage.start("Listagem")

	err := stage.fail("Listagem", cause)
	if !errors.Is(err, cause) || !errors.Is(err, io.ErrClosedPipe) || !writer.Failed {
		t.Fatalf("causas não preservadas: %v", err)
	}
}

func testAnimatedProgress(t *testing.T) *ui.Progress {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")

	out, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Skipf("dispositivo de caracteres indisponível: %v", err)
	}

	t.Cleanup(func() {
		if err := out.Close(); err != nil {
			t.Error(err)
		}
	})

	progress := ui.NewProgress(out)
	if !progress.Animated() {
		t.Skip("ambiente não oferece dispositivo de caracteres")
	}

	t.Cleanup(progress.Stop)

	return progress
}
