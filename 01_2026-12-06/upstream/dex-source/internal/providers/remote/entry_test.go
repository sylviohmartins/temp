package remote

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

type metadataClient struct {
	entries   []Entry
	cause     error
	directory string
}

func TestVerifyEntryStableChecksMetadataWithoutReading(t *testing.T) {
	// Cenário: PROV-REMOTE-003 — Detecta alterações nos metadados de arquivos remotos
	// Dado um arquivo remoto com nome, tamanho e data conhecidos
	// Quando a estabilidade for conferida contra a listagem do diretório
	// Então deve aceitar metadados intactos e rejeitar remoção ou alterações
	// E deve consultar somente o diretório da origem

	modified := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

	original := Entry{
		Name: "SystemOut.log", Path: "/logs/was/SystemOut.log",
		Size: 123, Modified: modified,
	}
	for _, tc := range []struct {
		name    string
		entries []Entry
		want    string
	}{
		// Cenário: Aceita arquivo com metadados preservados
		{"arquivo inalterado", []Entry{{Name: "outro.log"}, original}, ""},
		// Cenário: Recusa arquivo removido entre descoberta e verificação
		{"arquivo removido", []Entry{{Name: "outro.log"}}, "desapareceu"},
		// Cenário: Detecta alteração no tamanho do arquivo remoto
		{"tamanho alterado", []Entry{{Name: original.Name, Size: original.Size + 1, Modified: modified}}, "alterado"},
		// Cenário: Detecta alteração na data de modificação remota
		{"data alterada", []Entry{{Name: original.Name, Size: original.Size, Modified: modified.Add(time.Second)}}, "alterado"},
		// Cenário: Recusa diretório que substituiu o arquivo remoto
		{"directory replaces file", []Entry{{Name: original.Name, Directory: true, Size: original.Size, Modified: modified}}, "alterado"},
		// Cenário: Recusa link simbólico que substituiu o arquivo remoto
		{"link substitui arquivo", []Entry{{Name: original.Name, Link: true, Size: original.Size, Modified: modified}}, "alterado"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &metadataClient{entries: tc.entries}

			err := VerifyEntryStable(context.Background(), client, original)
			if client.directory != "/logs/was" {
				t.Fatalf("deve consultar somente o diretório da origem: %q", client.directory)
			}

			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("verificação inconsistente: %v", err)
			}
		})
	}
}

func TestVerifyEntryStablePropagatesErrorsAndCancellation(t *testing.T) {
	// Cenário: PROV-REMOTE-004 — Propaga erros de listagem e cancelamento da verificação
	// Dada uma inspeção de metadados cuja listagem falha
	// Quando a verificação de estabilidade for solicitada
	// Então deve preservar a causa original da listagem
	// E deve respeitar context.Canceled quando o contexto estiver cancelado

	cause := errors.New("listagem indisponível")
	original := Entry{Name: "app.log", Path: "/logs/app.log"}

	client := &metadataClient{cause: cause}
	if err := VerifyEntryStable(context.Background(), client, original); !errors.Is(err, cause) {
		t.Fatalf("erro da listagem deve ser preservado: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client = &metadataClient{}
	if err := VerifyEntryStable(ctx, client, original); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento deve impedir a verificação: %v", err)
	}
}

func TestVerifyEntryStableSkipsMissingTimestamp(t *testing.T) {
	// Cenário: PROV-REMOTE-006 — Não exige horário remoto que nunca foi anunciado
	// Dado um arquivo remoto sem timestamp inicial de modificação
	// Quando a estabilidade da entrada for verificada
	// Então deve evitar comparação temporal artificial

	original := Entry{Name: "app.log", Path: "/logs/app.log", Size: 10}

	client := &metadataClient{entries: []Entry{{
		Name: original.Name, Size: original.Size,
		Modified: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC),
	}}}
	if err := VerifyEntryStable(context.Background(), client, original); err != nil {
		t.Fatalf("metadado ausente na origem não deve criar uma exigência nova: %v", err)
	}
}

func (c *metadataClient) List(ctx context.Context, directory string) ([]Entry, error) {
	c.directory = directory

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return c.entries, c.cause
}

func (*metadataClient) Open(context.Context, string, int64) (io.ReadCloser, error) {
	return nil, errors.New("abertura não esperada durante verificação de metadados")
}

func (*metadataClient) Close() error { return nil }
