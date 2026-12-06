package collect

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

type edgeDateRange struct {
	first, last time.Time
}

var (
	wasDate   = regexp.MustCompile(`(\d{1,2}/\d{1,2}/\d{2,4} \d{2}:\d{2}:\d{2}:\d{3})\s+(BRT|BRST|UTC|GMT)`)
	localDate = regexp.MustCompile(`(\d{4}[-/]\d{2}[-/]\d{2}[ T]\d{2}:\d{2}:\d{2}(?:[.,]\d{1,9})?)(?:\s+|[|])`)
	isoDate   = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:[.,]\d{1,9})?(?:Z|[+-]\d{2}:?\d{2})`)
)

// BeginsWithUnknownDate reconhece fronteiras temporais que não podem ser
// interpretadas com segurança. Assim, eventos de data ambígua não herdam
// a data de outro evento e não são descartados silenciosamente.
func BeginsWithUnknownDate(line []byte) bool {
	prefix := line
	if len(prefix) > 512 {
		prefix = prefix[:512]
	}

	for _, rx := range []*regexp.Regexp{wasDate, localDate, isoDate} {
		pos := rx.FindIndex(prefix)
		if pos != nil && pos[0] <= 96 {
			return true
		}
	}

	return false
}

// EventDateRange considera os dois horários dos índices FFDC quando presentes.
func EventDateRange(line []byte, location *time.Location) (time.Time, time.Time, bool) {
	matches := wasDate.FindAllStringSubmatch(string(line), 3)
	if len(matches) >= 2 {
		start, a := parseWASDate(matches[0][1], matches[0][2])

		end, b := parseWASDate(matches[1][1], matches[1][2])
		if a && b && !end.Before(start) {
			return start, end, true
		}
	}

	t, ok := EventTime(line, location)

	return t, t, ok
}

// EventTime reutiliza os parsers temporais empregados na inspeção do list.
// Apenas timestamps próximos ao início são considerados fronteiras de eventos.
func EventTime(line []byte, location *time.Location) (time.Time, bool) {
	const maxPrefix = 96

	prefix := line
	if len(prefix) > 512 {
		prefix = prefix[:512]
	}

	if pos := wasDate.FindIndex(prefix); pos != nil && pos[0] <= maxPrefix {
		t, _, uncertain := extractEdgeDatesWithPolicy(prefix, false, false, location)
		return t, !uncertain && !t.IsZero()
	}

	if pos := localDate.FindIndex(prefix); pos != nil && pos[0] <= maxPrefix && location != nil {
		t, _, uncertain := extractEdgeDatesWithPolicy(prefix, false, false, location)
		return t, !uncertain && !t.IsZero()
	}

	if pos := isoDate.FindIndex(prefix); pos != nil && pos[0] <= maxPrefix {
		t, _, uncertain := extractEdgeDatesWithPolicy(prefix, false, false, location)
		return t, !uncertain && !t.IsZero()
	}

	return time.Time{}, false
}

// A análise de datas de eventos é independente da leitura remota; os
// protocolos usam estes parsers depois de obter trechos limitados.
func extractEdgeDates(content []byte, skipPartial bool, location ...*time.Location) (time.Time, time.Time) {
	first, last, _ := extractEdgeDatesWithPolicy(content, skipPartial, true, location...)
	return first, last
}

// extractEdgeDatesWithPolicy admite dia/mês nos incidentes FFDC conhecidos.
// Nos demais logs, datas com dia e mês intercambiáveis tornam o intervalo
// indeterminado e nunca servem para excluir o arquivo.
func extractEdgeDatesWithPolicy(content []byte, skipPartial, knownBrazilian bool,
	location ...*time.Location,
) (time.Time, time.Time, bool) {
	lines := strings.Split(string(content), "\n")
	if skipPartial && len(lines) > 1 {
		lines = lines[1:]
	}

	var dates edgeDateRange

	for _, line := range lines {
		if dates.addWASDates(line, knownBrazilian) {
			return time.Time{}, time.Time{}, true
		}

		if len(location) > 0 && location[0] != nil {
			dates.addLocalDate(line, location[0])
		}

		for _, value := range isoDate.FindAllString(line, -1) {
			t, ok := parseISODate(value)
			if ok {
				dates.add(t)
			}
		}
	}

	return dates.first, dates.last, false
}

func (r *edgeDateRange) add(t time.Time) {
	if r.first.IsZero() {
		r.first = t
	}

	r.last = t
}

func (r *edgeDateRange) addWASDates(line string, knownBrazilian bool) bool {
	for _, match := range wasDate.FindAllStringSubmatch(line, -1) {
		if !knownBrazilian && ambiguousNumericDate(match[1]) {
			return true
		}

		t, ok := parseWASDate(match[1], match[2])
		if ok {
			r.add(t)
		}
	}

	return false
}

func (r *edgeDateRange) addLocalDate(line string, location *time.Location) {
	// Logs de aplicação podem registrar um prefixo antes do horário,
	// como "Non-deferrable Alarm : 3 2026/09/01 06:46:47".
	// Limitar a posição evita interpretar datas de payloads extensos.
	if match := localDate.FindStringSubmatchIndex(line); len(match) >= 4 &&
		match[0] <= 96 {
		if t, ok := parseLocalDate(line[match[2]:match[3]], location); ok {
			r.add(t)
		}
	}
}

// ambiguousNumericDate indica datas para as quais dia/mês e mês/dia
// geram calendários distintos, sem contexto suficiente para escolher.
func ambiguousNumericDate(value string) bool {
	date, _, ok := strings.Cut(value, " ")
	if !ok {
		return false
	}

	parts := strings.Split(date, "/")
	if len(parts) != 3 {
		return false
	}

	a, errA := strconv.Atoi(parts[0])
	b, errB := strconv.Atoi(parts[1])

	return errA == nil && errB == nil && a >= 1 && a <= 12 &&
		b >= 1 && b <= 12 && a != b
}

func parseWASDate(value, zone string) (time.Time, bool) {
	var offset int

	switch zone {
	case "BRT":
		offset = -3 * 3600
	case "BRST":
		offset = -2 * 3600
	case "UTC", "GMT":
		offset = 0
	default:
		return time.Time{}, false
	}

	i := strings.LastIndex(value, ":")
	if i < 0 {
		return time.Time{}, false
	}

	normalized := value[:i] + "." + value[i+1:]
	yearLayout := "06"

	if date := strings.Fields(value); len(date) != 0 {
		if fields := strings.Split(date[0], "/"); len(fields) == 3 && len(fields[2]) == 4 {
			yearLayout = "2006"
		}
	}

	// Os arquivos WAS brasileiros usam dia/mês/ano, como 13/11/26.
	// Alguns logs nativos usam mês/dia/ano, como 6/23/26.
	// Prioriza dia/mês quando ambos são possíveis e usa mês/dia
	// somente quando a primeira convenção não é válida.
	for _, dateLayout := range []string{"2/1/", "1/2/"} {
		parsed, err := time.ParseInLocation(dateLayout+yearLayout+" 15:04:05.000",
			normalized, time.FixedZone(zone, offset))
		if err == nil {
			return parsed, true
		}
	}

	return time.Time{}, false
}

func parseLocalDate(value string, location *time.Location) (time.Time, bool) {
	value = strings.Replace(value, "T", " ", 1)
	value = strings.Replace(value, ",", ".", 1)

	var layout string
	if strings.Contains(value[:10], "/") {
		layout = "2006/01/02 15:04:05"
	} else {
		layout = "2006-01-02 15:04:05"
	}

	if strings.Contains(value[10:], ".") {
		layout += ".999999999"
	}

	t, err := time.ParseInLocation(layout, value, location)

	return t, err == nil
}

func parseISODate(value string) (time.Time, bool) {
	value = strings.Replace(value, " ", "T", 1)

	value = strings.Replace(value, ",", ".", 1)
	if len(value) >= 5 {
		suffix := value[len(value)-5:]
		if (suffix[0] == '+' || suffix[0] == '-') && suffix[3] != ':' {
			value = value[:len(value)-5] + suffix[:3] + ":" + suffix[3:]
		}
	}

	t, err := time.Parse(time.RFC3339Nano, value)

	return t, err == nil
}
