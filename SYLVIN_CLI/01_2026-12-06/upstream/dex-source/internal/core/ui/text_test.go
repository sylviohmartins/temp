package ui

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestHeaderRendersOptionalDescription(t *testing.T) {
	// Cenário: Exibe título e descrição opcional sem alterar os espaçamentos
	t.Setenv("NO_COLOR", "1")

	for _, tc := range []struct {
		name, description, want string
	}{
		// Cenário: Exibe cabeçalho com descrição
		{"with_description", "Consulta somente leitura", DefaultGlyphs.Brand + " Listando logs\n  Consulta somente leitura\n\n"},
		// Cenário: Exibe cabeçalho sem descrição
		{"without_description", "", DefaultGlyphs.Brand + " Listando logs\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			if err := Header(&output, "Listando logs", tc.description); err != nil {
				t.Fatal(err)
			}

			if got := output.String(); got != tc.want {
				t.Fatalf("cabeçalho divergente: obtido %q, esperado %q", got, tc.want)
			}
		})
	}
}

func TestSuccessAndHintRenderReadableFeedback(t *testing.T) {
	// Cenário: Apresenta confirmação e orientação sem espaços excedentes
	t.Setenv("NO_COLOR", "1")

	var output bytes.Buffer
	if err := Success(&output, "Coleta concluída"); err != nil {
		t.Fatal(err)
	}

	if err := Hint(&output, "  Consulte os relatórios  "); err != nil {
		t.Fatal(err)
	}

	want := DefaultGlyphs.Success + " Coleta concluída\n  Consulte os relatórios\n"
	if got := output.String(); got != want {
		t.Fatalf("mensagens divergentes: obtidas %q, esperadas %q", got, want)
	}
}

func TestBrandHeaderUsesNameTaglineAndDynamicVersion(t *testing.T) {
	// Cenário: Exibe marca, descrição e versão dinâmica no cabeçalho
	// Cenário: Exibe marca, descrição e versão dinâmica no cabeçalho
	t.Setenv("NO_COLOR", "1")

	var output bytes.Buffer
	if err := BrandHeader(&output, "Dex CLI", "Developer Experience", "v2.3.4"); err != nil {
		t.Fatal(err)
	}

	got := output.String()

	want := "Dex CLI • Developer Experience v2.3.4\n\n"
	if got != want {
		t.Fatalf("unexpected brand header: got %q, want %q", got, want)
	}

	if strings.Contains(got, "\x1b[") {
		t.Fatal("NO_COLOR should disable ANSI sequences")
	}
}

func TestBrandHeaderDoesNotInventVersion(t *testing.T) {
	// Cenário: Omite a versão do cabeçalho quando não informada
	// Cenário: Omite a versão do cabeçalho quando não informada
	t.Setenv("NO_COLOR", "1")

	var output bytes.Buffer
	if err := BrandHeader(&output, "Dex CLI", "Developer Experience", ""); err != nil {
		t.Fatal(err)
	}

	if output.String() != "Dex CLI • Developer Experience\n\n" {
		t.Fatalf("unexpected header without version: %q", output.String())
	}
}

func TestBrandHeaderUnderlinesFullDexCLIName(t *testing.T) {
	// Cenário: Sublinha a marca Dex CLI por completo quando há cores
	// Cenário: Sublinha a marca Dex CLI por completo quando há cores
	styled := brandLabel("Dex CLI", true)

	expected := "\x1b[4mDex CLI\x1b[24m"
	if styled != expected {
		t.Fatalf("marca com sublinhado inesperada: obtida %q, esperada %q", styled, expected)
	}

	if plainLabel := brandLabel("Dex CLI", false); plainLabel != "Dex CLI" {
		t.Fatalf("marca sem ANSI deve permanecer legível: %q", plainLabel)
	}
}

func TestPaletteEmitsANSIWithoutChangingText(t *testing.T) {
	// Cenário: Aplica cores ANSI preservando o conteúdo textual
	// Cenário: Aplica cores ANSI preservando o conteúdo textual
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	device, err := os.Open(os.DevNull)
	if err != nil {
		t.Skipf("dispositivo de caracteres indisponível: %v", err)
	}

	defer func() {
		if err := device.Close(); err != nil {
			t.Error(err)
		}
	}()

	original := os.Stdout
	os.Stdout = device

	t.Cleanup(func() { os.Stdout = original })

	if !ColorEnabled() {
		t.Skip("ambiente não disponibiliza saída de dispositivo de caracteres")
	}

	got := paint("Operação concluída", "32")
	if got != "\x1b[32mOperação concluída\x1b[0m" {
		t.Fatalf("paleta em TTY deve encapsular texto com escape ANSI completo: %q", got)
	}

	if !strings.Contains(got, "Operação concluída") {
		t.Fatalf("coloração nunca deve remover o conteúdo: %q", got)
	}
}

func TestPaletteOmitsANSIWhenColorsDisabled(t *testing.T) {
	// Cenário: Mantém texto legível sem sequências ANSI quando as cores estão desativadas
	// Cenário: Mantém texto legível sem sequências ANSI quando as cores estão desativadas
	t.Setenv("NO_COLOR", "1")

	got := paint("Relatório JSON", "32")
	if got != "Relatório JSON" {
		t.Fatalf("sem cores, a saída não pode conter escapes: %q", got)
	}
}
