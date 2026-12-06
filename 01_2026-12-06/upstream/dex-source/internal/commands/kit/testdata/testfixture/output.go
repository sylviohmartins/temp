// Package testfixture contém recursos de teste para a fronteira de terminal.
package testfixture

import (
	"io"
	"strings"
)

// RejectedOutput aceita a saída até encontrar o fragmento que deve falhar.
// Registra tentativas posteriores para detectar renderização após a falha.
type RejectedOutput struct {
	Exact        bool
	Skip         int
	Fragment     string
	Failed       bool
	AfterFailure int
}

func (w *RejectedOutput) Write(p []byte) (int, error) {
	if w.Failed {
		w.AfterFailure++
		return 0, io.ErrClosedPipe
	}

	match := strings.Contains(string(p), w.Fragment)
	if w.Exact {
		match = string(p) == w.Fragment
	}

	if match && w.Skip > 0 {
		w.Skip--
		return len(p), nil
	}

	if match {
		w.Failed = true
		return 0, io.ErrClosedPipe
	}

	return len(p), nil
}
