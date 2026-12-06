package output

import (
	"bytes"
	"testing"
)

func TestExitDiagnosticPreservesFailureStatus(t *testing.T) {
	// Cenário: Preserva o código de falha mesmo com diagnóstico indisponível

	var body bytes.Buffer
	if code := ExitDiagnostic(&body, 2, "uso inválido\n"); code != 2 || body.String() != "uso inválido\n" {
		t.Fatalf("diagnóstico divergente: %d / %q", code, body.String())
	}

	writer := &partialPrinterDestination{}
	if code := ExitDiagnostic(writer, 1, "falha\n"); code != 1 || writer.calls != 1 {
		t.Fatalf("falha de saída alterou status: %d / %d", code, writer.calls)
	}
}
