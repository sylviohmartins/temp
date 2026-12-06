package service

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"strconv"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"dex/internal/commands/host/shared"
)

type restrictedProcessFS struct {
	fs.FS
}

type cancelReadFS struct {
	fs.FS
	cancel context.CancelFunc
}

func TestInspectLocalCollectsAndRanksObservedMetrics(t *testing.T) {
	// Cenário: HOST-INSPECT-001 — Consulta recursos e limita processos por CPU
	// Dado snapshots Linux controlados com doze processos
	// Quando a inspeção local for executada
	// Então deve retornar medições observadas e os dez processos de maior CPU

	files := sampleFiles()

	for pid := 1; pid <= 12; pid++ {
		id := strconv.Itoa(pid)
		files["proc/"+id+"/stat"] = &fstest.MapFile{Data: processStat(id, "worker "+id, "10", "0", "5", "2")}
	}

	source := sampleSource(files)
	source.wait = func(_ context.Context, duration time.Duration) error {
		if duration != SampleInterval {
			t.Fatalf("intervalo inesperado: %v", duration)
		}

		files["proc/stat"].Data = []byte("cpu 30 0 30 110 30 0 0 0\ncpu0 20\ncpu1 40\n")

		for pid := 1; pid <= 12; pid++ {
			id := strconv.Itoa(pid)
			files["proc/"+id+"/stat"].Data = processStat(id, "worker "+id, strconv.Itoa(10+pid), "0", "5", "2")
		}

		return nil
	}

	result, err := inspectLocal(context.Background(), source)
	if err != nil || len(result.Failures) != 0 {
		t.Fatalf("inspeção incorreta: %v / %+v", err, result.Failures)
	}

	assertObservedMetrics(t, result)

	disk, diskOK := result.Storage.Value()
	processes, processOK := result.Processes.Value()

	assertObservedResources(t, disk, diskOK, processes, processOK)
}

func TestInspectLocalPreservesPartialReadings(t *testing.T) {
	// Cenário: HOST-INSPECT-002 — Mantém informações válidas quando a coleta falha
	// Dado fontes ausentes e falhas de acesso ao armazenamento
	// Quando a inspeção for realizada
	// Então deve retornar dados válidos e identificar as seções indisponíveis

	source := sampleSource(fstest.MapFS{"proc/meminfo": &fstest.MapFile{Data: []byte("MemTotal: 1024 kB\n")}})
	source.hostname = func() (string, error) { return "", errors.New("hostname") }
	source.uname = func(*syscall.Utsname) error { return errors.New("uname") }
	source.statfs = func(string, *syscall.Statfs_t) error { return errors.New("statfs") }

	result, err := inspectLocal(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}

	total, ok := result.Memory.TotalBytes.Value()
	if !ok || total != 1048576 || result.Memory.AvailableBytes.State() != shared.StateUnavailable || len(result.Failures) != 7 {
		t.Fatalf("resultado parcial incorreto: %+v", result)
	}

	if result.CPU.UsagePercent.State() != shared.StateUnavailable || result.Processes.State() != shared.StateUnavailable || result.Storage.State() != shared.StateUnavailable {
		t.Fatal("uma métrica ausente não deve se tornar uma observação")
	}
}

func TestInspectLocalPreservesCancellation(t *testing.T) {
	// Cenário: HOST-INSPECT-003 — Interrompe a coleta mediante cancelamento
	// Dado um contexto cancelado ou cancelado durante a amostragem
	// Quando a inspeção for solicitada
	// Então deve preservar a causa e não anunciar conclusão da operação

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := inspectLocal(ctx, sampleSource(sampleFiles())); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento inicial não preservado: %v", err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()

	source := sampleSource(sampleFiles())
	source.wait = func(ctx context.Context, _ time.Duration) error {
		cancel()
		return ctx.Err()
	}

	if _, err := inspectLocal(ctx, source); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento da amostragem não preservado: %v", err)
	}
}

func TestRankProcessesDiscardsUnmeasurableIdentities(t *testing.T) {
	// Cenário: HOST-INSPECT-004 — Recusa deltas de PID reutilizado e ordena empates
	// Dado processos novos, reutilizados, regressivos e com consumo idêntico
	// Quando os deltas forem classificados
	// Então somente medições válidas devem ser ordenadas e a parcialidade indicada

	initial := map[int]processSample{
		1: {ticks: 10, start: 1},
		2: {ticks: 10, start: 1},
		3: {ticks: 10, start: 1},
		4: {ticks: 10, start: 1},
		5: {ticks: 10, start: 1},
	}
	final := map[int]processSample{
		1: {ticks: 20, start: 1, memory: shared.Observed(uint64(0))},
		2: {ticks: 20, start: 1, memory: shared.Unavailable[uint64]()},
		3: {ticks: 100, start: 2},
		4: {ticks: 9, start: 1},
		5: {ticks: 120, start: 1},
		6: {ticks: 10, start: 1},
	}

	result, partial := rankProcesses(cpuSample{total: 100}, cpuSample{total: 200, count: 2}, initial, final)
	if !partial || len(result) != 2 || result[0].PID != 1 || result[1].PID != 2 {
		t.Fatalf("classificação incorreta: %+v / %v", result, partial)
	}
}

func TestInspectReadsRealLinuxWithoutInventory(t *testing.T) {
	// Cenário: HOST-INSPECT-005 — Executa leitura Linux sem inventário
	// Dado a máquina atual e um inventário explicitamente inválido
	// Quando os recursos locais forem consultados
	// Então o resultado deve identificar a própria máquina e o sistema Linux

	t.Setenv("DEX_CONFIG", t.TempDir()+"/invalid.yaml")

	result, err := Inspect(context.Background(), nil)
	if err != nil || result.Target != shared.LocalTarget || result.Identity.OS.State() != shared.StateObserved {
		t.Fatalf("inspeção local indisponível: %v / %+v", err, result)
	}
}

func TestSystemNamesAndStorageLimits(t *testing.T) {
	// Cenário: Identifica arquitetura e rejeita capacidades inconsistentes

	for _, tc := range []struct{ data, want string }{
		{"NAME=Linux\nPRETTY_NAME='Linux Test'", "Linux Test"},
		{"PRETTY_NAME=\"invalid", ""},
		{"NAME=Linux", ""},
		{"PRETTY_NAME=Linux", "Linux"},
	} {
		if got := distributionName([]byte(tc.data)); got != tc.want {
			t.Errorf("nome de distribuição: %q / %q", got, tc.want)
		}
	}

	source := sampleSource(sampleFiles())
	source.uname = func(info *syscall.Utsname) error {
		info.Machine[0] = 'a'
		info.Machine[1] = 'a'
		info.Machine[2] = 'r'
		info.Machine[3] = 'c'
		info.Machine[4] = 'h'
		info.Machine[5] = '6'
		info.Machine[6] = '4'

		return nil
	}

	_, arch := identifySystem(source)
	if value, ok := arch.Value(); !ok || value != "arm64" {
		t.Fatalf("arquitetura incorreta: %+v", arch)
	}

	for _, tc := range []syscall.Statfs_t{
		{Bsize: 0}, {Bsize: 4096, Blocks: math.MaxUint64}, {Bsize: 4096, Blocks: 1, Bavail: 2},
	} {
		result := rootStorage(func(_ string, stat *syscall.Statfs_t) error {
			*stat = tc
			return nil
		})

		if result.State() != shared.StateUnavailable {
			t.Fatalf("capacidade inválida aceita: %+v", tc)
		}
	}
}

func TestInspectionCancellationAtStageBoundaries(t *testing.T) {
	// Cenário: Preserva cancelamento entre etapas de coleta

	for _, boundary := range []string{"system", "first_read", "second_read", "wait"} {
		t.Run(boundary, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			source := sampleSource(sampleFiles())

			switch boundary {
			case "system":
				source.report = func(stage Stage, _ bool) {
					if stage == StageSystem {
						cancel()
					}
				}
			case "first_read":
				source.files = cancelReadFS{FS: source.files, cancel: cancel}
			case "second_read":
				source.wait = func(context.Context, time.Duration) error {
					cancel()
					return nil
				}
			case "wait":
				source.wait = func(ctx context.Context, _ time.Duration) error {
					cancel()
					return waitSample(ctx, time.Second)
				}
			}

			if _, err := inspectLocal(ctx, source); !errors.Is(err, context.Canceled) {
				t.Fatalf("cancelamento não preservado: %v", err)
			}
		})
	}
}

func TestReadProcessesDistinguishesUnavailableAndDisappeared(t *testing.T) {
	// Cenário: Distingue processos encerrados de registros inválidos

	files := sampleFiles()
	files["proc/1/stat"] = &fstest.MapFile{Data: processStat("1", "worker", "1", "1", "1", "1")}
	files["proc/2/status"] = &fstest.MapFile{}
	files["proc/3/stat"] = &fstest.MapFile{Data: []byte("invalid")}

	source := sampleSource(files)

	samples, partial, err := readProcesses(context.Background(), source)
	if err != nil || !partial || len(samples) != 1 {
		t.Fatalf("leitura parcial incorreta: %+v / %v / %v", samples, partial, err)
	}

	delete(files, "proc/3/stat")

	samples, partial, err = readProcesses(context.Background(), source)

	if err != nil || partial || len(samples) != 1 {
		t.Fatalf("processo encerrado não deve invalidar coleta: %+v / %v / %v", samples, partial, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, _, err := readProcesses(ctx, source); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento não preservado: %v", err)
	}

	source.files = fstest.MapFS{}
	if _, _, err := readProcesses(context.Background(), source); err == nil {
		t.Fatal("diretório proc ausente aceito")
	}
}

func TestInspectionRetainsAccessibleProcessesOnPermissionFailure(t *testing.T) {
	// Cenário: Preserva processos acessíveis diante de restrições de leitura

	files := sampleFiles()
	files["proc/1/stat"] = &fstest.MapFile{Data: processStat("1", "worker", "10", "0", "5", "2")}
	files["proc/2/stat"] = &fstest.MapFile{Data: processStat("2", "private", "10", "0", "5", "2")}

	source := sampleSource(files)
	source.files = restrictedProcessFS{FS: files}
	source.wait = func(context.Context, time.Duration) error {
		files["proc/stat"].Data = []byte("cpu 30 0 30 110 30 0 0 0\ncpu0 20\ncpu1 40\n")
		files["proc/1/stat"].Data = processStat("1", "worker", "20", "0", "5", "2")

		return nil
	}

	result, err := inspectLocal(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}

	processes, ok := result.Processes.Value()
	if !ok || len(processes) != 1 || processes[0].PID != 1 {
		t.Fatalf("processos acessíveis não preservados: %+v", processes)
	}

	if len(result.Failures) != 1 || result.Failures[0].Section != "processes" {
		t.Fatalf("restrição não identificada: %+v", result.Failures)
	}
}

func (s cancelReadFS) Open(name string) (fs.File, error) {
	if name == "proc/stat" {
		s.cancel()
	}

	return s.FS.Open(name)
}

func sampleFiles() fstest.MapFS {
	return fstest.MapFS{
		"proc/stat":      &fstest.MapFile{Data: []byte("cpu 10 0 10 70 10 0 0 0\ncpu0 10\ncpu1 20\n")},
		"proc/uptime":    &fstest.MapFile{Data: []byte("123.9 12.0")},
		"proc/meminfo":   &fstest.MapFile{Data: []byte("MemTotal: 1024 kB\nMemAvailable: 256 kB\n")},
		"etc/os-release": &fstest.MapFile{Data: []byte("PRETTY_NAME=\"Linux Test\"\n")},
	}
}

func sampleSource(files fstest.MapFS) localSource {
	return localSource{
		files:    files,
		hostname: func() (string, error) { return "local", nil },
		uname: func(info *syscall.Utsname) error {
			info.Machine[0] = 'x'
			info.Machine[1] = '8'
			info.Machine[2] = '6'
			info.Machine[3] = '_'
			info.Machine[4] = '6'
			info.Machine[5] = '4'

			return nil
		},
		statfs: func(path string, stat *syscall.Statfs_t) error {
			if path != "/" {
				return errors.New("path")
			}

			stat.Bsize = 4096
			stat.Blocks = 100
			stat.Bavail = 25

			return nil
		},
		wait:     func(context.Context, time.Duration) error { return nil },
		pageSize: 4096,
	}
}

func (s restrictedProcessFS) Open(name string) (fs.File, error) {
	if name == "proc/2/stat" {
		return nil, fs.ErrPermission
	}

	return s.FS.Open(name)
}

func assertObservedMetrics(t *testing.T, result shared.Inspection) {
	t.Helper()

	name, _ := result.Identity.Hostname.Value()
	system, _ := result.Identity.OS.Value()
	arch, _ := result.Identity.Architecture.Value()
	uptime, _ := result.UptimeSeconds.Value()
	count, _ := result.CPU.LogicalCount.Value()
	cpu, _ := result.CPU.UsagePercent.Value()
	total, _ := result.Memory.TotalBytes.Value()
	available, _ := result.Memory.AvailableBytes.Value()

	if result.Target != shared.LocalTarget || name != "local" || system != "Linux Test" || arch != "amd64" || uptime != 123 || count != 2 || cpu != 40 || total != 1048576 || available != 262144 {
		t.Fatalf("métricas incorretas: %+v", result)
	}
}

func assertObservedResources(t *testing.T, disk []shared.Filesystem, diskOK bool, processes []shared.Process, processOK bool) {
	t.Helper()

	if !diskOK || len(disk) != 1 || disk[0].MountPoint != "/" {
		t.Fatalf("armazenamento incorreto: %+v", disk)
	}

	diskTotal, _ := disk[0].Capacity.TotalBytes.Value()
	diskAvailable, _ := disk[0].Capacity.AvailableBytes.Value()

	if diskTotal != 409600 || diskAvailable != 102400 || !processOK || len(processes) != 10 {
		t.Fatalf("capacidade ou processos incorretos: %d / %d / %+v", diskTotal, diskAvailable, processes)
	}

	for i, p := range processes {
		cpu, _ := p.CPUPercent.Value()
		memory, _ := p.MemoryBytes.Value()

		if p.PID != 12-i || cpu != 2*float64(p.PID) || memory != 8192 {
			t.Errorf("ordenação ou métrica incorreta: %+v", p)
		}
	}
}
