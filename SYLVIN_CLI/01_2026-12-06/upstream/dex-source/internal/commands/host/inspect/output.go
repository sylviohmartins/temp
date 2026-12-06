package inspect

import (
	"fmt"
	"io"
	"math"
	"strings"
	"text/tabwriter"
	"time"

	"dex/internal/commands/host/inspect/service"
	"dex/internal/commands/host/shared"
	"dex/internal/core/output"
	"dex/internal/core/size"
	"dex/internal/core/ui"
)

const unavailable = "Indisponível"

func render(w io.Writer, result shared.Inspection) error {
	printer := output.NewPrinter(w)
	printer.Println()
	rows := tabwriter.NewWriter(printer, 0, 0, 2, ' ', 0)
	rowPrinter := output.NewPrinter(rows)
	rowPrinter.Printf("    Host\t%s\n", textReading(result.Identity.Hostname))
	rowPrinter.Printf("    Sistema\t%s · %s\n", textReading(result.Identity.OS), textReading(result.Identity.Architecture))
	rowPrinter.Printf("    Uptime\t%s\n", uptimeLabel(result.UptimeSeconds))
	rowPrinter.Printf("    CPU\t%s\n", cpuLabel(result.CPU))
	rowPrinter.Printf("    Memória\t%s disponíveis / %s\n", bytesLabel(result.Memory.AvailableBytes), bytesLabel(result.Memory.TotalBytes))
	rowPrinter.Printf("    Armazenamento\t%s\n", storageLabel(result.Storage))

	if err := rowPrinter.Err(); err != nil {
		return err
	}

	if err := rows.Flush(); err != nil {
		return err
	}

	var body strings.Builder

	fmt.Fprintln(&body, "\n    "+ui.Muted("Processos · Top 10 por CPU"))

	processes, known := result.Processes.Value()
	if !known {
		fmt.Fprintln(&body, "    "+unavailable)
	} else {
		headers := []string{"PID", "Processo", "CPU", "Memória"}
		records := make([][]string, 0, len(processes))

		for _, process := range processes {
			records = append(records, []string{
				fmt.Sprint(process.PID), process.Name, percentLabel(process.CPUPercent), bytesLabel(process.MemoryBytes),
			})
		}

		fmt.Fprintln(&body, ui.BorderedTable(headers, records))

		if len(processes) == 0 {
			fmt.Fprintln(&body, "    Nenhum processo com amostragem disponível")
		}
	}

	for _, failure := range result.Failures {
		fmt.Fprintln(&body, "    "+failure.Message)
	}

	printer.Print(body.String())

	return printer.Err()
}

func textReading(reading shared.Reading[string]) string {
	if value, ok := reading.Value(); ok {
		return value
	}

	return unavailable
}

func uptimeLabel(reading shared.Reading[uint64]) string {
	seconds, ok := reading.Value()
	if !ok {
		return unavailable
	}

	switch {
	case seconds >= 86400:
		return quantity(seconds/86400, "dia", "dias")
	case seconds >= 3600:
		return quantity(seconds/3600, "hora", "horas")
	case seconds >= 60:
		return fmt.Sprintf("%d min", seconds/60)
	default:
		return fmt.Sprintf("%d s", seconds)
	}
}

func quantity(value uint64, singular, plural string) string {
	if value == 1 {
		return fmt.Sprintf("%d %s", value, singular)
	}

	return fmt.Sprintf("%d %s", value, plural)
}

func cpuLabel(cpu shared.CPU) string {
	count := unavailable
	if value, ok := cpu.LogicalCount.Value(); ok {
		count = quantity(uint64(value), "núcleo", "núcleos")
	}

	label := percentLabel(cpu.UsagePercent) + " · " + count
	if cpu.UsagePercent.State() == shared.StateObserved {
		label += fmt.Sprintf(" · amostra de %d s", service.SampleInterval/time.Second)
	}

	return label
}

func percentLabel(reading shared.Reading[float64]) string {
	if value, ok := reading.Value(); ok {
		return strings.ReplaceAll(strings.TrimSuffix(fmt.Sprintf("%.1f", value), ".0"), ".", ",") + "%"
	}

	return unavailable
}

func bytesLabel(reading shared.Reading[uint64]) string {
	if value, ok := reading.Value(); ok {
		if value > math.MaxInt64 {
			return fmt.Sprintf("%d B", value)
		}

		return decimal(size.Format(int64(value)))
	}

	return unavailable
}

func decimal(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, ".0 ", " "), ".", ",")
}

func storageLabel(reading shared.Reading[[]shared.Filesystem]) string {
	values, ok := reading.Value()
	if !ok || len(values) == 0 {
		return unavailable
	}

	value := values[0]

	return bytesLabel(value.Capacity.AvailableBytes) + " livres / " + bytesLabel(value.Capacity.TotalBytes) + " · " + value.MountPoint
}
