package ftpfs

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// A chamada nésima de Err simula um cancelamento concorrente exatamente na
// fronteira entre a validação do caminho e a próxima operação de protocolo.
type cancelAtCheckpoint struct {
	context.Context
	cancel    context.CancelFunc
	remaining int
}

type connectionCloseFailure struct {
	net.Conn
	err   error
	calls int
}

// ftpLocal reproduz o contrato de rede necessário à listagem e à leitura FTP,
// usando apenas a biblioteca padrão. Nenhuma conexão sai do loopback.
type ftpLocal struct {
	listener         net.Listener
	mu               sync.Mutex
	control          net.Conn
	done             chan struct{}
	content          []byte
	mlsdAvailable    bool
	mlsdPayload      string
	onListingEnd     func(string)
	onRetrievalBegin func(string)
	retrievalFailure bool
}

func TestFTPRejectsMissingConnectionOptions(t *testing.T) {
	// Cenário: PROV-FTP-007 — Recusa conexão sem parâmetros essenciais
	// Dado um perfil FTP sem dados obrigatórios de autenticação ou endereço
	// Quando a conexão for solicitada
	// Então deve retornar falha sem cliente utilizável

	scenarios := []struct {
		name     string
		host     string
		user     string
		password string
	}{
		// Cenário: Recusa conexão FTP sem endereço do servidor
		{name: "missing host", user: "usuario", password: "senha-ficticia"},
		// Cenário: Recusa conexão FTP sem usuário
		{name: "missing user", host: "127.0.0.1", password: "senha-ficticia"},
		// Cenário: Recusa conexão FTP sem senha
		{name: "missing password", host: "127.0.0.1", user: "usuario"},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			client, err := Connect(context.Background(), Options{Host: scenario.host, Port: 21, User: scenario.user, Password: scenario.password, TLSServerName: "", TLSRequired: false})
			if err == nil {
				t.Fatal("a conexão sem os dados obrigatórios deve ser recusada")
			}

			if client != nil {
				t.Fatal("uma conexão recusada não deve disponibilizar um cliente")
			}
		})
	}
}

func TestFTPSkipsListingWhenCanceled(t *testing.T) {
	// Cenário: PROV-FTP-008 — Não entrega arquivos após cancelar listagem FTP
	// Dado um contexto cancelado durante a listagem
	// Quando o provider FTP consultar diretório
	// Então deve retornar context.Canceled sem entradas

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	entries, err := (&Client{}).List(ctx, "/var/log/app")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("a listagem cancelada deve preservar context.Canceled, recebido: %v", err)
	}

	if len(entries) != 0 {
		t.Fatalf("uma listagem cancelada não deve devolver entradas: %+v", entries)
	}
}

func TestFTPRejectsNegativeOffsetBeforeOpen(t *testing.T) {
	// Cenário: PROV-FTP-009 — Recusa deslocamento negativo no arquivo FTP
	// Dado um pedido de leitura com offset negativo
	// Quando o provider tentar abrir o arquivo
	// Então deve rejeitar o deslocamento e não devolver leitor

	reader, err := (&Client{}).Open(context.Background(), "/var/log/app.log", -1)
	if err == nil || !strings.Contains(err.Error(), "deslocamento negativo") {
		t.Fatal("não deve ser permitido iniciar a leitura antes do começo do arquivo")
	}

	if reader != nil {
		t.Fatal("um offset inválido não pode produzir um leitor remoto")
	}
}

func TestFTPRejectsUnsafeDirectoryPaths(t *testing.T) {
	// Cenário: PROV-FTP-010 — Restringe diretórios FTP a caminhos absolutos e limitados
	// Dado um caminho relativo ou com profundidade excessiva
	// Quando o provider validar o diretório
	// Então deve rejeitar a entrada insegura e manter a raiz válida

	client := &Client{}

	if err := client.checkSymlinkParents(context.Background(), "var/log/app", true); err == nil {
		t.Fatal("o servidor FTP deve receber somente caminhos absolutos")
	}

	if err := client.checkSymlinkParents(context.Background(), "/"+strings.Repeat("diretorio/", 33), true); err == nil || !strings.Contains(err.Error(), "excede a profundidade permitida") {
		t.Fatal("um caminho com profundidade excessiva deve ser recusado")
	}

	if err := client.checkSymlinkParents(context.Background(), "/", true); err != nil {
		t.Fatalf("a raiz do servidor deve continuar válida: %v", err)
	}
}

func TestFTPListingCancellationSkipsDial(t *testing.T) {
	// Cenário: PROV-FTP-012 — Evita LIST após cancelar validação de caminho
	// Dado um contexto cancelado após validar a raiz FTP
	// Quando a listagem tentar prosseguir
	// Então deve preservar cancelamento sem executar LIST

	client := &Client{}
	ctx := newCheckpointContext(t, 4)

	entries, err := client.List(ctx, "/")
	if len(entries) != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento após validar raiz não pode iniciar LIST: %+v / %v", entries, err)
	}
}

func TestFTPReadCancellationSkipsRetrieval(t *testing.T) {
	// Cenário: PROV-FTP-013 — Evita RETR após cancelamento de validação
	// Dado um cancelamento entre checagem de diretório e recuperação do arquivo
	// Quando a leitura FTP tentar iniciar
	// Então deve preservar context.Canceled sem entregar leitor

	client := &Client{}
	ctx := newCheckpointContext(t, 4)

	reader, err := client.Open(ctx, "/SystemOut.log", 0)
	if reader != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento após validar pasta pai deve impedir RETR: %v", err)
	}
}

func TestFTPPathCheckStopsOnCancellation(t *testing.T) {
	// Cenário: PROV-FTP-014 — Interrompe inspeção FTP antes de próxima consulta
	// Dado um contexto cancelado entre componentes de caminho remoto
	// Quando o provider continuar a validação
	// Então deve preservar o cancelamento sem nova listagem

	_, host, port := startFTPLocal(t)
	client := connectLocalFTP(t, host, port)
	ctx := newCheckpointContext(t, 4)

	err := client.checkSymlinkParents(ctx, "/logs/SystemOut.log", true)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento entre componentes deve impedir novo LIST: %v", err)
	}
}

func TestFTPReadCancellationClosesRETRStream(t *testing.T) {
	// Cenário: PROV-FTP-015 — Fecha fluxo RETR recebido após cancelamento
	// Dado um pedido FTP cancelado quando o servidor devolve o stream
	// Quando a leitura terminar de iniciar
	// Então deve fechar o fluxo e devolver context.Canceled sem leitor

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, host, port := startFTPLocalWithRetrieval(t, false, "", nil, func(filename string) {
		if filename == "/logs/SystemOut.log" {
			cancel()
		}
	})
	client := connectLocalFTP(t, host, port)

	reader, err := client.Open(ctx, "/logs/SystemOut.log", 0)
	if reader != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("fluxo recebido após cancelamento deve ser fechado, sem retornar leitor: %v", err)
	}
}

// A conexão de controle e os canais de dados devem ser fechados, inclusive
// quando um dos sockets retorna erro. A causa não pode desaparecer no Close.
func TestFTPClosePropagatesSocketErrorsOnce(t *testing.T) {
	// Cenário: PROV-FTP-016 — Preserva erros do fechamento FTP sem repetir efeitos
	// Dado um transporte com erros diferentes ao fechar os sockets
	// Quando o cliente for encerrado
	// Então deve preservar as falhas originais e não repetir fechamentos

	firstError := errors.New("falha ao fechar canal de controle")
	secondError := errors.New("falha ao fechar canal de dados")
	control := &connectionCloseFailure{err: firstError}
	data := &connectionCloseFailure{err: secondError}
	alreadyClosed := &connectionCloseFailure{err: net.ErrClosed}

	client := &Client{dial: &dialer{conns: []net.Conn{control, data, alreadyClosed}}}

	err := client.Close()
	if !errors.Is(err, firstError) || !errors.Is(err, secondError) ||
		errors.Is(err, net.ErrClosed) {
		t.Fatalf("fechamento deve preservar falhas reais e ignorar sockets previamente fechados: %v", err)
	}

	if !client.dial.closed || len(client.dial.conns) != 0 ||
		control.calls != 1 || data.calls != 1 || alreadyClosed.calls != 1 {
		t.Fatalf("cada conexão deve ser fechada uma única vez: %+v", client.dial)
	}

	if repeated := client.Close(); !errors.Is(repeated, firstError) || !errors.Is(repeated, secondError) ||
		control.calls != 1 || data.calls != 1 || alreadyClosed.calls != 1 {
		t.Fatalf("fechamento repetido deve retornar o mesmo diagnóstico sem novos efeitos: %v", repeated)
	}
}

func TestFTPSRequiresTLSAndHonorsCancellation(t *testing.T) {
	// Cenário: PROV-FTPS-003 — Respeita cancelamento sem autenticar FTPS inseguro
	// Dado um perfil FTPS com TLS obrigatório e contexto cancelado
	// Quando a conexão for solicitada sem nome de servidor
	// Então deve recusar a sessão sem autenticar

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client, err := Connect(ctx, Options{Host: "127.0.0.1", Port: 21, User: "operador", Password: "senha-local", TLSServerName: "", TLSRequired: true})
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || client != nil {
		t.Fatalf("FTPS obrigatório precisa respeitar cancelamento antes do login: %v", err)
	}

	if !strings.Contains(err.Error(), "falha na conexão FTP") && !errors.Is(err, context.Canceled) {
		t.Fatalf("falha TLS ou cancelamento não pode aparentar sessão autenticada: %v", err)
	}
}

func TestFTPCancellationClosesTransport(t *testing.T) {
	// Cenário: PROV-FTP-017 — Encerra sessão FTP autenticada ao cancelar contexto
	// Dada uma conexão FTP local já autenticada
	// Quando seu contexto de sessão for cancelado
	// Então deve fechar o transporte e permitir Close posterior sem erro duplicado

	server, host, port := startFTPLocal(t)

	ctx, cancel := context.WithCancel(context.Background())

	client, err := Connect(ctx, Options{Host: host, Port: port, User: "usuario", Password: "senha-ficticia", TLSServerName: "", TLSRequired: false})
	if err != nil {
		cancel()
		t.Fatalf("servidor local deveria autenticar: %v", err)
	}

	defer func() {
		cancel()

		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()

	cancel()

	select {
	case <-server.done:
		// O contexto encerrou os sockets FTP sem esperar um Close explícito.
	case <-time.After(5 * time.Second):
		t.Fatal("cancelar contexto deve fechar a conexão FTP autenticada")
	}

	if err := client.Close(); err != nil {
		t.Fatalf("Close após cancelamento não pode duplicar erros de socket fechado: %v", err)
	}
}

func TestFTPListingAfterCloseReturnsError(t *testing.T) {
	// Cenário: PROV-FTP-002 — Não apresenta listagem válida após fechamento da sessão
	// Dada uma sessão FTP local previamente encerrada
	// Quando uma listagem de diretório for solicitada
	// Então deve retornar erro de listagem
	// E não deve informar um resultado vazio como sucesso

	_, host, port := startFTPLocal(t)

	client := connectLocalFTP(t, host, port)
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}

	result, err := client.List(context.Background(), "/")
	if err == nil || len(result) != 0 ||
		!strings.Contains(err.Error(), "falha na listagem de diretório FTP") {
		t.Fatalf("sessão encerrada não pode declarar listagem válida: %+v / %v", result, err)
	}
}

func TestFTPReadAfterCloseRejectsStaleData(t *testing.T) {
	// Cenário: PROV-FTP-018 — Não reabre arquivo FTP em conexão encerrada
	// Dada uma conexão autenticada que já foi fechada
	// Quando o provider tentar recuperar outro arquivo
	// Então deve retornar falha sem leitor com dados antigos

	_, host, port := startFTPLocal(t)

	client := connectLocalFTP(t, host, port)
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}

	reader, err := client.Open(context.Background(), "/logs/SystemOut.log", 0)
	if reader != nil {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || reader != nil ||
		!strings.Contains(err.Error(), "verificar diretório") {
		t.Fatalf("conexão encerrada não pode abrir novo leitor: reader=%v / %v", reader, err)
	}
}

func TestFTPRejectsRelativePathAfterLogin(t *testing.T) {
	// Cenário: PROV-FTP-019 — Recusa caminho relativo após autenticação FTP
	// Dada uma conexão FTP autenticada
	// Quando um diretório relativo for solicitado
	// Então deve rejeitar o caminho antes de listar conteúdo

	_, host, port := startFTPLocal(t)
	client := connectLocalFTP(t, host, port)

	err := client.checkSymlinkParents(context.Background(), "logs/SystemOut.log", false)
	if err == nil || !strings.Contains(err.Error(), "devem ser absolutos") {
		t.Fatalf("caminho FTP relativo deve ser bloqueado: %v", err)
	}
}

func TestFTPListsLocalServerFiles(t *testing.T) {
	// Cenário: PROV-FTP-020 — Lista arquivos de servidor FTP real
	// Dado um servidor FTP local com arquivos conhecidos
	// Quando o provider consultar o diretório permitido
	// Então deve retornar os metadados das entradas remotas

	server, host, port := startFTPLocal(t)
	client := connectLocalFTP(t, host, port)

	files, err := client.List(context.Background(), "/logs")
	if err != nil {
		t.Fatalf("a listagem FTP local deveria funcionar: %v", err)
	}

	if len(files) != 1 || files[0].Name != "SystemOut.log" ||
		files[0].Path != "/logs/SystemOut.log" || files[0].Size != int64(len(server.content)) ||
		files[0].Directory || files[0].Link {
		t.Fatalf("os metadados do arquivo remoto não foram preservados: %+v", files)
	}
}

func TestFTPReadWithOffsetPreservesBytes(t *testing.T) {
	// Cenário: PROV-FTP-021 — Preserva bytes ao ler log FTP com offset
	// Dado um arquivo remoto com bytes conhecidos
	// Quando o provider iniciar a leitura em deslocamentos válidos
	// Então deve devolver o trecho esperado sem alterar seu conteúdo

	server, host, port := startFTPLocal(t)

	client := connectLocalFTP(t, host, port)
	for _, start := range []int64{0, 5} {
		reader, err := client.Open(context.Background(), "/logs/SystemOut.log", start)
		if err != nil {
			t.Fatalf("a leitura FTP a partir do byte %d deveria funcionar: %v", start, err)
		}

		got, readErr := io.ReadAll(reader)

		closeErr := reader.Close()
		if readErr != nil || closeErr != nil {
			t.Fatalf("erro na leitura ou fechamento do arquivo FTP: %v / %v", readErr, closeErr)
		}

		if !bytes.Equal(got, server.content[start:]) {
			t.Fatalf("conteúdo incorreto a partir do byte %d: %q", start, got)
		}
	}

	if !bytes.Equal(server.content, []byte("INFO normal\nERROR selecionado\n")) {
		t.Fatal("a leitura não pode alterar o conteúdo remoto")
	}
}

func TestFTPRejectsIncorrectPassword(t *testing.T) {
	// Cenário: PROV-FTP-003 — Recusa senha FTP incorreta sem expor credenciais
	// Dado um servidor FTP local e uma senha incorreta
	// Quando a autenticação for tentada
	// Então não deve retornar cliente autenticado
	// E o erro não deve incluir a senha fornecida

	_, host, port := startFTPLocal(t)

	client, err := Connect(context.Background(), Options{Host: host, Port: port, User: "usuario", Password: "senha-incorreta", TLSServerName: "", TLSRequired: false})
	if client != nil || err == nil {
		if client != nil {
			if err := client.Close(); err != nil {
				t.Error(err)
			}
		}

		t.Fatalf("uma senha incorreta deve impedir a autenticação FTP: %v", err)
	}

	if strings.Contains(err.Error(), "senha-incorreta") {
		t.Fatal("o erro de autenticação não deve revelar a senha")
	}
}

func TestFTPRejectsSymlinkDirectory(t *testing.T) {
	// Cenário: PROV-FTP-022 — Não atravessa diretório simbólico em FTP
	// Dado um servidor FTP com link de diretório para outra origem
	// Quando uma listagem ou leitura usar esse caminho
	// Então deve recusar a operação sem seguir o link

	_, host, port := startFTPLocal(t)

	client := connectLocalFTP(t, host, port)
	if _, err := client.List(context.Background(), "/atalho"); err == nil {
		t.Fatal("o provider não deve atravessar diretório simbólico por FTP")
	}

	if _, err := client.Open(context.Background(), "/atalho/SystemOut.log", 0); err == nil {
		t.Fatal("o provider não deve ler um arquivo por caminho simbólico")
	}
}

func TestFTPRejectsCanceledQueryAfterLogin(t *testing.T) {
	// Cenário: PROV-FTP-023 — Respeita cancelamento após autenticação FTP
	// Dada uma conexão FTP autenticada e um contexto cancelado
	// Quando listar ou abrir arquivo remoto
	// Então deve preservar context.Canceled sem entregar entradas nem leitor

	_, host, port := startFTPLocal(t)
	client := connectLocalFTP(t, host, port)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if entries, err := client.List(ctx, "/logs"); err != context.Canceled || len(entries) != 0 {
		t.Fatalf("listagem cancelada deve retornar context.Canceled: %v", err)
	}

	reader, err := client.Open(ctx, "/logs/SystemOut.log", 0)
	if reader != nil {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}

	if reader != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("leitura cancelada deve retornar context.Canceled: %v", err)
	}
}

func TestFTPRejectsUnknownUserWithoutLeakingPassword(t *testing.T) {
	// Cenário: PROV-FTP-024 — Recusa credencial FTP incorreta sem revelá-la
	// Dado um login FTP com usuário desconhecido e senha de teste
	// Quando a autenticação for solicitada
	// Então deve retornar falha sem incluir a senha no diagnóstico

	_, host, port := startFTPLocal(t)

	const private = "senha-nao-deve-sair-na-mensagem"

	client, err := Connect(context.Background(), Options{Host: host, Port: port, User: "usuario-desconhecido", Password: private, TLSServerName: "", TLSRequired: false})
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if client != nil || err == nil || strings.Contains(err.Error(), private) {
		t.Fatalf("autenticação recusada não pode expor a credencial: %v", err)
	}
}

func TestFTPRejectsRemovedFileBeforeOpen(t *testing.T) {
	// Cenário: PROV-FTP-025 — Não abre arquivo FTP removido após descoberta
	// Dado um arquivo que desapareceu antes da abertura remota
	// Quando a leitura FTP for solicitada
	// Então deve retornar erro e não entregar leitor

	_, host, port := startFTPLocal(t)
	client := connectLocalFTP(t, host, port)

	reader, err := client.Open(context.Background(), "/logs/arquivo-rotacionado.log", 0)
	if reader != nil {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}

	if reader != nil || err == nil || !strings.Contains(err.Error(), "leitura do arquivo") {
		t.Fatalf("origem ausente não pode produzir leitor válido: %v", err)
	}
}

func TestFTPMissingDirectoryReturnsError(t *testing.T) {
	// Cenário: PROV-FTP-026 — Diferencia pasta FTP ausente de listagem vazia
	// Dado um diretório remoto inexistente
	// Quando a listagem FTP for solicitada
	// Então deve retornar falha em vez de sucesso com lista vazia

	_, host, port := startFTPLocal(t)
	client := connectLocalFTP(t, host, port)

	entries, err := client.List(context.Background(), "/logs/nao-existe")
	if err == nil || len(entries) != 0 {
		t.Fatalf("diretório ausente não pode parecer listagem sem logs: %+v / %v", entries, err)
	}
}

func TestFTPConcurrentCloseClosesSocketOnce(t *testing.T) {
	// Cenário: PROV-FTP-028 — Garante fechamento FTP único mesmo em concorrência
	// Dado um cliente FTP sujeito a chamadas simultâneas de Close
	// Quando o transporte for encerrado
	// Então deve fechar o socket uma vez e preservar o erro original

	cause := errors.New("falha ao fechar transporte FTP")
	socket := &connectionCloseFailure{err: cause}
	client := &Client{dial: &dialer{conns: []net.Conn{socket}}}

	const parallel = 16

	var wg sync.WaitGroup

	results := make(chan error, parallel)
	for i := 0; i < parallel; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			results <- client.Close()
		}()
	}

	wg.Wait()
	close(results)

	for err := range results {
		if !errors.Is(err, cause) {
			t.Fatalf("todas as chamadas devem conservar o erro original: %v", err)
		}
	}

	if socket.calls != 1 || !client.dial.closed || len(client.dial.conns) != 0 {
		t.Fatalf("encerramento concorrente não pode repetir efeitos: chamadas=%d / dialer=%+v", socket.calls, client.dial)
	}
}

func TestFTPCloseSucceedsWithoutErrors(t *testing.T) {
	// Cenário: Fecha a conexão FTP sem reportar erro
	control := &connectionCloseFailure{}

	client := &Client{dial: &dialer{conns: []net.Conn{control}}}
	if err := client.Close(); err != nil {
		t.Fatalf("socket encerrado normalmente não deve ser reportado como falha: %v", err)
	}

	if err := client.Close(); err != nil || control.calls != 1 {
		t.Fatalf("fechamento repetido deve continuar idempotente: %v / chamadas=%d", err, control.calls)
	}
}

// A ausência de porta explícita usa o padrão do protocolo, mas conexões
// canceladas não podem ficar presas aguardando TCP, login ou TLS.
func TestFTPDefaultPortChecksCancellation(t *testing.T) {
	// Cenário: Verifica cancelamento antes de utilizar a porta FTP padrão
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client, err := Connect(ctx, Options{Host: "127.0.0.1", Port: 0, User: "operador", Password: "senha-local", TLSServerName: "", TLSRequired: false})
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || client != nil || !strings.Contains(err.Error(), "falha na conexão FTP") {
		t.Fatalf("conexão FTP cancelada na porta padrão deve falhar rapidamente: %v", err)
	}
}

func TestFTPCloseWithoutTransportIsIdempotent(t *testing.T) {
	// Cenário: Permite fechar repetidamente cliente FTP sem transporte
	client := &Client{}
	if err := client.Close(); err != nil {
		t.Fatalf("cliente sem sockets não precisa simular falha de encerramento: %v", err)
	}
}

func (c *cancelAtCheckpoint) Err() error {
	c.remaining--
	if c.remaining == 0 {
		c.cancel()
	}

	return c.Context.Err()
}

func newCheckpointContext(t *testing.T, callLimit int) context.Context {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	return &cancelAtCheckpoint{Context: ctx, cancel: cancel, remaining: callLimit}
}

func (c *connectionCloseFailure) Close() error {
	c.calls++
	return c.err
}

func startFTPLocal(t *testing.T) (*ftpLocal, string, int) {
	return startFTPLocalWithBehavior(t, false, "", nil)
}

func startFTPLocalWithBehavior(t *testing.T, mlsdAvailable bool, mlsdPayload string, onListingEnd func(string)) (*ftpLocal, string, int) {
	return startFTPLocalWithRetrieval(t, mlsdAvailable, mlsdPayload, onListingEnd, nil)
}

// startFTPLocalWithRetrieval permite interromper uma operação depois de o
// servidor receber RETR, antes de devolver o fluxo de dados ao cliente.
func startFTPLocalWithRetrieval(t *testing.T, mlsdAvailable bool, mlsdPayload string, onListingEnd, onRetrievalBegin func(string), retrievalFailure ...bool) (*ftpLocal, string, int) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("socket local indisponível: %v", err)
	}

	server := &ftpLocal{
		listener:      listener,
		done:          make(chan struct{}),
		content:       []byte("INFO normal\nERROR selecionado\n"),
		mlsdAvailable: mlsdAvailable, mlsdPayload: mlsdPayload, onListingEnd: onListingEnd,
		onRetrievalBegin: onRetrievalBegin,
		retrievalFailure: len(retrievalFailure) > 0 && retrievalFailure[0],
	}
	go server.serve(t)

	t.Cleanup(func() {
		checkFTPFixtureShutdown(t, listener.Close())

		server.mu.Lock()
		if server.control != nil {
			checkFTPFixtureShutdown(t, server.control.Close())
		}

		server.mu.Unlock()
		<-server.done
	})

	addr := listener.Addr().(*net.TCPAddr)

	return server, addr.IP.String(), addr.Port
}

func (s *ftpLocal) serve(t *testing.T) {
	defer close(s.done)

	conn, err := s.listener.Accept()
	if err != nil {
		return
	}

	s.mu.Lock()
	s.control = conn
	s.mu.Unlock()

	defer func() { checkFTPFixtureShutdown(t, conn.Close()) }()

	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Error(err)
		return
	}

	reader := bufio.NewReader(conn)
	reply := func(format string, args ...any) {
		if _, err := fmt.Fprintf(conn, format+"\r\n", args...); err != nil {
			checkFTPFixtureShutdown(t, err)
			checkFTPFixtureShutdown(t, conn.Close())
		}
	}
	reply("220 Servidor FTP local de teste")

	s.serveCommands(t, reader, reply)
}

func (s *ftpLocal) listing(directory string) string {
	switch directory {
	case "/", "":
		return "drwxr-xr-x 1 user group 0 Nov 20 12:00 logs\r\n" +
			"lrwxrwxrwx 1 user group 5 Nov 20 12:00 atalho -> /logs\r\n"
	case "/logs":
		return fmt.Sprintf("-rw-r--r-- 1 user group %d Nov 20 12:00 SystemOut.log\r\n", len(s.content))
	}

	return ""
}

func (s *ftpLocal) mlsd(directory string) string {
	switch directory {
	case "/", "":
		return "type=dir;modify=20261120120000; logs\r\n" +
			"type=OS.unix=slink;modify=20261120120000; atalho\r\n"
	case "/logs":
		if s.mlsdPayload != "" {
			return s.mlsdPayload
		}

		return fmt.Sprintf("type=file;size=%d;modify=20261120120000; SystemOut.log\r\n", len(s.content))
	}

	return ""
}

func connectLocalFTP(t *testing.T, host string, port int) *Client {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)

	client, err := Connect(ctx, Options{Host: host, Port: port, User: "usuario", Password: "senha-ficticia", TLSServerName: "", TLSRequired: false})
	if err != nil {
		t.Fatalf("a autenticação no servidor FTP local deveria funcionar: %v", err)
	}

	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})

	return client
}

// checkFTPFixtureShutdown aceita encerramentos normais do transporte de teste.
func checkFTPFixtureShutdown(t *testing.T, err error) {
	t.Helper()

	if err != nil && !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
		t.Errorf("falha na fixture FTP: %v", err)
	}
}

func (s *ftpLocal) serveCommands(t *testing.T, reader *bufio.Reader, reply func(string, ...any)) {
	t.Helper()

	var passive net.Listener
	defer func() {
		if passive != nil {
			checkFTPFixtureShutdown(t, passive.Close())
		}
	}()

	var offset int

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}

		line = strings.TrimSpace(line)
		command, argument, _ := strings.Cut(line, " ")

		command = strings.ToUpper(command)
		if s.replyControl(command, argument, reply) {
			continue
		}

		switch command {
		case "EPSV", "PASV":
			passive = prepareFTPPassive(t, passive, command, reply)
		case "REST":
			offset = restartFTPOffset(argument, reply)
		case "LIST", "MLSD", "RETR":
			if !s.transfer(t, &passive, &offset, command, argument, reply) {
				return
			}
		case "QUIT":
			reply("221 Encerrando")
			return
		default:
			reply("502 Comando não implementado")
		}
	}
}

func restartFTPOffset(argument string, reply func(string, ...any)) int {
	offset, err := strconv.Atoi(argument)
	if err != nil || offset < 0 {
		reply("501 Offset inválido")
		return offset
	}

	reply("350 Reinício permitido")

	return offset
}

func prepareFTPPassive(t *testing.T, passive net.Listener, command string, reply func(string, ...any)) net.Listener {
	t.Helper()

	if passive != nil {
		checkFTPFixtureShutdown(t, passive.Close())
	}

	passive, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		reply("425 Canal de dados indisponível")
		return passive
	}

	p := passive.Addr().(*net.TCPAddr).Port
	if command == "EPSV" {
		reply("229 Entering Extended Passive Mode (|||%d|)", p)
	} else {
		reply("227 Entering Passive Mode (127,0,0,1,%d,%d)", p/256, p%256)
	}

	return passive
}

func (s *ftpLocal) transfer(t *testing.T, passive *net.Listener, offset *int, command, argument string, reply func(string, ...any)) bool {
	t.Helper()

	if *passive == nil {
		reply("425 Canal de dados não preparado")
		return true
	}

	if command == "RETR" && argument != "/logs/SystemOut.log" {
		reply("550 Arquivo inexistente")
		return true
	}

	if command == "RETR" && s.onRetrievalBegin != nil {
		s.onRetrievalBegin(argument)
	}

	reply("150 Abrindo canal de dados")

	if err := (*passive).(*net.TCPListener).SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Error(err)
		return false
	}

	data, acceptErr := (*passive).Accept()
	checkFTPFixtureShutdown(t, (*passive).Close())
	*passive = nil

	if acceptErr != nil {
		reply("425 Falha na conexão de dados")
		return true
	}

	transferErr := s.writeFTPData(data, offset, command, argument)

	checkFTPFixtureShutdown(t, data.Close())

	if transferErr != nil {
		checkFTPFixtureShutdown(t, transferErr)
		reply("426 Transferência interrompida")

		return false
	}

	s.finishFTPTransfer(command, argument, reply)

	return true
}

func (s *ftpLocal) writeFTPData(data net.Conn, offset *int, command, argument string) error {
	var transferErr error

	switch command {
	case "RETR":
		if *offset > len(s.content) {
			*offset = len(s.content)
		}

		_, transferErr = data.Write(s.content[*offset:])
		*offset = 0
	case "LIST":
		_, transferErr = io.WriteString(data, s.listing(argument))
	case "MLSD":
		_, transferErr = io.WriteString(data, s.mlsd(argument))
	}

	return transferErr
}

func (s *ftpLocal) finishFTPTransfer(command, argument string, reply func(string, ...any)) {
	if s.onListingEnd != nil && (command == "LIST" || command == "MLSD") && argument == "/logs" {
		s.onListingEnd(argument)
	}

	if command == "RETR" && s.retrievalFailure {
		reply("426 Transferência interrompida")
	} else {
		reply("226 Transferência concluída")
	}
}

func (s *ftpLocal) replyControl(command, argument string, reply func(string, ...any)) bool {
	if s.replyLogin(command, argument, reply) {
		return true
	}

	switch command {
	case "OPTS", "TYPE", "MODE", "STRU", "NOOP":
		reply("200 OK")
	case "SYST":
		reply("215 UNIX Type: L8")
	case "PWD":
		reply("257 \"/\" é o diretório atual")
	case "CWD":
		reply("250 Diretório alterado")
	default:
		return false
	}

	return true
}

func (s *ftpLocal) replyLogin(command, argument string, reply func(string, ...any)) bool {
	switch command {
	case "USER":
		if argument != "usuario" {
			reply("530 Usuário desconhecido")
			return true
		}

		reply("331 Informe a senha")
	case "PASS":
		if argument != "senha-ficticia" {
			reply("530 Autenticação recusada")
			return true
		}

		reply("230 Autenticado")
	case "FEAT":
		reply("211-Features")
		reply(" UTF8")

		if s.mlsdAvailable {
			reply(" MLST type*;size*;modify*;")
		}

		reply("211 End")
	default:
		return false
	}

	return true
}
