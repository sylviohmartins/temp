package service

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"dex/internal/commands/host/shared"
)

// Stage identifica etapas da inspeção independentes da interface.
type Stage int

type localSource struct {
	files    fs.FS
	hostname func() (string, error)
	uname    func(*syscall.Utsname) error
	statfs   func(string, *syscall.Statfs_t) error
	wait     func(context.Context, time.Duration) error
	pageSize uint64
	report   func(Stage, bool)
}

const (
	StageHost Stage = iota
	StageSystem
	StageResources
)

const (
	// SampleInterval é o intervalo nominal entre as leituras.
	SampleInterval    = time.Second
	inspectionTimeout = 5 * time.Second
	processLimit      = 10
)

// Inspect consulta a máquina Linux atual sem inventário ou credenciais.
func Inspect(ctx context.Context, report func(Stage, bool)) (shared.Inspection, error) {
	ctx, cancel := context.WithTimeout(ctx, inspectionTimeout)
	defer cancel()

	source := localSource{
		files:    os.DirFS("/"),
		hostname: os.Hostname,
		uname:    syscall.Uname,
		statfs:   syscall.Statfs,
		wait:     waitSample,
		pageSize: uint64(os.Getpagesize()),
		report:   report,
	}

	return inspectLocal(ctx, source)
}

func inspectLocal(ctx context.Context, source localSource) (shared.Inspection, error) {
	result := shared.Inspection{Target: shared.LocalTarget}
	if err := ctx.Err(); err != nil {
		return result, err
	}

	inspectIdentity(source, &result)

	inspectSystem(source, &result)

	failuresBefore := len(result.Failures)
	data, err := fs.ReadFile(source.files, "proc/meminfo")

	result.Memory = parseMemory(data)
	if err != nil || result.Memory.TotalBytes.State() != shared.StateObserved || result.Memory.AvailableBytes.State() != shared.StateObserved {
		recordFailure(&result, "memory", "Informações de memória incompletas")
	}

	result.Storage = rootStorage(source.statfs)
	if result.Storage.State() != shared.StateObserved {
		recordFailure(&result, "storage", "Capacidade do sistema de arquivos raiz indisponível")
	}

	if err := ctx.Err(); err != nil {
		return result, err
	}

	result, err = sampleResources(ctx, source, result)
	if err != nil {
		return result, err
	}

	reportStage(source, StageResources, len(result.Failures) == failuresBefore)

	return result, nil
}

func identifySystem(source localSource) (shared.Reading[string], shared.Reading[string]) {
	system := shared.Observed("Linux")
	architecture := shared.Unavailable[string]()

	if data, err := fs.ReadFile(source.files, "etc/os-release"); err == nil {
		if name := distributionName(data); name != "" {
			system = shared.Observed(name)
		}
	}

	var info syscall.Utsname
	if err := source.uname(&info); err == nil {
		raw := make([]byte, 0, len(info.Machine))
		for _, value := range info.Machine {
			if value == 0 {
				break
			}

			raw = append(raw, byte(value))
		}

		if name := safeName(string(raw)); name != "" {
			switch name {
			case "x86_64":
				name = "amd64"
			case "aarch64":
				name = "arm64"
			}

			architecture = shared.Observed(name)
		}
	}

	return system, architecture
}

func distributionName(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		value, ok := strings.CutPrefix(line, "PRETTY_NAME=")
		if !ok {
			continue
		}

		if strings.HasPrefix(value, "\"") {
			decoded, err := strconv.Unquote(value)
			if err != nil {
				return ""
			}

			value = decoded
		} else if strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'") {
			value = strings.Trim(value, "'")
		}

		return safeName(value)
	}

	return ""
}

func rootStorage(statfs func(string, *syscall.Statfs_t) error) shared.Reading[[]shared.Filesystem] {
	var stat syscall.Statfs_t
	if err := statfs("/", &stat); err != nil || stat.Bsize <= 0 {
		return shared.Unavailable[[]shared.Filesystem]()
	}

	size := uint64(stat.Bsize)
	if stat.Blocks > math.MaxUint64/size || stat.Bavail > stat.Blocks {
		return shared.Unavailable[[]shared.Filesystem]()
	}

	return shared.Observed([]shared.Filesystem{{
		MountPoint: "/",
		Capacity: shared.Capacity{
			TotalBytes:     shared.Observed(stat.Blocks * size),
			AvailableBytes: shared.Observed(stat.Bavail * size),
		},
	}})
}

func sampleResources(ctx context.Context, source localSource, result shared.Inspection) (shared.Inspection, error) {
	result.CPU = shared.CPU{LogicalCount: shared.Unavailable[int](), UsagePercent: shared.Unavailable[float64]()}
	result.Processes = shared.Unavailable[[]shared.Process]()

	before, beforeOK := readCPU(source.files)

	initial, initialPartial, initialErr := readProcesses(ctx, source)
	if err := ctx.Err(); err != nil {
		return result, err
	}

	if err := source.wait(ctx, SampleInterval); err != nil {
		return result, err
	}

	final, finalPartial, finalErr := readProcesses(ctx, source)
	after, afterOK := readCPU(source.files)

	if err := ctx.Err(); err != nil {
		return result, err
	}

	if afterOK {
		result.CPU.LogicalCount = shared.Observed(after.count)
	}

	usage, valid := cpuUsage(before, after)
	if beforeOK && afterOK && valid {
		result.CPU.UsagePercent = shared.Observed(usage)
	} else {
		recordFailure(&result, "cpu", "Amostragem de CPU indisponível")
	}

	recordProcessSample(&result, before, after, initial, final, beforeOK && afterOK && valid && initialErr == nil && finalErr == nil, initialPartial || finalPartial)

	return result, nil
}

func readCPU(files fs.FS) (cpuSample, bool) {
	data, err := fs.ReadFile(files, "proc/stat")
	if err != nil {
		return cpuSample{}, false
	}

	sample, err := parseCPU(data)

	return sample, err == nil
}

func readProcesses(ctx context.Context, source localSource) (map[int]processSample, bool, error) {
	entries, err := fs.ReadDir(source.files, "proc")
	if err != nil {
		return nil, false, err
	}

	samples := make(map[int]processSample)
	partial := false

	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}

		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 || !entry.IsDir() {
			continue
		}

		data, err := fs.ReadFile(source.files, "proc/"+entry.Name()+"/stat")
		if err != nil {
			// Um processo pode terminar entre a listagem e a leitura.
			if !errors.Is(err, fs.ErrNotExist) {
				partial = true
			}

			continue
		}

		sample, err := parseProcess(pid, data, source.pageSize)
		if err != nil {
			partial = true
			continue
		}

		samples[pid] = sample
	}

	return samples, partial, nil
}

func rankProcesses(before, after cpuSample, initial, final map[int]processSample) ([]shared.Process, bool) {
	// Percentual equivalente a uma CPU lógica, como nos monitores Linux.
	// PID reutilizado, contador regressivo ou processo novo não têm delta válido.
	result := make([]shared.Process, 0, len(final))
	partial := false
	total := after.total - before.total

	for pid, current := range final {
		previous, ok := initial[pid]
		if !ok || previous.start != current.start {
			// Processos iniciados durante a amostragem não possuem delta.
			continue
		}

		if previous.ticks > current.ticks {
			partial = true
			continue
		}

		delta := current.ticks - previous.ticks
		if delta > total {
			partial = true
			continue
		}

		if current.memory.State() == shared.StateUnavailable {
			partial = true
		}

		result = append(result, shared.Process{
			PID: pid, Name: current.name,
			CPUPercent:  shared.Observed(100 * float64(delta) * float64(after.count) / float64(total)),
			MemoryBytes: current.memory,
		})
	}

	sort.Slice(result, func(i, j int) bool {
		left, _ := result[i].CPUPercent.Value()

		right, _ := result[j].CPUPercent.Value()
		if left == right {
			return result[i].PID < result[j].PID
		}

		return left > right
	})

	if len(result) > processLimit {
		result = result[:processLimit]
	}

	return result, partial
}

func reportStage(source localSource, stage Stage, success bool) {
	if source.report != nil {
		source.report(stage, success)
	}
}

func recordFailure(result *shared.Inspection, section, message string) {
	result.Failures = append(result.Failures, shared.Failure{Section: section, Message: message})
}

func waitSample(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}

func inspectIdentity(source localSource, result *shared.Inspection) {
	result.Identity.Hostname = shared.Unavailable[string]()

	if name, err := source.hostname(); err == nil {
		if name = safeName(name); name != "" {
			result.Identity.Hostname = shared.Observed(name)
		}
	}

	hostOK := result.Identity.Hostname.State() == shared.StateObserved
	if !hostOK {
		recordFailure(result, "identity", "Nome da máquina indisponível")
	}

	reportStage(source, StageHost, hostOK)
}

func inspectSystem(source localSource, result *shared.Inspection) {
	result.Identity.OS, result.Identity.Architecture = identifySystem(source)
	if result.Identity.Architecture.State() != shared.StateObserved {
		recordFailure(result, "system", "Arquitetura indisponível")
	}

	result.UptimeSeconds = shared.Unavailable[uint64]()

	if data, err := fs.ReadFile(source.files, "proc/uptime"); err == nil {
		if seconds, err := parseUptime(data); err == nil {
			result.UptimeSeconds = shared.Observed(seconds)
		}
	}

	if result.UptimeSeconds.State() == shared.StateUnavailable {
		recordFailure(result, "uptime", "Tempo de atividade indisponível")
	}

	reportStage(source, StageSystem, result.Identity.Architecture.State() == shared.StateObserved && result.UptimeSeconds.State() == shared.StateObserved)
}

func recordProcessSample(result *shared.Inspection, before, after cpuSample, initial, final map[int]processSample, valid, partialRead bool) {
	if valid {
		processes, partial := rankProcesses(before, after, initial, final)

		result.Processes = shared.Observed(processes)
		if partial || partialRead {
			recordFailure(result, "processes", "Amostragem parcial dos processos acessíveis")
		}
	} else {
		recordFailure(result, "processes", "Amostragem de processos indisponível")
	}
}
