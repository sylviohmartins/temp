package ui

import (
	"errors"
	"fmt"
	"io"
	"time"

	"dex/internal/core/output"
)

// Duration formata durações compactas na cor secundária ao lado das etapas.
func Duration(d time.Duration) string {
	if d <= 0 {
		return "done"
	}

	if d < time.Millisecond {
		return "<1ms"
	}

	if d < time.Second {
		return fmt.Sprintf("%dms", d.Round(time.Millisecond)/time.Millisecond)
	}

	return fmt.Sprintf("%.1fs", d.Seconds())
}

// Complete apresenta o resultado de uma operação concluída.
// Pacotes de domínio e provedores não devem gerar textos de terminal.
func Complete(w io.Writer, label string, elapsed time.Duration, detail string, verbose bool) error {
	printer := output.NewPrinter(w)

	printer.Print(paint(DefaultGlyphs.Success, DefaultPalette.Success) + " " + label)
	printer.Println("  " + paint(Duration(elapsed), DefaultPalette.Muted))

	if verbose && detail != "" {
		printer.Println(paint("  "+DefaultGlyphs.Next+" "+detail, DefaultPalette.Muted))
	}

	return printer.Err()
}

// Conclusion apresenta o resultado e o tempo total após os dados da operação.
func Conclusion(w io.Writer, label string, elapsed time.Duration, partial bool) error {
	glyph, color := DefaultGlyphs.Success, DefaultPalette.Success
	if partial {
		glyph, color = DefaultGlyphs.Warning, DefaultPalette.Warning
	}

	_, err := fmt.Fprintf(w, "\n  %s  %s\n", paint(glyph+" "+label, color), paint(Duration(elapsed), DefaultPalette.Muted))

	return err
}

// Step apresenta etapas que não possuem duração medida.
func Step(w io.Writer, label, detail string, verbose bool) error {
	return Complete(w, label, 0, detail, verbose)
}

func Warning(w io.Writer, label, detail string, verbose bool) error {
	printer := output.NewPrinter(w)

	printer.Println(paint(DefaultGlyphs.Warning, DefaultPalette.Warning) + " " + label)

	if verbose && detail != "" {
		printer.Println(paint("  "+DefaultGlyphs.Next+" "+detail, DefaultPalette.Muted))
	}

	return printer.Err()
}

func Failure(w io.Writer, label, detail string, verbose bool) error {
	printer := output.NewPrinter(w)

	printer.Println(paint(DefaultGlyphs.Failure, DefaultPalette.Error) + " " + label)

	if verbose && detail != "" {
		printer.Println(paint("  "+DefaultGlyphs.Next+" "+detail, DefaultPalette.Muted))
	}

	return printer.Err()
}

// Timed mede a duração real de uma etapa concluída.
func Timed(w io.Writer, label, detail string, verbose bool, action func() error) error {
	start := time.Now()

	if err := action(); err != nil {
		if writeErr := Failure(w, label, err.Error(), verbose); writeErr != nil {
			return errors.Join(err, writeErr)
		}

		return err
	}

	return Complete(w, label, time.Since(start), detail, verbose)
}
