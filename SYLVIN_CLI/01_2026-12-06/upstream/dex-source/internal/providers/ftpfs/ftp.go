// Package ftpfs oferece conexões FTP somente de leitura e FTPS com TLS explícito.
package ftpfs

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/jlaffaye/ftp"
)

type Client struct {
	conn *ftp.ServerConn
	dial *dialer
	stop func() bool
}

func Connect(ctx context.Context, config Options) (*Client, error) {
	host, port := config.Host, config.Port
	user, password := config.User, config.Password
	tlsServerName, tlsRequired := config.TLSServerName, config.TLSRequired

	if host == "" || user == "" || password == "" {
		return nil, errors.New("FTP exige servidor, usuário e senha")
	}

	if port == 0 {
		port = 21
	}

	d := &dialer{ctx: ctx}
	options := []ftp.DialOption{
		ftp.DialWithTimeout(10 * time.Second),
		ftp.DialWithContext(ctx),
		ftp.DialWithDialFunc(d.Dial),
	}

	if tlsRequired {
		if tlsServerName == "" {
			tlsServerName = host
		}

		options = append(options, ftp.DialWithExplicitTLS(secureTLSConfig(tlsServerName)))
	}

	conn, err := ftp.Dial(net.JoinHostPort(host, strconv.Itoa(port)), options...)
	if err != nil {
		return nil, fmt.Errorf("falha na conexão FTP: %w", errors.Join(err, d.Close()))
	}

	if err := conn.Login(user, password); err != nil {
		closeErr := d.Close()

		var certificateError *tls.CertificateVerificationError
		if tlsRequired && errors.As(err, &certificateError) {
			return nil, fmt.Errorf("falha na verificação do certificado FTPS: %w", errors.Join(certificateError.Err, closeErr))
		}

		return nil, errors.Join(errors.New("falha na autenticação FTP"), closeErr)
	}

	client := &Client{conn: conn, dial: d}
	client.stop = context.AfterFunc(ctx, func() {
		_ = d.Close() //nolint:errcheck // O dialer conserva a falha e a devolve em Client.Close.
	})

	return client, nil
}
func (c *Client) Close() error {
	if c.stop != nil {
		c.stop()
	}

	if c.dial != nil {
		return c.dial.Close()
	}

	return nil
}
