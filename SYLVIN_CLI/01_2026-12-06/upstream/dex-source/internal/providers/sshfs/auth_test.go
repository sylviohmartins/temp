package sshfs

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func TestSSHPasswordAuthSupportsKeyboardInteractive(t *testing.T) {
	// Cenário: PROV-SFTP-001 — Oferece métodos SSH compatíveis e exige senha
	// Dado um perfil SSH configurado para autenticação por senha
	// Quando os métodos forem preparados com uma senha disponível
	// Então deve oferecer dois métodos compatíveis sem recurso adicional de fechamento
	// E deve recusar a mesma configuração quando a senha estiver ausente

	methods, closer, err := authMethods(&Auth{Method: "password"}, "senha-de-teste")
	if err != nil || closer != nil || len(methods) != 2 {
		t.Fatalf("SSH password deve oferecer os dois métodos compatíveis: %d / %v", len(methods), err)
	}

	methods, closer, err = authMethods(&Auth{Method: "password"}, "")
	if err == nil || len(methods) != 0 || closer != nil || !strings.Contains(err.Error(), "senha") {
		t.Fatalf("senha ausente não pode permitir autenticação: %v", err)
	}
}

func TestSSHPrivateKeyAuthResolvesHomePath(t *testing.T) {
	// Cenário: PROV-SFTP-002 — Carrega chave SSH válida relativa ao diretório do usuário
	// Dado um arquivo de chave privada válido no diretório HOME de teste
	// Quando a autenticação usar o caminho relativo com til
	// Então deve preparar um método de chave privada
	// E não deve precisar de senha ou recurso adicional de fechamento

	base := t.TempDir()
	t.Setenv("HOME", base)
	private := testPrivateKey(t)

	block, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		t.Fatal(err)
	}

	filename := filepath.Join(base, "id_ed25519")
	if err := os.WriteFile(filename, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}

	methods, closer, err := authMethods(&Auth{Method: "ssh-key", Key: "~/id_ed25519"}, "")
	if err != nil || len(methods) != 1 || closer != nil {
		t.Fatalf("chave autorizada deve oferecer autenticador sem emitir senha: %v", err)
	}
}

func TestSSHPrivateKeyAuthRejectsInvalidKeys(t *testing.T) {
	// Cenário: PROV-SFTP-003 — Recusa chave privada ausente ou inválida
	// Dado um caminho inexistente ou um arquivo sem chave privada válida
	// Quando os métodos de autenticação SSH forem preparados
	// Então cada configuração deve retornar erro específico
	// E não deve disponibilizar um autenticador

	filename := filepath.Join(t.TempDir(), "id_ed25519")
	for _, tt := range []struct {
		name string
		key  string
		want string
	}{
		// Cenário: Recusa autenticação com arquivo de chave privada ausente
		{name: "missing key file", key: filename, want: "chave privada SSH"},
		// Cenário: Recusa autenticação com conteúdo de chave privada inválido
		{name: "invalid key content", key: filename + ".invalid", want: "inválida"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.name == "invalid key content" {
				if err := os.WriteFile(tt.key, []byte("arquivo não contém chave privada"), 0600); err != nil {
					t.Fatal(err)
				}
			}

			methods, closer, err := authMethods(&Auth{Method: "ssh-key", Key: tt.key}, "")
			if err == nil || len(methods) != 0 || closer != nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("chave inválida não pode autenticar: %v", err)
			}
		})
	}
}

func TestSSHAgentRequiresAccessibleSocket(t *testing.T) {
	// Cenário: PROV-SFTP-011 — Exige socket acessível para autenticação por ssh-agent
	// Dado um agente SSH não configurado ou um socket inacessível
	// Quando o provider solicitar métodos de autenticação
	// Então deve recusar a sessão sem retornar agente utilizável

	t.Setenv("SSH_AUTH_SOCK", "")

	_, closer, err := authMethods(&Auth{Method: "ssh-agent"}, "")
	if err == nil || closer != nil || !strings.Contains(err.Error(), "SSH_AUTH_SOCK") {
		t.Fatalf("agent não configurado deve ser diagnosticado: %v", err)
	}

	t.Setenv("SSH_AUTH_SOCK", filepath.Join(t.TempDir(), "socket-inexistente"))

	_, closer, err = authMethods(&Auth{Method: "ssh-agent"}, "")
	if err == nil || closer != nil || !strings.Contains(err.Error(), "inacessível") {
		t.Fatalf("socket ausente não pode ser tratado como cofre ativo: %v", err)
	}
}

func TestSSHAgentUsesLocalIdentity(t *testing.T) {
	// Cenário: PROV-SFTP-012 — Usa identidade fornecida por ssh-agent local
	// Dado um agente SSH de teste com identidade válida
	// Quando os métodos de autenticação forem resolvidos
	// Então deve fornecer a identidade do agente e permitir fechamento de sua conexão

	testLocalSSHAgent(t, true)

	methods, closer, err := authMethods(&Auth{Method: "ssh-agent"}, "")
	if err != nil || len(methods) != 1 || closer == nil {
		t.Fatalf("ssh-agent com identidade válida deveria funcionar: %v", err)
	}

	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSSHAgentRejectsMissingIdentity(t *testing.T) {
	// Cenário: PROV-SFTP-013 — Recusa ssh-agent sem identidade utilizável
	// Dado um agente SSH que não contém chaves para autenticação
	// Quando os métodos de autenticação forem consultados
	// Então deve rejeitar o agente sem retornar método utilizável

	testLocalSSHAgent(t, false)

	methods, closer, err := authMethods(&Auth{Method: "ssh-agent"}, "")
	if err == nil || len(methods) != 0 || closer != nil || !strings.Contains(err.Error(), "sem identidade utilizável") {
		t.Fatalf("ssh-agent vazio não pode autenticar: %v", err)
	}
}

func TestSSHAuthRejectsUnknownMethod(t *testing.T) {
	// Cenário: Recusa método de autenticação SSH desconhecido
	_, closer, err := authMethods(&Auth{Method: "none"}, "")
	if err == nil || closer != nil || !strings.Contains(err.Error(), "método de autenticação SSH") {
		t.Fatalf("método inexistente não pode cair em autenticação insegura: %v", err)
	}
}

func testPrivateKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return key
}

func testLocalSSHAgent(t *testing.T, possuiIdentidade bool) ssh.PublicKey {
	t.Helper()
	filename := filepath.Join(t.TempDir(), "agent.sock")

	listener, err := net.Listen("unix", filename)
	if err != nil {
		t.Skipf("socket local indisponível: %v", err)
		return nil
	}

	t.Cleanup(func() {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	})

	store := agent.NewKeyring()

	publicKey := prepareAgentIdentity(t, store, possuiIdentidade)

	var (
		workers sync.WaitGroup
		sockets []net.Conn
	)

	done := make(chan struct{})
	go serveAgentConnections(t, listener, store, &sockets, &workers, done)

	t.Setenv("SSH_AUTH_SOCK", filename)
	t.Cleanup(func() {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}

		<-done

		for _, conn := range sockets {
			if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Error(err)
			}
		}

		workers.Wait()
	})

	return publicKey
}

func prepareAgentIdentity(t *testing.T, store agent.Agent, possuiIdentidade bool) ssh.PublicKey {
	t.Helper()

	var publicKey ssh.PublicKey

	if possuiIdentidade {
		private := testPrivateKey(t)

		signer, err := ssh.NewSignerFromKey(private)
		if err != nil {
			t.Fatal(err)
		}

		if err := store.Add(agent.AddedKey{PrivateKey: private}); err != nil {
			t.Fatal(err)
		}

		publicKey = signer.PublicKey()
	}

	return publicKey
}

func serveAgentConnections(t *testing.T, listener net.Listener, store agent.Agent, sockets *[]net.Conn, workers *sync.WaitGroup, done chan struct{}) {
	defer close(done)

	for {
		conn, err := listener.Accept()
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				t.Error(err)
			}

			return
		}

		*sockets = append(*sockets, conn)

		workers.Add(1)

		go serveAgentConnection(t, store, workers, conn)
	}
}

func serveAgentConnection(t *testing.T, store agent.Agent, workers *sync.WaitGroup, c net.Conn) {
	defer workers.Done()

	if err := agent.ServeAgent(store, c); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
		t.Error(err)
	}

	if err := c.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Error(err)
	}
}
