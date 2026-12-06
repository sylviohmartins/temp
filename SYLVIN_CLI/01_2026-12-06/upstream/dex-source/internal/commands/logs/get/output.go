package get

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	getservice "dex/internal/commands/logs/get/service"
	"dex/internal/core/output"
	"dex/internal/core/size"
	"dex/internal/core/ui"
)

// output apresenta o resultado no formato solicitado sem alterar a coleta.
func (o *Options) output(cmd *cobra.Command, result getservice.Result, started time.Time, verbose bool) error {
	if o.Format == "json" {
		return kit.WriteJSON(cmd, result)
	}

	if o.Format == "csv" || o.Format == "md" {
		return writeStructured(cmd, o.Format, result)
	}

	printer := output.NewPrinter(cmd.OutOrStdout())

	if o.DryRun {
		if err := renderPreviewSummary(printer, result); err != nil {
			return err
		}
	} else {
		if err := renderCollectionSummary(printer, result, started); err != nil {
			return err
		}
	}

	if err := renderCollectionWarnings(printer, result.Warnings, o.DryRun); err != nil {
		return err
	}

	return printer.Err()
}

func renderPreviewSummary(printer *output.Printer, result getservice.Result) error {
	printer.Println()
	printer.Print("  ")

	label := fmt.Sprintf("%d servidores", len(result.Servers))
	if len(result.Servers) == 1 {
		label = "1 servidor"
	}

	if err := ui.Success(printer, "Plano pronto · "+label+" · sem conexão remota ou transferência"); err != nil {
		return err
	}

	return nil
}

func renderCollectionSummary(printer *output.Printer, result getservice.Result, started time.Time) error {
	printer.Println()
	printer.Print("  ")

	summary := "Coleta concluída"
	if result.Candidates > 0 && result.Completed == 0 {
		summary += " · sem correspondências"
	}

	if err := ui.Success(printer, summary+" · "+time.Since(started).Round(time.Millisecond).String()); err != nil {
		return err
	}

	printer.Printf("    Arquivos      %d de %d coletados", result.Completed, result.Candidates)

	if result.Skipped > 0 {
		printer.Printf(" · %d sem correspondência", result.Skipped)
	}

	printer.Println()

	if result.Mode == "events" {
		printer.Printf("    Eventos       %d selecionados\n", result.Events)
	}

	renderCollectionVolume(printer, result)
	renderCollectionDestination(printer, result)

	return nil
}

func renderCollectionVolume(printer *output.Printer, result getservice.Result) {
	if result.Archive == "zip" {
		if result.ArchivePath == "" {
			printer.Println("    Compactação   ZIP não gerado (sem conteúdo correspondente)")
		} else {
			printer.Printf("    Compactação   ZIP · %s no pacote\n", size.Format(result.WrittenBytes))
		}

		printer.Printf("    Selecionado   %s antes da compactação\n", size.Format(result.SelectedBytes))
		printer.Printf("    Origem        %s antes dos filtros\n", size.Format(result.SourceBytes))
	} else {
		printer.Printf("    Volume        %s gravados · %s na origem\n",
			size.Format(result.WrittenBytes), size.Format(result.SourceBytes))
	}
}

func renderCollectionDestination(printer *output.Printer, result getservice.Result) {
	destination := result.Output
	if destination == "" {
		destination = "nenhum arquivo publicado"
	}

	printer.Printf("    Destino       %s\n", destination)

	if result.Archive == "zip" && result.ArchivePath != "" {
		printer.Printf("    Pacote        %s\n", result.ArchivePath)
		printer.Printf("    SHA-256       %s\n", result.ArchiveSHA256)
	} else if len(result.Files) == 1 {
		printer.Printf("    Arquivo       %s\n", result.Files[0].Destination)
		printer.Printf("    SHA-256       %s\n", result.Files[0].SHA256)
	}
}

func renderCollectionWarnings(printer *output.Printer, warnings []string, dryRun bool) error {
	// O rótulo genérico ocultava o conteúdo no modo normal e podia
	// produzir linhas repetidas sem explicação. Cada aviso agora se explica.
	seen := map[string]bool{}

	var notices []string

	for _, warning := range warnings {
		warning = strings.TrimSpace(warning)
		if warning == "" || seen[warning] ||
			dryRun && warning == "Nenhuma conexão ou transferência foi executada." {
			continue
		}

		seen[warning] = true
		notices = append(notices, warning)
	}

	if len(notices) > 0 {
		printer.Println()

		for _, warning := range notices {
			if err := ui.Warning(printer, warning, "", false); err != nil {
				return err
			}
		}
	}

	return nil
}

func writeStructured(cmd *cobra.Command, format string, result getservice.Result) error {
	writtenTitle := "GRAVADO (B)"
	if result.Archive == "zip" {
		writtenTitle = "CONTEÚDO (B)"
	}

	columns := []output.Column{
		{Key: "server", Title: "SERVIDOR"}, {Key: "source", Title: "ORIGEM"},
		{Key: "destination", Title: "DESTINO"}, {Key: "archive_entry", Title: "ENTRADA ZIP"}, {Key: "original_bytes", Title: "ORIGINAL (B)"},
		{Key: "written_bytes", Title: writtenTitle}, {Key: "events", Title: "EVENTOS"}, {Key: "sha256", Title: "SHA-256"},
	}

	rows := make([]output.Row, 0, len(result.Files))
	for _, f := range result.Files {
		rows = append(rows, output.Row{"server": f.Server, "source": f.Source, "destination": f.Destination,
			"archive_entry": f.ArchiveEntry, "original_bytes": fmt.Sprint(f.OriginalBytes), "written_bytes": fmt.Sprint(f.WrittenBytes), "events": fmt.Sprint(f.Events), "sha256": f.SHA256})
	}

	if result.DryRun {
		for _, server := range result.Servers {
			rows = append(rows, output.Row{"server": server.ID, "source": server.Address, "destination": "prévia offline",
				"original_bytes": "—", "written_bytes": "—", "events": "—"})
		}
	}

	return output.Write(cmd.OutOrStdout(), format, columns, rows, ',')
}
