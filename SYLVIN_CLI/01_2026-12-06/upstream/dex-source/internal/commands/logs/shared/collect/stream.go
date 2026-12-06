package collect

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"dex/internal/core/archive"
)

// StreamStats separa os eventos selecionados dos bytes efetivamente gravados.
type StreamStats struct {
	Events       int64 `json:"events"`
	Bytes        int64 `json:"bytes"`
	UnknownDates int64 `json:"unknown_dates"`
}

type bufferedLogEvent struct {
	payload       bytes.Buffer
	date, endDate time.Time
	dated         bool
	knownLevel    string
}

const maxEventBytes = 8 << 20

var wasLevel = regexp.MustCompile(`^\s*\[[^\]]+\]\s+\S+\s+\S+\s+([A-Z])\s+`)
var standardLevel = regexp.MustCompile(`(?i)\b(TRACE|DEBUG|INFO|WARN|WARNING|ERROR|FATAL)\b`)

// CopyEvents lê eventos multiline de forma incremental. Eventos sem data segura
// permanecem elegíveis para não perder registros por causa do formato do logger.
// Limita cada evento a 8 MiB; falha em vez de produzir um registro incompleto.
func CopyEvents(ctx context.Context, reader io.Reader, writer io.Writer, filter EventFilter) (StreamStats, error) {
	var stats StreamStats

	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), maxEventBytes)

	var event bufferedLogEvent

	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return stats, err
		}

		if err := event.appendLine(scanner.Bytes(), writer, filter, &stats); err != nil {
			return stats, err
		}
	}

	if err := scanner.Err(); err != nil {
		return stats, fmt.Errorf("falha ao ler evento (linha superior a 8 MiB): %w", err)
	}

	if err := event.flush(writer, filter, &stats); err != nil {
		return stats, err
	}

	return stats, ctx.Err()
}

// OpenLogStream descompacta gzip em fluxo apenas no modo eventos.
func OpenLogStream(file string, input io.Reader) (io.Reader, io.Closer, error) {
	return archive.OpenMaybeGZIP(file, input)
}

func (event *bufferedLogEvent) appendLine(line []byte, writer io.Writer, filter EventFilter, stats *StreamStats) error {
	t, end, found := EventDateRange(line, filter.Location)

	boundary := found || BeginsWithUnknownDate(line)
	if boundary && event.payload.Len() != 0 {
		if err := event.flush(writer, filter, stats); err != nil {
			return err
		}

		event.payload.Reset()
	}

	if boundary {
		event.date, event.endDate, event.dated = t, end, found
		event.knownLevel = eventLevel(line)
	} else if event.payload.Len() == 0 {
		event.date, event.endDate, event.dated = time.Time{}, time.Time{}, false
		event.knownLevel = eventLevel(line)
	}

	if event.payload.Len()+len(line)+1 > maxEventBytes {
		return errors.New("evento excede 8 MiB; refine a coleta ou use --mode files")
	}

	event.payload.Write(line)
	event.payload.WriteByte('\n')

	return nil
}

func (event *bufferedLogEvent) flush(writer io.Writer, filter EventFilter, stats *StreamStats) error {
	if event.payload.Len() == 0 {
		return nil
	}

	if event.dated && (event.endDate.Before(filter.Period.From) || event.date.After(filter.Period.Until)) {
		return nil
	}

	payload := event.payload.Bytes()
	if filter.Search != "" && !bytes.Contains(bytes.ToLower(payload), bytes.ToLower([]byte(filter.Search))) {
		return nil
	}

	if filter.Level != "" && event.knownLevel != filter.Level {
		return nil
	}

	n, err := writer.Write(payload)
	stats.Bytes += int64(n)

	if err != nil {
		return err
	}

	if n != len(payload) {
		return io.ErrShortWrite
	}

	stats.Events++
	if !event.dated {
		stats.UnknownDates++
	}

	return nil
}

func eventLevel(line []byte) string {
	if match := wasLevel.FindSubmatch(line); len(match) > 1 {
		switch string(match[1]) {
		case "E", "F":
			return "error"
		case "W":
			return "warn"
		case "I", "A":
			return "info"
		case "D":
			return "debug"
		}
	}

	if match := standardLevel.FindSubmatch(line); len(match) > 1 {
		switch strings.ToLower(string(match[1])) {
		case "fatal", "error":
			return "error"
		case "warning", "warn":
			return "warn"
		default:
			return strings.ToLower(string(match[1]))
		}
	}

	return ""
}
