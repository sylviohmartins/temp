package sshfs

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type negotiationResult struct {
	client *Client
	err    error
}

type meteredSFTPReader struct {
	sftpSession
	calls int
}

type sessionCloseFailure struct {
	sftpSession
	cause error
	calls int
}

// A sessão real permanece aberta e autenticada no loopback. Cada substituição
// reproduz apenas a resposta negativa relevante do subsistema SFTP.
type failingSFTPServer struct {
	sftpSession
	onLstat    func(string) (os.FileInfo, error)
	onRealPath func(string) (string, error)
	onMkdir    func(string) error
	onOpen     func(string) (*sftp.File, error)
	onOpenFile func(string, int) (*sftp.File, error)
}

// sftpLocal usa o servidor SFTP da mesma biblioteca empregada pelo cliente.
// Todos os arquivos de teste ficam em t.TempDir, sem acesso a servidores reais.
type sftpLocal struct {
	listener    net.Listener
	mu          sync.Mutex
	control     net.Conn
	done        chan struct{}
	signer      ssh.Signer
	allowedKey  ssh.PublicKey
	disableSFTP bool
	stallStage  string
	stalled     chan struct{}
	home        string
	logs        string
	dest        string
	content     []byte
}

func TestSFTPCopiesAuthorizedRootsFromOptions(t *testing.T) {
	// Cenário: PROV-SFTP-035 — Não amplia raízes SFTP por alteração posterior de configuração
	// Dado um cliente SFTP conectado com raízes autorizadas
	// Quando o slice de configuração for alterado após a conexão
	// Então deve manter as raízes originais e bloquear acesso externo

	server, options := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, options)

	options.Roots[0] = server.home // diretório acima das raízes originalmente autorizadas
	if _, err := client.List(context.Background(), server.home); err == nil {
		t.Fatal("alterar o slice de configuração após a conexão não pode ampliar acesso SFTP")
	}

	entries, err := client.List(context.Background(), server.logs)
	if err != nil || len(entries) == 0 {
		t.Fatalf("a raiz original deve continuar autorizada: %+v / %v", entries, err)
	}
}

func TestSSHChallengeAnswersPasswordPromptOnly(t *testing.T) {
	// Cenário: PROV-SFTP-036 — Responde somente desafios SSH de senha reconhecidos
	// Dado um mecanismo keyboard-interactive configurado com senha
	// Quando receber perguntas de autenticação esperadas e inesperadas
	// Então deve responder somente desafios de senha e não revelar segredo no erro

	testPassword := "senha-ficticia"
	challenge := passwordChallenge(testPassword)

	answers, err := challenge("usuario", "", []string{"(usuario@servidor) Password:"}, []bool{false})
	if err != nil || len(answers) != 1 || answers[0] != testPassword {
		t.Fatalf("desafio de senha deveria ser atendido sem expor a senha: %v", err)
	}

	// Servidores SSH podem enviar mensagens informativas sem perguntas.
	vazio, err := challenge("usuario", "Autenticando...", nil, nil)
	if err != nil || len(vazio) != 0 {
		t.Fatalf("desafio informativo sem perguntas deve ser aceito: %v", err)
	}

	for _, testCase := range []struct {
		name      string
		questions []string
		echoes    []bool
	}{
		// Cenário: Recusa desafio SSH que solicita código de verificação
		{"MFA", []string{"Verification code:"}, []bool{false}},
		// Cenário: Recusa desafio de senha com eco habilitado
		{"echo enabled", []string{"Password:"}, []bool{true}},
		// Cenário: Recusa desafio com múltiplas perguntas
		{"multiple prompts", []string{"Password:", "OTP:"}, []bool{false, false}},
		// Cenário: Recusa desafio com indicadores de eco incompatíveis
		{"mismatched lengths", []string{"Password:"}, nil},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := challenge("usuario", "", testCase.questions, testCase.echoes)
			if err == nil || result != nil {
				t.Fatalf("desafio inesperado deve ser recusado")
			}

			if strings.Contains(err.Error(), testPassword) {
				t.Fatal("erro não pode revelar a senha")
			}
		})
	}
}

func TestSSHKeyboardInteractiveAuthenticates(t *testing.T) {
	// Cenário: PROV-SFTP-037 — Autentica por keyboard-interactive em servidor SSH local
	// Dado um servidor SSH de teste com autenticação por desafio
	// Quando o cliente fornecer credenciais via keyboard-interactive
	// Então o servidor deve aceitar a sessão autenticada

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	hostSigner, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}

	const testPassword = "senha-para-teste"

	serverConfig := &ssh.ServerConfig{
		KeyboardInteractiveCallback: func(conn ssh.ConnMetadata, ask ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			// Reproduz a rodada informativa enviada por servidores SSH reais.
			vazio, err := ask(conn.User(), "Autenticação da sessão", nil, nil)
			if err != nil || len(vazio) != 0 {
				return nil, errors.New("desafio informativo rejeitado")
			}

			answers, err := ask(conn.User(), "", []string{"(usuario@servidor) Password:"}, []bool{false})
			if err != nil || len(answers) != 1 || answers[0] != testPassword {
				return nil, errors.New("senha rejeitada")
			}

			return &ssh.Permissions{}, nil
		},
	}
	serverConfig.AddHostKey(hostSigner)

	// Usa TCP exclusivamente no loopback: net.Pipe não possui buffer e pode
	// bloquear a negociação SSH quando as duas pontas escrevem ao mesmo tempo.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	serverResult := make(chan error, 1)
	finishSession := make(chan struct{})
	serverDone := make(chan struct{})

	defer func() {
		close(finishSession)
		checkSSHFixtureShutdown(t, listener.Close())
		<-serverDone
	}()

	go serveKeyboardInteractive(t, listener, serverConfig, serverResult, finishSession, serverDone)

	clienteRaw, err := net.DialTimeout("tcp", listener.Addr().String(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { checkSSHFixtureShutdown(t, clienteRaw.Close()) }()

	if err := clienteRaw.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}

	methods, _, err := authMethods(&Auth{Method: "password"}, testPassword)
	if err != nil {
		t.Fatal(err)
	}

	conn, _, _, clientErr := ssh.NewClientConn(clienteRaw, listener.Addr().String(), &ssh.ClientConfig{
		User:            "usuario",
		Auth:            methods,
		HostKeyCallback: ssh.FixedHostKey(hostSigner.PublicKey()),
		Timeout:         5 * time.Second,
	})
	if clientErr == nil {
		checkSSHFixtureShutdown(t, conn.Close())
	}

	serverError := <-serverResult
	if serverError != nil {
		t.Fatalf("servidor simulado rejeitou autenticação: %v", serverError)
	}

	if clientErr != nil {
		t.Fatalf("cliente não autenticou por keyboard-interactive: %v", clientErr)
	}
}

func TestSFTPCanceledRemovalPreservesPublishedFile(t *testing.T) {
	// Cenário: PROV-SFTP-038 — Preserva arquivo publicado após cancelamento da remoção
	// Dado um pacote remoto já publicado
	// Quando Remove for solicitado com contexto cancelado
	// Então deve preservar context.Canceled e manter os bytes do pacote

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	filename := filepath.Join(server.dest, "pacote-finalizado.zip")

	original := []byte("pacote publicado por outra operação")
	if err := os.WriteFile(filename, original, 0600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := client.Remove(ctx, filename)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("remoção cancelada deve preservar a causa do cancelamento: %v", err)
	}

	after, readErr := os.ReadFile(filename)
	if readErr != nil || !bytes.Equal(after, original) {
		t.Fatalf("cancelamento não pode excluir ou modificar publicação existente: %q / %v", after, readErr)
	}
}

func TestSFTPCleanupRemovesPartialAfterCancellation(t *testing.T) {
	// Cenário: PROV-SFTP-039 — Permite limpeza explícita de parcial após cancelar operação
	// Dado um arquivo parcial remoto e uma operação cancelada
	// Quando uma limpeza independente e autorizada for executada
	// Então deve remover somente o parcial sem continuar a operação cancelada

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	filename := filepath.Join(server.dest, "pacote-incompleto.part")
	if err := os.WriteFile(filename, []byte("transmissão incompleta"), 0600); err != nil {
		t.Fatal(err)
	}

	operation, cancel := context.WithCancel(context.Background())
	cancel()

	if err := client.Remove(operation, filename); !errors.Is(err, context.Canceled) {
		t.Fatalf("a operação cancelada não pode continuar excluindo arquivos: %v", err)
	}

	if err := client.Remove(context.Background(), filename); err != nil {
		t.Fatalf("limpeza explícita, com contexto independente, deve eliminar o artefato parcial: %v", err)
	}

	if _, err := os.Lstat(filename); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("arquivo parcial deve ser removido exclusivamente pela etapa de limpeza: %v", err)
	}
}

func TestSFTPCleanupRejectsOutsideRoot(t *testing.T) {
	// Cenário: PROV-SFTP-040 — Não permite limpeza SFTP fora da raiz autorizada
	// Dado um arquivo remoto externo à raiz de publicação
	// Quando Remove tentar excluí-lo com contexto válido
	// Então deve recusar a operação e preservar o arquivo externo

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	filename := filepath.Join(server.home, "segredo-de-outro-projeto.txt")

	original := []byte("conteúdo protegido")
	if err := os.WriteFile(filename, original, 0600); err != nil {
		t.Fatal(err)
	}

	if err := client.Remove(context.Background(), filename); err == nil {
		t.Fatal("limpeza com contexto válido continua sujeita à raiz autorizada")
	}

	after, err := os.ReadFile(filename)
	if err != nil || !bytes.Equal(after, original) {
		t.Fatalf("limpeza não pode alterar dados externos à raiz: %q / %v", after, err)
	}
}

func TestSFTPListChecksCancellationBeforeQuery(t *testing.T) {
	// Cenário: PROV-SFTP-041 — Não consulta servidor para listagem SFTP cancelada
	// Dado um contexto cancelado antes da consulta de diretório
	// Quando List for chamado
	// Então deve preservar context.Canceled sem realizar I/O

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	called := false
	client := &Client{
		roots: []string{"/logs"},
		sftp: &failingSFTPServer{onLstat: func(string) (os.FileInfo, error) {
			called = true
			return nil, errors.New("não deveria consultar rede")
		}},
	}

	entries, err := client.List(ctx, "/logs")
	if !errors.Is(err, context.Canceled) || called || entries != nil {
		t.Fatalf("List deve falhar antes do I/O quando cancelado: %v / consultou=%t", err, called)
	}
}

func TestSFTPListCancellationAfterResolveSkipsQuery(t *testing.T) {
	// Cenário: PROV-SFTP-042 — Interrompe listagem após cancelamento na resolução canônica
	// Dado um contexto cancelado durante a resolução do caminho SFTP
	// Quando List tentar consultar a pasta
	// Então não deve executar ReadDir e deve retornar context.Canceled

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fault := cancelDuringRealPath(t, client, server.logs, cancel)
	spy := &meteredSFTPReader{sftpSession: fault}
	client.sftp = spy

	entries, err := client.List(ctx, server.logs)
	if !errors.Is(err, context.Canceled) || entries != nil || spy.calls != 0 {
		t.Fatalf("cancelamento durante RealPath deve impedir ReadDirContext: %v / chamadas=%d", err, spy.calls)
	}
}

func TestSFTPOpenCancellationAfterResolveSkipsOpen(t *testing.T) {
	// Cenário: PROV-SFTP-043 — Não abre arquivo SFTP após cancelar a resolução
	// Dado um cancelamento durante validação canônica do arquivo
	// Quando Open tentar ler o log
	// Então deve preservar context.Canceled sem abrir a origem

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	target := filepath.Join(server.logs, "SystemOut.log")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fault := cancelDuringRealPath(t, client, target, cancel)
	opened := false
	fault.onOpen = func(string) (*sftp.File, error) {
		opened = true
		return nil, errors.New("não deveria abrir arquivo")
	}

	reader, err := client.Open(ctx, target, 0)
	if reader != nil || !errors.Is(err, context.Canceled) || opened {
		t.Fatalf("Open cancelado na verificação canônica não pode abrir origem: %v / abriu=%t", err, opened)
	}
}

func TestSFTPOpenCreateCancellationSkipsPublication(t *testing.T) {
	// Cenário: PROV-SFTP-044 — Não publica SFTP quando caminho é cancelado na resolução
	// Dado um contexto cancelado durante a resolução do destino
	// Quando OpenCreate tentar iniciar a publicação
	// Então deve rejeitar a criação sem arquivo parcial

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cancelDuringRealPath(t, client, server.dest, cancel)
	target := filepath.Join(server.dest, "cancelado.part")

	writer, err := client.OpenCreate(ctx, target)
	if writer != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento durante RealPath deve impedir publicação: %v", err)
	}

	if _, statErr := os.Lstat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("OpenCreate cancelado não pode criar parcial: %v", statErr)
	}
}

func TestSFTPOpenCreateCancellationAfterLstatSkipsCreate(t *testing.T) {
	// Cenário: PROV-SFTP-045 — Interrompe publicação SFTP após Lstat cancelado
	// Dado um cancelamento ocorrido depois da verificação do destino
	// Quando OpenCreate tentar criar o arquivo exclusivo
	// Então não deve gravar destino e deve retornar context.Canceled

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	target := filepath.Join(server.dest, "cancelado-depois-do-lstat.part")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	original := client.sftp
	fault := &failingSFTPServer{sftpSession: original}
	fault.onLstat = func(p string) (os.FileInfo, error) {
		info, err := original.Lstat(p)
		if p == target {
			cancel()
		}

		return info, err
	}
	client.sftp = fault

	writer, err := client.OpenCreate(ctx, target)
	if writer != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento depois de Lstat não deve prosseguir com O_EXCL: %v", err)
	}

	if _, statErr := os.Lstat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("destino não pode existir após cancelamento: %v", statErr)
	}
}

func TestSFTPRemoveCancellationPreservesDestination(t *testing.T) {
	// Cenário: PROV-SFTP-046 — Preserva destino quando remoção SFTP é cancelada
	// Dado um pacote remoto existente e cancelamento durante RealPath
	// Quando Remove tentar continuar
	// Então deve preservar os bytes do pacote e retornar context.Canceled

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	target := filepath.Join(server.dest, "pacote-pronto.zip")

	content := []byte("coleta anterior")
	if err := os.WriteFile(target, content, 0600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cancelDuringRealPath(t, client, server.dest, cancel)

	err := client.Remove(ctx, target)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("remoção cancelada após RealPath deve ser rejeitada: %v", err)
	}

	actual, readErr := os.ReadFile(target)
	if readErr != nil || !bytes.Equal(actual, content) {
		t.Fatalf("cancelamento não pode remover uma publicação existente: %q / %v", actual, readErr)
	}
}

func TestSFTPMkdirAllCancellationReturnsError(t *testing.T) {
	// Cenário: PROV-SFTP-047 — Não declara criação de pasta SFTP após cancelamento
	// Dado um cancelamento durante resolução da pasta de destino
	// Quando MkdirAll tentar concluir
	// Então deve retornar context.Canceled em vez de sucesso

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cancelDuringRealPath(t, client, server.dest, cancel)

	err := client.MkdirAll(ctx, server.dest)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("MkdirAll deve informar cancelamento mesmo quando destino é a raiz: %v", err)
	}
}

func TestSFTPClosePropagatesTransportFailure(t *testing.T) {
	// Cenário: PROV-SFTP-048 — Propaga falha ao encerrar transporte SFTP
	// Dada uma sessão cujo fechamento remoto apresenta erro
	// Quando o cliente for encerrado
	// Então deve preservar a falha e finalizar o transporte

	_, source := startSFTPLocal(t, true)
	cause := errors.New("servidor SFTP recusou o fechamento")
	client := connectLocalSFTPWithCloseError(t, source, cause)
	fault := &sessionCloseFailure{sftpSession: client.sftp, cause: cause}
	client.sftp = fault

	err := client.Close()
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), "encerrar SFTP") || fault.calls != 1 {
		t.Fatalf("erro de fechamento SFTP deve chegar ao consumidor sem impedir SSH: %v / chamadas=%d", err, fault.calls)
	}

	done := make(chan error, 1)
	go func() { done <- client.ssh.Wait() }()

	select {
	case err := <-done:
		checkSSHFixtureShutdown(t, err)
		// O fechamento do transporte não depende do sucesso do Close SFTP.
	case <-time.After(5 * time.Second):
		t.Fatal("transporte SSH deve encerrar mesmo quando SFTP retorna erro")
	}
}

func TestSFTPCloseReturnsSameErrorOnRepeat(t *testing.T) {
	// Cenário: PROV-SFTP-049 — Não repete encerramento SFTP após falha
	// Dado um cliente cujo primeiro Close retorna erro
	// Quando Close for chamado novamente
	// Então deve preservar a causa original sem repetir limpeza

	_, source := startSFTPLocal(t, true)
	cause := errors.New("falha SFTP ao encerrar")
	client := connectLocalSFTPWithCloseError(t, source, cause)
	fault := &sessionCloseFailure{sftpSession: client.sftp, cause: cause}
	client.sftp = fault

	first := client.Close()

	second := client.Close()
	if !errors.Is(first, cause) || second != first || fault.calls != 1 {
		t.Fatalf("Close repetido deve retornar a mesma causa sem novo fechamento: inicial=%v, repetido=%v, chamadas=%d", first, second, fault.calls)
	}
}

func TestSFTPConcurrentCloseCleansUpOnce(t *testing.T) {
	// Cenário: PROV-SFTP-005 — Fecha sessão SFTP uma única vez sob concorrência
	// Dada uma sessão SFTP com erro controlado ao encerrar
	// Quando doze chamadas concorrentes solicitarem o fechamento
	// Então todas devem preservar a mesma causa de erro
	// E o fechamento da sessão subjacente deve ocorrer uma única vez

	_, source := startSFTPLocal(t, true)
	cause := errors.New("falha de fechamento controlada")
	client := connectLocalSFTPWithCloseError(t, source, cause)
	fault := &sessionCloseFailure{sftpSession: client.sftp, cause: cause}
	client.sftp = fault

	const workers = 12

	var wg sync.WaitGroup

	errorsReturned := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			errorsReturned <- client.Close()
		}()
	}

	wg.Wait()
	close(errorsReturned)

	for err := range errorsReturned {
		if !errors.Is(err, cause) {
			t.Fatalf("chamadas concorrentes devem preservar a causa original: %v", err)
		}
	}

	if fault.calls != 1 {
		t.Fatalf("Close concorrente não pode encerrar sessão mais de uma vez: %d", fault.calls)
	}
}

func TestSFTPRejectsInconsistentCanonicalPaths(t *testing.T) {
	// Cenário: PROV-SFTP-051 — Recusa respostas canônicas inconsistentes do servidor
	// Dado um servidor SFTP que devolve caminho canônico incompatível
	// Quando o cliente resolver um caminho autorizado
	// Então deve rejeitar a resposta sem ampliar o acesso

	for _, scenario := range []string{
		// Cenário: Propaga falha ao resolver caminho canônico do arquivo
		"falha ao resolver arquivo",
		// Cenário: Propaga falha ao resolver caminho canônico da raiz
		"falha ao resolver raiz",
		// Cenário: Recusa caminho canônico fora da raiz autorizada
		"resolucao fora da raiz",
	} {
		t.Run(scenario, func(t *testing.T) {
			server, src := startSFTPLocal(t, true)
			client := connectLocalSFTP(t, src)
			target := filepath.Join(server.logs, "SystemOut.log")
			original := client.sftp
			fault := &failingSFTPServer{sftpSession: original}
			cause := errors.New("servidor SFTP recusou resolução canônica")

			configureCanonicalFault(fault, original, scenario, target, server.logs, cause)

			client.sftp = fault

			err := client.canonicalAllowed(target)
			assertCanonicalFault(t, scenario, cause, err)
		})
	}
}

func TestSFTPReadRejectsChangedSourceAfterLstat(t *testing.T) {
	// Cenário: PROV-SFTP-052 — Recusa origem alterada entre verificação e abertura
	// Dado um arquivo remoto que muda durante a inspeção SFTP
	// Quando Open tentar entregar o stream
	// Então deve impedir leitura de origem instável

	for _, stage := range []string{
		// Cenário: Recusa origem cuja nova inspeção de metadados falha
		"lstat depois da verificacao",
		// Cenário: Propaga falha de abertura sem entregar leitor
		"open negado",
	} {
		t.Run(stage, func(t *testing.T) {
			server, src := startSFTPLocal(t, true)
			client := connectLocalSFTP(t, src)
			target := filepath.Join(server.logs, "SystemOut.log")
			original := client.sftp
			fault := &failingSFTPServer{sftpSession: original}
			cause := errors.New("arquivo rotacionado entre as operações SFTP")
			calls := 0

			configureReadFault(t, fault, original, stage, target, cause, &calls)

			client.sftp = fault

			reader, err := client.Open(context.Background(), target, 0)
			assertChangedSource(t, reader, err, cause, calls)
		})
	}
}

func TestSFTPMkdirAllPropagatesProtocolErrors(t *testing.T) {
	// Cenário: PROV-SFTP-053 — Propaga falhas SFTP na criação de pastas
	// Dado um servidor que falha em Mkdir, Lstat ou RealPath
	// Quando MkdirAll construir os diretórios
	// Então deve preservar a causa do protocolo

	for _, stage := range []string{
		// Cenário: Propaga falha de inspeção antes de criar diretório
		"lstat inicial",
		// Cenário: Propaga recusa do servidor ao criar diretório
		"mkdir negado",
		// Cenário: Propaga falha de inspeção após criar diretório
		"lstat depois do mkdir",
		// Cenário: Propaga falha de resolução canônica após criar diretório
		"realpath depois do mkdir",
	} {
		t.Run(stage, func(t *testing.T) {
			server, src := startSFTPLocal(t, true)
			client := connectLocalSFTP(t, src)
			target := filepath.Join(server.dest, "arquivo-temporario")
			cause := errors.New("falha induzida no subsistema SFTP")
			original := client.sftp
			fault := &failingSFTPServer{sftpSession: original}
			calls := 0

			configureMkdirFault(fault, original, stage, target, cause, &calls)

			client.sftp = fault

			err := client.MkdirAll(context.Background(), target)
			if !errors.Is(err, cause) {
				t.Fatalf("falha SFTP na etapa %s não pode ser ignorada: %v", stage, err)
			}
		})
	}
}

func TestSFTPPublishRejectsExclusiveOpenFailure(t *testing.T) {
	// Cenário: PROV-SFTP-054 — Não deixa arquivo após falha na criação exclusiva SFTP
	// Dado um destino cuja abertura O_EXCL é recusada pelo servidor
	// Quando OpenCreate tentar publicar
	// Então deve preservar o erro sem criar arquivo remoto

	server, src := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, src)
	target := filepath.Join(server.dest, "resultado.zip")
	cause := errors.New("servidor SFTP recusou criação O_EXCL")
	original := client.sftp
	fault := &failingSFTPServer{sftpSession: original}
	fault.onOpenFile = func(p string, flags int) (*sftp.File, error) {
		if p != target || flags != os.O_WRONLY|os.O_CREATE|os.O_EXCL {
			t.Fatalf("a criação deve ser exclusiva para o destino autorizado: %s / %d", p, flags)
		}

		return nil, cause
	}
	client.sftp = fault

	writer, err := client.OpenCreate(context.Background(), target)
	if writer != nil {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	}

	if writer != nil || !errors.Is(err, cause) {
		t.Fatalf("criação recusada não pode apresentar sucesso ou publicar parcial: %v", err)
	}

	if _, statErr := os.Stat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("erro do servidor não pode criar arquivo destino: %v", statErr)
	}
}

func TestSSHAuthRejectsUnavailableHome(t *testing.T) {
	// Cenário: PROV-SFTP-055 — Não infere known_hosts sem diretório HOME
	// Dado um processo sem HOME conhecido
	// Quando a autenticação SSH tentar identificar o host
	// Então deve recusar configuração que dependeria de outro usuário

	t.Setenv("HOME", "")

	src := Options{
		Address: "127.0.0.1",
		Auth:    &Auth{Method: "password", User: "operador"},
	}

	client, err := Connect(context.Background(), src, "senha-local")
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || client != nil {
		t.Fatalf("sem HOME não pode usar known_hosts de outro operador: %v", err)
	}
}

func TestSSHRelativeKeyRequiresHome(t *testing.T) {
	// Cenário: PROV-SFTP-056 — Não resolve chave SSH relativa sem HOME
	// Dado um arquivo de chave privada com prefixo de usuário e HOME ausente
	// Quando os métodos de autenticação forem construídos
	// Então deve rejeitar o caminho sem carregar chave

	t.Setenv("HOME", "")

	methods, closer, err := authMethods(&Auth{
		Method: "ssh-key", Key: "~/chaves/id_ed25519",
	}, "")
	if err == nil || len(methods) != 0 || closer != nil {
		t.Fatalf("sem HOME não se pode inferir caminho de chave privada: métodos=%d / %v", len(methods), err)
	}
}

func TestSFTPRejectsOperationsAfterClose(t *testing.T) {
	// Cenário: PROV-SFTP-057 — Recusa operações em sessão SFTP encerrada
	// Dado um cliente SFTP cujo transporte já foi fechado
	// Quando listar, ler, criar ou remover arquivos
	// Então deve rejeitar as operações na sessão encerrada

	server, source := startSFTPLocal(t, true)

	client := connectLocalSFTP(t, source)
	if err := client.Close(); err != nil {
		t.Fatalf("encerramento SSH/SFTP deve concluir: %v", err)
	}

	filename := filepath.Join(server.logs, "SystemOut.log")

	target := filepath.Join(server.dest, "nao-criado.log")
	if _, err := client.List(context.Background(), server.logs); err == nil {
		t.Fatal("sessão encerrada não pode listar diretórios")
	}

	if _, err := client.Open(context.Background(), filename, 0); err == nil {
		t.Fatal("sessão encerrada não pode reabrir logs")
	}

	if err := client.MkdirAll(context.Background(), filepath.Join(server.dest, "diretorio")); err == nil {
		t.Fatal("sessão encerrada não pode criar diretórios")
	}

	if w, err := client.OpenCreate(context.Background(), target); err == nil {
		if w != nil {
			if err := w.Close(); err != nil {
				t.Error(err)
			}
		}

		t.Fatal("sessão encerrada não pode publicar arquivos")
	}

	if err := client.Remove(context.Background(), target); err == nil {
		t.Fatal("sessão encerrada não pode remover arquivos")
	}

	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("comandos após encerramento não podem modificar disco do servidor: %v", err)
	}
}

func TestSFTPRejectsSymlinkParent(t *testing.T) {
	// Cenário: PROV-SFTP-058 — Não atravessa diretório pai simbólico em SFTP
	// Dado um caminho com diretório pai apontando para arquivo externo
	// Quando abrir ou remover arquivo pelo caminho simbólico
	// Então deve recusar acesso e preservar conteúdo externo

	server, source := startSFTPLocal(t, true)

	secret := filepath.Join(server.home, "arquivo-de-outra-aplicacao.log")
	if err := os.WriteFile(secret, []byte("conteúdo fora da raiz"), 0600); err != nil {
		t.Fatal(err)
	}

	parent := filepath.Join(server.dest, "servico")
	if err := os.Symlink(server.home, parent); err != nil {
		t.Skipf("links simbólicos indisponíveis: %v", err)
	}

	client := connectLocalSFTP(t, source)
	if w, err := client.OpenCreate(context.Background(), filepath.Join(parent, "novo.log")); err == nil {
		if w != nil {
			if err := w.Close(); err != nil {
				t.Error(err)
			}
		}

		t.Fatal("abertura de arquivo com diretório pai simbólico não pode ser permitida")
	}

	if err := client.Remove(context.Background(), filepath.Join(parent, "novo.log")); err == nil {
		t.Fatal("remoção em diretório pai simbólico não pode ser permitida")
	}

	if data, err := os.ReadFile(secret); err != nil || string(data) != "conteúdo fora da raiz" {
		t.Fatalf("conteúdo externo deve permanecer imutável: %q / %v", data, err)
	}
}

func TestSFTPRequiresAuthorizedRoots(t *testing.T) {
	// Cenário: PROV-SFTP-059 — Exige raízes de acesso antes de operações SFTP
	// Dado um cliente sem allowlist de raízes configuradas
	// Quando listar, ler ou criar pastas
	// Então deve recusar as operações sem escopo declarado

	server, source := startSFTPLocal(t, true)
	source.Roots = nil

	client := connectLocalSFTP(t, source)
	if _, err := client.List(context.Background(), server.logs); err == nil {
		t.Fatal("cliente sem allowlist de raízes não pode listar logs")
	}

	if _, err := client.Open(context.Background(), filepath.Join(server.logs, "SystemOut.log"), 0); err == nil {
		t.Fatal("cliente sem raízes não pode ler logs")
	}

	if err := client.MkdirAll(context.Background(), filepath.Join(server.dest, "nova")); err == nil {
		t.Fatal("cliente sem raízes não pode criar pasta")
	}
}

// Uma identidade SSH carregada no agente local deve autenticar uma sessão
// SFTP real, sem senha explícita e sem acessar servidores externos.
func TestSFTPAgentAuthReadsLocalServerLog(t *testing.T) {
	// Cenário: PROV-SFTP-060 — Autentica com agente SSH e lê log autorizado
	// Dado um agente com chave válida e servidor SFTP local
	// Quando o cliente autenticar e consultar o arquivo
	// Então deve devolver os bytes íntegros da origem autorizada

	publicKey := testLocalSSHAgent(t, true)
	if publicKey == nil {
		t.Fatal("o agente local precisa disponibilizar uma identidade")
	}

	server, source := startSFTPLocalWithKey(t, true, publicKey)
	source.Auth.Method = "ssh-agent"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := Connect(ctx, source, "")
	if err != nil {
		t.Fatalf("agente com identidade aceita deve autenticar no servidor local: %v", err)
	}

	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()

	reader, err := client.Open(ctx, filepath.Join(server.logs, "SystemOut.log"), 0)
	if err != nil {
		t.Fatalf("autenticação pelo agente deve permitir consultar logs autorizados: %v", err)
	}

	data, readErr := io.ReadAll(reader)

	closeErr := reader.Close()
	if readErr != nil || closeErr != nil || !bytes.Equal(data, server.content) {
		t.Fatalf("conteúdo retornado pelo agente SSH/SFTP deve ser íntegro: %q / %v / %v", data, readErr, closeErr)
	}
}

// Depois da autenticação, cancelar a operação deve encerrar também a conexão
// SSH de transporte, evitando sessões SFTP remanescentes no servidor.
func TestSFTPCancellationClosesAuthenticatedSession(t *testing.T) {
	// Cenário: PROV-SFTP-061 — Cancela sessão SFTP autenticada e impede reutilização
	// Dado um cliente SSH já autenticado e capaz de ler logs
	// Quando o contexto de sessão for cancelado
	// Então deve encerrar o transporte e impedir novas listagens

	server, source := startSFTPLocal(t, true)
	ctx, cancel := context.WithCancel(context.Background())

	client, err := Connect(ctx, source, "senha-ficticia")
	if err != nil {
		cancel()
		t.Fatalf("fixture SSH deve autenticar antes de exercitar o cancelamento: %v", err)
	}

	t.Cleanup(func() {
		cancel()
		checkSSHFixtureShutdown(t, client.Close())
	})

	original := filepath.Join(server.logs, "SystemOut.log")

	reader, err := client.Open(context.Background(), original, 0)
	if err != nil {
		t.Fatalf("sessão inicial deve conseguir ler um arquivo permitido: %v", err)
	}

	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- client.ssh.Wait() }()

	cancel()

	select {
	case err := <-done:
		checkSSHFixtureShutdown(t, err)
		// A conexão saiu do ar após o contexto ser cancelado.
	case <-time.After(5 * time.Second):
		t.Fatal("o contexto cancelado deve encerrar a sessão SSH autenticada")
	}

	entries, err := client.List(context.Background(), server.logs)
	if err == nil || len(entries) != 0 {
		t.Fatalf("a sessão SSH encerrada não pode oferecer nova listagem: %+v / %v", entries, err)
	}

	if errors.Is(err, context.Canceled) {
		t.Fatalf("a nova operação usa contexto independente: a falha deve vir da sessão fechada: %v", err)
	}
}

func TestSFTPListsAndReadsLocalServerFiles(t *testing.T) {
	// Cenário: PROV-SFTP-062 — Lista e lê arquivo real por SFTP preservando bytes
	// Dado um servidor SFTP local com log conhecido
	// Quando o cliente listar a raiz e ler por offset
	// Então deve preservar metadados e bytes do trecho retornado

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	entries, err := client.List(context.Background(), server.logs)
	if err != nil {
		t.Fatalf("a listagem SFTP deveria funcionar: %v", err)
	}

	if len(entries) != 1 || entries[0].Name != "SystemOut.log" ||
		entries[0].Size != int64(len(server.content)) || entries[0].Directory || entries[0].Link {
		t.Fatalf("metadados SFTP inesperados: %+v", entries)
	}

	for _, offset := range []int64{0, 5} {
		reader, err := client.Open(context.Background(), filepath.Join(server.logs, "SystemOut.log"), offset)
		if err != nil {
			t.Fatalf("a leitura SFTP deve aceitar offset %d: %v", offset, err)
		}

		data, readErr := io.ReadAll(reader)

		closeErr := reader.Close()
		if readErr != nil || closeErr != nil {
			t.Fatalf("falha lendo ou fechando arquivo SFTP: %v / %v", readErr, closeErr)
		}

		if !bytes.Equal(data, server.content[offset:]) {
			t.Fatalf("conteúdo SFTP alterado na leitura com offset %d: %q", offset, data)
		}
	}
}

func TestSFTPRejectsInvalidPasswordWithoutExposure(t *testing.T) {
	// Cenário: PROV-SFTP-063 — Recusa senha SSH incorreta sem exposição
	// Dado um host SSH conhecido e senha inválida
	// Quando a autenticação for solicitada
	// Então deve rejeitar o login sem revelar a credencial no erro

	_, source := startSFTPLocal(t, true)

	const password = "senha-errada-de-teste"

	client, err := Connect(context.Background(), source, password)
	if client != nil || err == nil {
		if client != nil {
			if err := client.Close(); err != nil {
				t.Error(err)
			}
		}

		t.Fatalf("credencial incorreta deve impedir autenticação SSH: %v", err)
	}

	if strings.Contains(err.Error(), password) {
		t.Fatal("mensagem de autenticação não pode expor senha")
	}
}

func TestSFTPBlocksAccessOutsideRootsViaSymlink(t *testing.T) {
	// Cenário: PROV-SFTP-007 — Bloqueia leitura externa e travessia por link simbólico
	// Dada uma raiz SFTP autorizada e um link para conteúdo externo
	// Quando a listagem pelo link e a leitura fora da raiz forem solicitadas
	// Então as duas operações devem ser recusadas
	// E o arquivo externo deve permanecer intacto

	server, source := startSFTPLocal(t, true)

	external := filepath.Join(server.home, "segredo.log")
	if err := os.WriteFile(external, []byte("conteúdo protegido"), 0600); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(server.logs, "atalho")
	if err := os.Symlink(server.home, link); err != nil {
		t.Skipf("links simbólicos indisponíveis: %v", err)
	}

	client := connectLocalSFTP(t, source)
	if _, err := client.List(context.Background(), link); err == nil || !strings.Contains(err.Error(), "componente simbólico") {
		t.Fatalf("listagem através de link deve ser negada pela verificação do caminho: %v", err)
	}

	if _, err := client.Open(context.Background(), external, 0); err == nil {
		t.Fatal("leitura fora das raízes deve ser negada")
	}

	if data, err := os.ReadFile(external); err != nil || string(data) != "conteúdo protegido" {
		t.Fatalf("origem fora das raízes deve permanecer intacta: %q / %v", data, err)
	}
}

func TestSFTPOpenCreateRejectsOverwrite(t *testing.T) {
	// Cenário: PROV-SFTP-064 — Publica arquivo SFTP exclusivamente sem sobrescrita
	// Dado um destino autorizado e um nome de arquivo livre
	// Quando OpenCreate publicar pela primeira vez e tentar repetir
	// Então deve preservar a primeira publicação e rejeitar a segunda

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	path := filepath.Join(server.dest, "arquivos", "novo.log")
	if err := client.MkdirAll(context.Background(), filepath.Dir(path)); err != nil {
		t.Fatalf("a pasta de publicação autorizada deveria ser criada: %v", err)
	}

	writer, err := client.OpenCreate(context.Background(), path)
	if err != nil {
		t.Fatalf("a primeira publicação deve funcionar: %v", err)
	}

	if _, err := writer.Write([]byte("evento selecionado\n")); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	assertOverwriteRejected(t, client, path)

	data, err := os.ReadFile(path)
	if err != nil || string(data) != "evento selecionado\n" {
		t.Fatalf("publicação anterior não pode ser modificada: %q / %v", data, err)
	}

	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("arquivo publicado deve ser privado (0600): %v / %v", info, err)
	}

	if err := client.Remove(context.Background(), path); err != nil {
		t.Fatalf("limpeza de artefato autorizado deveria funcionar: %v", err)
	}

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a limpeza deve remover somente o arquivo indicado: %v", err)
	}
}

func TestSFTPRejectsChangedHostKey(t *testing.T) {
	// Cenário: PROV-SFTP-006 — Recusa chave SSH divergente do servidor conhecido
	// Dado um servidor SSH local cuja chave não corresponde ao registro conhecido
	// Quando a conexão autenticada for solicitada
	// Então deve recusar a sessão e não retornar cliente utilizável

	server, source := startSFTPLocal(t, true)

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	anotherHostKey, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}

	address := net.JoinHostPort(source.Address, strconv.Itoa(source.Port))

	known := knownhosts.Line([]string{knownhosts.Normalize(address)}, anotherHostKey.PublicKey()) + "\n"
	if err := os.WriteFile(filepath.Join(server.home, ".ssh", "known_hosts"), []byte(known), 0600); err != nil {
		t.Fatal(err)
	}

	client, err := Connect(context.Background(), source, "senha-ficticia")
	if client != nil || err == nil {
		if client != nil {
			if err := client.Close(); err != nil {
				t.Error(err)
			}
		}

		t.Fatalf("uma chave de servidor alterada não pode ser aceita: %v", err)
	}
}

func TestSFTPPublishRejectsSymlinkDirectory(t *testing.T) {
	// Cenário: PROV-SFTP-065 — Recusa publicação através de diretório simbólico
	// Dado um diretório de destino SFTP que aponta para caminho externo
	// Quando a criação de pasta for solicitada
	// Então deve bloquear a saída da raiz e não criar artefato externo

	server, source := startSFTPLocal(t, true)

	link := filepath.Join(server.dest, "atalho")
	if err := os.Symlink(server.home, link); err != nil {
		t.Skipf("links simbólicos indisponíveis: %v", err)
	}

	client := connectLocalSFTP(t, source)
	if err := client.MkdirAll(context.Background(), filepath.Join(link, "novo")); err == nil {
		t.Fatal("o provider não pode criar diretórios através de links simbólicos")
	}

	if _, err := os.Stat(filepath.Join(server.home, "novo")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a recusa não pode criar pasta fora do destino: %v", err)
	}
}

func TestSFTPCancellationSkipsDestinationCreation(t *testing.T) {
	// Cenário: PROV-SFTP-066 — Não cria destino SFTP depois do cancelamento
	// Dado um cliente SFTP com contexto cancelado
	// Quando abrir origem ou criar destino
	// Então deve retornar context.Canceled sem produzir arquivo

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	target := filepath.Join(server.dest, "cancelado.log")
	if _, err := client.Open(ctx, filepath.Join(server.logs, "SystemOut.log"), 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("leitura cancelada deve retornar context.Canceled: %v", err)
	}

	if _, err := client.OpenCreate(ctx, target); !errors.Is(err, context.Canceled) {
		t.Fatalf("publicação cancelada deve retornar context.Canceled: %v", err)
	}

	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("um cancelamento não pode criar arquivo parcial: %v", err)
	}
}

// A conexão SSH pode autenticar com sucesso sem que o servidor disponibilize
// o subsistema SFTP. O Dex não pode declarar a origem como conectada nesse caso.
func TestSSHRejectsMissingSFTPSubsystem(t *testing.T) {
	// Cenário: PROV-SFTP-067 — Recusa SSH autenticado sem subsistema SFTP
	// Dado um servidor SSH que autentica mas não oferece subsistema SFTP
	// Quando o provider tentar montar o cliente
	// Então deve retornar erro sem cliente utilizável

	_, source := startSFTPLocalWithOptions(t, true, nil, true)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := Connect(ctx, source, "senha-ficticia")
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if client != nil || err == nil || !strings.Contains(err.Error(), "servidor não possui subsistema SFTP funcional") {
		t.Fatalf("SSH autenticado sem subsistema SFTP não pode produzir cliente utilizável: %v", err)
	}
}

// Port=0 deve selecionar a porta padrão do SSH, mas um contexto cancelado
// não pode iniciar handshake nem contornar a validação de host conhecida.
func TestSFTPRejectsUnauthorizedLocalUser(t *testing.T) {
	// Cenário: PROV-SFTP-017 — Recusa identidade local não autorizada pelo servidor
	// Dado um perfil sem usuário e uma identidade local diferente da autorizada
	// Quando a negociação SSH usar essa identidade
	// Então deve recusar a conexão sem disponibilizar cliente nem expor a senha

	_, source := startSFTPLocal(t, true)
	source.Auth.User = ""

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	const password = "senha-ficticia"

	calls := 0

	client, err := connect(ctx, source, password, func() (*user.User, error) {
		calls++
		return &user.User{Username: "unauthorized-local-user"}, nil
	})
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if client != nil || err == nil || calls != 1 ||
		!strings.Contains(err.Error(), "falha no handshake SSH") ||
		!strings.Contains(err.Error(), "unable to authenticate") {
		t.Fatalf("unauthorized local identity must fail authentication: %v / %v / lookups=%d", client, err, calls)
	}

	if strings.Contains(err.Error(), password) {
		t.Fatal("authentication failure must not disclose the password")
	}
}

func TestSSHPasswordOffersCompatibleAuthMethods(t *testing.T) {
	// Cenário: Oferece métodos de autenticação SSH compatíveis com senha
	methods, closer, err := authMethods(&Auth{Method: "password"}, "senha-ficticia")
	if err != nil || closer != nil || len(methods) != 2 {
		t.Fatalf("esperados password e keyboard-interactive: métodos=%d, erro=%v", len(methods), err)
	}

	if _, _, err := authMethods(&Auth{Method: "password"}, ""); err == nil {
		t.Fatal("não deve iniciar autenticação sem senha")
	}
}

func TestSFTPOpenCancellationAfterLstatSkipsOpen(t *testing.T) {
	// Cenário: Evita abrir arquivo SFTP quando há cancelamento após inspeção
	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	target := filepath.Join(server.logs, "SystemOut.log")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	original := client.sftp
	fault := &failingSFTPServer{sftpSession: original}
	calls := 0
	fault.onLstat = func(p string) (os.FileInfo, error) {
		info, err := original.Lstat(p)
		if p == target {
			calls++
			if calls == 2 {
				cancel()
			}
		}

		return info, err
	}
	opened := false
	fault.onOpen = func(string) (*sftp.File, error) {
		opened = true
		return nil, errors.New("não deveria abrir arquivo")
	}
	client.sftp = fault

	reader, err := client.Open(ctx, target, 0)
	if reader != nil || !errors.Is(err, context.Canceled) || opened || calls != 2 {
		t.Fatalf("Open cancelado após Lstat não pode abrir arquivo: %v / abriu=%t / lstat=%d", err, opened, calls)
	}
}

func TestSFTPRepeatedClosePreservesSuccess(t *testing.T) {
	// Cenário: Permite fechar conexão SFTP repetidamente após sucesso
	_, source := startSFTPLocal(t, true)

	client := connectLocalSFTP(t, source)
	if err := client.Close(); err != nil {
		t.Fatalf("fechamento inicial deve ser bem-sucedido: %v", err)
	}

	if err := client.Close(); err != nil {
		t.Fatalf("fechamento repetido não pode inventar falha: %v", err)
	}
}

func TestSSHConnectResolvesUserOnlyWhenNeeded(t *testing.T) {
	// Cenário: Preserva usuário explícito e resolve identidade local somente quando necessário

	cause := errors.New("local account unavailable")
	for _, tc := range []struct {
		name, configured string
		lookupErr        error
		calls            int
	}{
		// Cenário: Mantém usuário explícito sem consultar conta local
		{"explicit", "usuario", cause, 0},
		// Cenário: Autentica com a identidade local quando não há usuário configurado
		{"fallback", "", nil, 1},
		// Cenário: Recusa conexão quando não consegue determinar identidade local
		{"unavailable", "", cause, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, options := startSFTPLocal(t, true)
			options.Auth.User = tc.configured

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			calls := 0

			client, err := connect(ctx, options, "senha-ficticia", fixtureUserLookup(tc.lookupErr, &calls))
			if client != nil {
				defer func() {
					if err := client.Close(); err != nil {
						t.Error(err)
					}
				}()
			}

			if calls != tc.calls {
				t.Fatalf("unexpected local identity lookups: %d, want %d", calls, tc.calls)
			}

			assertResolvedSSHIdentity(t, ctx, client, server.logs, tc.name, cause, err)
		})
	}
}

func TestSSHNegotiationStopsOnContext(t *testing.T) {
	// Cenário: Interrompe negociação SSH/SFTP cancelada sem entregar cliente ou manter transporte aberto

	for _, tc := range []struct {
		name, stage string
		deadline    bool
		want        error
	}{
		// Cenário: Interrompe handshake SSH após cancelamento explícito
		{"handshake-canceled", "handshake", false, context.Canceled},
		// Cenário: Interrompe inicialização SFTP após cancelamento explícito
		{"subsystem-canceled", "subsystem", false, context.Canceled},
		// Cenário: Preserva prazo expirado durante handshake SSH
		{"handshake-deadline", "handshake", true, context.DeadlineExceeded},
		// Cenário: Preserva prazo expirado durante inicialização SFTP
		{"subsystem-deadline", "subsystem", true, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, options := startSFTPLocalWithStall(t, true, nil, false, tc.stage)

			var (
				ctx    context.Context
				cancel context.CancelFunc
			)
			if tc.deadline {
				ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
			} else {
				ctx, cancel = context.WithCancel(context.Background())
			}

			defer cancel()

			results := make(chan negotiationResult, 1)

			finished := make(chan struct{})
			go connectStalledSSH(t, ctx, options, results, finished)

			defer func() {
				cancel()

				checkSSHFixtureShutdown(t, server.listener.Close())
				server.mu.Lock()
				if server.control != nil {
					checkSSHFixtureShutdown(t, server.control.Close())
				}

				server.mu.Unlock()
				<-finished
			}()

			assertNegotiationCanceled(t, server, cancel, tc.deadline, results, tc.want)
		})
	}
}

func TestSFTPDefaultPortChecksCancellation(t *testing.T) {
	// Cenário: Verifica cancelamento antes de utilizar a porta SFTP padrão
	_, source := startSFTPLocal(t, true)
	source.Port = 0
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client, err := Connect(ctx, source, "senha-ficticia")
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || client != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("conexão com porta padrão deve respeitar cancelamento: cliente=%v / %v", client, err)
	}
}

func TestSFTPRootResolutionSkipsEmptySegments(t *testing.T) {
	// Cenário: Ignora segmentos vazios ao resolver raiz SFTP
	_, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	// A raiz / é válida apenas neste cliente isolado de teste, nunca
	// uma alteração na política de caminhos das configurações do usuário.
	client.roots = []string{"/"}
	if err := client.canonicalAllowed("/"); err != nil {
		t.Fatalf("raiz SFTP autorizada deve admitir caminho sem segmentos: %v", err)
	}
}

func TestSFTPMkdirAllAvoidsDuplicateDirectories(t *testing.T) {
	// Cenário: Evita recriar diretórios remotos já existentes
	server, source := startSFTPLocal(t, true)

	client := connectLocalSFTP(t, source)
	if err := client.MkdirAll(context.Background(), server.dest); err != nil {
		t.Fatalf("destino existente e autorizado deve ser idempotente: %v", err)
	}

	if err := client.MkdirAll(context.Background(), filepath.Clean(server.dest)+"/"); err != nil {
		t.Fatalf("caminho com barra final não pode criar componentes vazios: %v", err)
	}

	info, err := os.Stat(server.dest)
	if err != nil || !info.IsDir() {
		t.Fatalf("diretório de publicação precisa permanecer intacto: %v", err)
	}
}

func TestSFTPOpenRejectsDirectoriesAndRotatedFiles(t *testing.T) {
	// Cenário: Recusa diretórios e arquivos alterados após inspeção SFTP
	server, source := startSFTPLocal(t, true)

	client := connectLocalSFTP(t, source)
	if opened, err := client.Open(context.Background(), server.logs, 0); err == nil || opened != nil {
		if opened != nil {
			if err := opened.Close(); err != nil {
				t.Error(err)
			}
		}

		t.Fatalf("diretório não pode ser lido como log regular: %v", err)
	}

	target := filepath.Join(server.logs, "rotacionado.log")
	if err := os.WriteFile(target, []byte("antes"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}

	opened, err := client.Open(context.Background(), target, 0)
	if opened != nil {
		if err := opened.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || opened != nil ||
		(!errors.Is(err, os.ErrNotExist) && !strings.Contains(err.Error(), "verificar componente")) {
		t.Fatalf("arquivo rotacionado ou removido não pode fornecer dados antigos: %v", err)
	}
}

func TestSFTPRejectsUntrustedHostKey(t *testing.T) {
	// Cenário: Recusa chave de host SSH não confiável
	_, source := startSFTPLocal(t, false)

	client, err := Connect(context.Background(), source, "senha-ficticia")
	if client != nil || err == nil {
		if client != nil {
			if err := client.Close(); err != nil {
				t.Error(err)
			}
		}

		t.Fatalf("chave não cadastrada em known_hosts deve ser recusada: %v", err)
	}

	if !strings.Contains(strings.ToLower(err.Error()), "chave do servidor") {
		t.Fatalf("falha deve identificar verificação da identidade SSH: %v", err)
	}
}

func TestSFTPPublishRejectsOutsideRoot(t *testing.T) {
	// Cenário: Recusa publicação SFTP fora da raiz autorizada
	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	target := filepath.Join(server.home, "nao-autorizado.log")
	if _, err := client.OpenCreate(context.Background(), target); err == nil {
		t.Fatal("não deve publicar fora das raízes aprovadas")
	}

	if err := client.Remove(context.Background(), target); err == nil {
		t.Fatal("não deve excluir arquivo fora das raízes aprovadas")
	}

	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("nenhum arquivo deve ter sido criado fora das raízes: %v", err)
	}
}

// A verificação canônica realiza chamadas ao servidor. O cancelamento pode
// chegar durante essa etapa, antes de uma leitura ou mutação remota posterior.
func cancelDuringRealPath(t *testing.T, client *Client, target string, cancel context.CancelFunc) *failingSFTPServer {
	t.Helper()

	original := client.sftp
	fault := &failingSFTPServer{sftpSession: original}
	fault.onRealPath = func(p string) (string, error) {
		resolved, err := original.RealPath(p)
		if p == target {
			cancel()
		}

		return resolved, err
	}
	client.sftp = fault

	return fault
}

func (s *meteredSFTPReader) ReadDirContext(ctx context.Context, directory string) ([]os.FileInfo, error) {
	s.calls++
	return s.sftpSession.ReadDirContext(ctx, directory)
}

func (s *sessionCloseFailure) Close() error {
	s.calls++
	return errors.Join(s.cause, s.sftpSession.Close())
}

func (s *failingSFTPServer) Lstat(p string) (os.FileInfo, error) {
	if s.onLstat != nil {
		return s.onLstat(p)
	}

	return s.sftpSession.Lstat(p)
}
func (s *failingSFTPServer) RealPath(p string) (string, error) {
	if s.onRealPath != nil {
		return s.onRealPath(p)
	}

	return s.sftpSession.RealPath(p)
}
func (s *failingSFTPServer) Mkdir(p string) error {
	if s.onMkdir != nil {
		return s.onMkdir(p)
	}

	return s.sftpSession.Mkdir(p)
}
func (s *failingSFTPServer) Open(p string) (*sftp.File, error) {
	if s.onOpen != nil {
		return s.onOpen(p)
	}

	return s.sftpSession.Open(p)
}
func (s *failingSFTPServer) OpenFile(p string, flags int) (*sftp.File, error) {
	if s.onOpenFile != nil {
		return s.onOpenFile(p, flags)
	}

	return s.sftpSession.OpenFile(p, flags)
}

func startSFTPLocal(t *testing.T, trustHost bool) (*sftpLocal, Options) {
	return startSFTPLocalWithKey(t, trustHost, nil)
}

func startSFTPLocalWithKey(t *testing.T, trustHost bool, allowedKey ssh.PublicKey) (*sftpLocal, Options) {
	return startSFTPLocalWithOptions(t, trustHost, allowedKey, false)
}

func startSFTPLocalWithOptions(t *testing.T, trustHost bool, allowedKey ssh.PublicKey, disableSFTP bool) (*sftpLocal, Options) {
	return startSFTPLocalWithStall(t, trustHost, allowedKey, disableSFTP, "")
}

func startSFTPLocalWithStall(t *testing.T, trustHost bool, allowedKey ssh.PublicKey, disableSFTP bool, stallStage string) (*sftpLocal, Options) {
	t.Helper()
	home := t.TempDir()
	logs := filepath.Join(home, "logs")

	dest := filepath.Join(home, "coletas")
	for _, dir := range []string{logs, dest, filepath.Join(home, ".ssh")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}

	data := []byte("INFO normal\nERROR selecionado\n")
	if err := os.WriteFile(filepath.Join(logs, "SystemOut.log"), data, 0600); err != nil {
		t.Fatal(err)
	}

	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("socket local indisponível: %v", err)
	}

	server := &sftpLocal{
		listener: listener, done: make(chan struct{}), signer: signer,
		allowedKey: allowedKey, disableSFTP: disableSFTP, home: home, logs: logs, dest: dest, content: data,
		stallStage: stallStage, stalled: make(chan struct{}),
	}
	address := listener.Addr().(*net.TCPAddr)
	hostport := net.JoinHostPort(address.IP.String(), strconv.Itoa(address.Port))
	known := filepath.Join(home, ".ssh", "known_hosts")

	var knownData []byte
	if trustHost {
		knownData = []byte(knownhosts.Line([]string{knownhosts.Normalize(hostport)}, signer.PublicKey()) + "\n")
	}

	if err := os.WriteFile(known, knownData, 0600); err != nil {
		checkSSHFixtureShutdown(t, listener.Close())

		t.Fatal(err)
	}

	t.Setenv("HOME", home)

	go server.serve(t)

	t.Cleanup(func() {
		checkSSHFixtureShutdown(t, listener.Close())

		server.mu.Lock()
		if server.control != nil {
			checkSSHFixtureShutdown(t, server.control.Close())
		}

		server.mu.Unlock()
		<-server.done
	})

	source := Options{
		Address: address.IP.String(), Port: address.Port,
		Roots: []string{logs, dest},
		Auth:  &Auth{Method: "password", User: "usuario"},
	}

	return server, source
}

func (s *sftpLocal) serve(t *testing.T) {
	defer close(s.done)

	raw, err := s.listener.Accept()
	if err != nil {
		checkSSHFixtureShutdown(t, err)
		return
	}

	s.mu.Lock()
	s.control = raw
	s.mu.Unlock()

	defer func() { checkSSHFixtureShutdown(t, raw.Close()) }()

	if err := raw.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		// O encerramento concorrente do transporte impede continuar a sessão.
		if !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}

		return
	}

	if s.stallStage == "handshake" {
		close(s.stalled)

		_, err := io.Copy(io.Discard, raw)
		checkSSHFixtureShutdown(t, err)

		return
	}

	cfg := s.serverConfig()

	server, channels, requests, err := ssh.NewServerConn(raw, cfg)
	if err != nil {
		return
	}

	defer func() { checkSSHFixtureShutdown(t, server.Close()) }()

	if err := raw.SetDeadline(time.Time{}); err != nil {
		// O encerramento concorrente do transporte impede continuar a sessão.
		if !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}

		return
	}

	s.serveChannels(t, channels, requests)
}

func connectLocalSFTP(t *testing.T, source Options) *Client {
	t.Helper()

	return connectLocalSFTPWithCloseError(t, source, nil)
}

func connectLocalSFTPWithCloseError(t *testing.T, source Options, want error) *Client {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)

	client, err := Connect(ctx, source, "senha-ficticia")
	if err != nil {
		t.Fatalf("não foi possível estabelecer sessão SSH/SFTP local: %v", err)
	}

	t.Cleanup(func() {
		err := client.Close()
		if !errors.Is(err, want) {
			t.Errorf("fechamento da sessão SFTP: obtido %v, esperado %v", err, want)
		}
	})

	return client
}

// checkSSHFixtureShutdown distingue encerramentos esperados de falhas da fixture.
func checkSSHFixtureShutdown(t *testing.T, err error) {
	t.Helper()

	if err == nil {
		return
	}

	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, cause := range joined.Unwrap() {
			checkSSHFixtureShutdown(t, cause)
		}

		return
	}

	if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
		t.Errorf("falha na fixture SSH/SFTP: %v", err)
	}
}

func serveKeyboardInteractive(t *testing.T, listener net.Listener, serverConfig *ssh.ServerConfig, serverResult chan<- error, finishSession <-chan struct{}, serverDone chan struct{}) {
	defer close(serverDone)

	servidorRaw, err := listener.Accept()
	if err != nil {
		serverResult <- err
		return
	}

	defer func() { checkSSHFixtureShutdown(t, servidorRaw.Close()) }()

	if err := servidorRaw.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		serverResult <- err
		return
	}

	conn, _, _, err := ssh.NewServerConn(servidorRaw, serverConfig)
	serverResult <- err

	if err == nil {
		<-finishSession

		checkSSHFixtureShutdown(t, conn.Close())
	}
}

func configureCanonicalFault(fault *failingSFTPServer, original sftpSession, scenario, target, root string, cause error) {
	switch scenario {
	case "falha ao resolver arquivo":
		fault.onRealPath = func(p string) (string, error) {
			if p == target {
				return "", cause
			}

			return original.RealPath(p)
		}
	case "falha ao resolver raiz":
		fault.onRealPath = func(p string) (string, error) {
			if p == root {
				return "", cause
			}

			return original.RealPath(p)
		}
	case "resolucao fora da raiz":
		fault.onRealPath = func(p string) (string, error) {
			if p == target {
				return "/arquivos-de-outra-equipe/SystemOut.log", nil
			}

			return original.RealPath(p)
		}
	}
}

func assertCanonicalFault(t *testing.T, scenario string, cause, err error) {
	t.Helper()

	if err == nil {
		t.Fatal("nenhuma resposta do servidor pode escapar das raízes autorizadas")
	}

	if scenario == "resolucao fora da raiz" {
		if !strings.Contains(err.Error(), "fora da raiz SFTP autorizada") {
			t.Fatalf("escape de caminho canônico não foi detectado: %v", err)
		}
	} else if !errors.Is(err, cause) {
		t.Fatalf("erro de resolução remota deve conservar a causa: %v", err)
	}
}

func configureReadFault(t *testing.T, fault *failingSFTPServer, original sftpSession, stage, target string, cause error, calls *int) {
	t.Helper()

	if stage == "lstat depois da verificacao" {
		fault.onLstat = failSecondLstat(original, target, cause, calls)
	} else {
		fault.onOpen = func(p string) (*sftp.File, error) {
			if p != target {
				t.Fatalf("tentativa de abertura de outro arquivo: %s", p)
			}

			(*calls)++

			return nil, cause
		}
	}
}

func assertChangedSource(t *testing.T, reader io.ReadCloser, err, cause error, calls int) {
	t.Helper()

	if reader != nil {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}

	if reader != nil || !errors.Is(err, cause) || calls == 0 {
		t.Fatalf("arquivo que muda não pode ser entregue como log estável: reader=%v / erro=%v / chamadas=%d", reader, err, calls)
	}
}

func configureMkdirFault(fault *failingSFTPServer, original sftpSession, stage, target string, cause error, calls *int) {
	switch stage {
	case "lstat inicial":
		fault.onLstat = func(p string) (os.FileInfo, error) {
			if p == target {
				return nil, cause
			}

			return original.Lstat(p)
		}
	case "mkdir negado":
		fault.onMkdir = func(p string) error {
			if p == target {
				return cause
			}

			return original.Mkdir(p)
		}
	case "lstat depois do mkdir":
		fault.onLstat = failSecondLstat(original, target, cause, calls)
	case "realpath depois do mkdir":
		fault.onRealPath = func(p string) (string, error) {
			if p == target {
				return "", cause
			}

			return original.RealPath(p)
		}
	}
}

func assertOverwriteRejected(t *testing.T, client *Client, path string) {
	t.Helper()

	writer, err := client.OpenCreate(context.Background(), path)
	if err == nil || writer != nil {
		if writer != nil {
			if err := writer.Close(); err != nil {
				t.Error(err)
			}
		}

		t.Fatalf("publicação existente não pode ser sobrescrita: %v", err)
	}
}

func assertResolvedSSHIdentity(t *testing.T, ctx context.Context, client *Client, logs, scenario string, cause, err error) {
	t.Helper()

	if scenario == "unavailable" {
		if client != nil || !errors.Is(err, cause) || !strings.Contains(err.Error(), "usuário SSH não configurado") {
			t.Fatalf("identity failure must prevent connection: %v / %v", client, err)
		}

		return
	}

	if err != nil || client == nil {
		t.Fatalf("authorized identity must authenticate: %v", err)
	}

	entries, err := client.List(ctx, logs)
	if err != nil || len(entries) != 1 || entries[0].Name != "SystemOut.log" {
		t.Fatalf("authenticated session must remain usable: %+v / %v", entries, err)
	}
}

func connectStalledSSH(t *testing.T, ctx context.Context, options Options, results chan<- negotiationResult, finished chan struct{}) {
	defer close(finished)

	client, err := Connect(ctx, options, "senha-ficticia")
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	results <- negotiationResult{client, err}
}

func assertNegotiationCanceled(t *testing.T, server *sftpLocal, cancel context.CancelFunc, deadline bool, results <-chan negotiationResult, want error) {
	t.Helper()

	select {
	case <-server.stalled:
		// O servidor chegou à etapa solicitada antes do cancelamento.
	case <-time.After(5 * time.Second):
		t.Fatal("servidor não chegou à etapa de negociação")
	}

	if !deadline {
		cancel()
	}

	select {
	case got := <-results:
		if got.client != nil || !errors.Is(got.err, want) {
			t.Fatalf("negociação deve preservar causa do contexto sem cliente: %v / %v", got.client, got.err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("negociação não respondeu ao cancelamento do contexto")
	}

	select {
	case <-server.done:
		// O peer observou o encerramento do transporte.
	case <-time.After(5 * time.Second):
		t.Fatal("cancelamento deixou o transporte remoto aberto")
	}
}

func (s *sftpLocal) serverConfig() *ssh.ServerConfig {
	cfg := &ssh.ServerConfig{PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		if meta.User() != "usuario" || !bytes.Equal(password, []byte("senha-ficticia")) {
			return nil, errors.New("acesso negado")
		}

		return nil, nil
	}}
	if s.allowedKey != nil {
		cfg.PublicKeyCallback = func(meta ssh.ConnMetadata, offered ssh.PublicKey) (*ssh.Permissions, error) {
			if meta.User() == "usuario" && bytes.Equal(offered.Marshal(), s.allowedKey.Marshal()) {
				return nil, nil
			}

			return nil, errors.New("chave SSH rejeitada")
		}
	}

	cfg.AddHostKey(s.signer)

	return cfg
}

func (s *sftpLocal) serveChannelRequests(t *testing.T, channel ssh.Channel, channelRequests <-chan *ssh.Request) {
	t.Helper()

	for req := range channelRequests {
		var subsystem struct{ Name string }
		if req.Type != "subsystem" || ssh.Unmarshal(req.Payload, &subsystem) != nil || subsystem.Name != "sftp" {
			if err := req.Reply(false, nil); err != nil {
				checkSSHFixtureShutdown(t, err)
				return
			}

			continue
		}

		if s.disableSFTP {
			checkSSHFixtureShutdown(t, req.Reply(false, nil))
			return
		}

		if err := req.Reply(true, nil); err != nil {
			checkSSHFixtureShutdown(t, err)
			return
		}

		if s.stallStage == "subsystem" {
			close(s.stalled)

			_, err := io.Copy(io.Discard, channel)
			checkSSHFixtureShutdown(t, err)

			return
		}

		service, err := sftp.NewServer(channel)
		if err != nil {
			t.Error(err)
			return
		}

		checkSSHFixtureShutdown(t, service.Serve())
		checkSSHFixtureShutdown(t, service.Close())

		return
	}
}

func (s *sftpLocal) serveChannels(t *testing.T, channels <-chan ssh.NewChannel, requests <-chan *ssh.Request) {
	t.Helper()

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()

		ssh.DiscardRequests(requests)
	}()

	for newChannel := range channels {
		if newChannel.ChannelType() != "session" {
			checkSSHFixtureShutdown(t, newChannel.Reject(ssh.UnknownChannelType, "somente sessões SFTP são permitidas"))
			continue
		}

		channel, channelRequests, err := newChannel.Accept()
		if err != nil {
			checkSSHFixtureShutdown(t, err)
			continue
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { checkSSHFixtureShutdown(t, channel.Close()) }()

			s.serveChannelRequests(t, channel, channelRequests)
		}()
	}

	wg.Wait()
}

func fixtureUserLookup(lookupErr error, calls *int) func() (*user.User, error) {
	return func() (*user.User, error) {
		(*calls)++

		if lookupErr != nil {
			return nil, lookupErr
		}

		return &user.User{Username: "usuario"}, nil
	}
}

func failSecondLstat(original sftpSession, target string, cause error, calls *int) func(string) (os.FileInfo, error) {
	return func(p string) (os.FileInfo, error) {
		if p == target {
			(*calls)++
			if *calls == 2 {
				return nil, cause
			}
		}

		return original.Lstat(p)
	}
}
