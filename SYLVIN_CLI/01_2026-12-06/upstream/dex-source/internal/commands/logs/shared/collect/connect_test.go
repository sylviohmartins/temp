package collect

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

type fakeVault struct{ password string }

type inaccessibleVault struct {
	cause error
}

type unavailableVault struct{ failure error }

type readWriteDestination struct {
	*fakeRemote
	*memoryWriter
}

// TestSSHOptions garante que a tradução do inventário para o transporte
// descarta metadados de domínio e não compartilha referências mutáveis.
func TestSSHOptionsPreserveScopedRoots(t *testing.T) {
	// Cenário: LOG-CONNECT-001 — Isola raízes ao converter inventário em opções SSH
	// Dado uma origem com raízes de leitura e publicação e autenticação SSH
	// Quando as opções técnicas SFTP forem construídas
	// Então deve preservar as raízes de leitura sem compartilhar dados mutáveis com o inventário

	src := inventory.Source{
		Name: "origem", Protocol: "sftp",
		Address: "192.0.2.10", Port: 2222,
		Paths:        []string{"/logs", "/logs/app"},
		PublishPaths: []string{"/publicacoes"},
		Auth: &inventory.AuthProfile{
			Method: "ssh-key", User: "operador", Key: "/home/operador/.ssh/id_ed25519",
			Ref: "equipe/credencial",
		},
	}

	opts := sshOptions(src)
	if opts.Address != src.Address || opts.Port != src.Port ||
		opts.Auth == nil || opts.Auth.Method != src.Auth.Method ||
		opts.Auth.User != src.Auth.User || opts.Auth.Key != src.Auth.Key ||
		len(opts.Roots) != 2 || opts.Roots[0] != "/logs" || opts.Roots[1] != "/logs/app" {
		t.Fatalf("parâmetros técnicos SFTP incompletos: %+v", opts)
	}

	src.Paths[0] = "/modificado"

	src.Auth.Method = "ssh-agent"
	if opts.Roots[0] != "/logs" || opts.Auth.Method != "ssh-key" {
		t.Fatal("configuração técnica não pode compartilhar estado mutável do inventário")
	}

	opts.Roots[1] = "/outro"

	if src.Paths[1] != "/logs/app" {
		t.Fatal("alteração da configuração técnica não pode modificar o inventário")
	}

	withoutAuth := sshOptions(inventory.Source{Address: "127.0.0.1"})
	if withoutAuth.Auth != nil || len(withoutAuth.Roots) != 0 {
		t.Fatalf("perfil ausente não pode criar credenciais ou raízes fictícias: %+v", withoutAuth)
	}
}

func TestPlainFTPRequiresDoubleOptInBeforeDial(t *testing.T) {
	// Cenário: LOG-CONNECT-002 — Exige duas autorizações para FTP sem TLS
	// Dado um servidor FTP não produtivo sem autorização completa de acesso inseguro
	// Quando a conexão for solicitada
	// Então deve recusar a sessão antes de discar

	src := inventory.Source{Name: "hml-1", Protocol: "ftp", Environment: "homologation", Address: "127.0.0.1", Port: 1,
		Auth:   &inventory.AuthProfile{Method: "password", User: "ftpuser", Ref: "acme/hml/ftpuser"},
		Access: &inventory.Access{Read: true},
	}
	if _, err := Connect(context.Background(), src, fakeVault{password: "unused"}, true); err == nil || !strings.Contains(err.Error(), "allow_insecure") {
		t.Fatalf("expected inventory opt-in validation before dial, got %v", err)
	}

	src.AllowInsecure = true
	if _, err := Connect(context.Background(), src, fakeVault{password: "unused"}, false); err == nil || !strings.Contains(err.Error(), "--allow-insecure") {
		t.Fatalf("expected CLI opt-in validation before dial, got %v", err)
	}
}
func TestPlainFTPIsDeniedInProductionBeforeDial(t *testing.T) {
	// Cenário: LOG-CONNECT-003 — Bloqueia FTP sem TLS em produção
	// Dado um servidor de produção configurado com FTP inseguro
	// Quando a conexão for solicitada
	// Então deve bloquear o protocolo antes da conexão

	src := inventory.Source{Name: "prd", Protocol: "ftp", Environment: "production", AllowInsecure: true, Address: "127.0.0.1",
		Auth:   &inventory.AuthProfile{Method: "password", User: "ftpuser", Ref: "org/prd/password"},
		Access: &inventory.Access{Read: true},
	}
	if _, err := Connect(context.Background(), src, fakeVault{password: "unused"}, true); err == nil || !strings.Contains(err.Error(), "não é permitido") {
		t.Fatalf("expected production guard before connect, got %v", err)
	}
}
func TestReadDeniedBeforeDial(t *testing.T) {
	// Cenário: LOG-CONNECT-004 — Recusa conexão sem acesso de leitura
	// Dado um servidor remoto com leitura explicitamente proibida
	// Quando o conector tentar abrir uma origem de logs
	// Então deve rejeitar a operação antes do acesso remoto

	src := inventory.Source{Name: "protected", Protocol: "ftps", Address: "127.0.0.1", Access: &inventory.Access{},
		Auth: &inventory.AuthProfile{Method: "password", User: "user", Ref: "org/prd/u"}}
	if _, err := Connect(context.Background(), src, fakeVault{password: "unused"}, false); err == nil || !strings.Contains(err.Error(), "não permite leitura") {
		t.Fatalf("expected read permission denial, got %v", err)
	}
}

// Uma fonte FTPS autorizada ainda depende de uma credencial recuperável.
// A falha do cofre deve ser preservada e interromper a operação antes do dial.
func TestFTPSkipsDialWithoutVaultCredentials(t *testing.T) {
	// Cenário: LOG-CONNECT-005 — Não conecta por FTPS se o cofre falhar
	// Dado um servidor FTPS cuja credencial não está disponível no cofre
	// Quando a conexão for solicitada
	// Então deve preservar a causa do cofre e não retornar cliente

	cause := errors.New("cofre de credenciais temporariamente indisponível")
	source := inventory.Source{
		Name: "servidor-ftps", Address: "127.0.0.1", Port: 1,
		Protocol: "ftps", Environment: "development",
		Auth: &inventory.AuthProfile{
			Method: "password", User: "operador", Ref: "equipe/development/operador",
		},
		Access: &inventory.Access{Read: true},
	}

	client, err := Connect(context.Background(), source, inaccessibleVault{cause: cause}, false)
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if client != nil || !errors.Is(err, cause) || !strings.Contains(err.Error(), "credencial FTP") {
		t.Fatalf("falha do cofre deve interromper autenticação sem mascarar a causa: %v", err)
	}
}

func TestConnectorRejectsInvalidConfigBeforeDial(t *testing.T) {
	// Cenário: LOG-CONNECT-006 — Valida protocolo e credenciais antes da rede
	// Dado um conjunto de perfis remotos inválidos
	// Quando a criação do conector for solicitada
	// Então deve rejeitar cada perfil antes de iniciar conexão

	base := inventory.Source{
		Name: "desenvolvimento", Protocol: "ftps", Address: "127.0.0.1", Port: 1,
		Access: &inventory.Access{Read: true},
		Auth:   &inventory.AuthProfile{Method: "password", User: "usuario", Ref: "acme/dev/usuario"},
	}

	for _, tc := range []struct {
		name   string
		change func(*inventory.Source)
		want   string
	}{
		// Cenário: Recusa conexão sem autenticação configurada
		{"missing authentication", func(s *inventory.Source) { s.Auth = nil }, "autenticação configurada"},
		// Cenário: Recusa protocolo remoto não suportado
		{"unsupported protocol", func(s *inventory.Source) { s.Protocol = "telnet" }, "nenhum provider de logs remoto"},
		// Cenário: Recusa autenticação SSH em conexão FTPS
		{"FTPS com credencial SSH", func(s *inventory.Source) { s.Auth.Method = "ssh-agent" }, "exige referência de autenticação por senha"},
		// Cenário: Recusa conexão FTPS sem referência de credencial
		{"FTPS missing secret reference", func(s *inventory.Source) { s.Auth.Ref = "" }, "exige referência de credencial"},
		// Cenário: Recusa FTP inseguro no ambiente de produção
		{"insecure FTP in production", func(s *inventory.Source) { s.Protocol = "ftp"; s.Environment = "production"; s.AllowInsecure = true }, "não é permitido"},
		// Cenário: Recusa FTP inseguro no ambiente prod
		{"FTP inseguro em prod", func(s *inventory.Source) { s.Protocol = "ftp"; s.Environment = "prod"; s.AllowInsecure = true }, "não é permitido"},
		// Cenário: Recusa FTP inseguro no ambiente prd
		{"FTP inseguro em prd", func(s *inventory.Source) { s.Protocol = "ftp"; s.Environment = "prd"; s.AllowInsecure = true }, "não é permitido"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := base
			auth := *base.Auth
			source.Auth = &auth
			tc.change(&source)

			client, err := Connect(context.Background(), source, unavailableVault{errors.New("cofre indisponível")}, true)
			if client != nil {
				if err := client.Close(); err != nil {
					t.Error(err)
				}
			}

			if client != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("operação sem segurança não pode abrir rede: %v", err)
			}
		})
	}
}

func TestSSHPropagatesVaultFailure(t *testing.T) {
	// Cenário: LOG-CONNECT-007 — Interrompe autenticação SSH após falha do cofre
	// Dado um perfil SSH cujo segredo foi revogado pelo cofre
	// Quando a conexão for solicitada
	// Então deve propagar a causa e não criar cliente

	reason := errors.New("identidade de acesso revogada")
	source := inventory.Source{
		Name: "ssh", Protocol: "sftp", Address: "127.0.0.1", Port: 1,
		Auth:   &inventory.AuthProfile{Method: "password", User: "usuario", Ref: "acme/app"},
		Access: &inventory.Access{Read: true},
	}

	client, err := Connect(context.Background(), source, unavailableVault{reason}, false)
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if client != nil || !errors.Is(err, reason) || !strings.Contains(err.Error(), "credencial SSH") {
		t.Fatalf("erro da credencial SSH deve impedir handshake: %v", err)
	}
}

func TestSFTPReadUsesVaultCredential(t *testing.T) {
	// Cenário: LOG-CONNECT-008 — Restringe leitura SFTP a raiz autorizada
	// Dado um servidor SFTP local com credencial fornecida pelo cofre
	// Quando a conexão de leitura listar arquivos
	// Então deve permitir a raiz configurada e rejeitar o diretório pai

	source, _, logs := sftpPublicationServer(t)
	source.Access = &inventory.Access{Read: true}

	client, err := Connect(context.Background(), source, fakeVault{password: "senha-ficticia"}, false)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()

	entries, err := client.List(context.Background(), logs)
	if err != nil || len(entries) != 0 {
		t.Fatalf("conector SSH real deve consultar raiz de logs cadastrada: %+v / %v", entries, err)
	}

	if _, err := client.List(context.Background(), filepath.Dir(logs)); err == nil {
		t.Fatal("conector de leitura não pode consultar diretório pai não autorizado")
	}
}

func TestPublishConnectorPreservesReadAccess(t *testing.T) {
	// Cenário: LOG-CONNECT-009 — Mantém leitura e escrita somente nas raízes autorizadas
	// Dado um servidor SFTP local com permissões de leitura e escrita
	// Quando o conector de publicação executar operações autorizadas
	// Então deve permitir leitura e publicação e bloquear acesso fora das raízes

	source, publish, logs := sftpPublicationServer(t)
	source.Access = &inventory.Access{Read: true, Write: true}

	client, err := ConnectWrite(context.Background(), source, fakeVault{password: "senha-ficticia"}, false)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()

	writer, ok := client.(remote.WriteClient)
	if !ok {
		t.Fatal("a conexão SSH precisa oferecer interface de escrita")
	}

	entries, err := client.List(context.Background(), publish)
	if err != nil || len(entries) != 0 {
		t.Fatalf("destino autorizado para leitura e escrita deve permitir consulta: %+v / %v", entries, err)
	}

	name := filepath.Join(publish, "coleta.log")

	file, err := writer.OpenCreate(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}

	payload := []byte("evento coletado via SFTP\n")
	if n, err := file.Write(payload); err != nil || n != len(payload) {
		t.Fatalf("publicação remota incompleta: %v / %d", err, n)
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	reader, err := client.Open(context.Background(), name, 0)
	if err != nil {
		t.Fatal(err)
	}

	data, err := io.ReadAll(reader)
	if err := reader.Close(); err != nil {
		t.Error(err)
	}

	if err != nil || string(data) != string(payload) {
		t.Fatalf("destino SFTP com leitura permitida não retornou dados corretos: %q / %v", data, err)
	}

	if _, err := client.List(context.Background(), logs); err == nil {
		t.Fatal("conector de publicação não pode herdar caminhos de origem")
	}
}

func TestPublishConnectorPropagatesKeyLoadFailure(t *testing.T) {
	// Cenário: LOG-CONNECT-010 — Recusa publicação sem chave SSH válida
	// Dado um destino SFTP cujo arquivo de chave privada está ausente
	// Quando a conexão de escrita for solicitada
	// Então deve retornar erro sem abrir sessão de publicação

	source, _, _ := sftpPublicationServer(t)
	source.Auth = &inventory.AuthProfile{Method: "ssh-key", User: "usuario", Key: filepath.Join(t.TempDir(), "sem-chave")}
	source.Access = &inventory.Access{Write: true}

	client, err := ConnectWrite(context.Background(), source, nil, false)
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if client != nil || err == nil || !strings.Contains(err.Error(), "chave privada SSH") {
		t.Fatalf("chave SSH ausente não pode abrir sessão de publicação: %v", err)
	}
}

// A permissão de FTP sem TLS exige as duas autorizações explícitas. Com o
// ambiente e a política corretos, a conexão e o login devem ocorrer de fato,
// usando somente um servidor local, e o cofre não deve ser contornado.
func TestPlainFTPRequiresBothApprovals(t *testing.T) {
	// Cenário: LOG-CONNECT-011 — Autentica FTP inseguro apenas com dupla autorização
	// Dado um servidor FTP local em desenvolvimento
	// Quando a conexão for autorizada no inventário e na CLI
	// Então deve realizar autenticação real, rejeitando a falta de qualquer autorização

	listener, done := startFTPFixture(t, "220 FTP de teste\r\n", strings.TrimSpace, handlePlainFTPFixtureCommand)

	source := inventory.Source{
		Name: "dev-ftp", Address: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port,
		Protocol: "ftp", Environment: "development", AllowInsecure: true,
		Auth:   &inventory.AuthProfile{Method: "password", User: "operador", Ref: "empresa/dev/operador"},
		Access: &inventory.Access{Read: true},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for _, tt := range []struct {
		name      string
		inventory bool
		flag      bool
	}{
		// Cenário: Recusa FTP quando o inventário não autoriza o acesso
		{"inventory disallows access", false, true},
		// Cenário: Recusa FTP quando a opção de segurança não autoriza o acesso
		{"flag disallows access", true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertPlainFTPDenied(t, ctx, source, tt.inventory, tt.flag)
		})
	}

	client, err := Connect(ctx, source, fakeVault{password: "senha-de-teste"}, true)
	if err != nil || client == nil {
		t.Fatalf("FTP explicitamente autorizado em desenvolvimento deve autenticar: %v", err)
	}

	if err := client.Close(); err != nil {
		t.Fatal(err)
	}

	select {
	case commands := <-done:
		assertPlainFTPAuthentication(t, commands)
	case <-time.After(5 * time.Second):
		t.Fatal("a sessão FTP local deve ser encerrada após o login")
	}
}

// Um serviço FTP comum pode estar acessível, mas rejeitar a negociação
// AUTH TLS. O Dex deve falhar fechado: sem autenticar por texto puro.
func TestFTPSRefusesPlaintextFallback(t *testing.T) {
	// Cenário: LOG-CONNECT-012 — Impede downgrade FTPS para tráfego em texto puro
	// Dado um servidor que rejeita negociação TLS
	// Quando o cliente FTPS tentar autenticar
	// Então deve encerrar sem enviar senha em texto puro

	listener, observed := startFTPFixture(t, "220 servidor FTP local sem TLS\r\n", func(line string) string {
		return strings.ToUpper(strings.TrimSpace(line))
	}, handleRefusedTLSFixtureCommand)

	source := inventory.Source{
		Name: "servidor-ftps", Protocol: "ftps", Address: "127.0.0.1",
		Port: listener.Addr().(*net.TCPAddr).Port, Environment: "development",
		Auth:   &inventory.AuthProfile{Method: "password", User: "operador", Ref: "empresa/dev/operador"},
		Access: &inventory.Access{Read: true},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := Connect(ctx, source, fakeVault{password: "senha-de-teste"}, false)
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if client != nil || err == nil || !strings.Contains(err.Error(), "falha na conexão FTP") {
		t.Fatalf("FTPS deve recusar conexão com TLS indisponível sem fazer fallback: %v", err)
	}

	select {
	case commands := <-observed:
		assertFTPSNegotiationWithoutPassword(t, commands)
	case <-time.After(5 * time.Second):
		t.Fatal("a tentativa FTPS deve encerrar a conexão após a recusa de TLS")
	}
}

func TestSFTPPublishRequiresWritableSession(t *testing.T) {
	// Cenário: LOG-CONNECT-013 — Rejeita sessão SFTP sem capacidade segura de escrita
	// Dado um servidor que autentica mas não oferece publicação SFTP
	// Quando a conexão de escrita for criada
	// Então deve recusar e encerrar a sessão incompatível

	source := inventory.Source{
		Name: "backup", Protocol: "sftp", Address: "192.0.2.99",
		Paths: []string{"/logs"}, PublishPaths: []string{"/dados/logs"},
		Access: &inventory.Access{Write: true},
		Auth:   &inventory.AuthProfile{Method: "ssh-agent"},
	}
	readonly := newLogFixture()
	connected := 0

	client, err := connectWriteWith(context.Background(), source, fakeVault{}, func(
		_ context.Context, actual inventory.Source, _ credentials.Vault,
	) (remote.Client, error) {
		connected++

		if len(actual.Paths) != 1 || actual.Paths[0] != "/dados/logs" {
			t.Fatalf("a sessão de publicação deve usar somente publish_paths: %+v", actual.Paths)
		}

		return readonly, nil
	})
	if client != nil || err == nil || !strings.Contains(err.Error(), "não oferece publicação SFTP segura") ||
		connected != 1 || readonly.closed != 1 {
		t.Fatalf("conexão autenticada sem suporte a escrita deve ser encerrada: cliente=%v erro=%v conexões=%d encerradas=%d",
			client, err, connected, readonly.closed)
	}
}

func TestPublishConnectorChecksWriteCapability(t *testing.T) {
	// Cenário: LOG-CONNECT-014 — Não confunde leitura autorizada com escrita disponível
	// Dado um perfil com permissões de leitura e escrita mas backend somente de leitura
	// Quando a publicação for solicitada
	// Então deve falhar e fechar a sessão incompatível

	source := inventory.Source{
		Name: "backup", Protocol: "sftp", Address: "192.0.2.99",
		Paths: []string{"/logs"}, PublishPaths: []string{"/dados/logs"},
		Access: &inventory.Access{Read: true, Write: true},
		Auth:   &inventory.AuthProfile{Method: "ssh-agent"},
	}
	readonly := newLogFixture()

	client, err := connectWriteWith(context.Background(), source, fakeVault{}, func(
		_ context.Context, actual inventory.Source, _ credentials.Vault,
	) (remote.Client, error) {
		if len(actual.Paths) != 1 || actual.Paths[0] != "/dados/logs" {
			t.Fatalf("destino não pode herdar raízes de leitura: %+v", actual.Paths)
		}

		return readonly, nil
	})
	if client != nil || err == nil || !strings.Contains(err.Error(), "não oferece publicação SFTP segura") {
		t.Fatalf("permissão de leitura não substitui capacidade de escrita: cliente=%v, erro=%v", client, err)
	}

	if readonly.closed != 1 {
		t.Fatalf("sessão incompatível deve ser fechada exatamente uma vez: %d", readonly.closed)
	}
}

func TestWriteOnlySessionBlocksRemoteRead(t *testing.T) {
	// Cenário: LOG-CONNECT-015 — Não concede leitura a sessão SFTP somente de escrita
	// Dado um destino SFTP com acesso exclusivo de publicação
	// Quando o cliente listar ou abrir arquivos para leitura
	// Então deve recusar consultas e continuar permitindo escrita autorizada

	source := inventory.Source{
		Name: "backup", Protocol: "sftp", Address: "192.0.2.99",
		Paths: []string{"/logs"}, PublishPaths: []string{"/dados/logs"},
		Access: &inventory.Access{Write: true},
		Auth:   &inventory.AuthProfile{Method: "ssh-agent"},
	}
	backend := &readWriteDestination{
		fakeRemote:   newLogFixture(),
		memoryWriter: &memoryWriter{files: map[string]*bytes.Buffer{}},
	}

	client, err := connectWriteWith(context.Background(), source, fakeVault{}, func(
		_ context.Context, actual inventory.Source, _ credentials.Vault,
	) (remote.Client, error) {
		if len(actual.Paths) != 1 || actual.Paths[0] != "/dados/logs" {
			t.Fatalf("publicação deve usar raízes de escrita: %+v", actual.Paths)
		}

		return backend, nil
	})
	if err != nil || client == nil {
		t.Fatalf("destino SFTP com interface de escrita precisa ser aceito: %v", err)
	}

	assertWriteOnlyRemoteReadDenied(t, client)

	writer, ok := client.(remote.WriteClient)
	if !ok {
		t.Fatal("cliente com escrita autorizada deve manter a capacidade de publicação")
	}

	if err := writer.MkdirAll(context.Background(), "/dados/logs"); err != nil {
		t.Fatalf("destino deve permitir criar pasta autorizada: %v", err)
	}

	created, err := writer.OpenCreate(context.Background(), "/dados/logs/resultado.log")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := created.Write([]byte("ERROR preservado\n")); err != nil {
		t.Fatal(err)
	}

	if err := created.Close(); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(backend.memoryWriter.files["/dados/logs/resultado.log"].String(), "ERROR preservado") {
		t.Fatalf("destino deveria armazenar os dados autorizados: %+v", backend.memoryWriter.files)
	}

	if err := client.Close(); err != nil || backend.closed != 1 {
		t.Fatalf("sessão deve ser encerrada ao final da publicação: %v / fechamentos=%d", err, backend.closed)
	}
}

// Uma falha de segurança anterior ao handshake também deve devolver uma interface nula,
// e não um *sshfs.Client nulo encapsulado em remote.Client.
func TestSSHWithoutKnownHostsReturnsError(t *testing.T) {
	// Cenário: LOG-CONNECT-016 — Recusa SSH sem known_hosts confiável
	// Dado um perfil SSH cujo arquivo known_hosts não está configurado
	// Quando uma conexão autenticada for solicitada
	// Então deve retornar erro e nenhum cliente utilizável

	t.Setenv("HOME", t.TempDir())

	source := inventory.Source{
		Name: "origem-sem-known-hosts", Protocol: "sftp",
		Address: "127.0.0.1", Port: 22,
		Access: &inventory.Access{Read: true},
		Auth:   &inventory.AuthProfile{Method: "ssh-agent", User: "operador"},
	}

	client, err := Connect(context.Background(), source, fakeVault{}, false)
	if err == nil || client != nil || !strings.Contains(err.Error(), "known_hosts obrigatório") {
		t.Fatalf("falha de validação de host SSH não pode devolver cliente utilizável: cliente=%v / %v", client, err)
	}
}

func TestSFTPPublishRejectsUntrustedHost(t *testing.T) {
	// Cenário: LOG-CONNECT-017 — Rejeita publicação com chave de host não confiável
	// Dado um servidor SFTP local cuja identidade SSH não é confiável
	// Quando a conexão de publicação for solicitada
	// Então deve rejeitar a sessão

	destination, _, _ := sftpPublicationServer(t)
	home := os.Getenv("HOME")

	known := filepath.Join(home, ".ssh", "known_hosts")
	if err := os.WriteFile(known, nil, 0600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := ConnectWrite(ctx, destination, fakeVault{password: "senha-ficticia"}, false)
	if client != nil || err == nil || !strings.Contains(strings.ToLower(err.Error()), "chave do servidor") {
		if client != nil {
			if err := client.Close(); err != nil {
				t.Error(err)
			}
		}

		t.Fatalf("a publicação deve rejeitar chave SSH não confiável: %v", err)
	}
}

func TestSFTPPublishEnforcesWriteOnlyRoots(t *testing.T) {
	// Cenário: LOG-CONNECT-018 — Publica por SFTP real sem ampliar permissões
	// Dado um destino SFTP real com acesso somente de escrita
	// Quando um arquivo for publicado
	// Então deve preservar bytes, hash e permissão privada, impedir leitura e recusar sobrescrita

	destination, publish, logs := sftpPublicationServer(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := ConnectWrite(ctx, destination, fakeVault{password: "senha-ficticia"}, false)
	if err != nil {
		t.Fatalf("destino somente de escrita deveria conectar por SSH/SFTP: %v", err)
	}

	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()

	writer, ok := client.(remote.WriteClient)
	if !ok {
		t.Fatal("a conexão SFTP deve oferecer publicação exclusiva")
	}

	if _, err := client.List(ctx, publish); err == nil || !strings.Contains(err.Error(), "leitura não autorizada") {
		t.Fatalf("a capacidade de leitura não pode ser concedida ao destino: %v", err)
	}

	if _, err := client.Open(ctx, filepath.Join(publish, "log.txt"), 0); err == nil || !strings.Contains(err.Error(), "leitura não autorizada") {
		t.Fatalf("a leitura de conteúdo deve ser bloqueada: %v", err)
	}

	original := &memoryReader{
		filename: "/logs/evento.log",
		content:  []byte("2026-11-21T10:00:00Z INFO original\n2026-11-21T10:01:00Z ERROR real\n"),
	}
	entry := remote.Entry{Name: "evento.log", Path: original.filename, Size: int64(len(original.content))}

	copyResult, err := CopyToRemote(ctx, original, writer, RemoteCopyOptions{Entry: entry, SourceRoots: []string{"/logs"}, PublishRoots: []string{publish}, DestinationDir: publish, Folder: "127.0.0.1", Mode: "files", Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "", Level: ""}, MaxOutput: 1 << 20})
	if err != nil {
		t.Fatalf("a cópia direta para SFTP deve funcionar sem staging local: %v", err)
	}

	expected := filepath.Join(publish, "127.0.0.1", "evento.log")
	assertPublishedSFTPFile(t, expected, original.content, copyResult)

	if _, err := CopyToRemote(ctx, original, writer, RemoteCopyOptions{Entry: entry, SourceRoots: []string{"/logs"}, PublishRoots: []string{publish}, DestinationDir: publish, Folder: "127.0.0.1", Mode: "files", Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "", Level: ""}, MaxOutput: 1 << 20}); err == nil {
		t.Fatal("a segunda publicação não pode sobrescrever o arquivo existente")
	}

	again, err := os.ReadFile(expected)
	if err != nil || !bytes.Equal(again, original.content) {
		t.Fatalf("a tentativa de sobrescrita deve preservar os bytes: %v", err)
	}

	assertSFTPWriteRootDenied(t, ctx, writer, logs)
}

func TestPublishConnectorRequiresSecureProtocol(t *testing.T) {
	// Cenário: LOG-CONNECT-019 — Exige protocolo seguro e autorização de publicação
	// Dado um conjunto de perfis de destino inválidos para publicação
	// Quando o conector de escrita for solicitado
	// Então deve rejeitar perfis inseguros ou sem permissão

	basic := inventory.Source{
		Name:         "compartilhamento",
		Protocol:     "sftp",
		Address:      "127.0.0.1",
		PublishPaths: []string{"/publicacoes"},
		Auth:         &inventory.AuthProfile{Method: "password", User: "usuario", Ref: "equipe/share"},
	}

	for _, scenario := range []struct {
		name   string
		change func(*inventory.Source)
		want   string
	}{
		// Cenário: Recusa publicação remota sem permissão de escrita
		{name: "write access denied", change: func(s *inventory.Source) {
			s.Access = &inventory.Access{Read: true}
		}, want: "não permite publicação"},
		// Cenário: Recusa publicação remota sem permissões de acesso
		{name: "missing access permissions", change: func(s *inventory.Source) {
			s.Access = nil
		}, want: "não permite publicação"},
		// Cenário: Recusa FTP como destino de publicação
		{name: "FTP destination unsupported", change: func(s *inventory.Source) {
			s.Access = &inventory.Access{Write: true}
			s.Protocol = "ftp"
		}, want: "não oferece publicação por SFTP"},
		// Cenário: Recusa FTPS como destino de publicação
		{name: "FTPS destination unsupported", change: func(s *inventory.Source) {
			s.Access = &inventory.Access{Write: true}
			s.Protocol = "ftps"
		}, want: "não oferece publicação por SFTP"},
		// Cenário: Recusa publicação sem raiz de destino autorizada
		{name: "missing publish root", change: func(s *inventory.Source) {
			s.Access = &inventory.Access{Write: true}
			s.PublishPaths = nil
		}, want: "publish_paths"},
		// Cenário: Recusa publicação sem autenticação configurada
		{name: "missing authentication", change: func(s *inventory.Source) {
			s.Access = &inventory.Access{Write: true}
			s.Auth = nil
		}, want: "autenticação"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			source := basic
			scenario.change(&source)

			client, err := ConnectWrite(context.Background(), source, fakeVault{password: "teste"}, false)
			if client != nil || err == nil || !strings.Contains(err.Error(), scenario.want) {
				if client != nil {
					if err := client.Close(); err != nil {
						t.Error(err)
					}
				}

				t.Fatalf("conexão inválida deveria ser recusada por %q: %v", scenario.want, err)
			}
		})
	}
}

func TestReadConnectorRejectsWriteOnlyDestination(t *testing.T) {
	// Cenário: LOG-CONNECT-020 — Não usa destino somente de escrita como origem
	// Dado um servidor SFTP autorizado exclusivamente para publicação
	// Quando a conexão de leitura for solicitada
	// Então deve recusar a operação

	source := inventory.Source{
		Name: "somente-publicacao", Protocol: "sftp",
		Address: "127.0.0.1", Access: &inventory.Access{Write: true},
		PublishPaths: []string{"/publicacoes"},
		Auth:         &inventory.AuthProfile{Method: "password", User: "usuario", Ref: "equipe/share"},
	}

	client, err := Connect(context.Background(), source, fakeVault{password: "teste"}, false)
	if client != nil || err == nil || !strings.Contains(err.Error(), "não permite leitura") {
		if client != nil {
			if err := client.Close(); err != nil {
				t.Error(err)
			}
		}

		t.Fatalf("um destino de escrita não pode ser usado como origem: %v", err)
	}
}

func TestFTPSChecksCancellationBeforeDial(t *testing.T) {
	// Cenário: Verifica cancelamento antes de conectar via FTPS
	source := inventory.Source{
		Name: "teste-ftps", Protocol: "ftps", Environment: "development",
		Address: "127.0.0.1", Port: 1,
		Auth:   &inventory.AuthProfile{Method: "password", Ref: "alpha/app/ftp", User: "operador"},
		Access: &inventory.Access{Read: true},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client, err := Connect(ctx, source, fakeVault{password: "credencial-local-de-teste"}, false)
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if client != nil || !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "falha na conexão FTP") {
		t.Fatalf("cancelamento deve impedir autenticação FTPS, sem expor a senha: %v / %v", client, err)
	}

	if strings.Contains(err.Error(), "credencial-local-de-teste") {
		t.Fatal("mensagem de conexão não pode revelar credencial")
	}
}

func (v fakeVault) Get(context.Context, string) (string, error) { return v.password, nil }

func (v inaccessibleVault) Get(context.Context, string) (string, error) {
	return "", v.cause
}

func (v unavailableVault) Get(context.Context, string) (string, error) { return "", v.failure }

func startFTPFixture(t *testing.T, greeting string, normalize func(string) string, handle func(*testing.T, net.Conn, string) bool) (net.Listener, <-chan []string) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("socket local indisponível: %v", err)
	}

	observed := make(chan []string, 1)
	finished := make(chan struct{})

	t.Cleanup(func() {
		checkConnectionFixtureShutdown(t, listener.Close())
		<-finished
	})

	go serveFTPFixture(t, listener, greeting, normalize, handle, observed, finished)

	return listener, observed
}

func serveFTPFixture(t *testing.T, listener net.Listener, greeting string, normalize func(string) string, handle func(*testing.T, net.Conn, string) bool, observed chan<- []string, finished chan<- struct{}) {
	t.Helper()

	defer close(finished)

	commands := []string{}
	defer func() { observed <- commands }()

	conn, err := listener.Accept()
	if err != nil {
		return
	}

	defer func() { checkConnectionFixtureShutdown(t, conn.Close()) }()

	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Error(err)
		return
	}

	if !writeFTPFixtureReply(t, conn, greeting) {
		return
	}

	reader := bufio.NewReader(conn)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}

		line = normalize(line)
		commands = append(commands, line)

		if !handle(t, conn, line) {
			return
		}
	}
}

func writeFTPFixtureReply(t *testing.T, conn net.Conn, reply string) bool {
	t.Helper()

	if _, err := fmt.Fprint(conn, reply); err != nil {
		t.Error(err)
		return false
	}

	return true
}

func handlePlainFTPFixtureCommand(t *testing.T, conn net.Conn, line string) bool {
	t.Helper()

	verb, arg, _ := strings.Cut(line, " ")
	switch strings.ToUpper(verb) {
	case "USER":
		if arg != "operador" {
			writeFTPFixtureReply(t, conn, "530 Usuário inválido\r\n")
			return false
		}

		return writeFTPFixtureReply(t, conn, "331 Informe a senha\r\n")
	case "PASS":
		if arg != "senha-de-teste" {
			writeFTPFixtureReply(t, conn, "530 Senha inválida\r\n")
			return false
		}

		return writeFTPFixtureReply(t, conn, "230 Autenticado\r\n")
	case "FEAT":
		return writeFTPFixtureReply(t, conn, "211-Features\r\n UTF8\r\n211 End\r\n")
	case "SYST":
		return writeFTPFixtureReply(t, conn, "215 UNIX Type: L8\r\n")
	case "QUIT":
		writeFTPFixtureReply(t, conn, "221 Encerrando\r\n")
		return false
	default:
		return writeFTPFixtureReply(t, conn, "200 OK\r\n")
	}
}

func handleRefusedTLSFixtureCommand(t *testing.T, conn net.Conn, line string) bool {
	t.Helper()

	switch {
	case strings.HasPrefix(line, "AUTH "):
		writeFTPFixtureReply(t, conn, "502 TLS indisponível\r\n")
		return false
	case strings.HasPrefix(line, "FEAT"):
		return writeFTPFixtureReply(t, conn, "211-Features\r\n211 End\r\n")
	default:
		return writeFTPFixtureReply(t, conn, "200 OK\r\n")
	}
}

func assertPlainFTPDenied(t *testing.T, ctx context.Context, source inventory.Source, inventoryApproved, flagApproved bool) {
	t.Helper()

	deniedSource := source
	deniedSource.AllowInsecure = inventoryApproved

	denied, err := Connect(ctx, deniedSource, fakeVault{password: "senha-de-teste"}, flagApproved)
	if denied != nil {
		if err := denied.Close(); err != nil {
			t.Error(err)
		}
	}

	if denied != nil || err == nil || !strings.Contains(err.Error(), "exige allow_insecure") {
		t.Fatalf("FTP sem duas autorizações não pode tentar autenticação: %v", err)
	}
}

func assertPlainFTPAuthentication(t *testing.T, commands []string) {
	t.Helper()

	user, pass := false, false

	for _, command := range commands {
		if command == "USER operador" {
			user = true
		}

		if command == "PASS senha-de-teste" {
			pass = true
		}
	}

	if !user || !pass {
		t.Fatalf("a autenticação FTP deve realmente ocorrer no servidor local: %v", commands)
	}
}

func assertFTPSNegotiationWithoutPassword(t *testing.T, commands []string) {
	t.Helper()

	var requestedTLS bool

	for _, command := range commands {
		if strings.HasPrefix(command, "AUTH TLS") {
			requestedTLS = true
		}

		if strings.HasPrefix(command, "PASS ") {
			t.Fatalf("senha não pode trafegar antes da negociação TLS: %v", commands)
		}
	}

	if !requestedTLS {
		t.Fatalf("negociação FTPS explícita deveria ser tentada: %v", commands)
	}
}

// sftpPublicationServer fornece uma sessão SFTP local com known_hosts real.
func sftpPublicationServer(t *testing.T) (inventory.Source, string, string) {
	t.Helper()
	base := t.TempDir()
	publish := filepath.Join(base, "publicacoes")

	logs := filepath.Join(base, "logs")
	for _, directory := range []string{publish, logs, filepath.Join(base, ".ssh")} {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("HOME", base)

	signer := sftpFixtureSigner(t)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("socket local indisponível: %v", err)
	}

	port := listener.Addr().(*net.TCPAddr).Port
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

	knownHost := knownhosts.Line([]string{knownhosts.Normalize(address)}, signer.PublicKey()) + "\n"
	if err := os.WriteFile(filepath.Join(base, ".ssh", "known_hosts"), []byte(knownHost), 0600); err != nil {
		checkConnectionFixtureShutdown(t, listener.Close())

		t.Fatal(err)
	}

	var (
		mu     sync.Mutex
		active net.Conn
	)

	done := make(chan struct{})
	go serveSFTPFixture(t, listener, signer, func(raw net.Conn) {
		mu.Lock()
		active = raw
		mu.Unlock()
	}, done)

	t.Cleanup(func() {
		checkConnectionFixtureShutdown(t, listener.Close())

		mu.Lock()
		if active != nil {
			checkConnectionFixtureShutdown(t, active.Close())
		}

		mu.Unlock()
		<-done
	})

	return inventory.Source{
		Name: "destino-local", Protocol: "sftp", Address: "127.0.0.1", Port: port,
		Paths: []string{logs}, PublishPaths: []string{publish},
		Access: &inventory.Access{Write: true},
		Auth:   &inventory.AuthProfile{Method: "password", User: "usuario", Ref: "equipe/share"},
	}, publish, logs
}

func assertWriteOnlyRemoteReadDenied(t *testing.T, client remote.Client) {
	t.Helper()

	if _, err := client.List(context.Background(), "/logs"); err == nil ||
		!strings.Contains(err.Error(), "leitura não autorizada") {
		t.Fatalf("destino de escrita não pode ser usado para listar logs: %v", err)
	}

	if _, err := client.Open(context.Background(), "/logs/Cluster_A/SystemOut.log", 0); err == nil ||
		!strings.Contains(err.Error(), "leitura não autorizada") {
		t.Fatalf("destino de escrita não pode ler conteúdo de logs: %v", err)
	}
}

func assertPublishedSFTPFile(t *testing.T, expected string, content []byte, copyResult RemoteCopyResult) {
	t.Helper()

	if copyResult.Path != expected || copyResult.Bytes != int64(len(content)) {
		t.Fatalf("destino e quantidade de bytes incorretos: %+v", copyResult)
	}

	hash := sha256.Sum256(content)
	if copyResult.SHA256 != hex.EncodeToString(hash[:]) {
		t.Fatalf("checksum da cópia não corresponde aos bytes da origem: %+v", copyResult)
	}

	got, err := os.ReadFile(expected)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("arquivo publicado não corresponde à origem: %q / %v", got, err)
	}

	if info, err := os.Stat(expected); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("publicação deve manter permissão privada 0600: %v / %v", info, err)
	}
}

func assertSFTPWriteRootDenied(t *testing.T, ctx context.Context, writer remote.WriteClient, logs string) {
	t.Helper()

	if err := writer.MkdirAll(ctx, filepath.Join(logs, "fora-da-publicacao")); err == nil {
		t.Fatal("a conexão de destino não pode publicar na raiz de leitura")
	}

	if _, err := os.Stat(filepath.Join(logs, "fora-da-publicacao")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("nenhuma pasta pode ser criada fora de publish_paths: %v", err)
	}
}

func sftpFixtureSigner(t *testing.T) ssh.Signer {
	t.Helper()

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	signer, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}

	return signer
}

func serveSFTPFixture(t *testing.T, listener net.Listener, signer ssh.Signer, register func(net.Conn), done chan<- struct{}) {
	t.Helper()

	defer close(done)

	raw, err := listener.Accept()
	if err != nil {
		return
	}

	register(raw)

	defer func() { checkConnectionFixtureShutdown(t, raw.Close()) }()

	if err := raw.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Error(err)
		return
	}

	serverConfig := &ssh.ServerConfig{PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		if meta.User() != "usuario" || !bytes.Equal(password, []byte("senha-ficticia")) {
			return nil, errors.New("acesso negado")
		}

		return nil, nil
	}}
	serverConfig.AddHostKey(signer)

	server, channels, requests, err := ssh.NewServerConn(raw, serverConfig)
	if err != nil {
		return
	}

	defer func() { checkConnectionFixtureShutdown(t, server.Close()) }()

	if err := raw.SetDeadline(time.Time{}); err != nil {
		t.Error(err)
		return
	}

	go ssh.DiscardRequests(requests)

	serveSFTPFixtureSessions(t, channels)
}

func serveSFTPFixtureSessions(t *testing.T, channels <-chan ssh.NewChannel) {
	t.Helper()

	var workers sync.WaitGroup

	for session := range channels {
		if session.ChannelType() != "session" {
			if err := session.Reject(ssh.UnknownChannelType, "somente SFTP"); err != nil {
				checkConnectionFixtureShutdown(t, err)
			}

			continue
		}

		channel, channelRequests, err := session.Accept()
		if err != nil {
			continue
		}

		workers.Add(1)
		go serveSFTPFixtureChannel(t, channel, channelRequests, &workers)
	}

	workers.Wait()
}

func serveSFTPFixtureChannel(t *testing.T, channel ssh.Channel, channelRequests <-chan *ssh.Request, workers *sync.WaitGroup) {
	t.Helper()

	defer workers.Done()
	defer func() { checkConnectionFixtureShutdown(t, channel.Close()) }()

	for req := range channelRequests {
		var subsystem struct{ Name string }
		if req.Type != "subsystem" || ssh.Unmarshal(req.Payload, &subsystem) != nil || subsystem.Name != "sftp" {
			if err := req.Reply(false, nil); err != nil {
				checkConnectionFixtureShutdown(t, err)
			}

			continue
		}

		if err := req.Reply(true, nil); err != nil {
			checkConnectionFixtureShutdown(t, err)
			return
		}

		service, err := sftp.NewServer(channel)
		if err != nil {
			t.Error(err)
			return
		}

		checkConnectionFixtureShutdown(t, service.Serve())
		checkConnectionFixtureShutdown(t, service.Close())

		return
	}
}

// checkConnectionFixtureShutdown aceita apenas os retornos normais de encerramento do transporte.
func checkConnectionFixtureShutdown(t *testing.T, err error) {
	t.Helper()

	if err != nil && !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
		t.Errorf("falha na fixture de conexão: %v", err)
	}
}
