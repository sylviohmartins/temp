package inspect

import (
	"bytes"
	"errors"
	"io"
	"math"
	"os"
	"strings"
	"testing"

	"dex/internal/commands/host/shared"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"dex/internal/core/ui"
)

func TestRenderPreservesApprovedLayout(t *testing.T) {
	// Cenário: HOST-OUTPUT-001 — Preserva a composição de inspeção aprovada
	// Dado métricas de exemplo e um processo observado
	// Quando o resultado for apresentado
	// Então os seis campos devem preceder a tabela com as quatro colunas

	t.Setenv("NO_COLOR", "1")

	var out bytes.Buffer

	if err := render(&out, fixture()); err != nil {
		t.Fatal(err)
	}

	want := []string{"Host", "Sistema", "Uptime", "CPU", "Memória", "Armazenamento", "Processos · Top 10 por CPU", "┌", "PID", "Processo", "CPU", "Memória", "2841", "antivirusd", "86,4%", "1,2 GiB", "└"}
	remaining := out.String()

	for _, part := range want {
		index := strings.Index(remaining, part)
		if index < 0 {
			t.Fatalf("campo ausente ou fora de ordem %q: %s", part, out.String())
		}

		remaining = remaining[index+len(part):]
	}

	for _, part := range []string{"Linux · amd64", "12 dias", "18% · 8 núcleos · amostra de 1 s", "5,8 GiB disponíveis / 16 GiB", "72 GiB livres / 100 GiB · /"} {
		if !strings.Contains(out.String(), part) {
			t.Errorf("valor ausente: %q / %s", part, out.String())
		}
	}
}

func TestRenderPreservesUnavailableAndZero(t *testing.T) {
	// Cenário: HOST-OUTPUT-002 — Distingue ausência e valores zero
	// Dado métricas parciais, memória zero e processos indisponíveis
	// Quando o resultado for apresentado
	// Então dados ausentes devem ser identificados sem transformar zero em ausência

	result := shared.Inspection{
		Memory:   shared.Capacity{AvailableBytes: shared.Observed(uint64(0))},
		Failures: []shared.Failure{{Section: "cpu", Message: "Amostragem de CPU indisponível"}},
	}

	var out bytes.Buffer

	if err := render(&out, result); err != nil {
		t.Fatal(err)
	}

	for _, value := range []string{"Indisponível", "0 B disponíveis / Indisponível", "Amostragem de CPU indisponível"} {
		if !strings.Contains(out.String(), value) {
			t.Errorf("valor ausente: %q / %s", value, out.String())
		}
	}
}

func TestRenderReportsObservedEmptyProcesses(t *testing.T) {
	// Cenário: HOST-OUTPUT-003 — Distingue lista vazia de coleta indisponível
	// Dado uma lista observada sem processos mensuráveis
	// Quando o resultado for apresentado
	// Então deve informar ausência de processos com amostragem

	result := fixture()
	result.Processes = shared.Observed([]shared.Process{})

	var out bytes.Buffer

	if err := render(&out, result); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), "Nenhum processo com amostragem disponível") {
		t.Fatal(out.String())
	}
}

func TestRenderUsesMutedProcessHeading(t *testing.T) {
	// Cenário: Distingue o título da tabela dos dados da inspeção

	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	device, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := device.Close(); err != nil {
			t.Error(err)
		}
	}()

	original := os.Stdout
	os.Stdout = device

	t.Cleanup(func() { os.Stdout = original })

	var out bytes.Buffer

	if err := render(&out, fixture()); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), "\x1b["+ui.DefaultPalette.Muted+"mProcessos · Top 10 por CPU\x1b[0m") {
		t.Fatalf("título sem a cor secundária: %q", out.String())
	}
}

func TestUptimeAndByteLabels(t *testing.T) {
	// Cenário: Formata durações e capacidades sem perder valores

	for _, tc := range []struct {
		seconds uint64
		want    string
	}{
		{0, "0 s"}, {59, "59 s"}, {60, "1 min"}, {3600, "1 hora"}, {7200, "2 horas"}, {86400, "1 dia"},
	} {
		if got := uptimeLabel(shared.Observed(tc.seconds)); got != tc.want {
			t.Errorf("uptime %d: %q, esperado %q", tc.seconds, got, tc.want)
		}
	}

	if got := bytesLabel(shared.Observed(uint64(math.MaxUint64))); got != "18446744073709551615 B" {
		t.Fatalf("bytes observados não preservados: %q", got)
	}

	if got := storageLabel(shared.Observed([]shared.Filesystem{})); got != unavailable {
		t.Fatalf("armazenamento sem registros: %q", got)
	}
}

func TestRenderPropagatesEarlyTableWriteFailure(t *testing.T) {
	// Cenário: Interrompe renderização quando a tabela precisa emitir uma seção antes do flush final

	result := fixture()
	result.Identity.Hostname = shared.Observed("local\fsecao")
	writer := &terminalfixture.RejectedOutput{Fragment: "Host"}

	err := render(writer, result)
	if !errors.Is(err, io.ErrClosedPipe) || !writer.Failed || writer.AfterFailure != 0 {
		t.Fatalf("falha de escrita da seção não preservada: %v", err)
	}
}

func fixture() shared.Inspection {
	const gib = uint64(1 << 30)

	return shared.Inspection{
		Target:        shared.LocalTarget,
		Identity:      shared.Identity{Hostname: shared.Observed("local"), OS: shared.Observed("Linux"), Architecture: shared.Observed("amd64")},
		UptimeSeconds: shared.Observed(uint64(12 * 86400)),
		CPU:           shared.CPU{LogicalCount: shared.Observed(8), UsagePercent: shared.Observed(18.0)},
		Memory:        shared.Capacity{TotalBytes: shared.Observed(16 * gib), AvailableBytes: shared.Observed(58 * gib / 10)},
		Storage:       shared.Observed([]shared.Filesystem{{MountPoint: "/", Capacity: shared.Capacity{TotalBytes: shared.Observed(100 * gib), AvailableBytes: shared.Observed(72 * gib)}}}),
		Processes:     shared.Observed([]shared.Process{{PID: 2841, Name: "antivirusd", CPUPercent: shared.Observed(86.4), MemoryBytes: shared.Observed(12 * gib / 10)}}),
	}
}
