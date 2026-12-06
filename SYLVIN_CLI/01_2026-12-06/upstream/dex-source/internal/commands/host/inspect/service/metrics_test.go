package service

import (
	"strings"
	"testing"

	"dex/internal/commands/host/shared"
)

func TestCPUUsesDeltaWithoutDoubleCountingGuest(t *testing.T) {
	// Cenário: HOST-METRICS-001 — Calcula utilização real de CPU por amostragem
	// Dado dois snapshots dos contadores de CPU
	// Quando os deltas forem calculados
	// Então o percentual deve excluir idle e iowait sem somar guest novamente

	before, err := parseCPU([]byte("cpu 10 0 10 70 10 0 0 0 5 0\ncpu0 10\ncpu1 20\nintr 42\n"))
	if err != nil {
		t.Fatal(err)
	}

	after, err := parseCPU([]byte("cpu 30 0 30 110 30 0 0 0 10 0\ncpu0 20\ncpu1 40\n"))
	if err != nil {
		t.Fatal(err)
	}

	usage, ok := cpuUsage(before, after)
	if !ok || usage != 40 || after.count != 2 {
		t.Fatalf("CPU incorreta: %v / %v / %d", usage, ok, after.count)
	}
}

func TestCPURejectsInvalidSamples(t *testing.T) {
	// Cenário: HOST-METRICS-002 — Recusa contadores inválidos ou incompatíveis
	// Dado snapshots incompletos, inválidos ou regressivos
	// Quando uma utilização for solicitada
	// Então não deve ser produzido percentual fictício

	for _, raw := range []string{"", "cpu 1 2", "cpu x 0 0 0 0 0 0 0\ncpu0 1", "cpu 18446744073709551615 1 0 0 0 0 0 0\ncpu0 1", "cpu 1 2 3 4 5 6 7 8"} {
		if _, err := parseCPU([]byte(raw)); err == nil {
			t.Errorf("amostra inválida aceita: %q", raw)
		}
	}

	before := cpuSample{total: 100, idle: 50, count: 2}

	for _, after := range []cpuSample{{100, 50, 2}, {99, 50, 2}, {120, 49, 2}, {120, 80, 2}, {120, 60, 3}} {
		if _, ok := cpuUsage(before, after); ok {
			t.Errorf("delta inválido aceito: %+v", after)
		}
	}
}

func TestMemoryPreservesObservedValues(t *testing.T) {
	// Cenário: HOST-METRICS-003 — Preserva memória observada sem inferir disponibilidade
	// Dado contadores de memória válidos e incompletos
	// Quando o contrato for preenchido
	// Então bytes e ausência de informação devem permanecer distintos

	for _, tc := range []struct {
		data      string
		total     uint64
		available uint64
		known     bool
	}{
		{"MemTotal: 1024 kB\nMemAvailable: 256 kB\n", 1048576, 262144, true},
		{"MemTotal: 1024 kB\nMemAvailable: 0 kB\n", 1048576, 0, true},
		{"MemTotal: 1024 kB\nMemFree: 256 kB\n", 1048576, 0, false},
		{"MemTotal: 1024 kB\nMemAvailable: 2048 kB\n", 1048576, 0, false},
		{"MemTotal: 1024 kB\nMemAvailable: 18446744073709551615 kB\n", 1048576, 0, false},
	} {
		value := parseMemory([]byte(tc.data))
		total, totalOK := value.TotalBytes.Value()
		available, availableOK := value.AvailableBytes.Value()

		if !totalOK || total != tc.total || available != tc.available || availableOK != tc.known {
			t.Errorf("memória incorreta: %q / %+v", tc.data, value)
		}
	}

	if parseMemory(nil).TotalBytes.State() != shared.StateUnavailable {
		t.Fatal("memória ausente deve ser indisponível")
	}
}

func TestUptimeRejectsInvalidValues(t *testing.T) {
	// Cenário: HOST-METRICS-004 — Preserva o uptime observado
	// Dado tempos de atividade válidos e inválidos
	// Quando o valor for convertido para segundos
	// Então deve preservar segundos inteiros sem aceitar números não representáveis

	seconds, err := parseUptime([]byte("123.75 998.2"))
	if err != nil || seconds != 123 {
		t.Fatalf("uptime incorreto: %d / %v", seconds, err)
	}

	for _, raw := range []string{"", "NaN", "Inf", "-1", "18446744073709551616", "bad"} {
		if _, err := parseUptime([]byte(raw)); err == nil {
			t.Errorf("uptime inválido aceito: %q", raw)
		}
	}
}

func TestProcessStatPreservesIdentityAndRSS(t *testing.T) {
	// Cenário: HOST-METRICS-005 — Interpreta processos sem consultar seus argumentos
	// Dado um registro stat com espaços, parênteses e caracteres de controle no nome
	// Quando os contadores forem interpretados
	// Então PID, nome seguro, CPU, início e memória residente devem ser preservados

	value, err := parseProcess(42, processStat("42", "a (worker)\x1b", "10", "5", "100", "2"), 4096)
	if err != nil {
		t.Fatal(err)
	}

	memory, ok := value.memory.Value()
	if value.pid != 42 || value.name != "a (worker)" || value.ticks != 15 || value.start != 100 || !ok || memory != 8192 {
		t.Fatalf("processo incorreto: %+v", value)
	}
}

func TestProcessStatRejectsMalformedCounters(t *testing.T) {
	// Cenário: HOST-METRICS-006 — Diferencia processo inválido e memória indisponível
	// Dado registros inconsistentes ou contadores inválidos
	// Quando os dados forem interpretados
	// Então a identidade inválida deve ser rejeitada e RSS ausente identificado

	for _, raw := range [][]byte{
		[]byte("no parentheses"),
		[]byte("42 (worker) R"),
		processStat("43", "worker", "1", "1", "1", "1"),
		processStat("42", "worker", "bad", "1", "1", "1"),
		processStat("42", "worker", "1", "bad", "1", "1"),
		processStat("42", "worker", "1", "1", "bad", "1"),
		processStat("42", "worker", "18446744073709551615", "1", "1", "1"),
	} {
		if _, err := parseProcess(42, raw, 4096); err == nil {
			t.Errorf("processo inválido aceito: %s", raw)
		}
	}

	for _, rss := range []string{"-1", "18446744073709551615", "bad"} {
		value, err := parseProcess(42, processStat("42", "worker", "1", "1", "1", rss), 4096)
		if err != nil || value.memory.State() != shared.StateUnavailable {
			t.Fatalf("RSS inválido não foi isolado: %q / %+v / %v", rss, value, err)
		}
	}
}

func processStat(pid, name, user, system, start, rss string) []byte {
	fields := make([]string, 22)
	for i := range fields {
		fields[i] = "0"
	}

	fields[0] = "R"
	fields[11] = user
	fields[12] = system
	fields[19] = start
	fields[21] = rss

	return []byte(pid + " (" + name + ") " + strings.Join(fields, " ") + "\n")
}
