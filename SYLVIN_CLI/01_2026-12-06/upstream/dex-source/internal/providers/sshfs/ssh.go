// Package sshfs implementa acesso remoto a arquivos pelo subsistema SFTP do SSH.
// Servidores apenas SSH precisam habilitar SFTP; não são executados comandos de shell.
package sshfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// sftpSession contém somente as operações exigidas do protocolo SFTP.
// A implementação em produção é *sftp.Client; testes podem reproduzir
// respostas negativas do servidor sem acesso externo ou falhas por timing.
type sftpSession interface {
	Close() error
	Lstat(string) (os.FileInfo, error)
	RealPath(string) (string, error)
	ReadDirContext(context.Context, string) ([]os.FileInfo, error)
	Open(string) (*sftp.File, error)
	Mkdir(string) error
	OpenFile(string, int) (*sftp.File, error)
	Chmod(string, os.FileMode) error
	Remove(string) error
}

type connectionDependencies struct {
	currentUser  func() (*user.User, error)
	authenticate func(*Auth, string) ([]ssh.AuthMethod, io.Closer, error)
	dial         func(context.Context, string, string) (net.Conn, error)
}

type Client struct {
	ssh       *ssh.Client
	sftp      sftpSession
	stop      func() bool
	roots     []string
	closeOnce sync.Once
	closeErr  error
}

func Connect(ctx context.Context, options Options, password string) (*Client, error) {
	return connect(ctx, options, password, user.Current)
}

// connect resolve a identidade local apenas quando o perfil não define usuário.
// A consulta ao sistema é explícita para preservar suas falhas antes do dial.
func connect(ctx context.Context, options Options, password string, currentUser func() (*user.User, error)) (*Client, error) {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}

	return connectWith(ctx, options, password, connectionDependencies{
		currentUser: currentUser, authenticate: authMethods, dial: dialer.DialContext,
	})
}

// connectWith delimita a aquisição de identidade e transporte da negociação SSH.
func connectWith(ctx context.Context, options Options, password string, deps connectionDependencies) (result *Client, retErr error) {
	if options.Auth == nil {
		return nil, errors.New("perfil de autenticação SSH ausente")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	hostKeys, err := knownhosts.New(filepath.Join(home, ".ssh", "known_hosts"))
	if err != nil {
		return nil, fmt.Errorf("known_hosts obrigatório; valide a chave do servidor com ssh-keyscan e confira a impressão digital por outro canal: %w", err)
	}

	methods, agentConn, err := deps.authenticate(options.Auth, password)
	if err != nil {
		return nil, err
	}

	defer func() { retErr = closeTransport(retErr, agentConn) }()

	username := options.Auth.User
	if username == "" {
		local, err := deps.currentUser()
		if err != nil {
			return nil, fmt.Errorf("usuário SSH não configurado: %w", err)
		}

		username = local.Username
	}

	port := options.Port
	if port == 0 {
		port = 22
	}

	address := net.JoinHostPort(options.Address, strconv.Itoa(port))

	raw, err := deps.dial(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("falha na conexão SSH: %w", err)
	}

	// O contexto precisa interromper também a negociação SSH e o início do SFTP.
	// O mesmo callback permanece associado ao transporte durante toda a sessão.
	if err := raw.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		return nil, fmt.Errorf("falha ao configurar timeout SSH: %w", closeTransport(err, raw))
	}

	stop := context.AfterFunc(ctx, func() {
		// A interrupção assíncrona não tem retorno; o fluxo principal verifica contexto e fechamento.
		_ = raw.Close() //nolint:errcheck // Fecha o transporte para interromper I/O durante cancelamento.
	})

	configSSH := &ssh.ClientConfig{
		User: username, Auth: methods,
		HostKeyCallback: hostKeys, Timeout: 15 * time.Second,
	}

	cc, ch, req, err := ssh.NewClientConn(raw, address, configSSH)
	if err != nil {
		stop()

		return nil, fmt.Errorf("falha no handshake SSH ou na validação da chave do servidor: %w", closeTransport(errors.Join(err, ctx.Err()), raw))
	}

	client := ssh.NewClient(cc, ch, req)

	err = closeTransport(nil, agentConn)
	agentConn = nil

	if err != nil {
		stop()
		return nil, fmt.Errorf("falha ao encerrar agente SSH: %w", closeTransport(err, client))
	}

	sftpClient, err := sftp.NewClient(client, sftp.UseConcurrentReads(false))
	if err = errors.Join(err, ctx.Err()); err != nil {
		stop()
		// Fechar SSH encerra também os canais de qualquer subsistema iniciado.
		return nil, fmt.Errorf("servidor não possui subsistema SFTP funcional: %w", closeTransport(err, client))
	}

	if err := raw.SetDeadline(time.Time{}); err != nil {
		stop()
		return nil, fmt.Errorf("falha ao remover timeout de negociação SSH: %w", closeTransport(closeTransport(err, sftpClient), client))
	}

	return &Client{ssh: client, sftp: sftpClient, stop: stop, roots: append([]string(nil), options.Roots...)}, nil
}

// Close encerra SFTP e SSH uma única vez, inclusive em chamadas concorrentes.
// Preserva as causas de ambos os fechamentos e retorna o mesmo resultado em
// chamadas posteriores, sem repetir efeitos na sessão remota.
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		if c.stop != nil {
			c.stop()
		}

		sftpErr := c.sftp.Close()
		sshErr := c.ssh.Close()

		if sftpErr != nil {
			sftpErr = fmt.Errorf("falha ao encerrar SFTP: %w", sftpErr)
		}

		if sshErr != nil {
			sshErr = fmt.Errorf("falha ao encerrar SSH: %w", sshErr)
		}

		c.closeErr = errors.Join(sftpErr, sshErr)
	})

	return c.closeErr
}

// closeTransport evita acrescentar um fechamento repetido ao erro original.
func closeTransport(cause error, transport io.Closer) error {
	if transport == nil {
		return cause
	}

	if err := transport.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		return errors.Join(cause, err)
	}

	return cause
}
