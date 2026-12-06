package service

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode"

	"dex/internal/commands/host/shared"
)

type cpuSample struct {
	total uint64
	idle  uint64
	count int
}

type processSample struct {
	pid    int
	name   string
	ticks  uint64
	start  uint64
	memory shared.Reading[uint64]
}

var errMetric = errors.New("métrica ausente ou inválida")

func parseCPU(data []byte) (cpuSample, error) {
	var sample cpuSample

	lines := strings.Split(string(data), "\n")

	fields := strings.Fields(lines[0])
	if len(fields) < 9 || fields[0] != "cpu" {
		return sample, errMetric
	}

	// Os primeiros oito contadores incluem guest em user/nice.
	// Não somar guest novamente. Idle e iowait representam tempo não ocupado.
	for i, field := range fields[1:9] {
		value, err := strconv.ParseUint(field, 10, 64)
		if err != nil || math.MaxUint64-sample.total < value {
			return cpuSample{}, errMetric
		}

		sample.total += value
		if i == 3 || i == 4 {
			sample.idle += value
		}
	}

	sample.count = countLogicalCPUs(lines[1:])

	if sample.count == 0 {
		return cpuSample{}, errMetric
	}

	return sample, nil
}

func cpuUsage(before, after cpuSample) (float64, bool) {
	if before.count != after.count || after.total <= before.total || after.idle < before.idle {
		return 0, false
	}

	total := after.total - before.total

	idle := after.idle - before.idle
	if idle > total {
		return 0, false
	}

	return 100 * float64(total-idle) / float64(total), true
}

func parseUptime(data []byte) (uint64, error) {
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0, errMetric
	}

	value, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || math.IsNaN(value) || value < 0 || value >= float64(math.MaxUint64) {
		return 0, errMetric
	}

	return uint64(value), nil
}

func parseMemory(data []byte) shared.Capacity {
	capacity := shared.Capacity{
		TotalBytes:     shared.Unavailable[uint64](),
		AvailableBytes: shared.Unavailable[uint64](),
	}

	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[2] != "kB" {
			continue
		}

		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil || value > math.MaxUint64/1024 {
			continue
		}

		switch fields[0] {
		case "MemTotal:":
			capacity.TotalBytes = shared.Observed(value * 1024)
		case "MemAvailable:":
			capacity.AvailableBytes = shared.Observed(value * 1024)
		}
	}

	total, totalKnown := capacity.TotalBytes.Value()

	available, availableKnown := capacity.AvailableBytes.Value()
	if totalKnown && availableKnown && available > total {
		capacity.AvailableBytes = shared.Unavailable[uint64]()
	}

	return capacity
}

func parseProcess(pid int, data []byte, pageSize uint64) (processSample, error) {
	line := string(data)
	begin := strings.IndexByte(line, '(')

	end := strings.LastIndexByte(line, ')')
	if begin < 0 || end <= begin || strings.TrimSpace(line[:begin]) != strconv.Itoa(pid) {
		return processSample{}, errMetric
	}

	// comm pode conter espaços e parênteses. Os índices abaixo começam no campo 3.
	fields := strings.Fields(line[end+1:])
	if len(fields) < 22 {
		return processSample{}, errMetric
	}

	user, userErr := strconv.ParseUint(fields[11], 10, 64)
	system, systemErr := strconv.ParseUint(fields[12], 10, 64)

	start, startErr := strconv.ParseUint(fields[19], 10, 64)
	if userErr != nil || systemErr != nil || startErr != nil || math.MaxUint64-user < system {
		return processSample{}, errMetric
	}

	memory := shared.Unavailable[uint64]()

	pages, err := strconv.ParseUint(fields[21], 10, 64)
	if err == nil && pageSize > 0 && pages <= math.MaxUint64/pageSize {
		memory = shared.Observed(pages * pageSize)
	}

	name := safeName(line[begin+1 : end])

	return processSample{pid: pid, name: name, ticks: user + system, start: start, memory: memory}, nil
}

func safeName(value string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) {
			return ' '
		}

		return r
	}, value))
}

func countLogicalCPUs(lines []string) int {
	count := 0

	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 || !strings.HasPrefix(fields[0], "cpu") {
			continue
		}

		if _, err := strconv.ParseUint(strings.TrimPrefix(fields[0], "cpu"), 10, 32); err == nil {
			count++
		}
	}

	return count
}
