package ftpfs

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

type dialer struct {
	ctx      context.Context
	mu       sync.Mutex
	conns    []net.Conn
	closed   bool
	closeErr error
}
type idleConn struct{ net.Conn }

func (c idleConn) Read(b []byte) (int, error) {
	if err := c.SetReadDeadline(time.Now().Add(30 * time.Second)); err != nil {
		return 0, err
	}

	return c.Conn.Read(b)
}
func (c idleConn) Write(b []byte) (int, error) {
	if err := c.SetWriteDeadline(time.Now().Add(30 * time.Second)); err != nil {
		return 0, err
	}

	return c.Conn.Write(b)
}
func (d *dialer) Dial(network, address string) (net.Conn, error) {
	c, err := (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext(d.ctx, network, address)
	if err != nil {
		return nil, err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.closed {
		return nil, errors.Join(errors.New("conexão encerrada"), c.Close())
	}

	d.conns = append(d.conns, c)

	return idleConn{c}, nil
}

// Close encerra os sockets uma única vez e conserva eventuais falhas para
// que o consumidor receba o mesmo diagnóstico mesmo após um cancelamento.
func (d *dialer) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.closed {
		return d.closeErr
	}

	d.closed = true
	for _, c := range d.conns {
		if err := c.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			d.closeErr = errors.Join(d.closeErr, fmt.Errorf("falha ao fechar conexão FTP: %w", err))
		}
	}

	d.conns = nil

	return d.closeErr
}
