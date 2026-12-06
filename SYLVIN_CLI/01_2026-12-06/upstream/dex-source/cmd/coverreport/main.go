package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	terminal "dex/internal/core/output"
	"dex/internal/tools/coverreport"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("coverreport", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "Raiz do módulo Go")
	profile := flags.String("profile", "", "Perfil de cobertura Go")
	output := flags.String("output", "", "Destino do HTML")

	scope := flags.String("scope", "", "Escopo: unit, integration ou combined")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}

		return 2
	}

	if *profile == "" || *output == "" || flags.NArg() != 0 ||
		(*scope != "unit" && *scope != "integration" && *scope != "combined") {
		return terminal.ExitDiagnostic(stderr, 2, fmt.Sprintln("Uso: coverreport -profile coverage.out -scope unit|integration|combined -output coverage.html [-root .]"))
	}

	if err := coverreport.Generate(coverreport.Options{
		Root: *root, Profile: *profile, Output: *output, Scope: coverreport.Scope(*scope),
	}); err != nil {
		return terminal.ExitDiagnostic(stderr, 1, fmt.Sprintln("coverreport:", err))
	}

	return 0
}
