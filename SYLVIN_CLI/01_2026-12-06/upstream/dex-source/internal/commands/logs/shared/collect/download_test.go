package collect

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/core/storage"
	"dex/internal/providers/remote"
)

type temporaryFileFailure struct {
	*os.File
	failChmod bool
	failSync  bool
	failClose bool
	cause     error
}

type failingDownloadSource struct {
	*fakeRemote
	listCalls int
	openCalls int
	onList    func(int, []remote.Entry) ([]remote.Entry, error)
	onOpen    func(string, int64) (io.ReadCloser, error)
}

type readerWithError struct{ emitted bool }

var _ io.Writer = (*temporaryFileFailure)(nil)

func TestDownloadRejectsPublicationWithoutCleanup(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-001 — Recusa transferência sem rotina de limpeza segura
	// Dado um destino cuja operação de remoção não está disponível
	// Quando um download integral ou de eventos for iniciado
	// Então deve rejeitar a publicação e preservar a segurança dos temporários

	for _, mode := range []string{
		// Cenário: Recusa publicação de arquivo completo sem rotina de limpeza
		"files",
		// Cenário: Recusa publicação de eventos sem rotina de limpeza
		"events",
	} {
		t.Run(mode, func(t *testing.T) {
			source, req := failingEventSource(t)
			fs := systemDownloadIO()
			fs.check = func(string, int64, int, string) (spaceSnapshot, error) {
				return spaceSnapshot{Allowed: true}, nil
			}
			fs.probe = func(string) (int64, string, error) {
				return 10 * storage.GiB, req.Workspace, nil
			}
			// Injeção de dependência incompleta não deve causar panic,
			// abrir um destino final nem manter temporário no workspace.
			fs.remove = nil

			var (
				output string
				err    error
			)

			if mode == "files" {
				var got DownloadResult

				got, err = downloadWithIO(context.Background(), source, req, fs)
				output = got.LocalFile
			} else {
				var got EventDownload

				got, err = downloadEventsWithIO(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20}, fs)
				output = got.LocalFile
			}

			if err == nil || output != "" {
				t.Fatalf("remoção ausente deve impedir publicação: %q / %v", output, err)
			}

			assertNoPublishedFiles(t, req.Workspace)
		})
	}
}

func TestDownloadPreservesPublishedFileAfterCleanupFailure(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-002 — Preserva publicação concluída quando a limpeza falha
	// Dado um download concluído cuja remoção de temporário retorna erro
	// Quando a operação finalizar
	// Então deve preservar o arquivo publicado e propagar a falha de limpeza

	for _, mode := range []string{
		// Cenário: Preserva arquivo completo publicado após falha de limpeza
		"files",
		// Cenário: Preserva eventos publicados após falha de limpeza
		"events",
	} {
		t.Run(mode, func(t *testing.T) {
			checkDownloadCleanupFailure(t, mode)
		})
	}
}

func TestEventDownloadDetectsDiskFailureDuringWrite(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-003 — Interrompe eventos após perda de reserva em disco
	// Dada uma coleta de eventos que perde a margem de espaço durante a escrita
	// Quando a sondagem de espaço voltar a falhar ou a reserva for consumida
	// Então deve abortar sem publicar e preservar o erro de I/O ou limite

	for _, mode := range []string{
		// Cenário: Interrompe eventos quando a sondagem de espaço falha
		"sondagem interrompida",
		// Cenário: Interrompe eventos quando a reserva de disco é consumida
		"reserva consumida",
	} {
		t.Run(mode, func(t *testing.T) {
			source, req := failingEventSource(t)
			cause := errors.New("sistema de arquivos indisponível durante transferência")
			fs := failingPublicationIO(cause, "")
			checks := 0
			fs.probe = func(string) (int64, string, error) {
				checks++
				if checks == 1 {
					return 10 * storage.GiB, "", nil
				}

				if mode == "sondagem interrompida" {
					return 0, "", cause
				}

				return 5 * storage.GiB, "", nil
			}

			got, err := downloadEventsWithIO(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20}, fs)
			assertEventDiskFailure(t, got, err, cause, mode, checks, source.openCalls)

			assertNoEventPublication(t, req)
		})
	}
}

func TestFullDownloadRejectsDepletedReserve(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-004 — Recusa arquivo integral após esgotar reserva
	// Dada uma transferência cuja reserva em disco desaparece após preflight
	// Quando o arquivo estiver sendo produzido
	// Então deve rejeitar a publicação e preservar a causa ou limite

	cause := errors.New("sondagem posterior ao início indisponível")

	for _, mode := range []string{
		// Cenário: Interrompe arquivo completo quando a sondagem de espaço falha
		"sondagem interrompida",
		// Cenário: Interrompe arquivo completo quando a reserva de disco é consumida
		"reserva consumida",
	} {
		t.Run(mode, func(t *testing.T) {
			source := &failingDownloadSource{fakeRemote: newLogFixture()}
			req := privateWorkspaceDownloadRequest(t)
			fs := failingPublicationIO(cause, "")
			checks := 0
			fs.probe = func(string) (int64, string, error) {
				checks++

				if mode == "sondagem interrompida" {
					return 0, "", cause
				}

				return 5 * storage.GiB, "", nil
			}

			result, err := downloadWithIO(context.Background(), source, req, fs)
			assertFullDiskFailure(t, result, err, cause, mode, checks)

			assertNoPublishedFiles(t, req.Workspace)
		})
	}
}

func TestDownloadCancellationSkipsRemoteOpen(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-005 — Não abre arquivo após cancelamento na descoberta
	// Dado um download cancelado durante a consulta de metadados
	// Quando a transferência tentar avançar
	// Então deve preservar context.Canceled sem abrir o conteúdo remoto
	// E não deve deixar arquivo parcial

	source := &failingDownloadSource{fakeRemote: newLogFixture()}
	req := privateWorkspaceDownloadRequest(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	source.onList = func(_ int, entries []remote.Entry) ([]remote.Entry, error) {
		cancel()
		return entries, nil
	}

	result, err := downloadWithIO(ctx, source, req, systemDownloadIO())
	if !errors.Is(err, context.Canceled) || result.LocalFile != "" || source.openCalls != 0 {
		t.Fatalf("cancelamento após consulta de metadados deve impedir leitura: %+v / %v", result, err)
	}

	files, readErr := os.ReadDir(req.Workspace)
	if readErr != nil || len(files) != 0 {
		t.Fatalf("cancelamento não pode deixar pasta parcial: %+v / %v", files, readErr)
	}
}

func TestDownloadCleansUpDiskAndPublishFailures(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-006 — Não anuncia sucesso após falha do destino
	// Dada uma transferência com falha de armazenamento, sincronização ou publicação
	// Quando a escrita local for concluída com erro
	// Então não deve declarar sucesso nem deixar artefatos indevidos

	for _, stage := range []string{
		// Cenário: Recusa publicação quando não consegue verificar a reserva
		"reserva não verificável",
		// Cenário: Recusa publicação quando não há espaço suficiente
		"sem espaço",
		// Cenário: Recusa publicação quando o diretório não pode ser acessado
		"diretório inacessível",
		// Cenário: Recusa publicação quando falha a inspeção do arquivo
		"falha no lstat",
		// Cenário: Recusa publicação quando não consegue criar arquivo temporário
		"sem arquivo temporário",
		// Cenário: Recusa publicação quando falha o ajuste das permissões
		"chmod",
		// Cenário: Recusa publicação quando o disco fica indisponível
		"disco indisponível",
		// Cenário: Recusa publicação quando falha a sincronização do arquivo
		"sync",
		// Cenário: Recusa publicação quando falha o fechamento do arquivo
		"close",
		// Cenário: Recusa publicação quando outra operação ocupa o destino
		"publicação concorrente",
	} {
		t.Run(stage, func(t *testing.T) {
			cause := errors.New("sistema de arquivos indisponível")
			req := privateWorkspaceDownloadRequest(t)
			source := &failingDownloadSource{fakeRemote: newLogFixture()}

			result, err := downloadWithIO(context.Background(), source, req, failingPublicationIO(cause, stage))
			assertDownloadPublicationFailure(t, result, err, cause, stage, req.Workspace, source.openCalls)
		})
	}
}

func TestEventDownloadRejectsFilesystemFailures(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-007 — Não publica eventos com falha no sistema de arquivos
	// Dada uma coleta de eventos sujeita a falhas de disco ou publicação
	// Quando a escrita ou confirmação local falhar
	// Então deve preservar o erro e não declarar publicação concluída

	for _, stage := range []string{
		// Cenário: Recusa publicar eventos quando não há espaço suficiente
		"sem espaço",
		// Cenário: Recusa publicar eventos quando o diretório fica inacessível
		"diretório inacessível",
		// Cenário: Recusa publicar eventos quando falha a inspeção do arquivo
		"falha no lstat",
		// Cenário: Recusa publicar eventos quando não consegue criar temporário
		"sem arquivo temporário",
		// Cenário: Recusa publicar eventos quando falha o ajuste das permissões
		"chmod",
		// Cenário: Recusa publicar eventos quando o disco fica indisponível
		"disco indisponível",
		// Cenário: Recusa publicar eventos quando falha a sincronização
		"sync",
		// Cenário: Recusa publicar eventos quando falha o fechamento
		"close",
		// Cenário: Recusa publicar eventos quando há publicação concorrente
		"publicação concorrente",
	} {
		t.Run(stage, func(t *testing.T) {
			cause := errors.New("disco de coleta indisponível")
			req := privateWorkspaceDownloadRequest(t)
			req.MaxBytes = 1 << 20
			source := &failingDownloadSource{fakeRemote: newLogFixture()}

			result, err := downloadEventsWithIO(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20}, failingPublicationIO(cause, stage))
			assertEventPublicationFailure(t, result, err, cause, stage, req.Workspace, source.openCalls)
		})
	}
}

func TestEventDownloadRejectsExistingDestination(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-008 — Protege destino existente antes de abrir arquivo remoto
	// Dado um arquivo de eventos já publicado no destino
	// Quando a coleta tentar repetir a transferência
	// Então deve recusar sobrescrita sem abrir o log
	// E deve preservar o conteúdo anterior

	req := privateWorkspaceDownloadRequest(t)
	req.MaxBytes = 1 << 20

	dir := filepath.Join(req.Workspace, req.Org, req.Project, req.Environment, req.Server, "logs", "Cluster_A")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}

	filename := filepath.Join(dir, "SystemOut.log.events.log")

	original := []byte("dados já publicados")
	if err := os.WriteFile(filename, original, 0600); err != nil {
		t.Fatal(err)
	}

	source := &failingDownloadSource{fakeRemote: newLogFixture()}

	result, err := downloadEventsWithIO(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20}, failingPublicationIO(errors.New("sem uso"), ""))
	if err == nil || !strings.Contains(err.Error(), "já existe") || result.LocalFile != "" ||
		source.openCalls != 0 {
		t.Fatalf("destino concorrente não pode ser sobrescrito: %+v / %v / origem aberta %d", result, err, source.openCalls)
	}

	data, readErr := os.ReadFile(filename)
	if readErr != nil || string(data) != string(original) {
		t.Fatalf("conteúdo anterior deve permanecer intacto: %q / %v", data, readErr)
	}
}

func TestDownloadInspectionValidatesRanges(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-009 — Valida intervalos de download antes de ler conteúdo
	// Dado um intervalo de offsets e comprimento inválidos
	// Quando o download for inspecionado
	// Então deve recusar o pedido sem abrir bytes remotos

	for _, scenario := range []struct {
		name   string
		change func(*DownloadRequest)
		want   string
	}{
		// Cenário: Recusa deslocamento negativo na leitura
		{"offset negativo", func(r *DownloadRequest) { r.Offset = -1 }, "intervalo"},
		// Cenário: Recusa comprimento negativo na leitura
		{"comprimento negativo", func(r *DownloadRequest) { r.Length = -1 }, "intervalo"},
		// Cenário: Recusa limite de bytes zerado
		{"limite de bytes zero", func(r *DownloadRequest) { r.MaxBytes = 0 }, "intervalo"},
		// Cenário: Recusa reserva de disco inferior a cinco GiB
		{"reserva de disco abaixo de cinco GiB", func(r *DownloadRequest) { r.MinFreeGiB = 4 }, "pelo menos 5 GiB"},
		// Cenário: Recusa destino sem identificador de organização
		{"missing organization ID", func(r *DownloadRequest) { r.Org = "" }, "identificação do destino inválida"},
		// Cenário: Recusa identificador de projeto com travessia de diretórios
		{"unsafe project ID", func(r *DownloadRequest) { r.Project = "../other" }, "identificação do destino inválida"},
		// Cenário: Recusa identificador de ambiente contendo barra
		{"environment ID contains separator", func(r *DownloadRequest) { r.Environment = "prod/other" }, "identificação do destino inválida"},
		// Cenário: Recusa identificador de servidor com quebra de linha
		{"server ID contains control character", func(r *DownloadRequest) { r.Server = "server\nother" }, "identificação do destino inválida"},
		// Cenário: Recusa arquivo fora das raízes remotas autorizadas
		{"arquivo fora da raiz", func(r *DownloadRequest) { r.RemoteFile = "/etc/shadow" }, "fora das raízes autorizadas"},
		// Cenário: Recusa deslocamento além do tamanho do arquivo
		{"offset maior que arquivo", func(r *DownloadRequest) { r.Offset = 1000 }, "deslocamento excede"},
		// Cenário: Recusa intervalo que excede o final do arquivo
		{"range exceeds end", func(r *DownloadRequest) { r.Length = 1000 }, "intervalo excede"},
		// Cenário: Recusa intervalo de leitura vazio
		{"intervalo vazio", func(r *DownloadRequest) { r.Offset = 16 }, "intervalo selecionado do arquivo está vazio"},
		// Cenário: Recusa leitura quando o orçamento é insuficiente
		{"budget below content size", func(r *DownloadRequest) { r.MaxBytes = 1 }, "--max-file-size"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			f, request := testDownloadSource()
			source := &failingDownloadSource{fakeRemote: f}

			scenario.change(&request)

			_, _, err := inspectDownload(context.Background(), source, request)
			if err == nil || !strings.Contains(err.Error(), scenario.want) ||
				source.openCalls != 0 {
				t.Fatalf("inspeção deve rejeitar %q sem abrir bytes: %v / chamadas=%d", scenario.name, err, source.openCalls)
			}

			if scenario.want == "fora das raízes autorizadas" && source.listCalls != 0 {
				t.Fatal("unauthorized path must be rejected before remote listing")
			}
		})
	}
}

func TestDownloadInspectionValidatesMetadata(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-010 — Recusa metadados inconsistentes antes da cópia
	// Dado um arquivo remoto com caminho ou tipo inválido
	// Quando o download inspecionar seus metadados
	// Então deve rejeitar a entrada sem abrir o arquivo

	for _, scenario := range []struct {
		name   string
		change func(*fakeRemote, *DownloadRequest)
		want   string
	}{
		// Cenário: Recusa origem sem diretório remoto
		{"missing remote directory", func(f *fakeRemote, _ *DownloadRequest) {
			delete(f.listings, "/logs/Cluster_A")
		}, "falha ao ler metadados do arquivo remoto"},
		// Cenário: Detecta arquivo removido do diretório remoto
		{"file disappeared from directory", func(f *fakeRemote, _ *DownloadRequest) {
			f.listings["/logs/Cluster_A"] = nil
		}, "não encontrado na listagem remota"},
		// Cenário: Recusa diretório como origem de arquivo
		{"source is directory", func(f *fakeRemote, _ *DownloadRequest) {
			f.listings["/logs/Cluster_A"][0].Directory = true
		}, "somente arquivos regulares"},
		// Cenário: Recusa link simbólico como origem de arquivo
		{"source is symlink", func(f *fakeRemote, _ *DownloadRequest) {
			f.listings["/logs/Cluster_A"][0].Link = true
		}, "somente arquivos regulares"},
		// Cenário: Recusa arquivo de tamanho remoto desconhecido antes da leitura
		{"tamanho desconhecido", func(f *fakeRemote, _ *DownloadRequest) {
			f.listings["/logs/Cluster_A"][0].Size = -1
		}, "tamanho remoto desconhecido"},
		// Cenário: Recusa arquivo sem data de modificação
		{"missing modification timestamp", func(f *fakeRemote, r *DownloadRequest) {
			f.listings["/logs/Cluster_A"][0].Modified = time.Time{}
			r.Since = time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
		}, "data de modificação remota indisponível"},
		// Cenário: Recusa arquivo alterado antes do início da inspeção
		{"modified before start", func(_ *fakeRemote, r *DownloadRequest) {
			r.Since = time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
		}, "anterior a --since"},
		// Cenário: Recusa arquivo alterado após a inspeção
		{"modified after end", func(_ *fakeRemote, r *DownloadRequest) {
			r.Until = time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)
		}, "posterior a --until"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			f, req := testDownloadSource()
			scenario.change(f, &req)

			_, _, err := inspectDownload(context.Background(), f, req)
			if err == nil || !strings.Contains(err.Error(), scenario.want) || f.opened != 0 {
				t.Fatalf("metadados inválidos devem bloquear transferência: %v", err)
			}
		})
	}
}

func TestDownloadRejectsConcurrentDestination(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-013 — Preserva destino criado por concorrente durante cópia
	// Dada uma publicação concorrente que ocupa o nome do arquivo
	// Quando o download tentar publicar seus bytes
	// Então deve rejeitar sobrescrita e preservar o arquivo concorrente
	// E deve limpar somente os temporários próprios

	req := robustTransferRequest(t)
	req.CompactLayout = true
	req.RelativeRoot = "/logs"
	target := filepath.Join(req.Workspace, req.Server, "Cluster_A", "SystemOut.log")
	original := []byte("arquivo criado concorrentemente pelo operador\n")
	source := &failingDownloadSource{fakeRemote: newLogFixture()}
	source.onList = func(call int, entries []remote.Entry) ([]remote.Entry, error) {
		if call == 2 {
			if err := os.WriteFile(target, original, 0600); err != nil {
				t.Fatalf("não conseguiu reproduzir publicação concorrente: %v", err)
			}
		}

		return entries, nil
	}

	_, err := Download(context.Background(), source, req)
	if err == nil || !strings.Contains(err.Error(), "falha ao publicar arquivo local sem sobrescrever") {
		t.Fatalf("publicação deve recusar corrida em destino preexistente: %v", err)
	}

	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("download não pode alterar a publicação anterior: %q / %v", got, err)
	}

	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(target) {
		t.Fatalf("download recusado deve limpar somente os seus arquivos temporários: %+v / %v", entries, err)
	}
}

func TestDownloadChecksSpaceBeforeOpen(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-014 — Exige reserva local antes de baixar origem
	// Dado um workspace sem a margem de espaço exigida
	// Quando o download tentar iniciar
	// Então deve rejeitar a operação antes de abrir origem

	req := robustTransferRequest(t)

	free, _, err := storage.Probe(req.Workspace)
	if err != nil {
		t.Fatal(err)
	}

	req.MinFreeGiB = int(free/storage.GiB) + 1
	source := newLogFixture()

	_, err = Download(context.Background(), source, req)
	if err == nil || !strings.Contains(err.Error(), "espaço local insuficiente") || source.opened != 0 {
		t.Fatalf("reserva operacional deve ser protegida antes da transferência: %v", err)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestDownloadRejectsMissingWorkspace(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-015 — Exige workspace antes de transferir bytes
	// Dado um pedido sem diretório de trabalho
	// Quando o download for solicitado
	// Então deve retornar erro e não abrir a origem

	req := robustTransferRequest(t)
	req.Workspace = ""
	source := newLogFixture()

	_, err := Download(context.Background(), source, req)
	if err == nil || !strings.Contains(err.Error(), "diretório de trabalho obrigatório") || source.opened != 0 {
		t.Fatalf("sem destino local não pode iniciar cópia: %v", err)
	}
}

// Um servidor remoto pode anunciar metadados inconsistentes, inclusive nomes
// maiores que o limite de um componente do sistema de arquivos de destino.
// A validação deve rejeitar o nome antes de listar, baixar ou criar arquivos.
func TestDownloadRejectsOversizedRemoteName(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-016 — Rejeita nomes remotos incompatíveis sem efeitos locais
	// Dado um nome de arquivo remoto excessivamente longo
	// Quando downloads integrais ou de eventos forem solicitados
	// Então devem rejeitar o pedido antes de criar artefatos locais

	workspace := t.TempDir()
	req := DownloadRequest{
		Roots: []string{"/logs"}, RemoteFile: "/logs/" + strings.Repeat("a", 256) + ".log",
		Workspace: workspace, Org: "empresa", Project: "app", Environment: "development",
		Server: "host-01", MaxBytes: 1024, MinFreeGiB: 5,
	}

	t.Run("full files", func(t *testing.T) {
		// Cenário: Recusa download integral com nome remoto excessivamente longo
		result, err := Download(context.Background(), nil, req)
		if err == nil || !strings.Contains(err.Error(), "nome do arquivo remoto inválido") || result.LocalFile != "" {
			t.Fatalf("nome remoto incompatível não pode iniciar download: %+v / %v", result, err)
		}
	})
	t.Run("filtered events", func(t *testing.T) {
		// Cenário: Recusa coleta de eventos com nome remoto excessivamente longo
		result, err := DownloadEvents(context.Background(), nil, req, EventDownloadOptions{Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "", Level: ""}, MaxOutput: 1024})
		if err == nil || !strings.Contains(err.Error(), "nome remoto inválido") || result.LocalFile != "" {
			t.Fatalf("nome remoto incompatível não pode iniciar coleta de eventos: %+v / %v", result, err)
		}
	})

	entries, err := os.ReadDir(workspace)
	if err != nil || len(entries) != 0 {
		t.Fatalf("rejeição do nome remoto não pode gerar artefatos locais: %+v / %v", entries, err)
	}
}

func TestCompactDownloadPreservesPathAndChecksum(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-017 — Mantém layout compacto, bytes e checksum
	// Dado um log remoto com raiz compacta autorizada
	// Quando o download for publicado
	// Então deve preservar o caminho relativo e o SHA-256 dos bytes
	// E deve recusar uma segunda publicação no mesmo destino

	req := robustTransferRequest(t)
	req.CompactLayout = true
	req.RelativeRoot = "/logs"
	f := newLogFixture()

	got, err := Download(context.Background(), f, req)
	if err != nil {
		t.Fatal(err)
	}

	want := filepath.Join(req.Workspace, req.Server, "Cluster_A", "SystemOut.log")
	if got.LocalFile != want || got.Bytes != 16 || got.Offset != 0 {
		t.Fatalf("layout de compartilhamento inválido: %+v", got)
	}

	b, err := os.ReadFile(got.LocalFile)
	if err != nil {
		t.Fatal(err)
	}

	hash := sha256.Sum256(b)
	if string(b) != "ERROR something\n" || hex.EncodeToString(hash[:]) != got.SHA256 {
		t.Fatalf("conteúdo ou checksum divergente: %+v", got)
	}

	if _, err := Download(context.Background(), f, req); err == nil || !strings.Contains(err.Error(), "já existe") {
		t.Fatalf("download repetido não pode sobrescrever arquivo: %v", err)
	}
}

func TestDownloadRejectsInvalidCompactRoot(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-018 — Recusa raiz compacta fora do escopo
	// Dado um pedido de layout compacto com raiz incompatível
	// Quando a transferência for solicitada
	// Então deve rejeitar o destino antes de abrir origem

	req := robustTransferRequest(t)
	req.CompactLayout = true
	req.RelativeRoot = "/outro-projeto"
	source := newLogFixture()

	_, err := Download(context.Background(), source, req)
	if err == nil || source.opened != 0 {
		t.Fatalf("arquivo fora da raiz compacta não pode ser baixado: %v", err)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestDownloadRejectsSymlinkWorkspaceBeforeOpen(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-019 — Não usa caminho simbólico como workspace de logs
	// Dado um workspace cuja raiz é link simbólico
	// Quando a transferência for solicitada
	// Então deve recusar o caminho antes de abrir origem

	req := robustTransferRequest(t)
	workspaceReal := req.Workspace

	alias := filepath.Join(t.TempDir(), "atalho")
	if err := os.Symlink(req.Workspace, alias); err != nil {
		t.Skipf("link indisponível: %v", err)
	}

	req.Workspace = filepath.Join(alias, "destino")
	source := newLogFixture()

	_, err := Download(context.Background(), source, req)
	if err == nil || source.opened != 0 {
		t.Fatalf("um ancestral simbólico não pode receber logs: %v", err)
	}

	assertNoPublishedFiles(t, workspaceReal)
}

func TestDownloadCleansUpTruncatedSource(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-020 — Detecta origem truncada durante download
	// Dado um log cujo fluxo encerra antes do tamanho esperado
	// Quando o download ler o conteúdo
	// Então deve abortar a transferência sem publicar arquivo

	req := robustTransferRequest(t)
	source := &failingDownloadSource{fakeRemote: newLogFixture(),
		onOpen: func(string, int64) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("curto")), nil
		},
	}

	_, err := Download(context.Background(), source, req)
	if err == nil || !strings.Contains(err.Error(), "transferência") || source.openCalls != 1 {
		t.Fatalf("arquivo remoto truncado não pode ser publicado: %v", err)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestDownloadRejectsRotatedSource(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-021 — Recusa rotação de log durante transferência
	// Dado um arquivo remoto cujos metadados mudam após a leitura
	// Quando a cópia tentar ser confirmada
	// Então deve rejeitar a origem instável

	for _, scenario := range []struct {
		name   string
		change func(*remote.Entry)
		want   string
	}{
		// Cenário: Recusa download após mudança no tamanho da origem
		{"tamanho foi alterado", func(e *remote.Entry) { e.Size++ }, "alterado durante"},
		// Cenário: Recusa download quando a origem se torna link simbólico
		{"origem virou link", func(e *remote.Entry) { e.Link = true }, "alterado durante"},
		// Cenário: Recusa download quando a origem se torna diretório
		{"origem virou pasta", func(e *remote.Entry) { e.Directory = true }, "alterado durante"},
		// Cenário: Recusa download quando a data de modificação muda
		{"mtime mudou", func(e *remote.Entry) { e.Modified = e.Modified.Add(time.Hour) }, "alterado durante"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			req := robustTransferRequest(t)
			source := &failingDownloadSource{fakeRemote: newLogFixture()}
			source.onList = func(call int, entries []remote.Entry) ([]remote.Entry, error) {
				if call == 2 {
					scenario.change(&entries[0])
				}

				return entries, nil
			}

			_, err := Download(context.Background(), source, req)
			if err == nil || !strings.Contains(err.Error(), scenario.want) || source.openCalls != 1 {
				t.Fatalf("rotação durante cópia não pode publicar arquivo: %v", err)
			}

			assertNoPublishedFiles(t, req.Workspace)
		})
	}
}

func TestDownloadRejectsMissingSourceBeforePublish(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-022 — Recusa origem que desaparece durante verificação
	// Dado um log removido da listagem remota após sua leitura
	// Quando o download verificar estabilidade
	// Então deve rejeitar a publicação

	req := robustTransferRequest(t)
	source := &failingDownloadSource{fakeRemote: newLogFixture()}
	source.onList = func(call int, entries []remote.Entry) ([]remote.Entry, error) {
		if call == 2 {
			return nil, nil
		}

		return entries, nil
	}

	_, err := Download(context.Background(), source, req)
	if err == nil || !strings.Contains(err.Error(), "desapareceu durante") || source.openCalls != 1 {
		t.Fatalf("arquivo rotacionado para fora da listagem deve ser recusado: %v", err)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestDownloadPropagatesPostTransferCheckFailure(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-023 — Propaga falha da verificação final de estabilidade
	// Dado um servidor que falha ao consultar metadados depois da leitura
	// Quando o download verificar a origem para publicar
	// Então deve recusar o arquivo e preservar o erro remoto

	req := robustTransferRequest(t)
	source := &failingDownloadSource{fakeRemote: newLogFixture()}
	source.onList = func(call int, entries []remote.Entry) ([]remote.Entry, error) {
		if call == 2 {
			return nil, errors.New("servidor desligado após download")
		}

		return entries, nil
	}

	_, err := Download(context.Background(), source, req)
	if err == nil || !strings.Contains(err.Error(), "servidor desligado") || source.openCalls != 1 {
		t.Fatalf("falha de verificação deve impedir publicação: %v", err)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestDownloadCopiesExclusiveEndRange(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-024 — Copia intervalo de bytes com final exclusivo
	// Dado um pedido de download com offset e comprimento explícitos
	// Quando a cópia do intervalo for concluída
	// Então deve produzir exatamente os bytes solicitados e seus offsets

	req := robustTransferRequest(t)
	req.Offset, req.Length = 6, 4
	source := newLogFixture()

	got, err := Download(context.Background(), source, req)
	if err != nil {
		t.Fatal(err)
	}

	if got.Bytes != 4 || !strings.HasSuffix(got.LocalFile, "SystemOut.log.bytes-6-9") {
		t.Fatalf("intervalo deve registrar os offsets exatos: %+v", got)
	}

	data, err := os.ReadFile(got.LocalFile)
	if err != nil || !bytes.Equal(data, []byte("some")) {
		t.Fatalf("bytes do intervalo devem ser preservados: %q / %v", data, err)
	}
}

func TestDownloadSingleByteRangeWithNoOverwriteOrRemoteDelete(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-025 — Publica intervalo unitário sem sobrescrever destino
	// Dado um arquivo remoto e um intervalo com um byte
	// Quando o download produzir o arquivo privado
	// Então deve copiar somente o byte selecionado sem apagar a origem
	// E deve recusar sobrescrita em repetição

	dir := t.TempDir()

	free, _, err := storage.Probe(dir)
	if err != nil {
		t.Fatal(err)
	}

	if free < 7*storage.GiB {
		t.Skip("need at least 7 GiB available to safely exercise staged download")
	}

	f := newLogFixture()
	req := DownloadRequest{Roots: []string{"/logs"}, RemoteFile: "/logs/Cluster_A/SystemOut.log",
		Workspace: dir, Org: "acme", Project: "gefor", Environment: "production", Server: "prd-1",
		Offset: 6, Length: 10, MaxBytes: 128, MinFreeGiB: 5,
	}

	got, err := Download(context.Background(), f, req)
	if err != nil {
		t.Fatal(err)
	}

	if got.Bytes != 10 || got.Offset != 6 || got.SHA256 == "" {
		t.Fatalf("unexpected result %+v", got)
	}

	b, err := os.ReadFile(got.LocalFile)
	if err != nil {
		t.Fatal(err)
	}

	if string(b) != "something\n" {
		t.Fatalf("unexpected range content %q", b)
	}

	if f.opened != 1 {
		t.Fatal("expected a single remote open")
	}

	if info, err := os.Stat(got.LocalFile); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("wrong private file permissions: %v", err)
	}

	if _, err := Download(context.Background(), f, req); err == nil || !strings.Contains(err.Error(), "já existe") {
		t.Fatalf("expected no overwrite, got %v", err)
	}
}

func TestDownloadRejectsOversizeBeforeNetworkRead(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-026 — Bloqueia log acima do limite antes de transferir
	// Dado um arquivo maior que o limite de transferência permitido
	// Quando o download for solicitado
	// Então deve rejeitar a origem sem abrir conexão de leitura do arquivo

	f := newLogFixture()

	_, err := Download(context.Background(), f, DownloadRequest{
		Roots: []string{"/logs"}, RemoteFile: "/logs/Cluster_A/SystemOut.log", Workspace: t.TempDir(),
		Org: "acme", Project: "app", Environment: "production", Server: "prd",
		MaxBytes: 5, MinFreeGiB: 5,
	})
	if err == nil || !strings.Contains(err.Error(), "--max-file-size") {
		t.Fatalf("esperava rejeição pelo limite de tamanho: %v", err)
	}

	if f.opened != 0 {
		t.Fatal("download opened oversized source")
	}
}

func TestDownloadRespectsRemoteFileModificationWindow(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-027 — Respeita janela de modificação do log remoto
	// Dado um arquivo cujo horário de modificação é anterior ao filtro
	// Quando o download for solicitado
	// Então deve rejeitar a origem antes de abrir o conteúdo

	f := newLogFixture()

	_, err := Download(context.Background(), f, DownloadRequest{
		Roots: []string{"/logs"}, RemoteFile: "/logs/Cluster_A/SystemOut.log", Workspace: t.TempDir(),
		Org: "acme", Project: "gefor", Environment: "production", Server: "prd",
		MaxBytes: 100, MinFreeGiB: 5, Since: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
	})
	if err == nil || !strings.Contains(err.Error(), "anterior a --since") {
		t.Fatalf("expected modification-time rejection, got %v", err)
	}

	if f.opened != 0 {
		t.Fatal("file opened even though it did not match date window")
	}
}

// Se o worktree é removido durante uma coleta, destinos relativos deixam de
// ser resolvíveis. O teste restaura o cwd e não executa em paralelo.
func TestDownloadRejectsRemovedWorkingDirectory(t *testing.T) {
	// Cenário: LOG-DOWNLOAD-028 — Não transfere com workspace relativo e diretório removido
	// Dado um processo Linux cujo diretório de trabalho foi removido
	// Quando downloads integrais ou de eventos resolverem workspace relativo
	// Então devem rejeitar a publicação sem abrir a origem

	removeDownloadWorkingDirectory(t)

	archive, err := NewZIPArchive(context.Background(), ZIPOptions{
		LocalDir: "coletas", MaxBytes: 1 << 20, MinFreeGiB: 5,
	})
	if archive != nil {
		archive.Abort()
	}

	if err == nil {
		t.Fatal("ZIP não pode usar um destino relativo com cwd removido")
	}

	source, req := testDownloadSource()
	req.Workspace = "coletas"

	file, err := Download(context.Background(), source, req)
	if err == nil || file.LocalFile != "" || source.opened != 0 {
		t.Fatalf("arquivo não deve ser transferido sem destino resolvido: %+v / %v", file, err)
	}

	source, req = testDownloadSource()
	req.Workspace = "coletas"

	event, err := DownloadEvents(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: contract.Period{}, Location: nil, Search: "", Level: ""}, MaxOutput: 1 << 20})
	if err == nil || event.LocalFile != "" || source.opened != 0 {
		t.Fatalf("evento não deve ser transferido sem destino resolvido: %+v / %v", event, err)
	}
}

func TestDownloadInspectionValidatesSelectedRange(t *testing.T) {
	// Cenário: Valida intervalo selecionado antes do download
	f, req := testDownloadSource()
	req.Offset = 6
	req.Length = 9

	entry, length, err := inspectDownload(context.Background(), f, req)
	if err != nil {
		t.Fatal(err)
	}

	if entry.Path != req.RemoteFile || entry.Size != 16 || length != 9 || f.opened != 0 {
		t.Fatalf("planejamento deve retornar intervalo exato sem transferir bytes: %+v / %d", entry, length)
	}
}

func TestDownloadInspectionRespectsCancellation(t *testing.T) {
	// Cenário: Respeita cancelamento ao inspecionar arquivo remoto
	f, req := testDownloadSource()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := inspectDownload(ctx, f, req)
	if !errors.Is(err, context.Canceled) || f.opened != 0 {
		t.Fatalf("cancelamento deve impedir leitura de metadados remotos: %v", err)
	}
}

func TestDownloadCleansUpReadFailure(t *testing.T) {
	// Cenário: Limpa arquivos temporários após erro de leitura
	req := robustTransferRequest(t)
	source := &failingDownloadSource{fakeRemote: newLogFixture(),
		onOpen: func(string, int64) (io.ReadCloser, error) { return &readerWithError{}, nil },
	}

	_, err := Download(context.Background(), source, req)
	if err == nil || !strings.Contains(err.Error(), "fluxo remoto interrompido") {
		t.Fatalf("falha real de leitura deve ser propagada: %v", err)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestDownloadRejectsRemoteOpenFailure(t *testing.T) {
	// Cenário: Propaga falha ao abrir arquivo remoto para download
	req := robustTransferRequest(t)
	source := &failingDownloadSource{fakeRemote: newLogFixture(),
		onOpen: func(string, int64) (io.ReadCloser, error) { return nil, errors.New("permissão remota negada") },
	}

	_, err := Download(context.Background(), source, req)
	if err == nil || !strings.Contains(err.Error(), "permissão remota negada") {
		t.Fatalf("falha de abertura não pode virar transferência concluída: %v", err)
	}

	assertNoPublishedFiles(t, req.Workspace)
}

func TestDownloadRejectsCanceledContext(t *testing.T) {
	// Cenário: Recusa download quando o contexto está cancelado
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	f := newLogFixture()

	_, err := Download(ctx, f, DownloadRequest{
		Roots: []string{"/logs"}, RemoteFile: "/logs/Cluster_A/SystemOut.log", Workspace: t.TempDir(),
		Org: "acme", Project: "app", Environment: "production", Server: "prd",
		MaxBytes: 100, MinFreeGiB: 5,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled, got %v", err)
	}
}

func TestDiscardUntrackedTempPreservesCleanupFailures(t *testing.T) {
	// Cenário: Preserva falhas de registro, fechamento e remoção do temporário

	file, err := os.CreateTemp(t.TempDir(), "part-*")
	if err != nil {
		t.Fatal(err)
	}

	cause := errors.New("registro indisponível")
	closeErr := errors.New("fechamento indisponível")
	removeErr := errors.New("remoção indisponível")
	fixture := &temporaryFileFailure{File: file, failClose: true, cause: closeErr}

	got := discardUntrackedTemp(cause, fixture, func(name string) error {
		if name != file.Name() {
			t.Fatalf("nome inesperado: %s", name)
		}

		return removeErr
	})
	if !errors.Is(got, cause) || !errors.Is(got, closeErr) || !errors.Is(got, removeErr) {
		t.Fatalf("causas perdidas: %v", got)
	}
}

func (f *temporaryFileFailure) Chmod(mode os.FileMode) error {
	if f.failChmod {
		return f.cause
	}

	return f.File.Chmod(mode)
}
func (f *temporaryFileFailure) Sync() error {
	if f.failSync {
		return f.cause
	}

	return f.File.Sync()
}
func (f *temporaryFileFailure) Close() error {
	err := f.File.Close()
	if f.failClose {
		return f.cause
	}

	return err
}

func checkDownloadCleanupFailure(t *testing.T, mode string) {
	t.Helper()

	source, req := failingEventSource(t)
	failure := errors.New("remoção do temporário recusada")
	fs := systemDownloadIO()
	fs.check = func(string, int64, int, string) (spaceSnapshot, error) {
		return spaceSnapshot{Allowed: true}, nil
	}
	fs.probe = func(string) (int64, string, error) {
		return 10 * storage.GiB, req.Workspace, nil
	}

	var temporaryName string

	fs.createTemp = func(dir, pattern string) (downloadTemp, error) {
		f, err := os.CreateTemp(dir, pattern)
		if err == nil {
			temporaryName = f.Name()
		}

		return f, err
	}
	removed := 0
	fs.remove = func(name string) error {
		if name != temporaryName {
			t.Fatalf("tentativa de remover caminho alheio: %q", name)
		}

		removed++

		return failure
	}

	output, err := downloadWithCleanupFailure(source, req, fs, mode)

	assertPublishedAfterCleanupFailure(t, output, err, failure, removed)

	if temporaryName != "" {
		t.Cleanup(func() {
			if err := os.Remove(temporaryName); err != nil {
				t.Error(err)
			}
		})
	}
}

func downloadWithCleanupFailure(source *failingDownloadSource, req DownloadRequest, fs downloadIO, mode string) (string, error) {
	var (
		output string
		err    error
	)

	if mode == "files" {
		var result DownloadResult

		result, err = downloadWithIO(context.Background(), source, req, fs)
		output = result.LocalFile
	} else {
		var result EventDownload

		result, err = downloadEventsWithIO(context.Background(), source, req, EventDownloadOptions{Filter: EventFilter{Period: integrationEventPeriod(), Location: nil, Search: "ERROR", Level: ""}, MaxOutput: 1 << 20}, fs)
		output = result.LocalFile
	}

	return output, err
}

func assertPublishedAfterCleanupFailure(t *testing.T, output string, err, failure error, removed int) {
	t.Helper()

	if !errors.Is(err, failure) || output == "" || removed != 1 {
		t.Fatalf("arquivo íntegro deve ser identificado, sem ocultar a falha de limpeza: %q / %v / %d", output, err, removed)
	}

	if stat, statErr := os.Stat(output); statErr != nil || !stat.Mode().IsRegular() || stat.Size() == 0 {
		t.Fatalf("falha de limpeza não pode apagar publicação concluída: %v / %v", stat, statErr)
	}
}

func assertEventDiskFailure(t *testing.T, got EventDownload, err, cause error, mode string, checks, openCalls int) {
	t.Helper()

	if err == nil || got.LocalFile != "" || checks < 2 || openCalls != 1 {
		t.Fatalf("espaço esgotado durante evento deve abortar sem publicar: %+v / %v / sondagens=%d", got, err, checks)
	}

	if mode == "sondagem interrompida" && !errors.Is(err, cause) {
		t.Fatalf("erro de I/O deve preservar a causa original: %v", err)
	}

	if mode == "reserva consumida" && !strings.Contains(err.Error(), "preservar espaço livre") {
		t.Fatalf("reserva mínima não pode ser violada: %v", err)
	}
}

func assertFullDiskFailure(t *testing.T, result DownloadResult, err, cause error, mode string, checks int) {
	t.Helper()

	if err == nil || result.LocalFile != "" || checks == 0 {
		t.Fatalf("espaço insuficiente após preflight não pode concluir arquivo: %+v / %v", result, err)
	}

	if mode == "sondagem interrompida" && !errors.Is(err, cause) {
		t.Fatalf("erro real deve prevalecer: %v", err)
	}

	if mode == "reserva consumida" && !strings.Contains(err.Error(), "preservar espaço livre") {
		t.Fatalf("precisa preservar orçamento: %v", err)
	}
}

func assertDownloadPublicationFailure(t *testing.T, result DownloadResult, err, cause error, stage, workspace string, openCalls int) {
	t.Helper()

	if err == nil || result.LocalFile != "" {
		t.Fatalf("publicação incompleta não pode retornar sucesso: %+v / %v", result, err)
	}

	if stage != "sem espaço" && !errors.Is(err, cause) {
		t.Fatalf("erro original do disco precisa ser preservado: %v", err)
	}

	assertNoPublishedFiles(t, workspace)

	if stage == "reserva não verificável" || stage == "sem espaço" ||
		stage == "diretório inacessível" || stage == "falha no lstat" {
		if openCalls != 0 {
			t.Fatalf("pré-condição local falhou: origem não pode ser aberta: %d", openCalls)
		}
	}
}

func assertEventPublicationFailure(t *testing.T, result EventDownload, err, cause error, stage, workspace string, openCalls int) {
	t.Helper()

	if err == nil || result.LocalFile != "" {
		t.Fatalf("eventos sem publicação completa não podem declarar sucesso: %+v / %v", result, err)
	}

	if stage != "sem espaço" && !errors.Is(err, cause) {
		t.Fatalf("falha de disco deve permanecer identificável: %v", err)
	}

	assertNoPublishedFiles(t, workspace)

	if stage == "sem espaço" || stage == "diretório inacessível" ||
		stage == "falha no lstat" {
		if openCalls != 0 {
			t.Fatalf("falha de pré-condição local deve impedir transferência: %d", openCalls)
		}
	}
}

func removeDownloadWorkingDirectory(t *testing.T) {
	t.Helper()

	if runtime.GOOS != "linux" {
		t.Skip("remoção de cwd ativo exercitada em Linux")
	}

	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	dir, err := os.MkdirTemp("", "dex-worktree-removido-")
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chdir(original); err != nil {
			t.Errorf("diretório original deve ser restaurado: %v", err)
		}
	})

	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Getwd(); err == nil {
		t.Fatal("a pré-condição exige diretório de trabalho removido")
	}
}

func failingPublicationIO(cause error, stage string) downloadIO {
	fs := systemDownloadIO()
	fs.check = func(string, int64, int, string) (spaceSnapshot, error) {
		if stage == "reserva não verificável" {
			return spaceSnapshot{}, cause
		}

		return spaceSnapshot{Allowed: stage != "sem espaço"}, nil
	}

	fs.probe = func(string) (int64, string, error) {
		if stage == "disco indisponível" {
			return 0, "", cause
		}

		if stage == "sem espaço" {
			return 5 * storage.GiB, "/tmp", nil
		}

		return 10 * storage.GiB, "/tmp", nil
	}
	if stage == "diretório inacessível" {
		fs.mkdir = func(string) error { return cause }
	}

	if stage == "falha no lstat" {
		fs.lstat = func(string) (os.FileInfo, error) { return nil, cause }
	}

	if stage == "sem arquivo temporário" {
		fs.createTemp = func(string, string) (downloadTemp, error) { return nil, cause }
	}

	if stage == "chmod" || stage == "sync" || stage == "close" {
		fs.createTemp = func(dir, pattern string) (downloadTemp, error) {
			file, err := os.CreateTemp(dir, pattern)
			if err != nil {
				return nil, err
			}

			return &temporaryFileFailure{
				File: file, cause: cause,
				failChmod: stage == "chmod", failSync: stage == "sync",
				failClose: stage == "close",
			}, nil
		}
	}

	if stage == "publicação concorrente" {
		fs.publish = func(string, string) error { return cause }
	}

	return fs
}

func privateWorkspaceDownloadRequest(t *testing.T) DownloadRequest {
	t.Helper()

	_, req := testDownloadSource()
	req.Workspace = t.TempDir()

	return req
}

func testDownloadSource() (*fakeRemote, DownloadRequest) {
	f := newLogFixture()

	return f, DownloadRequest{
		Roots:      []string{"/logs"},
		RemoteFile: "/logs/Cluster_A/SystemOut.log",
		Workspace:  "/local/de-testes",
		Org:        "acme", Project: "gefor", Environment: "production", Server: "prd-1",
		MaxBytes: 1024, MinFreeGiB: 5,
	}
}

func (f *failingDownloadSource) List(ctx context.Context, dir string) ([]remote.Entry, error) {
	f.listCalls++

	entries, err := f.fakeRemote.List(ctx, dir)
	if err != nil {
		return nil, err
	}

	if f.onList != nil {
		return f.onList(f.listCalls, append([]remote.Entry(nil), entries...))
	}

	return entries, nil
}

func (f *failingDownloadSource) Open(ctx context.Context, name string, offset int64) (io.ReadCloser, error) {
	f.openCalls++
	if f.onOpen != nil {
		return f.onOpen(name, offset)
	}

	return f.fakeRemote.Open(ctx, name, offset)
}

func robustTransferRequest(t *testing.T) DownloadRequest {
	t.Helper()
	dir := t.TempDir()

	free, _, err := storage.Probe(dir)
	if err != nil {
		t.Fatal(err)
	}

	if free <= 5*storage.GiB+64*1024*1024 {
		t.Skip("teste de publicação local exige reserva de 5 GiB mais 64 MiB para staging")
	}

	return DownloadRequest{Roots: []string{"/logs"},
		RemoteFile: "/logs/Cluster_A/SystemOut.log", Workspace: dir,
		Org: "acme", Project: "app", Environment: "development", Server: "192.0.2.10",
		MaxBytes: 1024, MinFreeGiB: 5,
	}
}

func assertNoPublishedFiles(t *testing.T, root string) {
	t.Helper()

	err := filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() {
			t.Errorf("operação recusada deixou artefato: %s", info.Name())
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (r *readerWithError) Read(p []byte) (int, error) {
	if !r.emitted {
		r.emitted = true
		return copy(p, []byte("ERRO")), nil
	}

	return 0, errors.New("fluxo remoto interrompido")
}
func (*readerWithError) Close() error { return nil }
