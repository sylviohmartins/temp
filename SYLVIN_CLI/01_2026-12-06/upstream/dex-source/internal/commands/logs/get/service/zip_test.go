package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/core/storage"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

type zipDestinationWithRemovalError struct {
	*targetFixture
	cause   error
	removed int
}

type zipDestinationWithCloseError struct {
	*targetFixture
	cause error
}

type zipFileWithoutSync struct {
	io.WriteCloser
	cause error
}

func TestZipCollectUsesRelativeEntryPaths(t *testing.T) {
	// Cenário: LOG-GET-066 — Empacota arquivos em ZIP local com caminhos relativos
	// Dado uma coleta de vários logs com destino local autorizado
	// Quando o orquestrador concluir a compactação
	// Então deve publicar um ZIP íntegro com entradas relativas

	dir := t.TempDir()

	free, _, err := storage.Probe(dir)
	if err != nil {
		t.Fatal(err)
	}

	if free <= 6*storage.GiB {
		t.Skip("ZIP local exige reserva de 5 GiB")
	}

	cfg, src := getFixture()
	req := requestFixture(dir)
	req.Archive = "zip"
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return src, nil
		},
	}

	res, err := service.Collect(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}

	assertZIPCollectionMetadata(t, res)

	assertRelativeZIPCollection(t, res, dir)
}

func TestZipCollectWithoutOutputUsesTempDir(t *testing.T) {
	// Cenário: LOG-GET-067 — Usa destino temporário privado para ZIP sem --output
	// Dado uma coleta ZIP real aprovada sem destino explícito
	// Quando o pacote for gerado
	// Então deve publicá-lo na pasta temporária sem criar logs soltos

	parent := t.TempDir()

	free, _, err := storage.Probe(parent)
	if err != nil {
		t.Fatal(err)
	}

	if free <= 6*storage.GiB {
		t.Skip("ZIP temporário exige reserva de 5 GiB")
	}

	t.Setenv("TMPDIR", parent)

	cfg, src := getFixture()
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return src, nil
		},
	}
	req := requestFixture("")
	req.Archive = "zip"

	res, err := service.Collect(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}

	if !res.Temporary || res.Completed != 1 || res.ArchivePath == "" || filepath.Dir(res.ArchivePath) != res.Output {
		t.Fatalf("destino temporário ZIP incorreto: %+v", res)
	}

	files, err := os.ReadDir(res.Output)
	if err != nil || len(files) != 1 || filepath.Ext(files[0].Name()) != ".zip" {
		t.Fatalf("ZIP temporário não deve criar arquivos soltos: %+v / %v", files, err)
	}
}

func TestZipCollectRemoteAvoidsLocalStaging(t *testing.T) {
	// Cenário: LOG-ZIP-001 — Publica ZIP remoto com os eventos selecionados
	// Dado um destino SFTP autorizado e um log com eventos filtráveis
	// Quando a coleta publicar o arquivo compactado
	// Então deve registrar uma publicação remota e um pacote ZIP válido
	// E o conteúdo do pacote deve conter o evento selecionado

	cfg, src := getFixture()
	cfg.Servers = []inventory.Source{{
		Name: "share", Address: "10.200.240.158", Organization: "acme",
		Protocol: "sftp", Access: &inventory.Access{Write: true},
		PublishPaths: []string{"/dados/logs"}, Auth: &inventory.AuthProfile{Method: "ssh-agent"},
	}}
	target := &targetFixture{files: map[string]*bytes.Buffer{}}
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(_ context.Context, s inventory.Source, _ credentials.Vault, _ bool) (remote.Client, error) {
			if s.Name == "share" {
				return target, nil
			}

			return src, nil
		},
	}
	req := requestFixture("10.200.240.158:/dados/logs/teste")
	req.Archive = "zip"

	res, err := service.Collect(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(res.ArchivePath, "10.200.240.158:/dados/logs/teste/dex-logs-") ||
		res.Completed != 1 || res.WrittenBytes == 0 || len(target.files) != 1 {
		t.Fatalf("envio ZIP remoto incorreto: %+v", res)
	}

	key := strings.TrimPrefix(res.ArchivePath, "10.200.240.158:")

	payload := target.files[key]
	if payload == nil {
		t.Fatalf("pacote não está em %s", key)
	}

	archive, err := zip.NewReader(bytes.NewReader(payload.Bytes()), int64(payload.Len()))
	if err != nil || len(archive.File) != 1 {
		t.Fatalf("ZIP remoto inválido: %v", err)
	}

	content, err := archive.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}

	data, err := io.ReadAll(content)
	if closeErr := content.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}

	if err != nil || !strings.Contains(string(data), "ERROR correto") {
		t.Fatalf("eventos ausentes do ZIP remoto: %s / %v", data, err)
	}
}

func TestZipCollectPreservesSourceAndCleanupErrors(t *testing.T) {
	// Cenário: LOG-GET-068 — Preserva erro de origem e falha de limpeza ZIP
	// Dado uma falha de origem seguida de erro ao remover temporários
	// Quando o ZIP for abortado
	// Então deve preservar ambas as causas sem repetir descarte

	removeFailure := errors.New("SFTP recusou remover ZIP incompleto")
	destination := &zipDestinationWithRemovalError{
		targetFixture: &targetFixture{files: map[string]*bytes.Buffer{}},
		cause:         removeFailure,
	}
	c := preparedCollectionFixture()
	c.req.Archive = "zip"
	c.req.MaxTotalBytes = 1 << 20
	c.output = Destination{Remote: true, Host: "192.0.2.99", Path: "/dados/logs"}
	c.destinationSource = &inventory.Source{PublishPaths: []string{"/dados/logs"}}
	c.remoteWriter = destination
	file := plannedFileFixture()
	c.files = []plannedFile{file}
	c.clients[file.source.Name] = &remoteFixture{
		files: map[string][]byte{},
		list:  map[string][]remote.Entry{}, // falha antes de abrir o log
	}

	err := c.zip()
	if !errors.Is(err, removeFailure) || !strings.Contains(err.Error(), "diretório ausente") ||
		destination.removed != 1 || c.result.ArchivePath != "" || len(destination.files) != 1 {
		t.Fatalf("erro primário e falha de remoção devem chegar ao serviço sem segundo abort: %v / %+v / remoções=%d",
			err, c.result, destination.removed)
	}
}

func TestZipCollectRemovesPartialOnRemoteCloseFailure(t *testing.T) {
	// Cenário: LOG-GET-069 — Remove pacote parcial após fechamento remoto falho
	// Dado um ZIP remoto cujo fechamento retorna erro
	// Quando a publicação tentar concluir
	// Então deve preservar a falha e remover o pacote incompleto

	cause := errors.New("SFTP não confirmou fechamento do arquivo")
	dest := &zipDestinationWithCloseError{
		targetFixture: &targetFixture{files: map[string]*bytes.Buffer{}},
		cause:         cause,
	}
	c := preparedCollectionFixture()
	c.req.Archive = "zip"
	c.req.MaxTotalBytes = 1 << 20
	c.output = Destination{Remote: true, Host: "192.0.2.99", Path: "/dados/logs"}
	c.destinationSource = &inventory.Source{PublishPaths: []string{"/dados/logs"}}
	c.remoteWriter = dest
	file := plannedFileFixture()
	payload := []byte("2026-11-19T10:00:00Z ERROR ocorreu incidente\n")
	file.entry.Size = int64(len(payload))
	c.files = []plannedFile{file}
	c.clients[file.source.Name] = &remoteFixture{
		files: map[string][]byte{file.entry.Path: payload},
		list: map[string][]remote.Entry{
			"/logs": {file.entry},
		},
	}

	err := c.zip()
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), "publicação ZIP") ||
		c.result.ArchivePath != "" || len(dest.files) != 0 {
		t.Fatalf("fechamento não confirmado deve propagar erro e excluir ZIP parcial: %v / %+v / arquivos=%v", err, c.result, dest.files)
	}
}

func TestZipCollectRejectsCorruptGzipWithoutArtifacts(t *testing.T) {
	// Cenário: LOG-ZIP-002 — Descarta ZIP quando a origem gzip está corrompida
	// Dado um log gzip que não pode ser descompactado
	// Quando a coleta ZIP aprovada tentar processar a origem
	// Então deve retornar falha e não informar pacote concluído
	// E não deve manter um ZIP parcial no destino

	output := t.TempDir()
	requireCollectionSpace(t, output)

	cfg, source := getFixture()
	source.files = map[string][]byte{"/logs/app.log.gz": []byte("conteúdo corrompido não é gzip")}
	source.list["/logs"] = []remote.Entry{{
		Name: "app.log.gz", Path: "/logs/app.log.gz", Size: int64(len(source.files["/logs/app.log.gz"])),
	}}
	req := requestFixture(output)
	req.Archive = "zip"
	svc := simulatedCollectorFromFixture(cfg, map[string]*remoteFixture{"dev-a": source})
	approved := false

	result, err := svc.Collect(context.Background(), req, func(plan CollectionPlan) error {
		approved = true

		if plan.Files != 1 {
			t.Fatalf("plano de ZIP deve reconhecer um arquivo antes da leitura: %+v", plan)
		}

		return nil
	})
	if err == nil || !approved || !strings.Contains(err.Error(), "falha no ZIP") ||
		result.Status == "success" || result.ArchivePath != "" {
		t.Fatalf("origem gzip ilegível não pode publicar arquivo ou concluir pacote: %+v / %v", result, err)
	}

	files, readErr := os.ReadDir(output)
	if readErr != nil || len(files) != 0 {
		t.Fatalf("pacote interrompido não pode deixar ZIP parcial: %+v / %v", files, readErr)
	}
}

func TestZipCollectRejectsUnsafeServerID(t *testing.T) {
	// Cenário: LOG-GET-070 — Recusa pacote ZIP com identificação insegura de servidor
	// Dado um servidor de origem sem endereço válido para organizar entradas
	// Quando o ZIP tentar iniciar
	// Então deve rejeitar o destino sem abrir origem nem deixar pacote parcial

	output := t.TempDir()
	requireCollectionSpace(t, output)

	state := preparedCollectionFixture()
	state.output.Path = output
	state.req.Archive = "zip"
	state.req.MaxTotalBytes = 1 << 20
	entry := plannedFileFixture()
	entry.source.Address = ""
	state.files = []plannedFile{entry}

	err := state.zip()
	if err == nil || state.result.Completed != 0 {
		t.Fatalf("servidor sem endereço não pode identificar pasta ZIP: %v / %+v", err, state.result)
	}

	files, readErr := os.ReadDir(output)
	if readErr != nil || len(files) != 0 {
		t.Fatalf("falha de identidade não pode publicar ZIP parcial: %+v / %v", files, readErr)
	}
}

func (d *zipDestinationWithRemovalError) Remove(context.Context, string) error {
	d.removed++
	return d.cause
}

func (f zipFileWithoutSync) Close() error {
	if err := f.WriteCloser.Close(); err != nil {
		return errors.Join(f.cause, err)
	}

	return f.cause
}

func (d *zipDestinationWithCloseError) OpenCreate(ctx context.Context, name string) (io.WriteCloser, error) {
	writer, err := d.targetFixture.OpenCreate(ctx, name)
	if err != nil {
		return nil, err
	}

	return zipFileWithoutSync{WriteCloser: writer, cause: d.cause}, nil
}

func assertZIPCollectionMetadata(t *testing.T, res Result) {
	t.Helper()

	if res.Archive != "zip" || res.Completed != 1 || res.Events != 1 ||
		res.WrittenBytes < 1 || res.SelectedBytes < 1 ||
		res.ArchivePath == "" || res.ArchiveSHA256 == "" {
		t.Fatalf("resultado ZIP incoerente: %+v", res)
	}

	if res.Files[0].ArchiveEntry != "192.0.2.10/app.log.events.log" ||
		res.Files[0].Destination != res.ArchivePath {
		t.Fatalf("arquivo não está no ZIP: %+v", res.Files[0])
	}

	info, err := os.Stat(res.ArchivePath)
	if err != nil || info.Size() != res.WrittenBytes {
		t.Fatalf("bytes físicos incorretos: %v / %v", info, err)
	}
}

func assertRelativeZIPCollection(t *testing.T, res Result, dir string) {
	t.Helper()

	r, err := zip.OpenReader(res.ArchivePath)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()

	if len(r.File) != 1 {
		t.Fatalf("esperava uma entrada: %d", len(r.File))
	}

	item, err := r.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}

	payload, err := io.ReadAll(item)
	if closeErr := item.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}

	if err != nil || !bytes.Contains(payload, []byte("ERROR correto")) || bytes.Contains(payload, []byte("INFO normal")) {
		t.Fatalf("ZIP filtrou incorretamente: %s / %v", payload, err)
	}

	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || filepath.Ext(files[0].Name()) != ".zip" {
		t.Fatalf("arquivos soltos indevidos: %+v / %v", files, err)
	}
}
