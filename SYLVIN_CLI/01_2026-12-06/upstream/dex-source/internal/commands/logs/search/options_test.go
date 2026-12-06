package search

import (
	"strings"
	"testing"
)

func TestSearchRejectsInvalidRegexBeforeScan(t *testing.T) {
	// Cenário: LOG-SEARCH-018 — Valida regex antes de inspecionar arquivos de logs
	// Dado um padrão regex inválido com ou sem ignore-case
	// Quando os parâmetros da pesquisa forem validados
	// Então deve informar erro de expressão regular sem aceitar a configuração

	for _, ignoreCase := range []bool{false, true} {
		opts := Options{Path: "/diretorio-ainda-nao-consultado", Query: "[", Regex: true,
			IgnoreCase: ignoreCase, MaxResults: 20}

		err := opts.validate()
		if err == nil || (!strings.Contains(err.Error(), "missing") && !strings.Contains(err.Error(), "invalid")) {
			t.Fatalf("expressão inválida deve falhar durante análise de parâmetros; ignoreCase=%t: %v", ignoreCase, err)
		}
	}
}

func TestSearchRejectsBlankPathBeforeDisk(t *testing.T) {
	// Cenário: Recusa caminho vazio antes de consultar o disco
	for _, filename := range []string{"", " ", "\t"} {
		opts := Options{Path: filename, Query: "ERROR", MaxResults: 20}
		if err := opts.validate(); err == nil || !strings.Contains(err.Error(), "--path e --query não podem ser vazios") {
			t.Fatalf("caminho em branco não pode iniciar leitura local: %q / %v", filename, err)
		}
	}
}

func TestSearchResultLimitBoundaries(t *testing.T) {
	// Cenário: Valida os limites de resultados antes de compilar o filtro
	for _, tc := range []struct {
		name  string
		limit int
		want  string
	}{
		// Cenário: Recusa limite inferior a um
		{"below-minimum", 0, "--max-results deve estar entre 1 e 100000"},
		// Cenário: Aceita limite mínimo e prossegue para validar regex
		{"minimum", 1, "error parsing regexp"},
		// Cenário: Aceita limite máximo e prossegue para validar regex
		{"maximum", 100000, "error parsing regexp"},
		// Cenário: Recusa limite superior ao máximo antes de interpretar regex
		{"above-maximum", 100001, "--max-results deve estar entre 1 e 100000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := Options{Path: "unavailable.log", Query: "[", Regex: true, MaxResults: tc.limit}

			err := opts.validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("limite %d: esperado erro %q, recebido %v", tc.limit, tc.want, err)
			}

			if tc.limit == 1 || tc.limit == 100000 {
				opts.Query = "ERROR"
				if err := opts.validate(); err != nil {
					t.Fatalf("limite válido %d rejeitado: %v", tc.limit, err)
				}
			}
		})
	}
}
