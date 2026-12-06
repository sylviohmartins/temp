package testreport

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"dex/internal/core/files"
)

type editorialSummary struct {
	total      int
	documented int
	functions  int
	subtests   int
}

// writeEditorialAudit audits the same cases and titles rendered in the HTML.
// Fallback is an exact metadata fact; it is not an automatic language detector.
func writeEditorialAudit(view reportView, path string) (editorialSummary, error) {
	var totals editorialSummary

	for _, group := range view.Groups {
		for _, item := range group.Cases {
			totals.add(item)
		}
	}

	if path == "" {
		return totals, nil
	}

	var output strings.Builder
	fmt.Fprintf(&output, "AUDITORIA EDITORIAL — DEX CLI\n\n"+
		"Escopo: %s\nCenários executados: %d\n"+
		"Títulos com descrição editorial: %d\n"+
		"Títulos usando fallback Go: %d\n"+
		"  Funções sem título: %d\n  Subtestes sem título: %d\n\n",
		suiteLabel(view.Scope), totals.total, totals.documented,
		totals.functions+totals.subtests, totals.functions, totals.subtests)
	output.WriteString("Critério: fallback significa que nenhum título // Cenário: ou // Subteste: foi associado ao resultado.\n" +
		"Isso não comprova que o texto esteja em inglês nem que o gerador precise de suporte extra.\n" +
		"A solução depende de inspecionar o teste e suas asserções; não traduzir nomes Go.\n" +
		"Função: avaliar comentário inicial. Subteste: verificar linha literal, t.Run, caminho explícito e ambiguidade.\n\n" +
		"RESUMO POR RESPONSABILIDADE\n" +
		"Total | Títulos | Funções | Subtestes | Namespace / comando / capacidade\n")

	writeEditorialSections(&output, view.Groups)

	output.WriteString("\nRESULTADOS COM FALLBACK (REVISÃO EDITORIAL)\n")

	for _, group := range view.Groups {
		writeEditorialFallbacks(&output, group)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return totals, fmt.Errorf("prepare editorial audit directory: %w", err)
	}

	err := files.ReplaceAtomic(path, files.AtomicOptions{
		Pattern: ".editorial-audit-*.txt", Label: "editorial audit",
	}, func(w io.Writer) error {
		if _, err := io.WriteString(w, output.String()); err != nil {
			return fmt.Errorf("write editorial audit: %w", err)
		}

		return nil
	})
	if err != nil {
		return totals, err
	}

	return totals, nil
}

func (totals *editorialSummary) add(item reportCase) {
	totals.total++
	if !item.Fallback {
		totals.documented++
	} else if strings.Contains(item.Function, "/") {
		totals.subtests++
	} else {
		totals.functions++
	}
}

func writeEditorialSections(output *strings.Builder, groups []*reportGroup) {
	for _, group := range groups {
		var section editorialSummary
		for _, item := range group.Cases {
			section.add(item)
		}

		fmt.Fprintf(output, "%5d | %7d | %7d | %9d | %s / %s / %s\n",
			section.total, section.documented, section.functions, section.subtests,
			group.Namespace, group.Command, group.Capability)
	}
}

func writeEditorialFallbacks(output *strings.Builder, group *reportGroup) {
	header := false

	for _, item := range group.Cases {
		if !item.Fallback {
			continue
		}

		if !header {
			fmt.Fprintf(output, "\n%s / %s / %s\n",
				group.Namespace, group.Command, group.Capability)

			header = true
		}

		kind, action := "FUNÇÃO", "Revisar comentário inicial"
		if strings.Contains(item.Function, "/") {
			kind, action = "SUBTESTE", "Revisar comentário na linha, associação t.Run ou caminho explícito"
		}

		fmt.Fprintf(output, "  [%s] %s\n    Título atual: %s\n    Pacote: %s | Suíte: %s\n    Próximo passo: %s\n",
			kind, item.Function, item.Name, item.Package, suiteLabel(item.Suite), action)
	}
}
