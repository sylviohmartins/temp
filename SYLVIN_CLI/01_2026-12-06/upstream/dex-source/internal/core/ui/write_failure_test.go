package ui

import (
	"errors"
	"io"
	"testing"
	"time"

	"dex/internal/core/output"
)

type failedUIWriter struct {
	cause error
	calls int
}

func TestUIReportsWriteFailure(t *testing.T) {
	// Cenário: Preserva falha de escrita nos renderizadores de terminal

	cause := errors.New("terminal indisponível")
	for _, render := range []func(io.Writer) error{
		func(w io.Writer) error { return BrandHeader(w, "Dex CLI", "Developer Experience", "v1") },
		func(w io.Writer) error { return Header(w, "Logs", "Consulta") },
		func(w io.Writer) error { return Success(w, "Concluído") },
		func(w io.Writer) error { return Hint(w, "Consulte os detalhes") },
		func(w io.Writer) error { return Complete(w, "Concluído", time.Second, "detalhe", true) },
		func(w io.Writer) error { return Step(w, "Concluído", "detalhe", true) },
		func(w io.Writer) error { return Warning(w, "Aviso", "detalhe", true) },
		func(w io.Writer) error { return Failure(w, "Falha", "detalhe", true) },
	} {
		writer := &failedUIWriter{cause: cause}
		if err := render(writer); !errors.Is(err, cause) || writer.calls != 1 {
			t.Fatalf("falha não preservada: %v / %d", err, writer.calls)
		}
	}
}

func TestTimedPreservesOperationAndWriteFailures(t *testing.T) {
	// Cenário: Preserva falhas operacionais e de apresentação

	cause := errors.New("operação indisponível")

	writeErr := errors.New("terminal indisponível")
	for _, operationErr := range []error{nil, cause} {
		writer := &failedUIWriter{cause: writeErr}

		err := Timed(writer, "Operação", "", true, func() error { return operationErr })
		if !errors.Is(err, writeErr) || (operationErr != nil && !errors.Is(err, operationErr)) {
			t.Fatalf("causas não preservadas: %v", err)
		}
	}
}

func TestProgressPreservesWriteFailure(t *testing.T) {
	// Cenário: Preserva primeira falha de escrita e sincroniza o spinner

	cause := errors.New("terminal indisponível")
	for _, interactive := range []bool{false, true} {
		writer := &failedUIWriter{cause: cause}
		progress := NewProgress(writer)
		progress.interactive = interactive
		progress.Heading("Consulta", "local")
		progress.Start("Executando")

		if err := progress.Err(); !errors.Is(err, cause) || progress.active {
			t.Fatalf("progresso deve encerrar e preservar erro: %v", err)
		}

		progress.Finish()

		if writer.calls != 1 {
			t.Fatalf("escritas após falha: %d", writer.calls)
		}
	}
}

func TestFreezeHeadingStopsActiveAnimation(t *testing.T) {
	// Cenário: Congela cabeçalho somente após encerrar a animação

	progress := &Progress{writer: output.NewPrinter(io.Discard), interactive: true}
	progress.Heading("Consulta", "local")
	progress.Start("Executando")
	progress.FreezeHeading()

	if progress.active || progress.heading != "" || progress.Err() != nil {
		t.Fatal("a animação deve ser encerrada antes de congelar o cabeçalho")
	}
}

func (w *failedUIWriter) Write([]byte) (int, error) {
	w.calls++

	return 0, w.cause
}
