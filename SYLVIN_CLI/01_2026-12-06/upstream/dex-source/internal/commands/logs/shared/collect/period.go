package collect

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
)

// edgeBytes limita a transferência total a 64 KiB por arquivo verificado.
const edgeBytes int64 = 32 * 1024

// ProbePeriodForProtocol centraliza a política de inspeção de conteúdo
// durante a descoberta. FTP e FTPS permanecem apenas em metadados; SSH e
// SFTP podem inspecionar trechos limitados, sem baixar arquivos inteiros.
func ProbePeriodForProtocol(ctx context.Context, client remote.Client, item remote.Entry,
	protocol string, period contract.Period, location *time.Location,
) (bool, error) {
	if protocol != "ssh" && protocol != "sftp" {
		return true, nil
	}

	return ProbePeriod(ctx, client, item, period, location)
}

// ProbePeriod utiliza trechos pequenos do começo e do fim de um log remoto.
// Sem duas datas confiáveis, preserva o arquivo como possível correspondência.
// Para um relatório FFDC .txt, uma única data de incidente é suficiente.
func ProbePeriod(ctx context.Context, client remote.Client, item remote.Entry, period contract.Period, location *time.Location) (bool, error) {
	if item.Directory || item.Link || item.Size <= 0 {
		return true, nil
	}

	// Trechos de gzip não contêm linhas de texto legíveis isoladamente.
	// Sem descompactação integral, o intervalo permanece indeterminado.
	if strings.HasSuffix(strings.ToLower(item.Path), ".gz") {
		return true, nil
	}

	if err := ctx.Err(); err != nil {
		return false, err
	}

	// O resumo FFDC não é uma sequência cronológica: as linhas mostram
	// incidentes agrupados. Inspecionar integralmente apenas os resumos
	// pequenos; quando não couber no orçamento, manter o candidato.
	if isSummaryFFDC(item.Path) && item.Size > edgeBytes {
		return true, nil
	}

	firstBytes := min(item.Size, edgeBytes)

	start, err := readRemoteEdge(ctx, client, item.Path, 0, firstBytes)
	if err != nil {
		return false, err
	}

	// Logs de aplicações e JVMs podem misturar ordens de data.
	// Sem evidência inequívoca, não descartar arquivos relevantes.
	isFFDC := strings.Contains(strings.ToLower(item.Path), "/ffdc/")

	first, headLast, headUncertain := extractEdgeDatesWithPolicy(start, false, isFFDC, location)
	if isSummaryFFDC(item.Path) {
		// Índices FFDC usam convenção de data conhecida. Portanto,
		// extractEdgeDatesWithPolicy não marca headUncertain nesse caso;
		// o próprio resumo define o intervalo pelos seus incidentes.
		minimum, maximum := summaryFFDCDateRange(start)
		return periodMatches(minimum, maximum, item.Path, period), nil
	}

	if item.Size <= firstBytes {
		if headUncertain {
			return true, nil
		}

		return periodMatches(first, headLast, item.Path, period), nil
	}

	return probeTailPeriod(ctx, client, item, period, location, firstBytes, first, headUncertain, isFFDC)
}

func probeTailPeriod(ctx context.Context, client remote.Client, item remote.Entry, period contract.Period, location *time.Location, firstBytes int64, first time.Time, headUncertain, isFFDC bool) (bool, error) {
	lastOffset := max(firstBytes, item.Size-edgeBytes)

	tail, err := readRemoteEdge(ctx, client, item.Path, lastOffset, item.Size-lastOffset)
	if err != nil {
		return false, err
	}

	_, last, tailUncertain := extractEdgeDatesWithPolicy(tail, lastOffset > 0, isFFDC, location)
	// Uma data ambígua em qualquer ponta impede excluir o candidato,
	// mas não dispensa a segunda leitura em logs grandes: a inspeção
	// mantém o orçamento de até 64 KiB e verifica ambas as extremidades.
	if headUncertain || tailUncertain {
		return true, nil
	}

	if last.IsZero() && isSingleFFDC(item.Path) {
		last = first
	}

	return periodMatches(first, last, item.Path, period), nil
}

func periodMatches(first, last time.Time, filename string, p contract.Period) bool {
	// Ausência de datas, ordem contraditória ou formatos não reconhecidos
	// não constituem evidência suficiente para descartar um arquivo.
	if first.IsZero() {
		return true
	}

	if last.IsZero() {
		if !isSingleFFDC(filename) {
			return true
		}

		last = first
	}

	if last.Before(first) {
		return true
	}

	return !last.Before(p.From) && !first.After(p.Until)
}

// O índice de exceções FFDC não ordena necessariamente a última ocorrência.
func isSummaryFFDC(filename string) bool {
	name := strings.ToLower(path.Base(filename))

	return strings.Contains(strings.ToLower(filename), "/ffdc/") &&
		strings.HasSuffix(name, "_exception.log")
}

func summaryFFDCDateRange(data []byte) (time.Time, time.Time) {
	var earliest, latest time.Time

	for _, match := range wasDate.FindAllStringSubmatch(string(data), -1) {
		eventTime, ok := parseWASDate(match[1], match[2])
		if !ok {
			continue
		}

		if earliest.IsZero() || eventTime.Before(earliest) {
			earliest = eventTime
		}

		if latest.IsZero() || eventTime.After(latest) {
			latest = eventTime
		}
	}

	return earliest, latest
}

func isSingleFFDC(filename string) bool {
	return strings.Contains(strings.ToLower(filename), "/ffdc/") &&
		strings.HasSuffix(strings.ToLower(filename), ".txt")
}

func readRemoteEdge(ctx context.Context, client remote.Client, filename string, offset, count int64) (data []byte, retErr error) {
	if count <= 0 {
		return nil, nil
	}

	reader, err := client.Open(ctx, filename, offset)
	if err != nil {
		return nil, fmt.Errorf("falha ao abrir trecho remoto de %s: %w", path.Base(filename), err)
	}

	defer func() {
		if closeErr := reader.Close(); closeErr != nil {
			retErr = errors.Join(retErr,
				fmt.Errorf("falha ao fechar trecho remoto de %s: %w", path.Base(filename), closeErr))
			data = nil
		}
	}()

	data, err = io.ReadAll(io.LimitReader(reader, count))
	if err != nil {
		return nil, fmt.Errorf("falha ao ler trecho remoto de %s: %w", path.Base(filename), err)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return data, nil
}
