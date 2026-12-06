package sshfs

import (
	"context"
	"errors"
	"io"
	"net"
	"os/user"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

type deadlineFailureTransport struct {
	net.Conn
	clear  bool
	cause  error
	closed atomic.Bool
}

type failingAgentResource struct {
	cause  error
	closes int
}

func TestSSHRejectsUnavailableNegotiationDeadlines(t *testing.T) {
	// Cenário: Encerra o transporte se não for possível configurar ou retirar o timeout de negociação
	// Dado um servidor SFTP local e um transporte que recusa a alteração de deadline
	// Quando a conexão for negociada
	// Então não deve devolver sessão utilizável
	// E deve preservar a causa e fechar o transporte
	// Subteste: "configuração" — Encerra transporte quando configuração do timeout falha
	// Subteste: "remoção" — Recusa sessão quando remoção do timeout falha

	for _, tc := range []struct {
		name    string
		clear   bool
		message string
	}{
		{"configuração", false, "configurar timeout SSH"},
		{"remoção", true, "remover timeout de negociação SSH"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, options := startSFTPLocal(t, true)
			cause := errors.New("deadline indisponível")

			var transport *deadlineFailureTransport

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			dialer := &net.Dialer{Timeout: time.Second}

			client, err := connectWith(ctx, options, "senha-ficticia", connectionDependencies{
				currentUser:  user.Current,
				authenticate: authMethods,
				dial: func(ctx context.Context, network, address string) (net.Conn, error) {
					raw, err := dialer.DialContext(ctx, network, address)
					if err != nil {
						return nil, err
					}

					transport = &deadlineFailureTransport{Conn: raw, clear: tc.clear, cause: cause}

					return transport, nil
				},
			})
			assertNegotiationDeadlineFailure(t, client, transport, cause, err, tc.message)
		})
	}
}

func TestSSHRejectsSessionWhenAgentCleanupFails(t *testing.T) {
	// Cenário: Não entrega sessão autenticada quando o recurso de autenticação não pode ser encerrado

	_, options := startSFTPLocal(t, true)
	cause := errors.New("agente não encerrado")
	resource := &failingAgentResource{cause: cause}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dialer := &net.Dialer{Timeout: time.Second}

	client, err := connectWith(ctx, options, "senha-ficticia", connectionDependencies{
		currentUser: user.Current,
		authenticate: func(auth *Auth, password string) ([]ssh.AuthMethod, io.Closer, error) {
			methods, _, err := authMethods(auth, password)

			return methods, resource, err
		},
		dial: dialer.DialContext,
	})
	if client != nil {
		if err := client.Close(); err != nil {
			t.Errorf("encerramento inesperado: %v", err)
		}
	}

	if client != nil || !errors.Is(err, cause) || resource.closes != 1 || !strings.Contains(err.Error(), "encerrar agente SSH") {
		t.Fatalf("falha de encerramento não preservada: %v / %d", err, resource.closes)
	}
}

func TestCloseTransportPreservesRelevantErrors(t *testing.T) {
	// Cenário: Preserva a causa operacional e diferencia encerramento repetido de falha de fechamento

	cause := errors.New("handshake indisponível")

	closeErr := errors.New("falha de fechamento")
	for _, failure := range []error{nil, net.ErrClosed, closeErr} {
		resource := &failingAgentResource{cause: failure}

		got := closeTransport(cause, resource)
		if !errors.Is(got, cause) || resource.closes != 1 || (failure == closeErr && !errors.Is(got, closeErr)) {
			t.Fatalf("causas não preservadas: %v / %d", got, resource.closes)
		}

		if failure != closeErr && got != cause {
			t.Fatalf("encerramento repetido não deve alterar causa: %v", got)
		}
	}
}

func (c *deadlineFailureTransport) SetDeadline(deadline time.Time) error {
	if deadline.IsZero() == c.clear {
		return c.cause
	}

	return c.Conn.SetDeadline(deadline)
}

func (c *deadlineFailureTransport) Close() error {
	c.closed.Store(true)

	return c.Conn.Close()
}

func (r *failingAgentResource) Close() error {
	r.closes++

	return r.cause
}

func assertNegotiationDeadlineFailure(t *testing.T, client *Client, transport *deadlineFailureTransport, cause, err error, message string) {
	t.Helper()

	if client != nil {
		if err := client.Close(); err != nil {
			t.Errorf("encerramento inesperado: %v", err)
		}
	}

	if client != nil || !errors.Is(err, cause) || !strings.Contains(err.Error(), message) || transport == nil || !transport.closed.Load() {
		t.Fatalf("falha de negociação não preservada: %v", err)
	}
}
