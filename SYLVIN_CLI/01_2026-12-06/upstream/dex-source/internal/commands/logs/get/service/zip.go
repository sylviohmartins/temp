package service

import (
	"errors"
	"fmt"

	"dex/internal/commands/logs/shared/collect"
	"dex/internal/core/size"
)

// zip compacta os candidatos em um pacote publicado sem sobrescrever.
func (c *collection) zip() (retErr error) {
	ctx, req := c.ctx, c.req
	output, destinationSource := c.output, c.destinationSource
	remoteWriter, clients := c.remoteWriter, c.clients
	files, period, location := c.files, c.period, c.location
	result, stage := &c.result, c.stage
	stage(true, "Preparando pacote ZIP")

	zipOptions := collect.ZIPOptions{
		MaxBytes: req.MaxTotalBytes, MinFreeGiB: c.minFreeGiB(),
	}
	if remoteWriter != nil {
		zipOptions.Remote = remoteWriter
		zipOptions.RemoteDir = output.Path
		zipOptions.PublishRoots = destinationSource.PublishPaths
	} else {
		zipOptions.LocalDir = output.Path
	}

	archive, err := collect.NewZIPArchive(ctx, zipOptions)
	if err != nil {
		return fmt.Errorf("preparar ZIP: %w", err)
	}

	defer func() {
		if cleanupErr := archive.AbortChecked(); cleanupErr != nil && !errors.Is(retErr, cleanupErr) {
			retErr = errors.Join(retErr, cleanupErr)
		}
	}()

	stage(false, "Pacote ZIP preparado")

	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}

		folder, err := collect.ServerFolder(file.source)
		if err != nil {
			return err
		}

		stage(true, "Compactando "+file.displayName()+" · "+file.source.Address)

		got, err := archive.Add(collect.ZIPEntry{
			Source: clients[file.source.Name], File: file.entry, Roots: []string{file.root},
			Folder: folder, Mode: req.Mode, Period: period, Location: location,
			Search: req.Search, Level: req.Level,
		})
		if err != nil {
			return fmt.Errorf("falha no ZIP em %s: %w", file.entry.Path, err)
		}

		recordZIPEntry(result, file, got, stage)
	}

	stage(true, "Finalizando e verificando integridade do ZIP")

	return finishZIP(archive, result, output, remoteWriter != nil, stage)
}

func recordZIPEntry(result *Result, file plannedFile, got collect.ZIPEntryResult, stage func(bool, string)) {
	if got.Bytes == 0 {
		result.Skipped++

		stage(false, "Sem conteúdo selecionado · "+file.displayName())

		return
	}

	result.Completed++
	result.Events += got.Events
	result.UnknownDates += got.UnknownDates
	result.SelectedBytes += got.Bytes
	result.Files = append(result.Files, FileResult{
		Server: file.source.Name, Source: file.entry.Path, ArchiveEntry: got.Name,
		OriginalBytes: file.entry.Size, WrittenBytes: got.Bytes,
		Events: got.Events, SHA256: got.SHA256,
	})
	stage(false, fmt.Sprintf("Arquivo adicionado ao ZIP · %s · %s", file.displayName(), size.Format(got.Bytes)))
}

func finishZIP(archive *collect.ZIPArchive, result *Result, output Destination, remotePublication bool, stage func(bool, string)) error {
	got, err := archive.Finish()
	// Finish pode entregar o caminho de um ZIP íntegro mesmo se o .part não
	// puder ser removido após a publicação. Preservar esse endereço no
	// resultado parcial para que a falha de limpeza não esconda o artefato.
	if got.Path != "" {
		result.ArchivePath = got.Path
		if remotePublication {
			result.ArchivePath = output.Host + ":" + got.Path
		}

		result.ArchiveSHA256 = got.SHA256
		result.CleanupPath = got.CleanupPath

		result.WrittenBytes = got.Bytes
		for i := range result.Files {
			result.Files[i].Destination = result.ArchivePath
		}
	}

	if err != nil {
		return fmt.Errorf("publicação ZIP: %w", err)
	}

	if got.Path != "" {
		label := "arquivos"
		if result.Completed == 1 {
			label = "arquivo"
		}

		stage(false, fmt.Sprintf("ZIP publicado · %s · %d %s", size.Format(got.Bytes), result.Completed, label))
	} else {
		stage(false, "Nenhuma entrada correspondente · ZIP não publicado")
	}

	return nil
}
