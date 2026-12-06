package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

type listClientFixture struct {
	entries []remote.Entry
	content []byte
	openErr error
	opened  int
}

func TestListDiscoverSamplesPeriodOnlyOnSupportedProtocols(t *testing.T) {
	// Cenário: LOG-LIST-078 — Inspeciona período somente quando o protocolo permite
	// Dado origens remotas com e sem suporte à leitura temporal
	// Quando a listagem selecionar candidatos por período
	// Então deve ler amostras apenas nos protocolos suportados

	content := []byte("2026-11-15T12:00:00Z início\n2026-11-15T13:00:00Z fim\n")
	period := &contract.Period{
		From:  time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}

	for _, tc := range []struct {
		name, protocol string
		expected       int
		opens          int
	}{
		// Cenário: Filtra eventos antigos em origem SFTP
		{"SFTP filtra eventos antigos", "sftp", 0, 1},
		// Cenário: Filtra eventos antigos em origem SSH
		{"SSH filtra eventos antigos", "ssh", 0, 1},
		// Cenário: Preserva candidatos FTP sem inspeção temporal
		{"FTP retains uninspected candidates", "ftp", 1, 0},
		// Cenário: Preserva candidatos FTPS sem inspeção temporal
		{"FTPS retains uninspected candidates", "ftps", 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &listClientFixture{
				content: content,
				entries: []remote.Entry{{Name: "app.log", Path: "/logs/app.log", Size: int64(len(content))}},
			}

			got, err := Discover(context.Background(), client, DiscoveryRequest{
				Source:    inventory.Source{Protocol: tc.protocol, Paths: []string{"/logs"}},
				Directory: "/logs", Depth: 0, Limit: 10, Period: period,
				Include: func(remote.Entry) bool { return true },
			})
			if err != nil {
				t.Fatal(err)
			}

			if len(got.Entries) != tc.expected || client.opened != tc.opens {
				t.Fatalf("protocolo %s: entradas=%d aberturas=%d", tc.protocol, len(got.Entries), client.opened)
			}
		})
	}
}

func TestListDiscoverSamplingFailureRejectsEntry(t *testing.T) {
	// Cenário: LOG-LIST-079 — Não aceita arquivo após falha de amostragem remota
	// Dado uma inspeção temporal cujo leitor retorna erro
	// Quando a consulta avaliar o arquivo
	// Então deve preservar a causa sem apresentar entradas como válidas

	reason := errors.New("acesso remoto negado")
	client := &listClientFixture{
		content: []byte("2026-11-15T12:00:00Z\n"),
		entries: []remote.Entry{{Name: "app.log", Path: "/logs/app.log", Size: 21}},
		openErr: reason,
	}
	period := &contract.Period{
		From:  time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}

	got, err := Discover(context.Background(), client, DiscoveryRequest{
		Source:    inventory.Source{Protocol: "sftp", Paths: []string{"/logs"}},
		Directory: "/logs", Depth: 0, Limit: 10, Period: period,
	})
	if !errors.Is(err, reason) || len(got.Entries) != 0 || client.opened != 1 {
		t.Fatalf("falha na inspeção não pode ser tratada como sucesso: %+v / %v", got, err)
	}
}

func TestListDiscoverFiltersNamesBeforeSampling(t *testing.T) {
	// Cenário: LOG-LIST-080 — Aplica filtro de nome antes de ler período
	// Dado um arquivo descartado por filtro e uma pasta autorizada
	// Quando a consulta filtrar candidatos
	// Então não deve abrir o arquivo e deve preservar o diretório

	client := &listClientFixture{
		entries: []remote.Entry{
			{Name: "app.log", Path: "/logs/app.log", Size: 40},
			{Name: "jvm", Path: "/logs/jvm", Directory: true},
		},
	}
	period := &contract.Period{
		From:  time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	}

	got, err := Discover(context.Background(), client, DiscoveryRequest{
		Source:    inventory.Source{Protocol: "sftp", Paths: []string{"/logs"}},
		Directory: "/logs", Depth: 0, Limit: 10, Period: period,
		Include: func(entry remote.Entry) bool { return entry.Directory },
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Entries) != 1 || !got.Entries[0].Directory || client.opened != 0 {
		t.Fatalf("arquivo descartado pelo filtro não pode exigir leitura; pastas continuam visíveis: %+v, leituras=%d", got, client.opened)
	}
}

func TestListDiscoverCancellationSkipsOpeningFiles(t *testing.T) {
	// Cenário: LOG-LIST-081 — Não abre arquivos após cancelar consulta remota
	// Dado um contexto cancelado antes da inspeção
	// Quando a consulta tentar processar logs
	// Então deve preservar context.Canceled sem abrir arquivos

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client := &listClientFixture{entries: []remote.Entry{{Name: "app.log", Path: "/logs/app.log"}}}

	_, err := Discover(ctx, client, DiscoveryRequest{
		Source:    inventory.Source{Protocol: "sftp", Paths: []string{"/logs"}},
		Directory: "/logs", Depth: 0, Limit: 10,
	})
	if !errors.Is(err, context.Canceled) || client.opened != 0 {
		t.Fatalf("cancelamento não deve consultar arquivos: %v / %d", err, client.opened)
	}
}

func (c *listClientFixture) List(context.Context, string) ([]remote.Entry, error) {
	return c.entries, nil
}

func (c *listClientFixture) Open(_ context.Context, _ string, offset int64) (io.ReadCloser, error) {
	c.opened++
	if c.openErr != nil {
		return nil, c.openErr
	}

	if offset < 0 || offset > int64(len(c.content)) {
		return nil, errors.New("deslocamento inválido")
	}

	return io.NopCloser(bytes.NewReader(c.content[offset:])), nil
}

func (*listClientFixture) Close() error { return nil }
