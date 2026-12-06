// Package ui fornece uma apresentação discreta para o terminal.
package ui

import (
	"io"
	"os"
	"strings"

	"dex/internal/core/output"
)

func ColorEnabled() bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}

	st, err := os.Stdout.Stat()

	return err == nil && (st.Mode()&os.ModeCharDevice) != 0
}

// BrandHeader apresenta a identidade da CLI em uma única linha.
// O nome, a descrição e a versão recebem estilos independentes.
func BrandHeader(w io.Writer, name, tagline, version string) error {
	printer := output.NewPrinter(w)
	printer.Print(BrandHeaderText(name, tagline, version))

	return printer.Err()
}

// BrandHeaderText compõe a marca sem depender de um destino de escrita.
func BrandHeaderText(name, tagline, version string) string {
	var body strings.Builder

	body.WriteString(paint(brandLabel(name, ColorEnabled()), DefaultPalette.Brand))

	if tagline != "" {
		body.WriteString(" " + paint("•", DefaultPalette.Highlight))
		body.WriteString(" " + paint(tagline, DefaultPalette.Highlight))
	}

	if version != "" {
		body.WriteString(" " + paint(version, DefaultPalette.Muted))
	}

	body.WriteString("\n\n")

	return body.String()
}

func Header(w io.Writer, title, description string) error {
	printer := output.NewPrinter(w)

	printer.Println(paint(DefaultGlyphs.Brand, DefaultPalette.Accent) + " " + title)

	if description != "" {
		printer.Println(paint("  "+description, DefaultPalette.Muted))
	}

	printer.Println()

	return printer.Err()
}

// Muted aplica a cor secundária usada na ajuda e nos detalhes.
func Muted(s string) string { return paint(s, DefaultPalette.Muted) }

func Success(w io.Writer, value string) error {
	printer := output.NewPrinter(w)

	printer.Println(paint(DefaultGlyphs.Success+" "+value, DefaultPalette.Success))

	return printer.Err()
}

func Hint(w io.Writer, value string) error {
	printer := output.NewPrinter(w)

	printer.Println(paint("  "+strings.TrimSpace(value), DefaultPalette.Muted))

	return printer.Err()
}

func paint(s, code string) string {
	if !ColorEnabled() {
		return s
	}

	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// brandLabel sublinha o nome completo Dex CLI quando houver suporte a ANSI.
func brandLabel(name string, color bool) string {
	if color && name == "Dex CLI" {
		return "\x1b[4m" + name + "\x1b[24m"
	}

	return name
}
