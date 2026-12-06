package service

import (
	"strings"
	"testing"
)

func TestSearchMatcherSupportsRegexAndLiteral(t *testing.T) {
	// Cenário: LOG-SEARCH-012 — Distingue correspondências literais e regex
	// Dadas consultas literais sem distinção de caixa e consultas regex
	// Quando o matcher comparar linhas com e sem correspondência
	// Então deve aceitar e rejeitar cada linha conforme o tipo de busca
	// E deve rejeitar uma expressão regular malformada

	literal, err := newMatcher(Options{Query: "ERROR", IgnoreCase: true})
	if err != nil {
		t.Fatal(err)
	}

	if !literal.matches([]byte("erro: Error")) || literal.matches([]byte("info")) {
		t.Fatal("a busca literal deve respeitar a opção de caixa")
	}

	regex, err := newMatcher(Options{Query: "id=[0-9]+", Regex: true})
	if err != nil {
		t.Fatal(err)
	}

	if !regex.matches([]byte("id=123")) || regex.matches([]byte("id=abc")) {
		t.Fatal("regex interpretada incorretamente")
	}

	if _, err := newMatcher(Options{Query: "[", Regex: true}); err == nil {
		t.Fatal("regex inválida deve ser rejeitada")
	}
}

func TestSearchPreviewSanitizesControlCharacters(t *testing.T) {
	// Cenário: LOG-SEARCH-013 — Sanitiza caracteres de controle e limita prévia textual
	// Dada uma linha com tabulação e byte de controle
	// Quando o texto da prévia for preparado
	// Então deve omitir os controles e preservar o prefixo legível
	// E deve limitar a prévia de linhas extensas a 500 caracteres

	payload := []byte{'A', '\t', 'B', 0xff, 0x00}

	text := previewLine(payload)
	if strings.Contains(text, "\t") || strings.Contains(text, "\x00") || !strings.HasPrefix(text, "A B") {
		t.Fatalf("a prévia ainda contém controles: %q", text)
	}

	if len(previewLine([]byte(strings.Repeat("x", 800)))) != 500 {
		t.Fatal("a prévia deve limitar o texto exibido")
	}
}
