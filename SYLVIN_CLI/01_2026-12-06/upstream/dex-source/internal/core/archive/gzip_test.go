package archive

import (
	"bytes"
	"compress/gzip"
	"io"
	"testing"
)

func TestOpenMaybeGZIPRejectsInvalidContent(t *testing.T) {
	// Cenário: CORE-ARCHIVE-005 — Recusa gzip inválido sem devolver descritor
	// Dado um fluxo identificado como gzip com dados inválidos
	// Quando a abertura do descompressor for solicitada
	// Então deve retornar erro sem entregar leitor utilizável

	reader, closer, err := OpenMaybeGZIP("falha.gz", bytes.NewReader([]byte("não é gzip")))
	if err == nil || reader != nil || closer != nil {
		t.Fatalf("gzip inválido deve falhar sem devolver descritor: %v", err)
	}
}

func TestOpenMaybeGZIPPreservesStreamOwnership(t *testing.T) {
	payload := []byte("linha com log\n")

	var compressed bytes.Buffer

	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(payload); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		file string
		data []byte
		gzip bool
	}{
		// Cenário: Lê o arquivo de texto sem descompressão
		{"texto comum", "arquivo.log", payload, false},
		// Cenário: Descomprime o arquivo GZIP e preserva o conteúdo
		{"gzip", "arquivo.log.gz", compressed.Bytes(), true},
		// Cenário: Reconhece a extensão GZIP em letras maiúsculas
		{"uppercase extension", "arquivo.LOG.GZ", compressed.Bytes(), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := bytes.NewReader(tc.data)

			reader, closer, err := OpenMaybeGZIP(tc.file, source)
			if err != nil {
				t.Fatal(err)
			}

			assertGZIPRead(t, reader, closer, source, payload, tc.gzip)
		})
	}
}

func assertGZIPRead(t *testing.T, reader io.Reader, closer io.Closer, source *bytes.Reader, payload []byte, compressed bool) {
	t.Helper()

	if (closer != nil) != compressed {
		t.Fatalf("fechamento do descompressor incorreto: %v", closer)
	}

	actual, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, payload) {
		t.Fatalf("conteúdo diferente: %q", actual)
	}

	if closer != nil {
		if err := closer.Close(); err != nil {
			t.Fatal(err)
		}
	}

	if reader != source && !compressed {
		t.Fatal("arquivo simples deve preservar o leitor original")
	}
}
