package collect

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"dex/internal/core/files"
	"dex/internal/core/stream"
	"dex/internal/providers/remote"
)

// RemoteCopyResult descreve a transferência direta entre servidores e seu checksum.
type RemoteCopyResult struct {
	Path         string
	Bytes        int64
	Events       int64
	UnknownDates int64
	SHA256       string
}

// RemoteCopyOptions descreve uma cópia direta com origens, raízes, destino
// e limites explícitos, sem depender de inventário ou configuração da CLI.
type RemoteCopyOptions struct {
	Entry          remote.Entry
	SourceRoots    []string
	PublishRoots   []string
	DestinationDir string
	Folder         string
	Mode           string
	Filter         EventFilter
	MaxOutput      int64
}

// CopyToRemote encaminha os bytes pela memória da CLI, sem gravar no disco local.
// O destino é criado exclusivamente (O_EXCL) e removido em caso de falha.
func CopyToRemote(ctx context.Context, source remote.Client, destination remote.WriteClient, options RemoteCopyOptions) (result RemoteCopyResult, retErr error) {
	original := options.Entry

	target, err := remoteCopyTarget(options)
	if err != nil {
		return result, err
	}

	if err := destination.MkdirAll(ctx, path.Dir(target)); err != nil {
		return result, err
	}

	input, err := source.Open(ctx, original.Path, 0)
	if err != nil {
		return result, err
	}

	inputClosed := false
	defer func() { retErr = joinDownloadSourceClose(retErr, input, inputClosed, original.Path) }()

	output, err := destination.OpenCreate(ctx, target)
	if err != nil {
		return result, err
	}

	published, outputClosed := false, false
	defer func() { retErr = cleanupRemoteCopy(retErr, destination, output, target, outputClosed, published) }()

	digest := sha256.New()

	writer := stream.NewLimitedWriter(ctx, io.MultiWriter(output, digest), options.MaxOutput, nil)

	stats, err := copyRemotePayload(ctx, input, writer, options)
	if err != nil {
		return result, err
	}

	result.Events, result.UnknownDates = stats.Events, stats.UnknownDates

	if err := remote.VerifyEntryStable(ctx, source, original); err != nil {
		return result, err
	}

	// Confirmar o encerramento da leitura antes de publicar a saída.
	inputClosed = true

	if err := input.Close(); err != nil {
		return result, fmt.Errorf("falha ao fechar origem %s: %w", original.Path, err)
	}

	outputClosed = true

	if err := output.Close(); err != nil {
		return result, fmt.Errorf("falha ao fechar destino %s: %w", target, err)
	}

	if err := ctx.Err(); err != nil {
		return result, err
	}

	if writer.Written() == 0 {
		// Sem eventos, o defer remove a saída vazia uma única vez.
		return result, nil
	}

	published = true
	result.Path, result.Bytes, result.SHA256 = target, writer.Written(), hex.EncodeToString(digest.Sum(nil))

	return result, nil
}

func remoteCopyTarget(options RemoteCopyOptions) (string, error) {
	original := options.Entry
	sourceRoots, publishRoots := options.SourceRoots, options.PublishRoots
	base, folder, mode := options.DestinationDir, options.Folder, options.Mode

	maxOutput := options.MaxOutput
	if maxOutput < 1 {
		return "", errors.New("limite de saída atingido")
	}

	if err := remote.CheckAllowedPath(sourceRoots, original.Path); err != nil {
		return "", err
	}

	if original.Directory || original.Link || original.Size < 0 {
		return "", errors.New("origem não é arquivo regular")
	}

	if !remote.ValidEntryName(folder) {
		return "", errors.New("pasta do servidor inválida")
	}

	rel, err := RelativeLogPath(original.Path, sourceRoots)
	if err != nil {
		return "", err
	}

	name := path.Base(rel)
	if mode == "events" {
		name += ".events.log"
	}

	target := path.Join(base, folder, path.Dir(rel), name)
	if err := remote.CheckAllowedPath(publishRoots, target); err != nil {
		return "", fmt.Errorf("destino não autorizado: %w", err)
	}

	return target, nil
}

func cleanupRemoteCopy(cause error, destination remote.WriteClient, output io.Closer, target string, outputClosed, published bool) error {
	if !outputClosed {
		if closeErr := output.Close(); closeErr != nil {
			cause = errors.Join(cause, fmt.Errorf("falha ao fechar destino %s: %w", target, closeErr))
		}
	}

	if !published {
		// A limpeza continua após cancelamento, mas não pode ocultar falhas.
		if removeErr := destination.Remove(context.Background(), target); removeErr != nil {
			cause = errors.Join(cause, fmt.Errorf("falha ao remover publicação parcial %s: %w", target, removeErr))
		}
	}

	return cause
}

func copyRemotePayload(ctx context.Context, input io.Reader, writer io.Writer, options RemoteCopyOptions) (StreamStats, error) {
	switch options.Mode {
	case "files":
		if options.Entry.Size > options.MaxOutput {
			return StreamStats{}, errors.New("arquivo excede o limite acumulado")
		}

		if _, err := stream.CopyExact(ctx, writer, input, options.Entry.Size, nil); err != nil {
			return StreamStats{}, err
		}

		return StreamStats{}, nil
	case "events":
		return copyRemoteEvents(ctx, input, writer, options)
	default:
		return StreamStats{}, errors.New("modo de coleta desconhecido")
	}
}

func copyRemoteEvents(ctx context.Context, input io.Reader, writer io.Writer, options RemoteCopyOptions) (StreamStats, error) {
	original := options.Entry

	src := &io.LimitedReader{R: input, N: original.Size}

	reader, decompressor, err := OpenLogStream(original.Path, src)
	if err != nil {
		return StreamStats{}, err
	}

	stats, err := CopyEvents(ctx, reader, writer, options.Filter)

	err = files.JoinClose(err, decompressor)
	if err != nil {
		return StreamStats{}, err
	}

	if src.N != 0 && !strings.HasSuffix(strings.ToLower(original.Path), ".gz") {
		return StreamStats{}, errors.New("arquivo remoto encurtado durante a coleta")
	}

	return stats, nil
}
