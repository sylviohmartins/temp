package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"dex/internal/core/output"
	"dex/internal/tools/testorder"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("testorder", flag.ContinueOnError)
	flags.SetOutput(stderr)
	fix := flags.Bool("fix", false, "Reorder Go test declarations in place")

	root := flags.String("root", ".", "Go module root")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}

		return 2
	}

	if flags.NArg() != 0 {
		return output.ExitDiagnostic(stderr, 2, fmt.Sprintln("Usage: testorder [-fix] [-root path]"))
	}

	report, err := testorder.Check(*root, *fix)
	if err != nil {
		return output.ExitDiagnostic(stderr, 1, fmt.Sprintln("testorder:", err))
	}

	if *fix {
		if _, err := fmt.Fprintf(stdout, "Organização dos testes: %d arquivos verificados, %d reorganizados.\n",
			report.Files, report.Changed); err != nil {
			return output.ExitDiagnostic(stderr, 1, fmt.Sprintln("testorder:", err))
		}

		return 0
	}

	if len(report.Issues) == 0 {
		if _, err := fmt.Fprintf(stdout, "Organização dos testes: %d arquivos aprovados.\n", report.Files); err != nil {
			return output.ExitDiagnostic(stderr, 1, fmt.Sprintln("testorder:", err))
		}

		return 0
	}

	var body strings.Builder

	fmt.Fprintf(&body, "Organização dos testes: %d declarações fora de ordem (%d arquivos verificados).\n",
		len(report.Issues), report.Files)

	for i, issue := range report.Issues {
		if i >= 30 {
			fmt.Fprintf(&body, "... e mais %d achados.\n", len(report.Issues)-i)
			break
		}

		fmt.Fprintf(&body, "  %s:%d: %s fora do grupo esperado\n",
			issue.File, issue.Line, issue.Name)
	}

	return output.ExitDiagnostic(stderr, 1, body.String())
}
