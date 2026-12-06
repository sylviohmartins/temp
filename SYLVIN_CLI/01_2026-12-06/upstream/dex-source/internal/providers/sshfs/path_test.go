package sshfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSFTPRejectsMissingAuthProfile(t *testing.T) {
	// Cenário: PROV-SFTP-014 — Recusa conexão SFTP sem perfil de autenticação
	// Dado um servidor SFTP local sem perfil de credencial
	// Quando a conexão for solicitada
	// Então deve falhar sem iniciar uma sessão válida

	_, source := startSFTPLocal(t, true)
	source.Auth = nil

	client, err := Connect(context.Background(), source, "")
	if err == nil || client != nil || !strings.Contains(err.Error(), "perfil de autenticação") {
		t.Fatalf("perfil SSH ausente deve impedir qualquer negociação: %v", err)
	}
}

func TestSFTPRejectsMissingKnownHosts(t *testing.T) {
	// Cenário: PROV-SFTP-015 — Exige known_hosts na conexão SFTP
	// Dado um servidor local cujo arquivo known_hosts está ausente
	// Quando a conexão SSH for solicitada
	// Então deve recusar a configuração sem devolver cliente

	home := t.TempDir()
	t.Setenv("HOME", home)

	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0700); err != nil {
		t.Fatal(err)
	}

	client, err := Connect(context.Background(), testSFTPSourceOptions(0), "senha-ficticia")
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if !errors.Is(err, os.ErrNotExist) || client != nil || !strings.Contains(err.Error(), "known_hosts obrigatório") {
		t.Fatalf("identidade SSH não cadastrada não pode ser aceita: %v", err)
	}
}

func TestSFTPRejectsMissingPasswordBeforeDial(t *testing.T) {
	// Cenário: PROV-SFTP-016 — Não autentica SFTP sem senha disponível
	// Dado um servidor SSH cuja senha necessária não foi fornecida
	// Quando o provider iniciar conexão
	// Então deve recusar a tentativa sem cliente autenticado

	_, source := startSFTPLocal(t, true)

	client, err := Connect(context.Background(), source, "")
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || client != nil || !strings.Contains(err.Error(), "senha SSH indisponível") {
		t.Fatalf("senha não disponível deve recusar conexão sem transmiti-la: %v", err)
	}
}

func TestSFTPRejectsMissingAndNonDirectoryPaths(t *testing.T) {
	// Cenário: PROV-SFTP-018 — Diferencia ausência, arquivo e diretório na leitura SFTP
	// Dado um servidor com arquivo regular e caminhos não existentes
	// Quando listar ou abrir entradas inválidas
	// Então deve retornar erro sem tratar arquivo como pasta nem inventar conteúdo

	server, source := startSFTPLocal(t, true)

	client := connectLocalSFTP(t, source)
	if _, err := client.List(context.Background(), filepath.Join(server.logs, "SystemOut.log")); err == nil {
		t.Fatal("arquivo comum não pode ser listado como diretório")
	}

	if _, err := client.List(context.Background(), filepath.Join(server.logs, "inexistente")); err == nil {
		t.Fatal("pasta inexistente não deve ser reportada como vazia")
	}

	if _, err := client.Open(context.Background(), filepath.Join(server.logs, "inexistente.log"), 0); err == nil {
		t.Fatal("arquivo ausente não pode ser aberto")
	}
}

func TestSFTPMkdirAllCreatesDirectoriesIdempotently(t *testing.T) {
	// Cenário: PROV-SFTP-019 — Cria diretórios autorizados idempotentemente por SFTP
	// Dado um destino remoto com partes do caminho já existentes
	// Quando MkdirAll criar o restante mais de uma vez
	// Então deve preservar a árvore e recusar arquivo comum como diretório

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	nested := filepath.Join(server.dest, "2026", "novembro", "jvm")
	if err := client.MkdirAll(context.Background(), nested); err != nil {
		t.Fatal(err)
	}

	if err := client.MkdirAll(context.Background(), nested); err != nil {
		t.Fatalf("criação repetida deve preservar diretórios existentes: %v", err)
	}

	info, err := os.Stat(nested)
	if err != nil || !info.IsDir() {
		t.Fatalf("subdiretório não foi criado: %v", err)
	}

	if err := client.MkdirAll(context.Background(), filepath.Join(server.logs, "SystemOut.log", "invalido")); err == nil {
		t.Fatal("arquivo regular não pode ser tratado como diretório para publicação")
	}

	data, err := os.ReadFile(filepath.Join(server.logs, "SystemOut.log"))
	if err != nil || !bytes.Equal(data, server.content) {
		t.Fatalf("tentativa rejeitada não pode modificar o arquivo de origem: %v", err)
	}
}

func TestSFTPMkdirAllChecksRootAndCancellation(t *testing.T) {
	// Cenário: PROV-SFTP-020 — Recusa diretório fora da raiz ou após cancelamento
	// Dado um destino SFTP externo à raiz ou com contexto cancelado
	// Quando a criação de pasta for solicitada
	// Então deve recusar a alteração e não criar diretório indevido

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	other := filepath.Join(server.home, "fora-dos-diretorios")
	if err := client.MkdirAll(context.Background(), other); err == nil {
		t.Fatal("destino fora da raiz permitida não pode ser criado")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	target := filepath.Join(server.dest, "operacao-cancelada")
	if err := client.MkdirAll(ctx, target); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento deve impedir criação: %v", err)
	}

	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("diretório cancelado não pode ser criado: %v", err)
	}
}

func TestSFTPChecksCancellationBeforeHandshake(t *testing.T) {
	// Cenário: PROV-SFTP-022 — Impede handshake SFTP com contexto cancelado
	// Dado um contexto cancelado antes da autenticação SSH
	// Quando a conexão SFTP for solicitada
	// Então deve preservar context.Canceled sem prosseguir com handshake

	_, source := startSFTPLocal(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client, err := Connect(ctx, source, "senha-ficticia")
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("conexão SSH com contexto cancelado não deve negociar autenticação: %v", err)
	}
}

func TestSFTPRejectsUnavailableConnection(t *testing.T) {
	// Cenário: Propaga indisponibilidade da conexão SFTP
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".ssh"), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, ".ssh", "known_hosts"), nil, 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", root)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}

	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	source := testSFTPSourceOptions(port)

	client, err := Connect(context.Background(), source, "senha-ficticia")
	if client != nil {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || !strings.Contains(err.Error(), "falha na conexão SSH") {
		t.Fatalf("servidor de rede indisponível deve produzir erro de conexão: %v", err)
	}
}

func TestSFTPCanonicalIgnoresUnrelatedRoots(t *testing.T) {
	// Cenário: Lê origem autorizada sem consultar raízes inválidas ou não relacionadas

	for _, tc := range []struct {
		name  string
		roots func(*sftpLocal) []string
	}{
		// Cenário: Não consulta raiz indisponível de outro projeto
		{"unavailable", func(s *sftpLocal) []string {
			return []string{filepath.Join(s.home, "missing"), s.logs}
		}},
		// Cenário: Ignora raiz inválida mesmo quando sua normalização inclui a origem
		{"invalid", func(s *sftpLocal) []string {
			return []string{s.home + "/missing/../logs", s.logs}
		}},
		// Cenário: Resolve somente a raiz mais específica entre autorizações sobrepostas
		{"overlapping", func(s *sftpLocal) []string {
			return []string{s.home, s.logs}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, options := startSFTPLocal(t, true)
			options.Roots = tc.roots(server)
			client := connectLocalSFTP(t, options)
			target := filepath.Join(server.logs, "SystemOut.log")
			original := client.sftp

			var resolved []string

			client.sftp = &failingSFTPServer{sftpSession: original, onRealPath: func(name string) (string, error) {
				resolved = append(resolved, name)
				if name != target && name != server.logs {
					return "", os.ErrNotExist
				}

				return original.RealPath(name)
			}}

			reader, err := client.Open(context.Background(), target, 0)
			if err != nil || reader == nil {
				t.Fatalf("authorized source must remain readable: %v", err)
			}

			assertCanonicalContent(t, reader, server.content)

			if !slices.Equal(resolved, []string{target, server.logs}) {
				t.Fatalf("unexpected canonical resolutions: %v", resolved)
			}
		})
	}
}

func TestSFTPCanonicalRejectsInconsistentAuthorization(t *testing.T) {
	// Cenário: Não amplia autorização quando o caminho canônico diverge da raiz selecionada

	for _, tc := range []struct {
		name    string
		resolve func(*sftpLocal, string) (string, string)
	}{
		// Cenário: Recusa resolução dentro de outra raiz autorizada
		{"other-root", func(s *sftpLocal, _ string) (string, string) {
			return filepath.Join(s.dest, "SystemOut.log"), s.logs
		}},
		// Cenário: Recusa resolução que escapa da raiz específica para uma raiz ampla
		{"broader-root", func(s *sftpLocal, _ string) (string, string) {
			return filepath.Join(s.home, "SystemOut.log"), s.logs
		}},
		// Cenário: Recusa resposta canônica relativa
		{"relative-path", func(s *sftpLocal, _ string) (string, string) {
			return "SystemOut.log", s.logs
		}},
		// Cenário: Recusa componentes relativos na resposta do servidor
		{"traversal", func(s *sftpLocal, _ string) (string, string) {
			return s.logs + "/nested/../SystemOut.log", s.logs
		}},
		// Cenário: Recusa raiz canônica relativa ou vazia
		{"invalid-root", func(_ *sftpLocal, target string) (string, string) {
			return target, ""
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, options := startSFTPLocal(t, true)
			options.Roots = []string{server.home, server.dest, server.logs}
			client := connectLocalSFTP(t, options)
			target := filepath.Join(server.logs, "SystemOut.log")
			real, realRoot := tc.resolve(server, target)
			original := client.sftp
			client.sftp = &failingSFTPServer{sftpSession: original, onRealPath: func(name string) (string, error) {
				switch name {
				case target:
					return real, nil
				case server.logs:
					return realRoot, nil
				default:
					return original.RealPath(name)
				}
			}}

			reader, err := client.Open(context.Background(), target, 0)
			assertCanonicalRejection(t, reader, err)
		})
	}
}

func testSFTPSourceOptions(port int) Options {
	return Options{
		Address: "127.0.0.1", Port: port,
		Roots: []string{"/logs"}, Auth: &Auth{Method: "password", User: "usuario"},
	}
}

func assertCanonicalContent(t *testing.T, reader io.ReadCloser, expected []byte) {
	t.Helper()

	content, readErr := io.ReadAll(reader)

	closeErr := reader.Close()
	if readErr != nil || closeErr != nil || !bytes.Equal(content, expected) {
		t.Fatalf("unexpected source content: %q / %v / %v", content, readErr, closeErr)
	}
}

func assertCanonicalRejection(t *testing.T, reader io.ReadCloser, err error) {
	t.Helper()

	if reader != nil {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}

	if reader != nil || err == nil || !strings.Contains(err.Error(), "fora da raiz SFTP autorizada") {
		t.Fatalf("inconsistent canonical path must not deliver a stream: %v / %v", reader, err)
	}
}
