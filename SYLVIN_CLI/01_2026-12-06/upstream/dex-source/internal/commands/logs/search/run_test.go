package search

import (
	"context"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
)

type unavailableResultWriter struct {
	err   error
	calls int
}

// Falhas de pipe, disco ou consumidor da saída devem interromper o streaming
// e nunca produzir uma mensagem de pesquisa concluída com sucesso.
func TestSearchPropagatesTextAndJSONWriteErrors(t *testing.T) {
	// Cenário: LOG-SEARCH-014 — Propaga falha de escrita na saída textual ou JSON
	// Dado um consumidor de resultados que falha ao receber uma ocorrência
	// Quando a busca produzir saída textual ou JSON
	// Então deve propagar a causa da falha
	// E deve registrar que a escrita foi realmente tentada
	// Subteste: "json" — Propaga falha de escrita na pesquisa JSON
	// Subteste: "texto" — Propaga falha de escrita na pesquisa textual

	for _, structured := range []bool{false, true} {
		label := "texto"
		if structured {
			label = "json"
		}

		t.Run(label, func(t *testing.T) {
			t.Setenv("CI", "true")
			t.Setenv("NO_COLOR", "1")

			filename := filepath.Join(t.TempDir(), "SystemOut.log")
			if err := os.WriteFile(filename, []byte("2026-11-19T10:00:00Z ERROR incidente real\n"), 0600); err != nil {
				t.Fatal(err)
			}

			cause := errors.New("pipe de resultados encerrado pelo consumidor")
			output := &unavailableResultWriter{err: cause}
			root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
			root.PersistentFlags().Bool("json", structured, "")
			root.PersistentFlags().Bool("no-input", true, "")
			root.PersistentFlags().Bool("verbose", false, "")

			cmd := &cobra.Command{Use: "search"}
			root.AddCommand(cmd)
			cmd.SetContext(context.Background())
			root.SetOut(output)
			root.SetErr(output)

			opts := &Options{Path: filename, Query: "ERROR", MaxResults: 100}

			err := opts.run(cmd)
			if !errors.Is(err, cause) || output.calls == 0 {
				t.Fatalf("saída %s indisponível precisa encerrar a busca com o erro original: %v / escritas=%d", label, err, output.calls)
			}
		})
	}
}

func TestSearchPropagatesFinalPresentationFailure(t *testing.T) {
	// Cenário: Interrompe a apresentação da pesquisa mesmo após localizar resultados
	// Subteste: "_" — Propaga falha na linha de separação após a ocorrência
	// Subteste: "Pesquisa_concluída" — Propaga falha ao apresentar conclusão da pesquisa
	// Subteste: "Limite_alcançado" — Propaga falha ao apresentar limite de ocorrências

	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")

	file := filepath.Join(t.TempDir(), "app.log")
	if err := os.WriteFile(file, []byte("ERROR incidente\n"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, fragment := range []string{"\n", "Pesquisa concluída", "Limite alcançado"} {
		t.Run(fragment, func(t *testing.T) {
			writer := &terminalfixture.RejectedOutput{Fragment: fragment}
			cmd := &cobra.Command{Use: "search"}
			cmd.SetContext(context.Background())
			cmd.SetOut(writer)

			options := &Options{Path: file, Query: "ERROR", MaxResults: 1}

			if fragment == "\n" {
				// A linha vazia após a ocorrência é uma escrita independente.
				writer.Exact = true
				writer.Skip = 1
			}

			if err := options.run(cmd); !errors.Is(err, io.ErrClosedPipe) || !writer.Failed {
				t.Fatalf("falha final não preservada: %q / %v", fragment, err)
			}
		})
	}
}

func (w *unavailableResultWriter) Write(_ []byte) (int, error) {
	w.calls++
	return 0, w.err
}
