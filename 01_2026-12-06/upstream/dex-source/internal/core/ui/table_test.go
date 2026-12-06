package ui

import (
	"os"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestBorderedTablePreservesAlignmentAndValues(t *testing.T) {
	// Cenário: Apresenta tabela compacta alinhada em largura visual

	t.Setenv("NO_COLOR", "1")

	headers := []string{"PID", "Processo", "CPU", "Memória"}
	rows := [][]string{{"2841", "日本語", "86,4%", "1,2 GiB"}, {"1", "java", "0%", "0 B"}}
	value := BorderedTable(headers, rows)
	lines := strings.Split(value, "\n")

	if !strings.Contains(value, "│  2841  │") || !strings.Contains(value, "│  86,4%  │") {
		t.Fatalf("espaçamento horizontal divergente: %q", value)
	}

	if len(lines) != 6 || !strings.Contains(value, "┌") || !strings.Contains(value, "├") || !strings.Contains(value, "└") || strings.Contains(value, "\x1b[") {
		t.Fatalf("tabela divergente: %q", value)
	}

	for _, line := range lines {
		if !strings.HasPrefix(line, "    ") || lipgloss.Width(line) != lipgloss.Width(lines[0]) {
			t.Fatalf("linha desalinhada: %q / %q", line, lines[0])
		}
	}

	for _, row := range rows {
		for _, cell := range row {
			if !strings.Contains(value, cell) {
				t.Fatalf("valor omitido: %q", cell)
			}
		}
	}
}

func TestBorderedTableUsesMutedHeaderAndBorderPalette(t *testing.T) {
	// Cenário: Aplica cores secundárias ao cabeçalho e às divisórias, preservando os dados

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

	value := BorderedTable([]string{"PID", "Processo"}, [][]string{{"1", "java"}})
	lines := strings.Split(value, "\n")

	if !strings.Contains(lines[0], "\x1b["+DefaultPalette.Border+"m") {
		t.Fatalf("bordas sem a paleta esperada: %q", value)
	}

	if !strings.Contains(lines[1], "\x1b["+DefaultPalette.Muted+"m") || !strings.Contains(lines[1], "PID") || !strings.Contains(lines[1], "Processo") {
		t.Fatalf("cabeçalho sem a paleta esperada: %q", value)
	}

	if strings.Contains(lines[3], "\x1b["+DefaultPalette.Muted+"m") || !strings.Contains(lines[3], "java") {
		t.Fatalf("dados não devem receber o estilo do cabeçalho: %q", value)
	}
}
