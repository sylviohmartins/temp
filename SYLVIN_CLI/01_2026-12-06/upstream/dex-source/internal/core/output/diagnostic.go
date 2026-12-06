package output

import (
	"io"
)

// ExitDiagnostic emite um diagnóstico final e preserva o status de falha.
// Não existe outro destino seguro se stderr estiver indisponível.
func ExitDiagnostic(w io.Writer, status int, message string) int {
	_, _ = io.WriteString(w, message) //nolint:errcheck // Diagnóstico terminal best effort; a operação já falhou e o status deve ser preservado.

	return status
}
