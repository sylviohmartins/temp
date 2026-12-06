package archive

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

type partiallyFailingWriter struct {
	max int
	err error
}

func TestLazyZIPEntryCompressesAndHashesOriginalContent(t *testing.T) {
	// Cenário: CORE-ARCHIVE-001 — Compacta dados e calcula hash do conteúdo original
	// Dada uma entrada ZIP com dois trechos de log
	// Quando os trechos forem escritos e o pacote for fechado
	// Então a entrada deve preservar o conteúdo e o nome do arquivo
	// E deve informar tamanho e SHA-256 dos bytes originais

	var output bytes.Buffer

	z := zip.NewWriter(&output)
	modified := time.Date(2026, time.November, 19, 10, 0, 0, 0, time.UTC)

	entry := NewLazyZIPEntry(z, "server/arquivo.log", modified)
	if _, err := entry.Write([]byte("primeiro\n")); err != nil {
		t.Fatal(err)
	}

	if _, err := entry.Write([]byte("segundo\n")); err != nil {
		t.Fatal(err)
	}

	if err := z.Close(); err != nil {
		t.Fatal(err)
	}

	content := []byte("primeiro\nsegundo\n")

	checksum := sha256.Sum256(content)
	if entry.Written() != int64(len(content)) || entry.SHA256() != hex.EncodeToString(checksum[:]) {
		t.Fatal("tamanho ou hash da entrada incorreto")
	}

	reader, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}

	if len(reader.File) != 1 || reader.File[0].Name != "server/arquivo.log" {
		t.Fatalf("entradas inesperadas: %+v", reader.File)
	}

	r, err := reader.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()

	actual, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(actual, content) {
		t.Fatalf("conteúdo inválido: %q (%v)", actual, err)
	}
}

func TestLazyZIPEntrySkipsEmptyContent(t *testing.T) {
	// Cenário: CORE-ARCHIVE-007 — Não cria entrada ZIP sem dados
	// Dado um pacote com escrita vazia para uma entrada
	// Quando o pacote for encerrado
	// Então não deve incluir entrada vazia indevida

	var output bytes.Buffer

	z := zip.NewWriter(&output)

	entry := NewLazyZIPEntry(z, "vazio.log", time.Time{})
	if n, err := entry.Write(nil); err != nil || n != 0 {
		t.Fatalf("escrita vazia inesperada: %d %v", n, err)
	}

	if err := z.Close(); err != nil {
		t.Fatal(err)
	}

	reader, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}

	if len(reader.File) != 0 || entry.Written() != 0 {
		t.Fatal("entrada vazia publicada indevidamente")
	}
}

// A biblioteca archive/zip não garante erro imediato quando CreateHeader
// é chamado após Writer.Close. O ciclo de vida é controlado pelo ZIPArchive
// chamador, que impede Add após Finish. Aqui testamos falhas reais na
// criação de entradas enquanto a operação de compactação está ativa.
func TestZIPEntryRejectsCompressorInitializationFailure(t *testing.T) {
	// Cenário: CORE-ARCHIVE-008 — Preserva falha ao iniciar compressor ZIP
	// Dado um compressor que falha antes de aceitar bytes
	// Quando a entrada ZIP tentar iniciar a escrita
	// Então deve preservar a causa e contabilizar zero bytes sem incluir a entrada no pacote

	var output bytes.Buffer

	writer := zip.NewWriter(&output)
	failure := errors.New("não foi possível inicializar compressor")

	writer.RegisterCompressor(zip.Deflate, func(io.Writer) (io.WriteCloser, error) {
		return nil, failure
	})
	entry := NewLazyZIPEntry(writer, "192.0.2.10/SystemOut.log", time.Time{})

	n, err := entry.Write([]byte("ERROR evento em análise"))
	if !errors.Is(err, failure) || n != 0 || entry.Written() != 0 {
		t.Fatalf("falha de compressão não pode confirmar bytes: %d / %v", n, err)
	}

	emptyHash := sha256.Sum256(nil)
	if entry.SHA256() != hex.EncodeToString(emptyHash[:]) {
		t.Fatal("falha ao criar entrada não pode contabilizar dados como gravados")
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("falha de criação não deveria impedir o encerramento do pacote vazio: %v", err)
	}

	archive, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil || len(archive.File) != 0 {
		t.Fatalf("entrada recusada não pode aparecer no pacote final: %v", err)
	}
}

func TestZIPEntryRejectsOversizedNameBeforeWriting(t *testing.T) {
	// Cenário: CORE-ARCHIVE-003 — Recusa entrada ZIP com nome fora do limite
	// Dado um nome de entrada maior que o permitido pelo formato ZIP
	// Quando a entrada receber dados para escrita
	// Então deve rejeitar a gravação sem contabilizar bytes
	// E não deve produzir saída nem alterar o hash do conteúdo vazio

	var output bytes.Buffer

	writer := zip.NewWriter(&output)
	entry := NewLazyZIPEntry(writer, strings.Repeat("x", 1<<16), time.Time{})

	n, err := entry.Write([]byte("conteúdo que não pode ser incluído"))
	if err == nil || n != 0 || entry.Written() != 0 {
		t.Fatalf("metadados fora do formato ZIP não podem resultar em escrita: %d / %v", n, err)
	}

	// Mesmo ao rejeitar um cabeçalho, archive/zip pode reter metadados
	// internos. O chamador deve abortar o pacote, nunca finalizá-lo.
	if output.Len() != 0 {
		t.Fatalf("cabeçalho rejeitado não pode emitir bytes para publicação: %d", output.Len())
	}

	emptyHash := sha256.Sum256(nil)
	if entry.SHA256() != hex.EncodeToString(emptyHash[:]) {
		t.Fatal("dados recusados não podem afetar o hash da entrada")
	}
}

func TestZIPEntryDetectsShortWrite(t *testing.T) {
	// Cenário: CORE-ARCHIVE-002 — Detecta escrita parcial e contabiliza somente bytes aceitos
	// Dado um escritor que aceita menos bytes sem retornar erro
	// Quando uma entrada ZIP receber o conteúdo
	// Então deve retornar io.ErrShortWrite e registrar apenas os bytes confirmados
	// E o SHA-256 deve corresponder aos bytes efetivamente aceitos

	var output bytes.Buffer

	entry := NewLazyZIPEntry(zip.NewWriter(&output), "servidor/SystemOut.log", time.Time{})
	// Simula um compressor ou dispositivo que reconheceu apenas parte dos bytes,
	// embora tenha retornado erro nil. O tamanho e SHA são dos bytes confirmados.
	entry.writer = partiallyFailingWriter{max: 3}

	n, err := entry.Write([]byte("ERRO"))
	if !errors.Is(err, io.ErrShortWrite) || n != 3 || entry.Written() != 3 {
		t.Fatalf("gravação parcial não pode parecer cópia integral: %d / %d / %v", n, entry.Written(), err)
	}

	checksum := sha256.Sum256([]byte("ERR"))
	if entry.SHA256() != hex.EncodeToString(checksum[:]) {
		t.Fatal("hash deve refletir exclusivamente os bytes aceitos pelo destino")
	}
}

func TestZIPEntryPreservesWriteErrorAndAcceptedBytes(t *testing.T) {
	// Cenário: CORE-ARCHIVE-009 — Contabiliza somente bytes aceitos após falha de escrita ZIP
	// Dado um destino que aceita parte dos bytes e retorna erro
	// Quando uma entrada ZIP gravar seu conteúdo
	// Então deve preservar a causa e registrar somente os bytes aceitos

	var output bytes.Buffer

	entry := NewLazyZIPEntry(zip.NewWriter(&output), "servidor/SystemOut.log", time.Time{})
	failure := errors.New("armazenamento temporário indisponível")
	entry.writer = partiallyFailingWriter{max: 2, err: failure}

	n, err := entry.Write([]byte("ERRO"))
	if !errors.Is(err, failure) || n != 2 || entry.Written() != 2 {
		t.Fatalf("falha de gravação não pode ocultar bytes parcialmente aceitos: %d / %d / %v", n, entry.Written(), err)
	}
}

func (w partiallyFailingWriter) Write(p []byte) (int, error) {
	return min(len(p), w.max), w.err
}
