package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	terminal "dex/internal/core/output"
	"dex/internal/tools/testreport"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("testreport", flag.ContinueOnError)
	flags.SetOutput(stderr)
	unit := flags.String("unit", "", "Go test -json input for unit tests")
	integration := flags.String("integration", "", "Go test -json input for integration tests")
	output := flags.String("output", "", "Destination HTML file")
	audit := flags.String("editorial-audit", "", "Optional audit file for titles using Go fallback")

	root := flags.String("root", ".", "Go module root")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}

		return 2
	}

	if *output == "" || (*unit == "" && *integration == "") || flags.NArg() != 0 {
		return terminal.ExitDiagnostic(stderr, 2, fmt.Sprintln("Usage: testreport -unit unit.json [-integration integration.json] -output tests.html [-editorial-audit audit.txt] [-root .]"))
	}

	if err := testreport.GenerateWithEditorialAudit(*root, *unit, *integration, *output, *audit); err != nil {
		return terminal.ExitDiagnostic(stderr, 1, fmt.Sprintln("testreport:", err))
	}

	return 0
}
