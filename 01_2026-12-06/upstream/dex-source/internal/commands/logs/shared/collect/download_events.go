package collect

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"dex/internal/core/files"
	"dex/internal/core/storage"
	"dex/internal/core/stream"
	"dex/internal/providers/remote"
)

// EventDownload combina metadados da transferência com contadores de eventos.
// Os bytes gravados pertencem somente a DownloadResult; não repetimos a tag JSON.
type EventDownload struct {
	DownloadResult
	Events       int64 `json:"events"`
	UnknownDates int64 `json:"unknown_dates"`
}

// DownloadEvents mantém somente os eventos compatíveis, sem arquivo intermediário
// de origem e sem sobrescrita. A saída só aparece após leitura e sync completos.
func DownloadEvents(ctx context.Context, client remote.Client, req DownloadRequest, options EventDownloadOptions) (EventDownload, error) {
	return downloadEventsWithIO(ctx, client, req, options, systemDownloadIO())
}

func downloadEventsWithIO(ctx context.Context, client remote.Client, req DownloadRequest, options EventDownloadOptions, fs downloadIO) (result EventDownload, retErr error) {
	selected, err := inspectEventDownload(ctx, client, req, options)
	if err != nil {
		return EventDownload{}, err
	}

	size := selected.Size

	dir, target, err := prepareEventDownloadDestination(req, fs)
	if err != nil {
		return EventDownload{}, err
	}

	input, err := client.Open(ctx, req.RemoteFile, 0)
	if err != nil {
		return EventDownload{}, err
	}

	inputClosed := false
	defer func() { retErr = joinDownloadSourceClose(retErr, input, inputClosed, req.RemoteFile) }()

	src := &io.LimitedReader{R: input, N: size}

	reader, decompressor, err := OpenLogStream(req.RemoteFile, src)
	if err != nil {
		return EventDownload{}, err
	}

	defer func() { retErr = files.JoinClose(retErr, decompressor) }()

	tmp, err := fs.createTemp(dir, ".dex-*.part")
	if err != nil {
		return EventDownload{}, err
	}

	temporary, err := files.TrackTemporary(tmp, fs.remove)
	if err != nil {
		return EventDownload{}, discardUntrackedTemp(err, tmp, fs.remove)
	}

	defer func() {
		if cleanupErr := temporary.Cleanup(); cleanupErr != nil {
			retErr = errors.Join(retErr,
				fmt.Errorf("falha ao descartar arquivo temporário %s: %w", tmp.Name(), cleanupErr))
		}
	}()

	if err := tmp.Chmod(0600); err != nil {
		return EventDownload{}, err
	}

	digest := sha256.New()
	writer := stream.NewLimitedWriter(ctx, io.MultiWriter(tmp, digest), options.MaxOutput, reserveDownloadSpace(fs, dir, req.MinFreeGiB))

	stats, err := CopyEvents(ctx, reader, writer, options.Filter)
	err = files.JoinClose(err, decompressor)
	decompressor = nil

	if err != nil {
		return EventDownload{}, err
	}

	if src.N != 0 && !strings.HasSuffix(strings.ToLower(req.RemoteFile), ".gz") {
		return EventDownload{}, errors.New("arquivo remoto encurtado durante a coleta")
	}

	inputClosed = true

	if err := input.Close(); err != nil {
		return EventDownload{}, fmt.Errorf("falha ao fechar origem %s: %w", req.RemoteFile, err)
	}

	if stats.Bytes == 0 {
		return EventDownload{Events: stats.Events, UnknownDates: stats.UnknownDates}, nil
	}

	if err := publishEventDownload(ctx, client, selected, temporary, fs, tmp, target); err != nil {
		return EventDownload{}, err
	}

	return EventDownload{
		DownloadResult: DownloadResult{
			RemoteFile: req.RemoteFile,
			LocalFile:  target,
			Bytes:      stats.Bytes,
			SHA256:     hex.EncodeToString(digest.Sum(nil)),
		},
		Events:       stats.Events,
		UnknownDates: stats.UnknownDates,
	}, nil
}

func inspectEventDownload(ctx context.Context, client remote.Client, req DownloadRequest, options EventDownloadOptions) (remote.Entry, error) {
	if err := validateEventDownloadRequest(req, options); err != nil {
		return remote.Entry{}, err
	}

	name := path.Base(req.RemoteFile)
	if !remote.ValidEntryName(name) {
		return remote.Entry{}, errors.New("nome remoto inválido")
	}

	entries, err := client.List(ctx, path.Dir(req.RemoteFile))
	if err != nil {
		return remote.Entry{}, err
	}

	var selected *remote.Entry

	for i := range entries {
		if entries[i].Name == name && !entries[i].Directory && !entries[i].Link {
			selected = &entries[i]
			break
		}
	}

	if selected == nil || selected.Size < 0 {
		return remote.Entry{}, errors.New("arquivo comum não encontrado ou tamanho desconhecido")
	}

	size := selected.Size
	if size > req.MaxBytes {
		return remote.Entry{}, fmt.Errorf("arquivo de %d bytes excede --max-file-size", size)
	}

	return *selected, nil
}

func validateEventDownloadRequest(req DownloadRequest, options EventDownloadOptions) error {
	if err := remote.CheckAllowedPath(req.Roots, req.RemoteFile); err != nil {
		return err
	}

	if req.Workspace == "" || req.MaxBytes < 1 || req.MinFreeGiB < 5 || options.MaxOutput < 1 {
		return errors.New("diretório, limites de tamanho e reserva de 5 GiB são obrigatórios")
	}

	for _, id := range []string{req.Org, req.Project, req.Environment, req.Server} {
		if !files.ValidPathComponent(id) {
			return errors.New("identificador de saída inválido")
		}
	}

	return nil
}

func prepareEventDownloadDestination(req DownloadRequest, fs downloadIO) (string, string, error) {
	workspace, err := filepath.Abs(req.Workspace)
	if err != nil {
		return "", "", err
	}

	dir, name, err := localDownloadDestination(workspace, req)
	if err != nil {
		return "", "", err
	}

	target := filepath.Join(dir, name+".events.log")

	available, _, err := fs.probe(workspace)
	if err != nil {
		return "", "", err
	}

	if !storage.HasReserve(available, int64(req.MinFreeGiB)*storage.GiB, 1) {
		return "", "", errors.New("espaço local abaixo da reserva de 5 GiB")
	}

	if err := fs.mkdir(dir); err != nil {
		return "", "", err
	}

	if _, err := fs.lstat(target); err == nil {
		return "", "", fmt.Errorf("destino já existe: %s", target)
	} else if !os.IsNotExist(err) {
		return "", "", err
	}

	return dir, target, nil
}

func publishEventDownload(ctx context.Context, client remote.Client, selected remote.Entry, temporary *files.Temporary, fs downloadIO, tmp downloadTemp, target string) error {
	if err := remote.VerifyEntryStable(ctx, client, selected); err != nil {
		return err
	}

	// SyncAndClose encerra o temporário uma única vez, inclusive quando Sync falha.
	if err := temporary.SyncAndClose(); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if err := fs.publish(tmp.Name(), target); err != nil {
		return fmt.Errorf("não foi possível publicar sem sobrescrever: %w", err)
	}

	return nil
}
