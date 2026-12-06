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
	"time"

	"dex/internal/core/files"
	"dex/internal/core/storage"
	"dex/internal/core/stream"
	"dex/internal/providers/remote"
)

// DownloadRequest descreve a origem autorizada, o intervalo e a pasta de publicação.
type DownloadRequest struct {
	Roots         []string
	RemoteFile    string
	Workspace     string
	Org           string
	Project       string
	Environment   string
	Server        string
	Offset        int64
	Length        int64
	MaxBytes      int64
	MinFreeGiB    int
	CompactLayout bool
	RelativeRoot  string
	Since         time.Time
	Until         time.Time
}

// DownloadResult contém a localização final, quantidade transferida e integridade.
type DownloadResult struct {
	RemoteFile string `json:"remote_file"`
	LocalFile  string `json:"local_file"`
	Bytes      int64  `json:"bytes"`
	Offset     int64  `json:"offset"`
	SHA256     string `json:"sha256"`
}

// Download copia um arquivo ou intervalo de bytes selecionado explicitamente. Nunca exclui
// arquivos remotos nem sobrescreve arquivos locais; remove somente os temporários
// criados pela própria operação em caso de erro ou cancelamento.
func Download(ctx context.Context, c remote.Client, req DownloadRequest) (DownloadResult, error) {
	return downloadWithIO(ctx, c, req, systemDownloadIO())
}

func downloadWithIO(ctx context.Context, c remote.Client, req DownloadRequest, fs downloadIO) (result DownloadResult, retErr error) {
	entry, remaining, err := inspectDownload(ctx, c, req)
	if err != nil {
		return DownloadResult{}, err
	}

	targetDir, target, err := prepareDownloadDestination(ctx, req, remaining, fs)
	if err != nil {
		return DownloadResult{}, err
	}

	src, err := c.Open(ctx, req.RemoteFile, req.Offset)
	if err != nil {
		return DownloadResult{}, err
	}

	srcClosed := false
	defer func() { retErr = joinDownloadSourceClose(retErr, src, srcClosed, req.RemoteFile) }()

	tmp, err := fs.createTemp(targetDir, ".dex-*.part")
	if err != nil {
		return DownloadResult{}, err
	}

	tempName := tmp.Name()

	temporary, err := files.TrackTemporary(tmp, fs.remove)
	if err != nil {
		return DownloadResult{}, discardUntrackedTemp(err, tmp, fs.remove)
	}

	defer func() {
		if cleanupErr := temporary.Cleanup(); cleanupErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("falha ao descartar temporário %s: %w", tempName, cleanupErr))
		}
	}()

	if err := tmp.Chmod(0600); err != nil {
		return DownloadResult{}, err
	}

	digest := sha256.New()

	written, err := stream.CopyExact(ctx, io.MultiWriter(tmp, digest), src, remaining, reserveDownloadSpace(fs, targetDir, req.MinFreeGiB))
	if err != nil {
		return DownloadResult{}, fmt.Errorf("transferência de %s: %w", req.RemoteFile, err)
	}

	if err := remote.VerifyEntryStable(ctx, c, entry); err != nil {
		return DownloadResult{}, err
	}

	// Só publicar depois que a leitura remota tiver sido encerrada.
	srcClosed = true

	if err := src.Close(); err != nil {
		return DownloadResult{}, fmt.Errorf("falha ao fechar origem %s: %w", req.RemoteFile, err)
	}

	if err := publishDownload(ctx, temporary, fs, tempName, target); err != nil {
		return DownloadResult{}, err
	}

	return DownloadResult{
		RemoteFile: req.RemoteFile, LocalFile: target,
		Bytes: written, Offset: req.Offset, SHA256: hex.EncodeToString(digest.Sum(nil)),
	}, nil
}

func joinDownloadSourceClose(cause error, source io.Closer, closed bool, remoteFile string) error {
	if closed {
		return cause
	}

	if closeErr := source.Close(); closeErr != nil {
		return errors.Join(cause, fmt.Errorf("falha ao fechar origem %s: %w", remoteFile, closeErr))
	}

	return cause
}

func prepareDownloadDestination(ctx context.Context, req DownloadRequest, remaining int64, fs downloadIO) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}

	if req.Workspace == "" {
		return "", "", errors.New("diretório de trabalho obrigatório")
	}

	workspace, err := filepath.Abs(req.Workspace)
	if err != nil {
		return "", "", err
	}

	targetDir, name, err := localDownloadDestination(workspace, req)
	if err != nil {
		return "", "", err
	}

	if req.Offset != 0 || req.Length != 0 {
		name = fmt.Sprintf("%s.bytes-%d-%d", name, req.Offset, req.Offset+remaining-1)
	}

	target := filepath.Join(targetDir, name)
	// Não criar diretórios nem abrir conexões remotas antes de verificar o espaço livre.
	pre, err := fs.check(workspace, remaining, req.MinFreeGiB, "staged")
	if err != nil {
		return "", "", err
	}

	if !pre.Allowed {
		return "", "", fmt.Errorf("espaço local insuficiente (reserva de %d GiB): %s", req.MinFreeGiB, pre.Reason)
	}

	if err := fs.mkdir(targetDir); err != nil {
		return "", "", err
	}

	if _, err := fs.lstat(target); err == nil {
		return "", "", fmt.Errorf("destino já existe: %s", target)
	} else if !os.IsNotExist(err) {
		return "", "", err
	}

	return targetDir, target, nil
}

func reserveDownloadSpace(fs downloadIO, dir string, minFreeGiB int) func(int64) error {
	return func(next int64) error {
		free, _, err := fs.probe(dir)
		if err != nil {
			return err
		}

		if !storage.HasReserve(free, int64(minFreeGiB)*storage.GiB, next) {
			return errors.New("transferência interrompida para preservar espaço livre")
		}

		return nil
	}
}

func publishDownload(ctx context.Context, temporary *files.Temporary, fs downloadIO, tempName, target string) error {
	if err := temporary.SyncAndClose(); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	// O link é atômico e criado no mesmo diretório; a operação falha caso
	// o destino já exista, diferentemente de os.Rename no Linux.
	if err := fs.publish(tempName, target); err != nil {
		return fmt.Errorf("falha ao publicar arquivo local sem sobrescrever: %w", err)
	}

	return nil
}

// inspectDownload valida a origem, seus metadados e o intervalo solicitado.
// Não cria arquivos nem transfere conteúdo remoto.
func inspectDownload(ctx context.Context, c remote.Client, req DownloadRequest) (remote.Entry, int64, error) {
	if err := validateDownloadRequest(req); err != nil {
		return remote.Entry{}, 0, err
	}

	entry, err := findDownloadEntry(ctx, c, req.RemoteFile)
	if err != nil {
		return remote.Entry{}, 0, err
	}

	if err := validateDownloadModification(entry, req); err != nil {
		return remote.Entry{}, 0, err
	}

	remaining, err := downloadRange(entry, req)
	if err != nil {
		return remote.Entry{}, 0, err
	}

	return entry, remaining, nil
}

func validateDownloadRequest(req DownloadRequest) error {
	if err := remote.CheckAllowedPath(req.Roots, req.RemoteFile); err != nil {
		return err
	}

	if req.Offset < 0 || req.Length < 0 || req.MaxBytes <= 0 {
		return errors.New("intervalo ou --max-file-size inválido")
	}

	if req.MinFreeGiB < 5 {
		return errors.New("reserva de espaço livre deve ser de pelo menos 5 GiB")
	}

	for _, id := range []string{req.Org, req.Project, req.Environment, req.Server} {
		if !files.ValidPathComponent(id) {
			return errors.New("identificação do destino inválida")
		}
	}

	return nil
}

func findDownloadEntry(ctx context.Context, c remote.Client, remoteFile string) (remote.Entry, error) {
	filename := path.Base(remoteFile)
	if !remote.ValidEntryName(filename) {
		return remote.Entry{}, errors.New("nome do arquivo remoto inválido")
	}

	parent := path.Dir(remoteFile)

	items, err := c.List(ctx, parent)
	if err != nil {
		return remote.Entry{}, fmt.Errorf("falha ao ler metadados do arquivo remoto: %w", err)
	}

	var entry *remote.Entry

	for i := range items {
		if items[i].Name == filename {
			entry = &items[i]
			break
		}
	}

	if entry == nil {
		return remote.Entry{}, fmt.Errorf("arquivo %q não encontrado na listagem remota", filename)
	}

	if entry.Directory || entry.Link {
		return remote.Entry{}, errors.New("somente arquivos regulares podem ser baixados")
	}

	return *entry, nil
}

func validateDownloadModification(entry remote.Entry, req DownloadRequest) error {
	if !req.Since.IsZero() || !req.Until.IsZero() {
		if entry.Modified.IsZero() {
			return errors.New("data de modificação remota indisponível: filtro temporal não pode ser aplicado")
		}

		if !req.Since.IsZero() && entry.Modified.Before(req.Since) {
			return errors.New("data de modificação do arquivo anterior a --since")
		}

		if !req.Until.IsZero() && entry.Modified.After(req.Until) {
			return errors.New("data de modificação do arquivo posterior a --until")
		}
	}

	return nil
}

func downloadRange(entry remote.Entry, req DownloadRequest) (int64, error) {
	if entry.Size < 0 {
		return 0, errors.New("tamanho remoto desconhecido: impossível aplicar limite de tamanho")
	}

	if req.Offset > entry.Size {
		return 0, errors.New("deslocamento excede o tamanho do arquivo remoto")
	}

	remaining := entry.Size - req.Offset
	if req.Length > 0 {
		if req.Length > remaining {
			return 0, errors.New("intervalo excede o tamanho do arquivo remoto")
		}

		remaining = req.Length
	}

	if remaining <= 0 {
		return 0, errors.New("intervalo selecionado do arquivo está vazio")
	}

	if remaining > req.MaxBytes {
		return 0, fmt.Errorf("arquivo selecionado (%d bytes) excede --max-file-size (%d bytes)", remaining, req.MaxBytes)
	}

	return remaining, nil
}
