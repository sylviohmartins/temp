package service

import (
	"errors"
	"fmt"

	"dex/internal/commands/logs/shared/collect"
	"dex/internal/core/size"
)

// transferredFile normaliza o resultado de cada modalidade de transferência.
// A contabilidade do lote permanece em transfer, não nos adaptadores técnicos.
type transferredFile struct {
	bytes       int64
	destination string
	events      int64
	unknown     int64
	sha256      string
}

// transfer orquestra a coleta sem compactação e consolida os resultados do lote.
func (c *collection) transfer() error {
	result := &c.result
	for _, file := range c.files {
		if err := c.ctx.Err(); err != nil {
			return err
		}

		folder, err := collect.ServerFolder(file.source)
		if err != nil {
			return err
		}

		if file.entry.Size == 0 && c.req.Mode == "files" {
			result.Skipped++
			continue
		}

		remaining := c.req.MaxTotalBytes - result.WrittenBytes
		if remaining <= 0 {
			return errors.New("--max-size atingido antes de concluir a coleta")
		}

		c.stage(true, fmt.Sprintf("Coletando %s em %s", file.displayName(), file.source.Address))

		got, err := c.transferFile(file, folder, remaining)
		if err != nil {
			return err
		}

		if got.bytes == 0 {
			result.Skipped++

			c.stage(false, "Nenhum evento correspondente · "+file.displayName())

			continue
		}

		result.WrittenBytes += got.bytes
		result.SelectedBytes += got.bytes
		result.Events += got.events
		result.UnknownDates += got.unknown
		result.Completed++
		result.Files = append(result.Files, FileResult{
			Server: file.source.Name, Source: file.entry.Path,
			Destination: got.destination, OriginalBytes: file.entry.Size,
			WrittenBytes: got.bytes, Events: got.events, SHA256: got.sha256,
		})
		c.stage(false, fmt.Sprintf("Arquivo transferido e verificado · %s · %s", file.displayName(), size.Format(got.bytes)))
	}

	return nil
}

// transferFile escolhe o fluxo de transferência de uma única origem e adapta
// seu resultado. Download, DownloadEvents e CopyToRemote são operações do
// domínio de logs; este serviço não reimplementa seus mecanismos de I/O.
func (c *collection) transferFile(file plannedFile, folder string, remaining int64) (transferredFile, error) {
	req := collect.DownloadRequest{
		Roots: file.source.Paths, RemoteFile: file.entry.Path, Workspace: c.output.Path,
		Org: c.selectedContext.Organization, Project: c.selectedContext.Project,
		Environment: c.selectedContext.Environment, Server: folder,
		MaxBytes: c.req.MaxFileBytes, MinFreeGiB: c.minFreeGiB(),
		CompactLayout: true, RelativeRoot: file.root,
	}

	client := c.clients[file.source.Name]
	if c.remoteWriter != nil {
		got, err := collect.CopyToRemote(c.ctx, client, c.remoteWriter, collect.RemoteCopyOptions{Entry: file.entry, SourceRoots: []string{file.root}, PublishRoots: c.destinationSource.PublishPaths, DestinationDir: c.output.Path, Folder: folder, Mode: c.req.Mode, Filter: collect.EventFilter{Period: c.period, Location: c.location, Search: c.req.Search, Level: c.req.Level}, MaxOutput: remaining})
		if err != nil {
			return transferredFile{}, fmt.Errorf("cópia remota de %s: %w", file.entry.Path, err)
		}

		return transferredFile{
			bytes: got.Bytes, destination: c.output.Host + ":" + got.Path,
			events: got.Events, unknown: got.UnknownDates, sha256: got.SHA256,
		}, nil
	}

	if c.req.Mode == "files" {
		if remaining < req.MaxBytes {
			req.MaxBytes = remaining
		}

		got, err := collect.Download(c.ctx, client, req)
		if err != nil {
			return transferredFile{}, fmt.Errorf("coleta interrompida em %s: %w", file.entry.Path, err)
		}

		return transferredFile{bytes: got.Bytes, destination: got.LocalFile, sha256: got.SHA256}, nil
	}

	got, err := collect.DownloadEvents(c.ctx, client, req, collect.EventDownloadOptions{Filter: collect.EventFilter{Period: c.period, Location: c.location, Search: c.req.Search, Level: c.req.Level}, MaxOutput: remaining})
	if err != nil {
		return transferredFile{}, fmt.Errorf("coleta interrompida em %s: %w", file.entry.Path, err)
	}

	return transferredFile{
		bytes: got.Bytes, destination: got.LocalFile,
		events: got.Events, unknown: got.UnknownDates, sha256: got.SHA256,
	}, nil
}
