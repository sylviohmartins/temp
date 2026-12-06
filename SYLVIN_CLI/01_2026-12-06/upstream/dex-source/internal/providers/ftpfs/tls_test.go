package ftpfs

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

func TestExplicitFTPSRequiresCertificateVerification(t *testing.T) {
	// Cenário: PROV-FTPS-001 — Exige verificação de certificado e versão TLS segura
	// Dado um servidor FTPS com hostname informado
	// Quando a configuração TLS for construída
	// Então deve manter a verificação de certificados habilitada
	// E deve preservar o hostname e exigir TLS 1.2 ou superior

	cfg := secureTLSConfig("ftp.private.example")
	if cfg.InsecureSkipVerify {
		t.Fatal("FTPS certificate verification disabled")
	}

	if cfg.ServerName != "ftp.private.example" {
		t.Fatal("wrong verified hostname")
	}

	if cfg.MinVersion < tls.VersionTLS12 {
		t.Fatal("TLS version too old")
	}
}

// O handshake FTPS é real. O certificado autossinado é criado somente em
// memória para comprovar que o cliente recusa servidores não confiáveis.
func TestFTPSRejectsUntrustedCertificate(t *testing.T) {
	// Cenário: PROV-FTPS-002 — Rejeita certificado não confiável no handshake FTPS
	// Dado um servidor FTPS local com certificado autossinado não confiável
	// Quando o cliente tentar negociar TLS
	// Então não deve estabelecer uma sessão utilizável
	// E o erro deve identificar a validação do certificado

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		DNSNames:     []string{"ftp.local.test"},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}

	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("socket local indisponível: %v", err)
	}

	done := make(chan struct{})

	defer func() {
		checkFTPFixtureShutdown(t, listener.Close())

		<-done
	}()

	go serveUntrustedFTPS(t, listener, done, tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key})

	addr := listener.Addr().(*net.TCPAddr)

	client, err := Connect(context.Background(), Options{Host: addr.IP.String(), Port: addr.Port, User: "usuario", Password: "senha-ficticia", TLSServerName: "ftp.local.test", TLSRequired: true})
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}

		t.Fatal("FTPS não pode conectar com certificado autossinado não confiável")
	}

	if err == nil {
		t.Fatal("a negociação TLS deveria rejeitar o certificado não confiável")
	}

	if !strings.Contains(strings.ToLower(err.Error()), "certificate") &&
		!strings.Contains(strings.ToLower(err.Error()), "certificado") {
		t.Fatalf("falha deve indicar a validação do certificado: %v", err)
	}
}

func serveUntrustedFTPS(t *testing.T, listener net.Listener, done chan struct{}, certificate tls.Certificate) {
	defer close(done)

	conn, err := listener.Accept()
	if err != nil {
		return
	}

	defer func() { checkFTPFixtureShutdown(t, conn.Close()) }()

	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Error(err)
		return
	}

	if _, err := fmt.Fprint(conn, "220 FTPS local de teste\r\n"); err != nil {
		t.Error(err)
		return
	}

	negotiateUntrustedFTPS(t, conn, certificate)
}

func negotiateUntrustedFTPS(t *testing.T, conn net.Conn, certificate tls.Certificate) {
	reader := bufio.NewReader(conn)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}

		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		switch strings.ToUpper(fields[0]) {
		case "FEAT":
			if _, err := fmt.Fprint(conn, "211-Features\r\n AUTH TLS\r\n211 End\r\n"); err != nil {
				t.Error(err)
				return
			}
		case "AUTH":
			assertRejectedTLSHandshake(t, conn, certificate)

			return
		default:
			if _, err := fmt.Fprint(conn, "200 OK\r\n"); err != nil {
				t.Error(err)
				return
			}
		}
	}
}

func assertRejectedTLSHandshake(t *testing.T, conn net.Conn, certificate tls.Certificate) {
	t.Helper()

	if _, err := fmt.Fprint(conn, "234 Iniciando TLS\r\n"); err != nil {
		t.Error(err)
		return
	}

	secure := tls.Server(conn, &tls.Config{
		Certificates: []tls.Certificate{certificate},
		MinVersion:   tls.VersionTLS12,
	})
	if err := secure.Handshake(); err == nil || !strings.Contains(strings.ToLower(err.Error()), "certificate") {
		t.Errorf("servidor deveria receber rejeição do certificado: %v", err)
	}
}
