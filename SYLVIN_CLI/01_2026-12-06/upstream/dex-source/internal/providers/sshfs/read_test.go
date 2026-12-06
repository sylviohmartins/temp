package sshfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/sftp"
)

type controlledListSFTPSession struct {
	sftpSession
	after func([]os.FileInfo) []os.FileInfo
}

type cancelingSFTPMetadata struct {
	os.FileInfo
	cancel context.CancelFunc
}

func TestSFTPListFiltersTerminalControlNames(t *testing.T) {
	// Cenário: PROV-SFTP-023 — Não exibe nomes remotos com sequências ANSI
	// Dado um servidor SFTP com arquivo cujo nome contém escape de terminal
	// Quando o diretório for listado
	// Então deve omitir entradas que possam alterar a apresentação

	server, source := startSFTPLocal(t, true)

	bad := filepath.Join(server.logs, "\x1b[31m-injetado.log")
	if err := os.WriteFile(bad, []byte("texto de teste"), 0600); err != nil {
		t.Fatal(err)
	}

	client := connectLocalSFTP(t, source)

	entries, err := client.List(context.Background(), server.logs)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 || entries[0].Name != "SystemOut.log" {
		t.Fatalf("listagem não pode exibir nomes com sequências ANSI: %+v", entries)
	}
}

func TestSFTPListIdentifiesLinksWithoutFollowing(t *testing.T) {
	// Cenário: PROV-SFTP-024 — Identifica link remoto sem acessar alvo externo
	// Dado um diretório SFTP com link para arquivo de outra aplicação
	// Quando os metadados forem listados
	// Então deve sinalizar o link sem seguir seu conteúdo nem alterar o alvo

	server, source := startSFTPLocal(t, true)
	secret := filepath.Join(server.home, "outra-aplicacao.log")

	content := []byte("segredo pertencente a outra origem")
	if err := os.WriteFile(secret, content, 0600); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(server.logs, "atalho.log")
	if err := os.Symlink(secret, link); err != nil {
		t.Skipf("symlink não disponível: %v", err)
	}

	client := connectLocalSFTP(t, source)

	entries, err := client.List(context.Background(), server.logs)
	if err != nil {
		t.Fatal(err)
	}

	linkFound := false

	for _, entry := range entries {
		if entry.Name == "atalho.log" {
			linkFound = true

			if !entry.Link || entry.Directory {
				t.Fatalf("entrada simbólica deve ser identificada como link: %+v", entry)
			}
		}
	}

	if !linkFound {
		t.Fatalf("o link deve ser listado como metadado, sem segui-lo: %+v", entries)
	}

	data, err := os.ReadFile(secret)
	if err != nil || !bytes.Equal(data, content) {
		t.Fatalf("arquivo externo deve permanecer intocado: %q / %v", data, err)
	}
}

func TestSFTPOpenRejectsRemovedSource(t *testing.T) {
	// Cenário: PROV-SFTP-025 — Recusa origem SFTP removida após listagem
	// Dado um arquivo de log removido entre descoberta e abertura
	// Quando a transferência solicitar seu conteúdo
	// Então deve informar a origem ausente sem recriar o arquivo

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	filename := filepath.Join(server.logs, "SystemOut.log")
	if err := os.Remove(filename); err != nil {
		t.Fatal(err)
	}

	reader, err := client.Open(context.Background(), filename, 0)
	if reader != nil {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || reader != nil {
		t.Fatalf("arquivo rotacionado antes da abertura deve interromper transferência: %v", err)
	}

	if _, statErr := os.Stat(filename); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("coleta não pode recriar arquivo remoto apagado: %v", statErr)
	}
}

func TestSFTPListMissingDirectoryReturnsError(t *testing.T) {
	// Cenário: PROV-SFTP-026 — Distingue pasta SFTP inexistente de resultado vazio
	// Dado um diretório que não existe no servidor
	// Quando a listagem for solicitada
	// Então deve devolver erro em vez de lista vazia com sucesso

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	entries, err := client.List(context.Background(), filepath.Join(server.logs, "nao-existe"))
	if err == nil || len(entries) != 0 {
		t.Fatalf("não retornar listagem vazia como sucesso para pasta indisponível: %+v / %v", entries, err)
	}
}

func TestSFTPReadRejectsInvalidSources(t *testing.T) {
	// Cenário: PROV-SFTP-027 — Valida tipo de origem e deslocamento antes da leitura
	// Dado um pedido SFTP que aponta para pasta, arquivo ausente ou offset negativo
	// Quando o provider abrir o log
	// Então deve rejeitar o pedido sem devolver conteúdo inválido

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	ctx := context.Background()
	if _, err := client.Open(ctx, server.logs, 0); err == nil || !strings.Contains(err.Error(), "não é um arquivo regular") {
		t.Fatalf("SFTP não pode abrir diretório como conteúdo de log: %v", err)
	}

	missing := filepath.Join(server.logs, "arquivo-ausente.log")
	if _, err := client.Open(ctx, missing, 0); err == nil {
		t.Fatal("arquivo ausente deve ser comunicado ao usuário")
	}

	if _, err := client.Open(ctx, filepath.Join(server.logs, "SystemOut.log"), -1); err == nil ||
		!strings.Contains(err.Error(), "deslocamento de arquivo negativo") {
		t.Fatalf("offset negativo deve ser rejeitado antes de acesso SFTP: %v", err)
	}
}

func TestSFTPReadEnforcesProjectRoots(t *testing.T) {
	// Cenário: PROV-SFTP-028 — Isola listagem e leitura por raízes de projeto
	// Dado um servidor com logs em diretórios de projetos distintos
	// Quando listar ou abrir caminho fora das raízes permitidas
	// Então deve recusar acesso e preservar o arquivo externo

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	ctx := context.Background()

	external := filepath.Join(server.home, "outro-projeto")
	if err := os.Mkdir(external, 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(external, "restrito.log"), []byte("segredo"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := client.List(ctx, external); err == nil {
		t.Fatal("listar pasta fora das raízes aprovadas deve falhar")
	}

	if _, err := client.Open(ctx, filepath.Join(external, "restrito.log"), 0); err == nil {
		t.Fatal("ler arquivo fora das raízes aprovadas deve falhar")
	}

	original, err := os.ReadFile(filepath.Join(external, "restrito.log"))
	if err != nil || string(original) != "segredo" {
		t.Fatalf("tentativa recusada não deve alterar arquivo de outro projeto: %v", err)
	}
}

func TestSFTPReadReportsLinksWithoutFollowing(t *testing.T) {
	// Cenário: PROV-SFTP-029 — Não segue links simbólicos ao ler logs SFTP
	// Dado um link remoto para conteúdo externo ao projeto
	// Quando a listagem e a abertura forem solicitadas
	// Então deve permitir apenas metadados do link, bloqueando leitura do alvo

	server, source := startSFTPLocal(t, true)

	external := filepath.Join(server.home, "fora.log")
	if err := os.WriteFile(external, []byte("restrito"), 0600); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(server.logs, "atalho.log")
	if err := os.Symlink(external, link); err != nil {
		t.Skipf("links não disponíveis: %v", err)
	}

	client := connectLocalSFTP(t, source)

	entries, err := client.List(context.Background(), server.logs)
	if err != nil {
		t.Fatal(err)
	}

	found := false

	for _, entry := range entries {
		if entry.Name == "atalho.log" && entry.Link {
			found = true
		}
	}

	if !found {
		t.Fatalf("SFTP deveria sinalizar arquivo simbólico como link: %+v", entries)
	}

	if reader, err := client.Open(context.Background(), link, 0); err == nil {
		if reader != nil {
			if err := reader.Close(); err != nil {
				t.Error(err)
			}
		}

		t.Fatal("a origem simbólica não pode ser aberta para conteúdo")
	}
}

func TestSFTPReadWithOffsetPreservesBytes(t *testing.T) {
	// Cenário: PROV-SFTP-030 — Preserva bytes e fecha stream em leituras SFTP por offset
	// Dado um log remoto com conteúdo conhecido
	// Quando Open iniciar a leitura a partir de offsets válidos
	// Então deve devolver os bytes esperados, encerrar o stream e não modificar a origem

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	filename := filepath.Join(server.logs, "SystemOut.log")

	original, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}

	for _, offset := range []int64{0, 1, 10, int64(len(original))} {
		reader, err := client.Open(context.Background(), filename, offset)
		if err != nil {
			t.Fatalf("offset %d: %v", offset, err)
		}

		content, readErr := io.ReadAll(reader)

		closeErr := reader.Close()
		if readErr != nil || closeErr != nil || !bytes.Equal(content, original[offset:]) {
			t.Fatalf("leitura parcial incorreta: offset=%d conteúdo=%q erro=%v close=%v", offset, content, readErr, closeErr)
		}
	}

	after, err := os.ReadFile(filename)
	if err != nil || !bytes.Equal(after, original) {
		t.Fatalf("leitura SFTP não pode modificar origem: %v", err)
	}
}

func TestSFTPReadRejectsCanceledOperations(t *testing.T) {
	// Cenário: PROV-SFTP-031 — Não lê conteúdo SFTP após cancelamento
	// Dado um cliente SFTP com contexto já cancelado
	// Quando a leitura do arquivo for solicitada
	// Então deve preservar context.Canceled sem entregar stream

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := client.Open(ctx, filepath.Join(server.logs, "SystemOut.log"), 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("contexto cancelado não pode abrir conteúdo: %v", err)
	}
}

func TestSFTPListDropsMetadataAfterCancellation(t *testing.T) {
	// Cenário: PROV-SFTP-032 — Descarta listagem SFTP após cancelamento tardio
	// Dada uma consulta que é cancelada após receber ou converter metadados
	// Quando a listagem terminar
	// Então deve preservar context.Canceled e não entregar entradas

	for _, stage := range []string{
		// Cenário: Descarta listagem se o cancelamento ocorrer após resposta SFTP
		"depois da resposta",
		// Cenário: Descarta listagem se o cancelamento ocorrer durante conversão de metadados
		"durante a conversão",
	} {
		t.Run(stage, func(t *testing.T) {
			server, source := startSFTPLocal(t, true)
			client := connectLocalSFTP(t, source)

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			original := client.sftp
			client.sftp = controlledListSFTPSession{
				sftpSession: original,
				after: func(items []os.FileInfo) []os.FileInfo {
					if len(items) == 0 {
						t.Fatal("fixture deve fornecer arquivo remoto")
					}

					if stage == "depois da resposta" {
						cancel()
					} else {
						items[0] = cancelingSFTPMetadata{FileInfo: items[0], cancel: cancel}
					}

					return items
				},
			}

			items, err := client.List(ctx, server.logs)
			if !errors.Is(err, context.Canceled) || len(items) != 0 {
				t.Fatalf("metadados obtidos após cancelamento não podem ser entregues: %+v / %v", items, err)
			}
		})
	}
}

func TestSFTPOpenCancellationClosesDescriptor(t *testing.T) {
	// Cenário: PROV-SFTP-033 — Fecha descritor SFTP recebido depois do cancelamento
	// Dado um pedido de abertura cujo contexto é cancelado antes de entregar o stream
	// Quando o servidor retornar o descritor
	// Então deve fechar o arquivo e devolver context.Canceled sem leitor
	// Subteste: "offset-0" — Fecha descritor quando abertura inicial é cancelada
	// Subteste: "offset-5" — Fecha descritor quando abertura com deslocamento é cancelada

	for _, offset := range []int64{0, 5} {
		t.Run(fmt.Sprintf("offset-%d", offset), func(t *testing.T) {
			server, source := startSFTPLocal(t, true)
			client := connectLocalSFTP(t, source)

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			original := client.sftp
			filename := filepath.Join(server.logs, "SystemOut.log")

			var opened *sftp.File

			client.sftp = &failingSFTPServer{
				sftpSession: original,
				onOpen: func(filename string) (*sftp.File, error) {
					file, err := original.Open(filename)
					if err == nil {
						opened = file

						cancel()
					}

					return file, err
				},
			}

			reader, err := client.Open(ctx, filename, offset)
			if reader != nil || !errors.Is(err, context.Canceled) || opened == nil {
				t.Fatalf("arquivo aberto depois de cancelamento não pode ser entregue: reader=%v / err=%v", reader, err)
			}

			if _, err := opened.Read(make([]byte, 1)); err == nil {
				t.Fatal("descritor remoto deve ser fechado ao cancelar")
			}
		})
	}
}

func TestSFTPOpenPrefersCancellationOverServerError(t *testing.T) {
	// Cenário: PROV-SFTP-034 — Prioriza cancelamento quando abertura SFTP também falha
	// Dado um erro de servidor concorrente com cancelamento
	// Quando a abertura do log retornar
	// Então deve preservar context.Canceled sem entregar leitor

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	original := client.sftp
	client.sftp = &failingSFTPServer{
		sftpSession: original,
		onOpen: func(string) (*sftp.File, error) {
			cancel()
			return nil, errors.New("erro de leitura após cancelamento")
		},
	}

	reader, err := client.Open(ctx, filepath.Join(server.logs, "SystemOut.log"), 0)
	if reader != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento precisa ser identificado sem entregar descritor: %v / %v", reader, err)
	}
}

func TestSFTPOpenRejectsDirectory(t *testing.T) {
	// Cenário: Recusa abertura de diretório como arquivo SFTP
	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	reader, err := client.Open(context.Background(), server.logs, 0)
	if reader != nil {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || reader != nil || !strings.Contains(err.Error(), "não é um arquivo regular") {
		t.Fatalf("não permitir leitura de diretório pelo comando de coleta: %v", err)
	}
}

func TestSFTPReadRejectsNegativeOffsetBeforeOpen(t *testing.T) {
	// Cenário: Recusa deslocamento negativo antes de abrir o arquivo SFTP
	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	reader, err := client.Open(context.Background(), filepath.Join(server.logs, "SystemOut.log"), -1)
	if reader != nil {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || !strings.Contains(err.Error(), "deslocamento de arquivo negativo") {
		t.Fatalf("offset inválido não pode iniciar leitura remota: %v", err)
	}
}

func TestSFTPOpenRejectsClosedDescriptorAtOffset(t *testing.T) {
	// Cenário: Recusa descritor SFTP encerrado antes de posicionar leitura parcial

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	filename := filepath.Join(server.logs, "SystemOut.log")
	original := client.sftp
	openCalls := 0
	client.sftp = &failingSFTPServer{
		sftpSession: original,
		onOpen: func(name string) (*sftp.File, error) {
			openCalls++

			if name != filename {
				t.Fatalf("unexpected source: %q", name)
			}

			file, err := original.Open(name)
			if err != nil {
				t.Fatal(err)
			}

			// Entrega um descritor real já encerrado para exercitar a
			// proteção defensiva do Seek, sem simular erro do servidor.
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}

			return file, nil
		},
	}

	reader, err := client.Open(context.Background(), filename, 1)
	if reader != nil {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}

	if reader != nil || !errors.Is(err, os.ErrClosed) || openCalls != 1 {
		t.Fatalf("closed descriptor must not be returned: calls=%d err=%v", openCalls, err)
	}

	// A falha de posicionamento não encerra toda a sessão SFTP.
	client.sftp = original

	reader, err = client.Open(context.Background(), filename, 1)
	if err != nil {
		t.Fatal(err)
	}

	content, readErr := io.ReadAll(reader)

	closeErr := reader.Close()
	if readErr != nil || closeErr != nil || !bytes.Equal(content, server.content[1:]) {
		t.Fatalf("subsequent read must preserve source: read=%v close=%v", readErr, closeErr)
	}
}

func (s controlledListSFTPSession) ReadDirContext(ctx context.Context, directory string) ([]os.FileInfo, error) {
	items, err := s.sftpSession.ReadDirContext(ctx, directory)
	if err != nil {
		return nil, err
	}

	return s.after(items), nil
}

func (m cancelingSFTPMetadata) Name() string {
	m.cancel()
	return m.FileInfo.Name()
}
