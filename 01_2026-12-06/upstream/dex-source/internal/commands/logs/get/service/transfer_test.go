package service

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"dex/internal/core/storage"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

func TestTransferListingFailureSkipsPublish(t *testing.T) {
	// Cenário: LOG-GET-055 — Não publica arquivo após falha de listagem
	// Dado uma origem que falha ao listar logs remotos
	// Quando a transferência tentar selecionar arquivos
	// Então deve propagar a falha sem concluir publicação

	for _, mode := range []string{
		// Cenário: Interrompe transferência integral após falha de listagem sem publicar
		"files",
		// Cenário: Interrompe transferência de eventos após falha de listagem sem publicar
		"events",
	} {
		t.Run(mode, func(t *testing.T) {
			c := preparedCollectionFixture()
			c.req.Mode = mode
			c.output.Path = t.TempDir()
			file := plannedFileFixture()
			c.files = []plannedFile{file}
			origin := &remoteFixture{
				files: map[string][]byte{},
				list:  map[string][]remote.Entry{},
			}
			c.clients[file.source.Name] = origin
			starts := 0
			c.stage = func(start bool, _ string) {
				if start {
					starts++
				}
			}

			err := c.transfer()
			if err == nil || !strings.Contains(err.Error(), "coleta interrompida") ||
				c.result.Completed != 0 || len(c.result.Files) != 0 || origin.opens != 0 || starts != 1 {
				t.Fatalf("falha de metadados não pode gerar transferência concluída: %v / %+v", err, c.result)
			}
		})
	}
}

func TestTransferSFTPRejectsUnauthorizedRoot(t *testing.T) {
	// Cenário: LOG-TRANSFER-001 — Recusa destino SFTP fora da raiz autorizada
	// Dado um destino remoto fora das raízes permitidas
	// E uma origem remota preparada para transferência
	// Quando a transferência for solicitada
	// Então deve retornar erro antes de abrir a origem
	// E não deve registrar arquivos ou criar uma publicação

	c := preparedCollectionFixture()
	c.output.Path = "/fora-da-pasta-autorizada"
	c.output.Host = "192.0.2.99"
	file := plannedFileFixture()
	c.files = []plannedFile{file}
	origin := &remoteFixture{files: map[string][]byte{}, list: map[string][]remote.Entry{}}
	c.clients[file.source.Name] = origin
	destination := &targetFixture{files: map[string]*bytes.Buffer{}}
	c.remoteWriter = destination
	c.destinationSource = &inventory.Source{PublishPaths: []string{"/dados/logs"}}

	err := c.transfer()
	if err == nil || !strings.Contains(err.Error(), "cópia remota") ||
		c.result.Completed != 0 || len(c.result.Files) != 0 || origin.opens != 0 ||
		len(destination.files) != 0 {
		t.Fatalf("destino fora das raízes SFTP não pode ser publicado: %v / %+v", err, c.result)
	}
}

func TestTransferNoMatchingEventsOmitsFiles(t *testing.T) {
	// Cenário: LOG-GET-056 — Não registra transferência quando nenhum evento corresponde
	// Dado um log cujos eventos não atendem ao filtro
	// Quando a coleta de eventos terminar
	// Então não deve declarar arquivo transferido

	output := t.TempDir()
	requireCollectionSpace(t, output)

	c := preparedCollectionFixture()
	c.output.Path = output
	c.req.Mode = "events"
	c.req.MaxFileBytes = 1 << 20
	c.req.MaxTotalBytes = 1 << 20
	c.req.Search = "TOKEN-INEXISTENTE"
	c.selectedContext.Organization, c.selectedContext.Project, c.selectedContext.Environment = "acme", "app", "development"
	file := plannedFileFixture()
	contents := []byte("2026-11-19T10:00:00Z INFO consulta sem erro\n")
	file.entry.Path = "/logs/SystemOut.log"
	file.entry.Name = "SystemOut.log"
	file.entry.Size = int64(len(contents))
	c.files = []plannedFile{file}
	c.clients[file.source.Name] = &remoteFixture{files: map[string][]byte{file.entry.Path: contents}, list: map[string][]remote.Entry{
		"/logs": {file.entry},
	}}

	var complete bool

	c.stage = func(start bool, title string) {
		if !start && strings.Contains(title, "Nenhum evento") {
			complete = true
		}
	}
	if err := c.transfer(); err != nil {
		t.Fatal(err)
	}

	if c.result.Completed != 0 || c.result.Skipped != 1 ||
		len(c.result.Files) != 0 || !complete || c.result.WrittenBytes != 0 {
		t.Fatalf("sem evento não pode declarar sucesso de transferência: %+v", c.result)
	}
}

func TestTransferCancellationSkipsSource(t *testing.T) {
	// Cenário: LOG-TRANSFER-002 — Interrompe transferência previamente cancelada
	// Dado um arquivo planejado e um contexto já cancelado
	// Quando a transferência for iniciada
	// Então deve retornar o erro de cancelamento
	// E não deve contabilizar arquivos ou bytes concluídos

	c := preparedCollectionFixture()
	c.files = []plannedFile{plannedFileFixture()}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	c.ctx = ctx
	if err := c.transfer(); !errors.Is(err, context.Canceled) {
		t.Fatalf("coleta cancelada não deve abrir arquivo ou publicar resultado: %v", err)
	}

	if c.result.Completed != 0 || c.result.WrittenBytes != 0 {
		t.Fatalf("cancelamento não pode contabilizar arquivo: %+v", c.result)
	}
}

func TestTransferSkipsEmptySourceAndBudget(t *testing.T) {
	// Cenário: LOG-GET-057 — Não transfere arquivo vazio nem consome orçamento
	// Dado um candidato remoto cujo conteúdo está vazio
	// Quando o orquestrador avaliar a origem
	// Então deve evitar transferência e não debitar bytes

	c := preparedCollectionFixture()
	file := plannedFileFixture()
	file.entry.Size = 0

	c.files = []plannedFile{file}
	if err := c.transfer(); err != nil {
		t.Fatal(err)
	}

	if c.result.Skipped != 1 || c.result.Completed != 0 ||
		c.result.WrittenBytes != 0 || len(c.result.Files) != 0 {
		t.Fatalf("arquivo vazio não pode gerar saída ou consumir bytes do lote: %+v", c.result)
	}
}

func TestTransferStopsAtGlobalBudget(t *testing.T) {
	// Cenário: LOG-GET-058 — Bloqueia novo arquivo após consumir limite global
	// Dado uma coleta que já consumiu o orçamento global de bytes
	// Quando o orquestrador avaliar outro candidato
	// Então deve rejeitar a transferência sem registrá-la como concluída

	c := preparedCollectionFixture()
	c.files = []plannedFile{plannedFileFixture()}
	c.req.MaxTotalBytes = 100
	c.result.WrittenBytes = 100

	err := c.transfer()
	if err == nil || !strings.Contains(err.Error(), "--max-size atingido") {
		t.Fatalf("não iniciar outra transferência quando orçamento foi consumido: %v", err)
	}

	if c.result.Completed != 0 || len(c.result.Files) != 0 {
		t.Fatalf("limite atingido não pode registrar arquivo concluído: %+v", c.result)
	}
}

func TestTransferRequiresSafeServerID(t *testing.T) {
	// Cenário: LOG-GET-059 — Exige identificação segura para nomear a origem
	// Dado um servidor sem identidade segura para o destino de coleta
	// Quando o orquestrador montar o caminho de transferência
	// Então deve recusar publicação sem servidor identificável

	c := preparedCollectionFixture()
	file := plannedFileFixture()
	file.source.Address = ""
	c.files = []plannedFile{file}

	err := c.transfer()
	if err == nil || c.result.Completed != 0 {
		t.Fatalf("origem sem identificação não pode compor destino de transferência: %v / %+v", err, c.result)
	}
}

func TestTransferZipCancellationSkipsPublish(t *testing.T) {
	// Cenário: LOG-GET-060 — Não publica ZIP após cancelamento na preparação
	// Dado um ZIP preparado cujo contexto foi cancelado
	// Quando o orquestrador tentar avançar à origem
	// Então deve preservar cancelamento sem registrar arquivo concluído

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c := preparedCollectionFixture()
	c.ctx = ctx
	c.req.Archive = "zip"
	c.files = []plannedFile{plannedFileFixture()}
	c.stage = func(start bool, label string) {
		if !start && label == "Pacote ZIP preparado" {
			cancel()
		}
	}
	// A criação local pode ser recusada por falta da reserva de 5 GiB.
	// Neste caso a operação continua segura, mas o cenário de cancelamento
	// só pode ser verificado com um destino válido.
	dir := t.TempDir()
	c.output.Path = dir

	free, _, err := storage.Probe(dir)
	if err != nil {
		t.Fatal(err)
	}

	if free <= 5*(1<<30) {
		t.Skip("ZIP local requer espaço livre acima de 5 GiB")
	}

	err = c.zip()
	if !errors.Is(err, context.Canceled) || c.result.Completed != 0 {
		t.Fatalf("cancelamento após preparação deve interromper ZIP antes da origem: %v / %+v", err, c.result)
	}
}

// O limite de um lote também precisa limitar cada arquivo: um servidor pode
// anunciar um arquivo permitido isoladamente, mas maior que o saldo disponível.
func TestTransferHonorsRemainingGlobalBudget(t *testing.T) {
	// Cenário: LOG-GET-061 — Respeita saldo global mesmo com limite individual amplo
	// Dado um arquivo maior que o saldo restante do lote
	// Quando o orquestrador avaliar limites por arquivo e global
	// Então deve recusar a cópia sem exceder o saldo

	c := preparedCollectionFixture()
	c.output.Path = t.TempDir()
	c.req.Mode = "files"
	c.req.MaxFileBytes = 1024
	c.req.MaxTotalBytes = 64

	file := plannedFileFixture()
	c.files = []plannedFile{file}
	origin := &remoteFixture{
		files: map[string][]byte{file.entry.Path: make([]byte, file.entry.Size)},
		list: map[string][]remote.Entry{
			"/logs": {file.entry},
		},
	}
	c.clients[file.source.Name] = origin

	err := c.transfer()
	if err == nil || !strings.Contains(err.Error(), "--max-file-size") ||
		origin.opens != 0 || c.result.Completed != 0 ||
		c.result.WrittenBytes != 0 || len(c.result.Files) != 0 {
		t.Fatalf("saldo de 64 bytes não autoriza transferir arquivo de 128 bytes: erro=%v resultado=%+v aberturas=%d",
			err, c.result, origin.opens)
	}
}

func TestTransferSFTPRequiresNoLocalStaging(t *testing.T) {
	// Cenário: LOG-TRANSFER-003 — Preserva conteúdo e metadados da transferência SFTP
	// Dado um arquivo remoto e um destino SFTP autorizado
	// Quando um arquivo for transferido para publicação remota
	// Então os bytes publicados devem ser idênticos aos da origem
	// E o resultado deve preservar destino, tamanho e checksum
	// E a operação isolada não deve atualizar as contagens do lote

	c := preparedCollectionFixture()
	file := plannedFileFixture()
	payload := bytes.Repeat([]byte("X"), int(file.entry.Size))
	c.clients[file.source.Name] = &remoteFixture{
		files: map[string][]byte{file.entry.Path: payload},
		list:  map[string][]remote.Entry{"/logs": {file.entry}},
	}
	c.output = Destination{Remote: true, Host: "10.200.240.158", Path: "/dados/logs"}
	c.destinationSource = &inventory.Source{PublishPaths: []string{"/dados/logs"}}
	destination := &targetFixture{files: map[string]*bytes.Buffer{}}
	c.remoteWriter = destination

	got, err := c.transferFile(file, "192.0.2.10", c.req.MaxTotalBytes)
	if err != nil {
		t.Fatalf("cópia SFTP sem disco local deve funcionar: %v", err)
	}

	remotePath := "/dados/logs/192.0.2.10/SystemOut.log"

	published := destination.files[remotePath]
	if published == nil || !bytes.Equal(published.Bytes(), payload) {
		t.Fatalf("publicação SFTP não contém os bytes integrais: %+v", destination.files)
	}

	if got.bytes != int64(len(payload)) || got.destination != c.output.Host+":"+remotePath ||
		len(got.sha256) != 64 || got.events != 0 || got.unknown != 0 {
		t.Fatalf("resultado da operação remota perdeu metadados: %+v", got)
	}

	if c.result.Completed != 0 || c.result.WrittenBytes != 0 || len(c.result.Files) != 0 {
		t.Fatalf("execução de um arquivo não deve atualizar contabilidade do lote: %+v", c.result)
	}
}

func TestTransferZipRejectsLimitsBeforeSource(t *testing.T) {
	// Cenário: Recusa limites inválidos antes de acessar a origem do ZIP
	c := preparedCollectionFixture()
	c.req.Archive = "zip"
	c.req.MaxTotalBytes = 0
	c.files = []plannedFile{plannedFileFixture()}

	err := c.zip()
	if err == nil || !strings.Contains(err.Error(), "limite de saída ZIP") ||
		c.result.Completed != 0 {
		t.Fatalf("pacote sem orçamento não pode iniciar publicação: %v / %+v", err, c.result)
	}
}

func TestTransferEventsPropagatesListingFailure(t *testing.T) {
	// Cenário: Propaga falha de metadados na coleta de eventos sem publicar resultado.
	c := preparedCollectionFixture()
	c.req.Mode = "events"
	// Recusa a raiz antes de consultar espaço ou abrir a origem.
	file := plannedFileFixture()
	file.entry.Path = "/outside/SystemOut.log"
	origin := &remoteFixture{files: map[string][]byte{}, list: map[string][]remote.Entry{}}
	c.clients[file.source.Name] = origin

	got, err := c.transferFile(file, "192.0.2.10", c.req.MaxTotalBytes)
	if err == nil || !strings.Contains(err.Error(), "coleta interrompida") || got != (transferredFile{}) || origin.opens != 0 {
		t.Fatalf("coleta inválida não foi interrompida: %+v / %v", got, err)
	}
}

func plannedFileFixture() plannedFile {
	return plannedFile{
		source: inventory.Source{
			Name: "app-01", Address: "192.0.2.10", Protocol: "sftp", Paths: []string{"/logs"},
		},
		entry: remote.Entry{Name: "SystemOut.log", Path: "/logs/SystemOut.log", Size: 128},
		root:  "/logs",
	}
}

func preparedCollectionFixture() *collection {
	return &collection{
		ctx: context.Background(),
		req: Request{
			Mode: "files", Archive: "raw", MaxFileBytes: 1024, MaxTotalBytes: 4096,
		},
		selectedContext: inventory.Context{
			Organization: "acme", Project: "app", Environment: "development",
		},
		output:  Destination{Path: "/tmp/dex-coleta"},
		clients: map[string]remote.Client{},
		stage:   func(bool, string) {},
	}
}
