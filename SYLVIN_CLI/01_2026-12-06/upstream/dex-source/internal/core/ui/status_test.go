package ui

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTimedStageReportsSuccessAfterOperation(t *testing.T) {
	// Cenário: CORE-UI-017 — Não confirma sucesso antes da operação terminar
	// Dado uma etapa temporizada que executa uma ação
	// Quando a ação terminar sem erro
	// Então deve emitir sucesso somente após a execução

	t.Setenv("NO_COLOR", "1")

	var output bytes.Buffer

	called := false

	err := Timed(&output, "Autenticando no servidor", "", false, func() error {
		if output.Len() != 0 {
			t.Fatal("não pode indicar sucesso antes da autenticação")
		}

		called = true

		return nil
	})
	if err != nil || !called || !strings.Contains(output.String(), "✓ Autenticando no servidor") {
		t.Fatalf("etapa concluída deve ser identificada com status e tempo: %v / %q", err, output.String())
	}
}

func TestTimedStageReportsFailureWithoutSuccess(t *testing.T) {
	// Cenário: CORE-UI-018 — Preserva falha em etapa temporizada sem sucesso fictício
	// Dado uma etapa temporizada que retorna erro original
	// Quando o resultado for apresentado
	// Então deve exibir falha e preservar a causa sem marca de sucesso

	t.Setenv("NO_COLOR", "1")

	var output bytes.Buffer

	original := errors.New("falha de autenticação simulada")

	err := Timed(&output, "Autenticando no servidor", "detalhes técnicos", true, func() error { return original })
	if !errors.Is(err, original) || !strings.Contains(output.String(), "✕ Autenticando no servidor") ||
		!strings.Contains(output.String(), original.Error()) ||
		strings.Contains(output.String(), "✓") {
		t.Fatalf("falha deve conservar a causa e não declarar conclusão: %v / %q", err, output.String())
	}
}

func TestWarningShowsExtraCauseOnlyInVerbose(t *testing.T) {
	// Cenário: CORE-UI-019 — Exibe detalhe de aviso apenas em modo verbose
	// Dado um aviso sobre FTP inseguro com orientação adicional
	// Quando a mensagem for renderizada nos dois modos
	// Então deve manter texto curto por padrão e reservar detalhes para verbose

	t.Setenv("NO_COLOR", "1")

	for _, verbose := range []bool{false, true} {
		var output bytes.Buffer
		if err := Warning(&output, "FTP sem TLS", "o comando exige --allow-insecure", verbose); err != nil {
			t.Fatal(err)
		}

		if !strings.Contains(output.String(), "FTP sem TLS") ||
			strings.Contains(output.String(), "--allow-insecure") != verbose {
			t.Fatalf("aviso deve respeitar modo detalhado: %t / %q", verbose, output.String())
		}
	}
}

func TestFailureShowsConciseMessageAndVerboseCause(t *testing.T) {
	// Cenário: CORE-UI-020 — Mantém causa técnica ao resumir mensagem de falha
	// Dado uma falha SSH com causa detalhada
	// Quando a interface renderizar os modos normal e verbose
	// Então deve exibir mensagem concisa no normal e causa técnica no detalhado

	t.Setenv("NO_COLOR", "1")

	for _, verbose := range []bool{false, true} {
		var output bytes.Buffer
		if err := Failure(&output, "Conexão não concluída", "known_hosts: key is unknown", verbose); err != nil {
			t.Fatal(err)
		}

		if !strings.Contains(output.String(), "Conexão não concluída") ||
			strings.Contains(output.String(), "key is unknown") != verbose {
			t.Fatalf("falha deve usar informação curta na saída normal: %t / %q", verbose, output.String())
		}
	}
}

func TestConclusionStylesResultAndDurationIndependently(t *testing.T) {
	// Cenário: Distingue cor da conclusão e duração medida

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

	for _, tc := range []struct {
		partial bool
		label   string
		glyph   string
		color   string
	}{
		{false, "Concluída", DefaultGlyphs.Success, DefaultPalette.Success},
		{true, "Com alertas", DefaultGlyphs.Warning, DefaultPalette.Warning},
	} {
		var out bytes.Buffer

		if err := Conclusion(&out, tc.label, 1250*time.Millisecond, tc.partial); err != nil {
			t.Fatal(err)
		}

		want := "\n  \x1b[" + tc.color + "m" + tc.glyph + " " + tc.label + "\x1b[0m  \x1b[" + DefaultPalette.Muted + "m1.2s\x1b[0m\n"
		if got := out.String(); got != want {
			t.Fatalf("conclusão divergente: %q / %q", got, want)
		}
	}
}

func TestConclusionWithoutColors(t *testing.T) {
	// Cenário: Mantém conclusão e duração em saída sem cores

	t.Setenv("NO_COLOR", "1")

	var out bytes.Buffer

	if err := Conclusion(&out, "Concluída", 12*time.Millisecond, false); err != nil {
		t.Fatal(err)
	}

	if got := out.String(); got != "\n  ✓ Concluída  12ms\n" {
		t.Fatal(got)
	}
}

func TestDurationLabels(t *testing.T) {
	// Cenário: Formata durações com unidades legíveis
	// Cenário: Formata durações com unidades legíveis
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{0, "done"}, {400 * time.Microsecond, "<1ms"},
		{12 * time.Millisecond, "12ms"}, {1200 * time.Millisecond, "1.2s"},
	} {
		if got := Duration(tc.d); got != tc.want {
			t.Errorf("%v: got %q, expected %q", tc.d, got, tc.want)
		}
	}
}
func TestCompletionShowsMutedTimingAndOptionalDetail(t *testing.T) {
	// Cenário: Apresenta duração concisa e detalhes somente no modo verboso
	// Cenário: Apresenta duração concisa e detalhes somente no modo verboso
	var b bytes.Buffer
	if err := Complete(&b, "Configuração validada", 12*time.Millisecond, "detran/gefor/production", false); err != nil {
		t.Fatal(err)
	}

	text := b.String()
	if !strings.Contains(text, "12ms") || strings.Contains(text, "detran/gefor/production") {
		t.Fatalf("unexpected compact stage: %s", text)
	}

	b.Reset()

	if err := Complete(&b, "Configuração validada", 12*time.Millisecond, "detran/gefor/production", true); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(b.String(), "detran/gefor/production") {
		t.Fatalf("verbose detail absent: %s", b.String())
	}
}
