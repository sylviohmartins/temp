package files

import (
	"errors"
	"testing"
)

type closeFixture struct {
	cause error
	calls int
}

func TestJoinClosePreservesOriginalCause(t *testing.T) {
	// Cenário: Mantém a causa original quando o fechamento é bem-sucedido

	cause := errors.New("falha anterior")
	resource := &closeFixture{}

	if got := JoinClose(cause, resource); got != cause || resource.calls != 1 {
		t.Fatalf("causa alterada: %v / %d", got, resource.calls)
	}

	if got := JoinClose(cause, nil); got != cause {
		t.Fatalf("recurso ausente alterou causa: %v", got)
	}

	if got := JoinClose(nil, resource); got != nil {
		t.Fatalf("fechamento bem-sucedido retornou erro: %v", got)
	}
}

func TestJoinClosePreservesBothFailures(t *testing.T) {
	// Cenário: Preserva falhas de operação e fechamento

	cause := errors.New("falha anterior")
	closeErr := errors.New("falha de fechamento")
	resource := &closeFixture{cause: closeErr}
	got := JoinClose(cause, resource)

	if !errors.Is(got, cause) || !errors.Is(got, closeErr) || resource.calls != 1 {
		t.Fatalf("causas não preservadas: %v / %d", got, resource.calls)
	}

	if got := JoinClose(nil, resource); !errors.Is(got, closeErr) {
		t.Fatalf("falha de fechamento perdida: %v", got)
	}
}

func (f *closeFixture) Close() error {
	f.calls++

	return f.cause
}
