package ftpfs

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestFTPRootListsLinksWithoutFollowingThem(t *testing.T) {
	// Cenário: PROV-FTP-029 — Lista raízes FTP preservando tipos de entrada
	// Dada uma árvore FTP com arquivos, pastas e links simbólicos
	// Quando a raiz autorizada for consultada
	// Então deve identificar os tipos de entrada sem acessar conteúdo dos links

	_, host, port := startFTPLocal(t)
	client := connectLocalFTP(t, host, port)

	items, err := client.List(context.Background(), "/")
	if err != nil {
		t.Fatal(err)
	}

	var folder, link bool

	for _, entry := range items {
		if entry.Name == "logs" && entry.Directory && !entry.Link {
			folder = true
		}

		if entry.Name == "atalho" && entry.Link && !entry.Directory {
			link = true
		}
	}

	if !folder || !link {
		t.Fatalf("listagem da raiz precisa preservar tipos de arquivos e links: %+v", items)
	}
}

func TestFTPRejectsMissingAndNonDirectoryPaths(t *testing.T) {
	// Cenário: PROV-FTP-030 — Recusa tratar arquivo ou caminho ausente como diretório
	// Dado um caminho FTP ausente ou correspondente a arquivo comum
	// Quando o provider tentar listá-lo como diretório
	// Então deve retornar erro sem listar conteúdo indevido

	_, host, port := startFTPLocal(t)

	client := connectLocalFTP(t, host, port)
	for _, path := range []string{"/outro-projeto", "/logs/SystemOut.log"} {
		_, err := client.List(context.Background(), path)
		if err == nil {
			t.Fatalf("caminho %s não pode ser tratado como diretório remoto", path)
		}
	}
}

func TestFTPMissingFilePropagatesServerError(t *testing.T) {
	// Cenário: PROV-FTP-031 — Propaga erro de arquivo FTP ausente
	// Dado um arquivo que não existe no servidor FTP
	// Quando a leitura for solicitada
	// Então deve retornar falha sem stream utilizável

	_, host, port := startFTPLocal(t)
	client := connectLocalFTP(t, host, port)

	stream, err := client.Open(context.Background(), "/logs/inexistente.log", 0)
	if stream != nil {
		if err := stream.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || !strings.Contains(err.Error(), "falha na leitura do arquivo FTP") {
		t.Fatalf("FTP não pode retornar stream para arquivo remoto ausente: %v", err)
	}
}

// Um contexto cancelado durante a inspeção de componentes não permite que
// a próxima consulta seja anunciada como válida ou prossiga para RETR.
func TestFTPPathCancellationStopsListing(t *testing.T) {
	// Cenário: PROV-FTP-032 — Interrompe listagem quando inspeção de caminho é cancelada
	// Dado um contexto cancelado durante a verificação de componentes FTP
	// Quando a listagem continuar
	// Então deve retornar context.Canceled e nenhuma entrada

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, host, port := startFTPLocalWithBehavior(t, false, "", func(directory string) {
		if directory == "/logs" {
			cancel()
		}
	})
	client := connectLocalFTP(t, host, port)

	entries, err := client.List(ctx, "/logs/subdiretorio")
	if !errors.Is(err, context.Canceled) || len(entries) != 0 {
		t.Fatalf("cancelamento durante LIST de um componente deve prevalecer: %+v / %v", entries, err)
	}
}

func TestFTPPathCancellationSkipsRetrieval(t *testing.T) {
	// Cenário: PROV-FTP-033 — Evita RETR após cancelar inspeção FTP
	// Dado um cancelamento durante validação do caminho remoto
	// Quando o provider tentar recuperar o arquivo
	// Então deve preservar context.Canceled sem entregar leitor

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, host, port := startFTPLocalWithBehavior(t, false, "", func(directory string) {
		if directory == "/logs" {
			cancel()
		}
	})
	client := connectLocalFTP(t, host, port)

	reader, err := client.Open(ctx, "/logs/subdiretorio/SystemOut.log", 0)
	if reader != nil {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}

	if reader != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("contexto cancelado durante inspeção FTP deve impedir abertura: %v", err)
	}
}

func TestFTPRootPathHonorsCancellation(t *testing.T) {
	// Cenário: PROV-FTP-034 — Respeita cancelamento mesmo na raiz FTP
	// Dado um contexto cancelado durante validação de /
	// Quando o provider verificar a raiz remota
	// Então deve retornar context.Canceled

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client := &Client{}
	if err := client.checkSymlinkParents(ctx, "/", true); !errors.Is(err, context.Canceled) {
		t.Fatalf("caminho raiz não pode contornar cancelamento: %v", err)
	}
}

func TestFTPReadAtEOFReturnsNoExtraBytes(t *testing.T) {
	// Cenário: Não lê bytes adicionais após o final do arquivo FTP
	server, host, port := startFTPLocal(t)
	client := connectLocalFTP(t, host, port)

	stream, err := client.Open(context.Background(), "/logs/SystemOut.log", int64(len(server.content)))
	if err != nil {
		t.Fatal(err)
	}

	payload, err := io.ReadAll(stream)
	if err := stream.Close(); err != nil {
		t.Error(err)
	}

	if err != nil || len(payload) != 0 {
		t.Fatalf("leitura a partir de EOF deve produzir arquivo vazio: %q / %v", payload, err)
	}
}
