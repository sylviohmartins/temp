package ftpfs

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

type failedDeadlineConn struct {
	net.Conn
	cause error
}

// O discador não pode manter sockets ativos após o encerramento da operação,
// nem permitir novas conexões quando o cliente já foi fechado.
func TestFTPDialerRejectsClosedSessionReuse(t *testing.T) {
	// Cenário: PROV-FTP-005 — Não reutiliza transporte FTP encerrado
	// Dado um discador com conexões de controle ativas
	// Quando a sessão e o transporte forem fechados
	// Então deve liberar os sockets e impedir seu reuso

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("socket local indisponível: %v", err)
	}

	accepted := make(chan net.Conn, 2)

	done := make(chan struct{})
	go acceptFTPConnections(listener, accepted, done)

	defer func() {
		checkFTPFixtureShutdown(t, listener.Close())

		<-done
		close(accepted)

		for c := range accepted {
			checkFTPFixtureShutdown(t, c.Close())
		}
	}()

	d := &dialer{ctx: context.Background()}
	defer func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	}()

	connection, err := d.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	if !d.closed || len(d.conns) != 0 {
		t.Fatalf("discador fechado não pode reter conexões: %+v", d)
	}

	assertClosedFTPConnection(t, connection)

	assertFTPDialerRejectsReuse(t, d, listener.Addr().String())

	if _, err := connection.Write([]byte("test")); err == nil {
		t.Fatal("closed connection must not accept writes")
	}

	if err := d.Close(); err != nil {
		t.Fatalf("repeated close must succeed: %v", err)
	}
}

func TestFTPDialerChecksCancellationBeforeSocket(t *testing.T) {
	// Cenário: PROV-FTP-006 — Recusa conexão FTP com contexto cancelado
	// Dado um contexto cancelado antes da abertura do socket
	// Quando o discador tentar conectar
	// Então deve preservar context.Canceled sem estabelecer sessão

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	d := &dialer{ctx: ctx}

	c, err := d.Dial("tcp", "127.0.0.1:1")
	if c != nil {
		checkFTPFixtureShutdown(t, c.Close())
	}

	if c != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("conexão cancelada não pode iniciar sessão FTP: %v", err)
	}

	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestIdleConnStopsIOWhenDeadlineFails(t *testing.T) {
	// Cenário: Não inicia I/O remoto quando não consegue configurar seu timeout

	cause := errors.New("deadline unavailable")
	c := idleConn{failedDeadlineConn{cause: cause}}

	if n, err := c.Read(make([]byte, 1)); n != 0 || !errors.Is(err, cause) {
		t.Fatalf("read ignored deadline failure: %d / %v", n, err)
	}

	if n, err := c.Write([]byte("x")); n != 0 || !errors.Is(err, cause) {
		t.Fatalf("write ignored deadline failure: %d / %v", n, err)
	}
}

func (c failedDeadlineConn) SetReadDeadline(time.Time) error { return c.cause }

func (c failedDeadlineConn) SetWriteDeadline(time.Time) error { return c.cause }

func assertClosedFTPConnection(t *testing.T, connection net.Conn) {
	t.Helper()

	if err := connection.SetReadDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
		// A conexão deve estar fechada; o erro de SetReadDeadline é aceitável.
	} else {
		var buf [1]byte

		_, readErr := connection.Read(buf[:])
		if readErr == nil {
			t.Fatal("conexão deveria estar fechada após Close")
		}
	}
}

func assertFTPDialerRejectsReuse(t *testing.T, d *dialer, address string) {
	t.Helper()

	second, err := d.Dial("tcp", address)
	if second != nil {
		checkFTPFixtureShutdown(t, second.Close())
	}

	if second != nil || err == nil || !strings.Contains(err.Error(), "conexão encerrada") {
		t.Fatalf("discador encerrado não pode aceitar nova conexão: %v", err)
	}
}

func acceptFTPConnections(listener net.Listener, accepted chan<- net.Conn, done chan struct{}) {
	defer close(done)

	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		accepted <- conn
	}
}
