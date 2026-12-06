//go:build integration && linux

package integration

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/testdata/testfixture"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// sftpCollectionServer atende conexões reais exclusivamente pelo loopback. A
// sessão usa arquivos temporários, autenticação por chave e known_hosts real.
type sftpCollectionServer struct {
	destination   string
	content       []byte
	file          string
	inventoryFile string
}

func TestSFTPCollectionRejectionPublishesNothing(t *testing.T) {
	// Cenário: PTY-SFTP-001 — Recusa coleta SFTP sem alterar origem ou destino
	// Dado um servidor SFTP local e uma confirmação de coleta no terminal
	// Quando o operador recusar a publicação
	// Então a operação deve ser cancelada sem criar arquivos no destino
	// E deve preservar integralmente o arquivo remoto de origem

	env, base := isolatedEnvironment(t)
	server := prepareSFTPCollectionServer(t, base)
	env = withEnvironmentVariable(env, "DEX_CONFIG", server.inventoryFile)

	tty := openTestTerminalAt(t, base, env, sftpCollectionArgs(server.destination)...)
	tty.waitForReadyScreen(0, "Confirmar a coleta no destino informado?")
	tty.sendKeys("n") // A tecla n rejeita e conclui a confirmação Huh.

	if err := tty.finish(); err == nil {
		t.Fatalf("recusar o plano precisa interromper a coleta: %s", tty.transcript())
	}

	if !strings.Contains(tty.transcript(), "coleta cancelada antes da transferência") {
		t.Fatalf("cancelamento precisa informar a decisão do operador: %s", tty.transcript())
	}

	entries, err := os.ReadDir(server.destination)
	if err != nil || len(entries) != 0 {
		t.Fatalf("recusa não pode criar pasta nem arquivo no destino SFTP: %v / %+v", err, entries)
	}

	current, err := os.ReadFile(server.file)
	if err != nil || !bytes.Equal(current, server.content) {
		t.Fatalf("recusa não pode modificar o log remoto: %v / %q", err, current)
	}
}

func TestSFTPCollectionPublishesFilteredEvents(t *testing.T) {
	// Cenário: PTY-SFTP-002 — Publica somente eventos autorizados em SFTP
	// Dado um servidor SFTP local com logs e uma coleta autorizada no terminal
	// Quando o operador confirmar a transferência
	// Então deve publicar somente o evento selecionado em arquivo privado
	// E deve apresentar o hash, preservar a origem e não ocupar staging local

	env, base := isolatedEnvironment(t)
	server := prepareSFTPCollectionServer(t, base)
	env = withEnvironmentVariable(env, "DEX_CONFIG", server.inventoryFile)

	tty := openTestTerminalAt(t, base, env, sftpCollectionArgs(server.destination)...)
	tty.waitForReadyScreen(0, "Confirmar a coleta no destino informado?")
	tty.sendKeys("y") // A tecla y autoriza e conclui a confirmação Huh.
	tty.waitFor("Coleta concluída")

	if err := tty.finish(); err != nil {
		t.Fatalf("coleta aprovada deve concluir: %v\n%s", err, tty.transcript())
	}

	published := filepath.Join(server.destination, "127.0.0.1", "SystemOut.log.events.log")

	data, err := os.ReadFile(published)
	if err != nil {
		t.Fatalf("coleta aprovada deve publicar evento no destino SFTP: %v\n%s", err, tty.transcript())
	}

	if !bytes.Contains(data, []byte("ERROR incidente selecionado")) ||
		bytes.Contains(data, []byte("incidente antigo")) ||
		bytes.Contains(data, []byte("INFO normal")) ||
		bytes.Contains(data, []byte("incidente futuro")) {
		t.Fatalf("destino deve conter apenas o evento selecionado: %q", data)
	}

	if info, err := os.Stat(published); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("arquivo publicado deve ser privado: %v / %v", info, err)
	}

	checksum := sha256.Sum256(data)
	if !strings.Contains(tty.transcript(), hex.EncodeToString(checksum[:])) {
		t.Fatalf("terminal deve apresentar SHA-256 dos bytes publicados: %s", tty.transcript())
	}

	assertSFTPCollectionSideEffects(t, server, base)
}

// Reexecutar a mesma coleta não pode substituir um file de incidente
// previamente publicado. As duas execuções usam o CLI e o SFTP reais.
func TestSFTPCollectionDoesNotOverwriteExistingFile(t *testing.T) {
	// Cenário: PTY-SFTP-003 — Preserva publicação SFTP ao repetir a coleta
	// Dada uma primeira coleta SFTP autorizada e já publicada
	// Quando uma segunda coleta tentar usar o mesmo destino
	// Então deve rejeitar a sobrescrita e informar o conflito
	// E deve preservar os bytes e permissões do arquivo publicado anteriormente

	env, base := isolatedEnvironment(t)
	server := prepareSFTPCollectionServer(t, base)
	env = withEnvironmentVariable(env, "DEX_CONFIG", server.inventoryFile)

	firstRun := openTestTerminalAt(t, base, env, sftpCollectionArgs(server.destination)...)
	firstRun.waitForReadyScreen(0, "Confirmar a coleta no destino informado?")
	firstRun.sendKeys("y")
	firstRun.waitFor("Coleta concluída")

	if err := firstRun.finish(); err != nil {
		t.Fatalf("a primeira coleta autorizada deve concluir: %v\n%s", err, firstRun.transcript())
	}

	destination := filepath.Join(server.destination, "127.0.0.1", "SystemOut.log.events.log")

	original, err := os.ReadFile(destination)
	if err != nil {
		t.Fatalf("a primeira operação deve publicar o arquivo: %v", err)
	}

	if !bytes.Contains(original, []byte("ERROR incidente selecionado")) {
		t.Fatalf("o arquivo inicial deve ter o evento selecionado: %q", original)
	}

	secondRun := openTestTerminalAt(t, base, env, sftpCollectionArgs(server.destination)...)
	secondRun.waitForReadyScreen(0, "Confirmar a coleta no destino informado?")
	secondRun.sendKeys("y")

	if err := secondRun.finish(); err == nil {
		t.Fatalf("a segunda coleta não pode sobrescrever a publicação: %s", secondRun.transcript())
	}

	// A renderização PTY pode quebrar o diagnóstico entre palavras.
	transcript := strings.Join(strings.Fields(secondRun.transcript()), " ")
	if !strings.Contains(transcript, "destino remoto já existe") {
		t.Fatalf("o conflito precisa ser informado ao operador: %s", secondRun.transcript())
	}

	if strings.Contains(secondRun.transcript(), "Coleta concluída") {
		t.Fatalf("a segunda operação não pode anunciar sucesso: %s", secondRun.transcript())
	}

	assertSFTPCollectionPreserved(t, server, base, destination, original)
}

func prepareSFTPCollectionServer(t *testing.T, base string) sftpCollectionServer {
	t.Helper()

	logs, destination, file, content := prepareSFTPCollectionFiles(t, base)

	hostSigner, userSigner, keyFile := prepareSFTPCollectionKeys(t, base)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("integração SFTP exige socket loopback disponível: %v", err)
	}

	sshPort := listener.Addr().(*net.TCPAddr).Port

	hostLine := knownhosts.Line([]string{knownhosts.Normalize(listener.Addr().String())}, hostSigner.PublicKey()) + "\n"
	if err := os.WriteFile(filepath.Join(base, "home", ".ssh", "known_hosts"), []byte(hostLine), 0600); err != nil {
		checkIntegrationSFTPShutdown(t, listener.Close())

		t.Fatal(err)
	}

	serverConfig := &ssh.ServerConfig{
		PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if meta.User() != "operador" || !bytes.Equal(key.Marshal(), userSigner.PublicKey().Marshal()) {
				return nil, errors.New("identidade de teste não autorizada")
			}

			return nil, nil
		},
	}
	serverConfig.AddHostKey(hostSigner)

	var mu sync.Mutex

	active := make(map[net.Conn]struct{})

	var workers sync.WaitGroup

	acceptDone := make(chan struct{})
	go acceptIntegrationSFTPConnections(t, listener, serverConfig, &mu, active, &workers, acceptDone)

	t.Cleanup(func() {
		checkIntegrationSFTPShutdown(t, listener.Close())

		<-acceptDone
		mu.Lock()
		for conn := range active {
			checkIntegrationSFTPShutdown(t, conn.Close())
		}

		mu.Unlock()
		workers.Wait()
	})

	index := writeSFTPCollectionInventory(t, base, logs, destination, keyFile, sshPort)

	return sftpCollectionServer{destination: destination, content: content, file: file, inventoryFile: index}
}

func assertSFTPCollectionSideEffects(t *testing.T, server sftpCollectionServer, base string) {
	t.Helper()

	current, err := os.ReadFile(server.file)
	if err != nil || !bytes.Equal(current, server.content) {
		t.Fatalf("a origem deve permanecer imutável: %v / %q", err, current)
	}

	tmp, err := os.ReadDir(filepath.Join(base, "tmp"))
	if err != nil || len(tmp) != 0 {
		t.Fatalf("publicação direta SFTP não deve ocupar disco de staging local: %v / %+v", err, tmp)
	}

	// Não pode haver qualquer saída extra além da coleta autorizada.
	folders, err := os.ReadDir(server.destination)
	if err != nil || len(folders) != 1 || folders[0].Name() != "127.0.0.1" {
		t.Fatalf("destino deve conter somente a pasta do servidor: %v / %+v", err, folders)
	}
}

func assertSFTPCollectionPreserved(t *testing.T, server sftpCollectionServer, base, destination string, original []byte) {
	t.Helper()

	current, err := os.ReadFile(destination)
	if err != nil || !bytes.Equal(current, original) {
		t.Fatalf("coleta repetida precisa preservar integralmente os bytes anteriores: %v / %q", err, current)
	}

	if info, err := os.Stat(destination); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("a publicação anterior deve continuar privada: %v / %v", info, err)
	}

	remoteData, err := os.ReadFile(server.file)
	if err != nil || !bytes.Equal(remoteData, server.content) {
		t.Fatalf("a origem remota não pode ser modificada: %v / %q", err, remoteData)
	}

	entries, err := os.ReadDir(filepath.Dir(destination))
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(destination) {
		t.Fatalf("não podem sobrar artefatos de publicação parcial: %v / %+v", err, entries)
	}

	temporarios, err := os.ReadDir(filepath.Join(base, "tmp"))
	if err != nil || len(temporarios) != 0 {
		t.Fatalf("a segunda operação não pode usar staging local: %v / %+v", err, temporarios)
	}
}

func prepareSFTPCollectionFiles(t *testing.T, base string) (logs, destination, file string, content []byte) {
	t.Helper()

	root := filepath.Join(base, "remoto")
	logs = filepath.Join(root, "logs")

	destination = filepath.Join(root, "publicacoes")
	for _, directory := range []string{logs, destination, filepath.Join(base, "home", ".ssh")} {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}

	content = []byte(
		"2026-11-18T10:00:00Z ERROR incidente antigo\n" +
			"2026-11-19T10:00:00Z ERROR incidente selecionado\n" +
			"2026-11-19T11:00:00Z INFO normal\n" +
			"2026-11-20T10:00:00Z ERROR incidente futuro\n",
	)

	file = filepath.Join(logs, "SystemOut.log")
	if err := os.WriteFile(file, content, 0600); err != nil {
		t.Fatal(err)
	}

	return logs, destination, file, content
}

func prepareSFTPCollectionKeys(t *testing.T, base string) (ssh.Signer, ssh.Signer, string) {
	t.Helper()

	_, hostPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	hostSigner, err := ssh.NewSignerFromKey(hostPrivate)
	if err != nil {
		t.Fatal(err)
	}

	_, userPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	userSigner, err := ssh.NewSignerFromKey(userPrivate)
	if err != nil {
		t.Fatal(err)
	}

	keyBlock, err := ssh.MarshalPrivateKey(userPrivate, "dex-pty-integration")
	if err != nil {
		t.Fatal(err)
	}

	keyFile := filepath.Join(base, "home", ".ssh", "coleta")
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(keyBlock), 0600); err != nil {
		t.Fatal(err)
	}

	return hostSigner, userSigner, keyFile
}

func acceptIntegrationSFTPConnections(t *testing.T, listener net.Listener, serverConfig *ssh.ServerConfig, mu *sync.Mutex, active map[net.Conn]struct{}, workers *sync.WaitGroup, acceptDone chan<- struct{}) {
	t.Helper()

	defer close(acceptDone)

	for {
		conn, err := listener.Accept()
		if err != nil {
			checkIntegrationSFTPShutdown(t, err)
			return
		}

		mu.Lock()
		active[conn] = struct{}{}
		mu.Unlock()

		workers.Add(1)
		go serveIntegrationSFTPConnection(t, conn, serverConfig, mu, active, workers)
	}
}

func serveIntegrationSFTPConnection(t *testing.T, raw net.Conn, serverConfig *ssh.ServerConfig, mu *sync.Mutex, active map[net.Conn]struct{}, workers *sync.WaitGroup) {
	t.Helper()

	defer workers.Done()
	defer func() {
		checkIntegrationSFTPShutdown(t, raw.Close())

		mu.Lock()
		delete(active, raw)
		mu.Unlock()
	}()

	if err := raw.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		// O encerramento concorrente do transporte impede continuar a sessão.
		if !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}

		return
	}

	server, channels, requests, err := ssh.NewServerConn(raw, serverConfig)
	if err != nil {
		return
	}

	defer func() { checkIntegrationSFTPShutdown(t, server.Close()) }()

	if err := raw.SetDeadline(time.Time{}); err != nil {
		// O encerramento concorrente do transporte impede continuar a sessão.
		if !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}

		return
	}

	serveIntegrationSFTPSessions(t, channels, requests)
}

func serveIntegrationSFTPSessions(t *testing.T, channels <-chan ssh.NewChannel, requests <-chan *ssh.Request) {
	t.Helper()

	var sessions sync.WaitGroup

	sessions.Add(1)
	go func() {
		defer sessions.Done()

		ssh.DiscardRequests(requests)
	}()

	for request := range channels {
		if request.ChannelType() != "session" {
			checkIntegrationSFTPShutdown(t, request.Reject(ssh.UnknownChannelType, "somente SFTP"))
			continue
		}

		channel, events, err := request.Accept()
		if err != nil {
			checkIntegrationSFTPShutdown(t, err)
			continue
		}

		sessions.Add(1)
		go serveIntegrationSFTPChannel(t, channel, events, &sessions)
	}

	sessions.Wait()
}

func serveIntegrationSFTPChannel(t *testing.T, channel ssh.Channel, events <-chan *ssh.Request, sessions *sync.WaitGroup) {
	t.Helper()

	defer sessions.Done()
	defer func() { checkIntegrationSFTPShutdown(t, channel.Close()) }()

	for event := range events {
		var subsystem struct{ Name string }
		if event.Type != "subsystem" || ssh.Unmarshal(event.Payload, &subsystem) != nil || subsystem.Name != "sftp" {
			if err := event.Reply(false, nil); err != nil {
				checkIntegrationSFTPShutdown(t, err)
				return
			}

			continue
		}

		if err := event.Reply(true, nil); err != nil {
			checkIntegrationSFTPShutdown(t, err)
			return
		}

		service, err := sftp.NewServer(channel)
		if err != nil {
			t.Error(err)
			return
		}

		checkIntegrationSFTPShutdown(t, service.Serve())
		checkIntegrationSFTPShutdown(t, service.Close())

		return
	}
}

func writeSFTPCollectionInventory(t *testing.T, base, logs, destination, keyFile string, sshPort int) string {
	t.Helper()

	org := filepath.Join(base, "orgs", "equipe")
	index := testfixture.WriteAt(t, org, "equipe", "app", "development", testfixture.Server{
		ID: "origem", Host: "127.0.0.1", Port: sshPort, Roots: []string{logs},
		AuthMethod: "ssh-key", User: "operador", KeyFile: keyFile,
	})
	appendFile := func(name, fragment string) {
		t.Helper()

		path := filepath.Join(org, name)

		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, append(raw, []byte(fragment)...), 0600); err != nil {
			t.Fatal(err)
		}
	}
	appendFile("resources.yaml", "  - id: destino\n    kind: host\n    spec: {hostname: 127.0.0.1}\n")
	appendFile("connections.yaml", fmt.Sprintf(
		"  - id: conn-destino\n    transport: sftp\n    target_ref: host/destino\n"+
			"    endpoint: {host: 127.0.0.1, port: %d}\n"+
			"    auth: {method: ssh-key, user: operador, key_file: %q}\n",
		sshPort, keyFile))

	raw, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	manifest := strings.Replace(string(raw), "logs.yaml]", "logs.yaml, transfers.yaml]", 1)
	if err := os.WriteFile(index, []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}

	transfer := fmt.Sprintf(`transfer_bindings:
  - id: coleta-sftp
    scope: {kind: context, context_ref: equipe/app/development}
    actions: [copy]
    source:
      resource_ref: host/origem
      connection_ref: conn-origem
      read_roots: [%q]
    destination:
      resource_ref: host/destino
      connection_ref: conn-destino
      publish_roots: [%q]
    settings: {mode: direct, max_batch_bytes: 1073741824, min_free_gib: 5}
`, logs, destination)
	if err := os.WriteFile(filepath.Join(org, "transfers.yaml"), []byte(transfer), 0600); err != nil {
		t.Fatal(err)
	}

	return index
}

// checkIntegrationSFTPShutdown diferencia encerramentos normais de falhas da fixture.
func checkIntegrationSFTPShutdown(t *testing.T, err error) {
	t.Helper()

	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
		t.Errorf("falha na fixture SFTP de integração: %v", err)
	}
}

func sftpCollectionArgs(destination string) []string {
	return []string{
		"logs", "get", "--project", "app", "--env", "development",
		"--since", "2026-11-19T00:00:00Z", "--until", "2026-11-20T00:00:00Z",
		"--mode", "events", "--search", "ERROR",
		"--output", "destino:" + destination,
	}
}
