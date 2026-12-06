package collect

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/core/archive"
	"dex/internal/core/files"
	"dex/internal/core/storage"
	"dex/internal/core/stream"
	"dex/internal/providers/remote"
)

// ZIPOptions define a publicação de um único pacote, em disco local ou via SFTP.
// O destino remoto recebe o ZIP em fluxo, sem staging na máquina do Dex.
type ZIPOptions struct {
	LocalDir     string
	RemoteDir    string
	PublishRoots []string
	Remote       remote.WriteClient
	MaxBytes     int64
	MinFreeGiB   int
}

// ZIPEntry descreve uma origem remota e os filtros aplicados antes da compactação.
type ZIPEntry struct {
	Source   remote.Client
	File     remote.Entry
	Roots    []string
	Folder   string
	Mode     string
	Period   contract.Period
	Location *time.Location
	Search   string
	Level    string
}

// ZIPEntryResult contém os metadados de uma entrada incluída no pacote.
type ZIPEntryResult struct {
	Name         string
	Bytes        int64 // bytes selecionados antes da compactação
	Events       int64
	UnknownDates int64
	SHA256       string // hash dos dados descompactados desta entrada
}

// ZIPResult informa a localização, o tamanho físico e a integridade do pacote.
type ZIPResult struct {
	Path        string
	Bytes       int64  // tamanho físico do ZIP fechado
	SHA256      string // hash do arquivo ZIP final
	CleanupPath string // temporário não removido após a publicação
}

// ZIPArchive gerencia a publicação incremental de um pacote ZIP de logs.
type ZIPArchive struct {
	ctx       context.Context
	opts      ZIPOptions
	file      io.WriteCloser
	localFile zipLocalFile
	fs        zipLocalIO
	temp      string
	target    string
	zip       *archive.ZIPWriter
	names     map[string]bool
	entries   int
	published bool
	aborted   bool
	abortErr  error
}

// NewZIPArchive inicia um pacote local ou remoto com limites e publicação exclusiva.
func NewZIPArchive(ctx context.Context, options ZIPOptions) (*ZIPArchive, error) {
	return newZIPArchiveWithIO(ctx, options, systemZipLocalIO())
}

func zipFileName() (string, error) {
	return zipFileNameFrom(rand.Reader, time.Now())
}

// zipFileNameFrom usa um gerador injetável para testar indisponibilidade
// de entropia mantendo crypto/rand.Reader como única origem de produção.
func zipFileNameFrom(entropy io.Reader, now time.Time) (string, error) {
	var suffix [6]byte
	if _, err := io.ReadFull(entropy, suffix[:]); err != nil {
		return "", err
	}

	return "dex-logs-" + now.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(suffix[:]) + ".zip", nil
}

func newZIPArchiveWithIO(ctx context.Context, options ZIPOptions, fs zipLocalIO) (*ZIPArchive, error) {
	return newZIPArchiveWithName(ctx, options, fs, zipFileName)
}

// newZIPArchiveWithName permite reproduzir uma falha na origem de entropia
// antes da criação de arquivos locais ou remotos.
func newZIPArchiveWithName(ctx context.Context, options ZIPOptions, fs zipLocalIO, nextName func() (string, error)) (*ZIPArchive, error) {
	if options.MaxBytes < 1 {
		return nil, errors.New("limite de saída ZIP inválido")
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	name, err := nextName()
	if err != nil {
		return nil, err
	}

	a := &ZIPArchive{ctx: ctx, opts: options, fs: fs, names: map[string]bool{}}
	if options.Remote != nil {
		err = a.openRemoteZIP(name)
	} else {
		err = a.openLocalZIP(name)
	}

	if err != nil {
		return nil, err
	}

	a.zip = archive.NewZIPWriter(ctx, a.file, options.MaxBytes, zipReserve(options, fs))

	return a, nil
}

// Add lê cada origem uma única vez e só cria uma entrada quando houver dados
// selecionados. A pasta do servidor e o caminho relativo ficam dentro do ZIP.
func (a *ZIPArchive) Add(req ZIPEntry) (result ZIPEntryResult, retErr error) {
	entryName, err := a.validateEntry(req)
	if err != nil {
		return result, err
	}

	if err := remote.VerifyEntryStable(a.ctx, req.Source, req.File); err != nil {
		return result, err
	}

	if req.File.Size == 0 && req.Mode == "files" {
		return result, nil
	}

	source, err := req.Source.Open(a.ctx, req.File.Path, 0)
	if err != nil {
		return result, err
	}

	defer func() {
		if closeErr := source.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("falha ao fechar origem do ZIP %s: %w", req.File.Path, closeErr))
			result = ZIPEntryResult{}
			// Um arquivo sem confirmação de fechamento não pode compor pacote final.
			retErr = errors.Join(retErr, a.AbortChecked())
		}
	}()

	input := &io.LimitedReader{R: source, N: req.File.Size}

	payload := a.zip.NewEntry(entryName, req.File.Modified)

	stats, err := a.copyZIPEntry(req, input, payload)
	if err != nil {
		return result, err
	}

	result.Events, result.UnknownDates = stats.Events, stats.UnknownDates

	if err := remote.VerifyEntryStable(a.ctx, req.Source, req.File); err != nil {
		return result, err
	}

	if payload.Written() == 0 {
		return result, nil
	}

	a.names[entryName] = true
	a.entries++
	result.Name, result.Bytes, result.SHA256 = entryName, payload.Written(), payload.SHA256()

	return result, nil
}

// Finish fecha o diretório central do ZIP antes de publicar sem sobrescrever.
// Sem entradas, nenhum arquivo ZIP final é publicado.
func (a *ZIPArchive) Finish() (ZIPResult, error) {
	if a.aborted || a.published {
		return ZIPResult{}, errors.New("pacote ZIP já finalizado")
	}

	if a.entries == 0 {
		if err := a.AbortChecked(); err != nil {
			return ZIPResult{}, fmt.Errorf("falha ao descartar ZIP vazio: %w", err)
		}

		a.published = true // já descartado: não tentar excluir novamente

		return ZIPResult{}, nil
	}

	if err := a.ctx.Err(); err != nil {
		return ZIPResult{}, err
	}

	if err := a.zip.Close(); err != nil {
		return ZIPResult{}, fmt.Errorf("finalização ZIP: %w", err)
	}

	bytes, checksum := a.zip.Written(), a.zip.SHA256()

	a.zip = nil
	if err := a.closeZIPFile(); err != nil {
		return ZIPResult{}, err
	}

	return a.publishZIP(bytes, checksum)
}

// Abort mantém o contrato original de limpeza best effort.
// Use AbortChecked quando o fluxo precisa reportar falhas de limpeza.
func (a *ZIPArchive) Abort() {
	_ = a.AbortChecked() //nolint:errcheck // A API legada é best effort; o erro permanece disponível em AbortChecked.
}

// AbortChecked descarta somente o ZIP parcial desta operação e retorna as
// falhas de fechamento e remoção sem ocultar a causa principal do chamador.
// Uma segunda chamada não repete exclusões nem perde o erro já identificado.
func (a *ZIPArchive) AbortChecked() error {
	if a == nil || a.published {
		return nil
	}

	if a.aborted {
		return a.abortErr
	}

	// Marcar antes da limpeza impede uma segunda exclusão, inclusive se
	// outro processo ocupar o mesmo caminho depois de um abort malsucedido.
	a.aborted = true

	a.zip = nil
	if a.file != nil {
		if err := a.file.Close(); err != nil {
			a.abortErr = errors.Join(a.abortErr,
				fmt.Errorf("falha ao fechar ZIP parcial: %w", err))
		}

		a.file = nil
	}

	if a.temp != "" {
		if err := a.fs.remove(a.temp); err != nil && !errors.Is(err, os.ErrNotExist) {
			a.abortErr = errors.Join(a.abortErr,
				fmt.Errorf("falha ao remover ZIP temporário %s: %w", a.temp, err))
		}

		a.temp = ""
	}

	if a.opts.Remote != nil && a.target != "" {
		if err := a.opts.Remote.Remove(context.Background(), a.target); err != nil {
			a.abortErr = errors.Join(a.abortErr,
				fmt.Errorf("falha ao remover ZIP remoto parcial %s: %w", a.target, err))
		}
	}

	return a.abortErr
}

func (a *ZIPArchive) openRemoteZIP(name string) error {
	options, ctx := a.opts, a.ctx
	if err := remote.CheckAllowedPath(options.PublishRoots, options.RemoteDir); err != nil {
		return err
	}

	if err := options.Remote.MkdirAll(ctx, options.RemoteDir); err != nil {
		return err
	}

	a.target = path.Join(options.RemoteDir, name)
	if err := remote.CheckAllowedPath(options.PublishRoots, a.target); err != nil {
		return err
	}

	file, err := options.Remote.OpenCreate(ctx, a.target)
	if err != nil {
		return err
	}

	a.file = file

	return nil
}

func (a *ZIPArchive) openLocalZIP(name string) error {
	options, fs := a.opts, a.fs
	if options.MinFreeGiB < 5 {
		return errors.New("ZIP local exige reserva de pelo menos 5 GiB")
	}

	dir, err := filepath.Abs(options.LocalDir)
	if err != nil {
		return err
	}

	free, _, err := fs.probe(dir)
	if err != nil {
		return err
	}

	if !storage.HasReserve(free, int64(options.MinFreeGiB)*storage.GiB, 1) {
		return errors.New("espaço local insuficiente para criar ZIP")
	}

	if err := fs.mkdir(dir); err != nil {
		return err
	}

	a.localFile, err = fs.createTemp(dir, ".dex-*.zip.part")
	if err != nil {
		return err
	}

	a.file = a.localFile
	a.temp = a.localFile.Name()

	a.target = filepath.Join(dir, name)
	if err := a.localFile.Chmod(0600); err != nil {
		return errors.Join(err, a.AbortChecked())
	}

	return nil
}

func zipReserve(options ZIPOptions, fs zipLocalIO) func(int64) error {
	return func(next int64) error {
		if options.Remote != nil || options.LocalDir == "" {
			return nil
		}

		free, _, err := fs.probe(options.LocalDir)
		if err != nil {
			return err
		}

		if !storage.HasReserve(free, int64(options.MinFreeGiB)*storage.GiB, next) {
			return errors.New("espaço livre insuficiente para manter a reserva de 5 GiB")
		}

		return nil
	}
}

func (a *ZIPArchive) validateEntry(req ZIPEntry) (string, error) {
	if err := a.ctx.Err(); err != nil {
		return "", err
	}

	if a.published || a.aborted || a.zip == nil {
		return "", errors.New("pacote ZIP já finalizado")
	}

	if req.File.Directory || req.File.Link || req.File.Size < 0 {
		return "", errors.New("arquivo remoto inválido para ZIP")
	}

	if err := remote.CheckAllowedPath(req.Roots, req.File.Path); err != nil {
		return "", err
	}

	if !remote.ValidEntryName(req.Folder) {
		return "", errors.New("identificação do servidor inválida")
	}

	relative, err := RelativeLogPath(req.File.Path, req.Roots)
	if err != nil {
		return "", err
	}

	entryName := path.Join(req.Folder, relative)
	if req.Mode == "events" {
		entryName += ".events.log"
	}

	if a.names[entryName] {
		return "", fmt.Errorf("arquivo repetido no ZIP: %s", entryName)
	}

	return entryName, nil
}

func (a *ZIPArchive) copyZIPEntry(req ZIPEntry, input *io.LimitedReader, payload io.Writer) (StreamStats, error) {
	switch req.Mode {
	case "files":
		if _, err := stream.CopyExact(a.ctx, payload, input, req.File.Size, nil); err != nil {
			return StreamStats{}, fmt.Errorf("arquivo de origem truncado: %w", err)
		}

		return StreamStats{}, nil
	case "events":
		return a.copyZIPEvents(req, input, payload)
	default:
		return StreamStats{}, errors.New("modo de arquivo ZIP inválido")
	}
}

func (a *ZIPArchive) copyZIPEvents(req ZIPEntry, input *io.LimitedReader, payload io.Writer) (StreamStats, error) {
	reader, decompressor, err := OpenLogStream(req.File.Path, input)
	if err != nil {
		return StreamStats{}, err
	}

	stats, err := CopyEvents(a.ctx, reader, payload, EventFilter{
		Period: req.Period, Location: req.Location, Search: req.Search, Level: req.Level,
	})

	err = files.JoinClose(err, decompressor)
	if err != nil {
		return StreamStats{}, err
	}

	if input.N != 0 && !strings.HasSuffix(strings.ToLower(req.File.Path), ".gz") {
		return StreamStats{}, errors.New("arquivo de origem encurtado durante a leitura")
	}

	return stats, nil
}

func (a *ZIPArchive) closeZIPFile() error {
	// A posse do descritor termina nesta tentativa; se o fechamento falhar,
	// AbortChecked remove somente o temporário, sem repetir Close.
	file := a.file

	a.file = nil
	if a.localFile != nil {
		if err := files.SyncAndClose(a.localFile); err != nil {
			return fmt.Errorf("fechamento do ZIP: %w", err)
		}
	} else if err := file.Close(); err != nil {
		return fmt.Errorf("fechamento do ZIP: %w", err)
	}

	return nil
}

func (a *ZIPArchive) publishZIP(bytes int64, checksum string) (ZIPResult, error) {
	if a.localFile != nil {
		if err := a.fs.publish(a.temp, a.target); err != nil {
			return ZIPResult{}, fmt.Errorf("publicação ZIP sem sobrescrita: %w", err)
		}
	}

	// O link exclusivo já tornou o arquivo final válido. Mesmo que a remoção
	// do .part falhe, AbortChecked não deve apagar nem repetir a publicação.
	a.published = true

	result := ZIPResult{Path: a.target, Bytes: bytes, SHA256: checksum}
	if a.temp != "" {
		if err := a.fs.remove(a.temp); err != nil && !errors.Is(err, os.ErrNotExist) {
			result.CleanupPath = a.temp
			return result, fmt.Errorf("ZIP publicado em %s, mas falha ao remover temporário %s: %w", a.target, a.temp, err)
		}

		a.temp = ""
	}

	return result, nil
}
