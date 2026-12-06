package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	terminal "dex/internal/core/output"
	"dex/internal/tools/mutationreport"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("mutationreport", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "Raiz das fontes analisadas")
	profile := flags.String("profile", "", "Resultado JSON do Gremlins")
	metadata := flags.String("metadata", "", "Metadados da execução")
	output := flags.String("output", "", "Destino do HTML")
	scope := flags.String("scope", "", "Escopo: full, changed ou path")

	verified := flags.Bool("verified-sources", false, "Identidade já validada pela automação")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}

		return 2
	}

	if (*profile == "" && *metadata == "") || *output == "" || flags.NArg() != 0 ||
		(*scope != "full" && *scope != "changed" && *scope != "path") {
		return terminal.ExitDiagnostic(stderr, 2, fmt.Sprintln("Uso: mutationreport -profile gremlins.json -scope full|changed|path -output mutation.html"))
	}

	if err := mutationreport.Generate(mutationreport.Options{
		Root: *root, Profile: *profile, Output: *output, Scope: *scope, Metadata: *metadata, VerifiedSources: *verified,
	}); err != nil {
		return terminal.ExitDiagnostic(stderr, 1, fmt.Sprintln("mutationreport:", err))
	}

	return 0
}
