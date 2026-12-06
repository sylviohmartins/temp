package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	terminal "dex/internal/core/output"
	"dex/internal/tools/lintreport"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("lintreport", flag.ContinueOnError)
	flags.SetOutput(stderr)
	profile := flags.String("profile", "", "Resultado JSON nativo do lint")
	output := flags.String("output-dir", "", "Diretório dos relatórios")
	expected := flags.String("expect", "", "Estado esperado: clean ou violations")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}

		return 2
	}

	if *profile == "" || *output == "" || flags.NArg() != 0 {
		return terminal.ExitDiagnostic(stderr, 2, fmt.Sprintln("Uso: lintreport -profile lint.json -output-dir reports/quality/lint"))
	}

	if err := lintreport.Generate(lintreport.Options{Profile: *profile, OutputDir: *output, Expected: *expected}); err != nil {
		return terminal.ExitDiagnostic(stderr, 1, fmt.Sprintln("lintreport:", err))
	}

	return 0
}
