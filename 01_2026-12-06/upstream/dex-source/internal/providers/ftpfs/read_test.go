package ftpfs

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jlaffaye/ftp"
)

// O tamanho é recebido por protocolo, não pela estrutura simulada de uma
// função. A verificação deve ocorrer também com um servidor FTP local.
func TestFTPRejectsMLSDSizeOverflow(t *testing.T) {
	// Cenário: PROV-FTP-035 — Recusa tamanho de arquivo fora de int64 em MLSD
	// Dado um servidor FTP que anuncia tamanho maior que int64
	// Quando os metadados forem convertidos
	// Então deve rejeitar o registro sem publicar entradas

	payload := "type=file;size=9223372036854775808;modify=20261120120000; SystemOut.log\r\n"
	_, host, port := startFTPLocalWithBehavior(t, true, payload, nil)
	client := connectLocalFTP(t, host, port)

	files, err := client.List(context.Background(), "/logs")
	if err == nil || len(files) != 0 || !strings.Contains(err.Error(), "excede o limite suportado") {
		t.Fatalf("servidor FTP não pode injetar tamanho que ultrapasse int64: %+v / %v", files, err)
	}
}

// Cancelar depois da resposta de dados, mas antes do fechamento do comando,
// impede que uma listagem já recebida seja anunciada como resultado válido.
func TestFTPListingDropsMetadataOnLateCancellation(t *testing.T) {
	// Cenário: PROV-FTP-036 — Não publica metadados FTP após cancelamento tardio
	// Dada uma listagem FTP cancelada no final da transferência
	// Quando o resultado for entregue
	// Então deve preservar context.Canceled e não devolver entradas

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, host, port := startFTPLocalWithBehavior(t, false, "", func(string) {
		cancel()
	})
	client := connectLocalFTP(t, host, port)

	files, err := client.List(ctx, "/logs")
	if !errors.Is(err, context.Canceled) || len(files) != 0 {
		t.Fatalf("cancelamento durante fim da resposta FTP deve impedir listagem de sucesso: %+v / %v", files, err)
	}
}

func TestFTPListingFiltersUnsafeMetadata(t *testing.T) {
	// Cenário: PROV-FTP-004 — Descarta entradas FTP inválidas preservando metadados legítimos
	// Dada uma listagem FTP com nomes inseguros, entradas nulas e arquivos válidos
	// Quando as entradas forem convertidas para metadados remotos
	// Então deve descartar os nomes inválidos e preservar três entradas legítimas
	// E deve manter caminhos, tamanhos e tipos dos objetos aceitos

	modified := time.Date(2026, 11, 20, 10, 30, 0, 0, time.UTC)

	entries, err := convertFTPEntries("/logs", []*ftp.Entry{
		nil,
		{Name: "..", Type: ftp.EntryTypeFolder},
		{Name: "../outro-projeto", Type: ftp.EntryTypeFile, Size: 30},
		{Name: "com\\barra.log", Type: ftp.EntryTypeFile, Size: 30},
		{Name: "SystemOut.log", Type: ftp.EntryTypeFile, Size: 2048, Time: modified},
		{Name: "jvm", Type: ftp.EntryTypeFolder},
		{Name: "atual.log", Type: ftp.EntryTypeLink},
	})
	if err != nil || len(entries) != 3 {
		t.Fatalf("servidor FTP não pode incluir nomes inválidos ou objetos nulos: %+v / %v", entries, err)
	}

	if entries[0].Path != "/logs/SystemOut.log" || entries[0].Size != 2048 ||
		entries[0].Directory || entries[0].Link || !entries[0].Modified.Equal(modified) {
		t.Fatalf("metadados do arquivo legítimo devem ser preservados: %+v", entries[0])
	}

	if entries[1].Path != "/logs/jvm" || !entries[1].Directory ||
		entries[2].Path != "/logs/atual.log" || !entries[2].Link {
		t.Fatalf("diretórios e links legítimos devem permanecer identificados: %+v", entries)
	}
}

func TestFTPRejectsRemoteSizeIntegerOverflow(t *testing.T) {
	// Cenário: PROV-FTP-037 — Não converte tamanho remoto excedente em valor negativo
	// Dado um tamanho FTP fora do intervalo representável
	// Quando a listagem processar metadados
	// Então deve rejeitar o tamanho em vez de permitir overflow

	entries, err := convertFTPEntries("/logs", []*ftp.Entry{
		{Name: "SystemOut.log", Type: ftp.EntryTypeFile, Size: uint64(math.MaxInt64) + 1},
	})
	if err == nil || len(entries) != 0 || !strings.Contains(err.Error(), "excede o limite suportado") {
		t.Fatalf("tamanho anunciado fora de int64 não pode ser convertido nem aceito: %+v / %v", entries, err)
	}
}

func TestFTPListingDropsMetadataAfterConversionCancellation(t *testing.T) {
	// Cenário: PROV-FTP-038 — Descarta listagem após cancelamento na conversão
	// Dado um contexto cancelado depois de converter os metadados FTP
	// Quando a listagem terminar
	// Então deve devolver context.Canceled sem entradas

	_, host, port := startFTPLocal(t)
	client := connectLocalFTP(t, host, port)

	// A oitava inspeção ocorre após converter a listagem real recebida.
	ctx := newCheckpointContext(t, 8)

	items, err := client.List(ctx, "/logs")
	if len(items) != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("metadados não podem ser entregues após cancelar: %+v / %v", items, err)
	}
}

func TestFTPReadPreservesCancellationOverRETRError(t *testing.T) {
	// Cenário: PROV-FTP-039 — Prioriza cancelamento durante falha de RETR
	// Dada uma falha RETR concorrente ao cancelamento
	// Quando a abertura do arquivo terminar
	// Então deve preservar context.Canceled sem devolver leitor

	_, host, port := startFTPLocal(t)
	client := connectLocalFTP(t, host, port)

	// RETR informa arquivo ausente. O cancelamento simultâneo deve
	// permanecer reconhecível, mesmo quando o servidor devolve outro erro.
	ctx := newCheckpointContext(t, 7)

	reader, err := client.Open(ctx, "/logs/arquivo-ausente.log", 0)
	if reader != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("falha RETR com cancelamento não deve devolver leitor: %v / %v", reader, err)
	}
}

func TestFTPCanceledReadPreservesTransferFailure(t *testing.T) {
	// Cenário: Preserva cancelamento e resposta negativa ao encerrar leitura FTP
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, host, port := startFTPLocalWithRetrieval(t, false, "", nil, func(string) {
		cancel()
	}, true)
	client := connectLocalFTP(t, host, port)

	reader, err := client.Open(ctx, "/logs/SystemOut.log", 0)
	if reader != nil || !errors.Is(err, context.Canceled) ||
		!strings.Contains(err.Error(), "falha ao fechar leitura FTP cancelada") ||
		!strings.Contains(err.Error(), "426") {
		t.Fatalf("cancelamento e falha de encerramento devem ser preservados: %v / %v", reader, err)
	}

	entries, err := client.List(context.Background(), "/logs")
	if err != nil || len(entries) != 1 || entries[0].Name != "SystemOut.log" {
		t.Fatalf("canal de controle deve permanecer sincronizado: %+v / %v", entries, err)
	}
}
