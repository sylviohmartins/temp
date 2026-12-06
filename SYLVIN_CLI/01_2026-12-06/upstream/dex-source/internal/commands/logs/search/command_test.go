package search

import (
	"bytes"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestSearchAutomationRequiresArguments(t *testing.T) {
	// Cenário: LOG-SEARCH-015 — Exige parâmetros de busca em modo não interativo
	// Dado um pedido de pesquisa local sem caminho e expressão
	// Quando a busca for executada sem parâmetros
	// Então deve retornar orientação para fornecer path e query

	var output bytes.Buffer

	err := runLocalSearch(t, &output)
	if err == nil || !strings.Contains(err.Error(), "--path e --query") {
		t.Fatalf("busca sem entrada deve explicar as flags sem solicitar interação: %v", err)
	}
}

func TestSearchRejectsRegexBeforeReading(t *testing.T) {
	// Cenário: LOG-SEARCH-001 — Rejeita expressão regular inválida
	// Dado um arquivo local e uma expressão regular malformada
	// Quando a busca em modo regex for solicitada
	// Então deve retornar erro identificando a expressão inválida

	filename := createLocalSearchLog(t, "ERROR a investigar\n")

	var output bytes.Buffer

	err := runLocalSearch(t, &output, "--path", filename, "--query", "(", "--regex")
	if err == nil || !strings.Contains(err.Error(), "regexp") {
		t.Fatalf("expressão regular inválida deve ser rejeitada antes da pesquisa: %v", err)
	}
}

func TestSearchReportsMissingFile(t *testing.T) {
	// Cenário: LOG-SEARCH-016 — Não declara sucesso quando o log desaparece
	// Dado um arquivo de log que não existe no caminho informado
	// Quando a pesquisa local for executada
	// Então deve propagar os.ErrNotExist
	// E não deve anunciar pesquisa concluída

	filename := filepath.Join(t.TempDir(), "rotacionado.log")

	var output bytes.Buffer

	err := runLocalSearch(t, &output, "--path", filename, "--query", "ERROR")
	if !errors.Is(err, os.ErrNotExist) || strings.Contains(output.String(), "Pesquisa concluída") {
		t.Fatalf("log ausente não pode produzir resultado de sucesso: %v / %s", err, output.String())
	}
}

func TestSearchRejectsSymlinkWithoutReadingTarget(t *testing.T) {
	// Cenário: LOG-SEARCH-002 — Bloqueia busca em link simbólico para arquivo externo
	// Dado um link simbólico para um arquivo com conteúdo sensível
	// Quando a busca for solicitada pelo caminho do link
	// Então deve rejeitar o link simbólico
	// E não deve exibir o conteúdo sensível no resultado

	secret := createLocalSearchLog(t, "token-externo-secreto\n")

	link := filepath.Join(t.TempDir(), "atalho.log")
	if err := os.Symlink(secret, link); err != nil {
		t.Skipf("symlink indisponível: %v", err)
	}

	var output bytes.Buffer

	err := runLocalSearch(t, &output, "--path", link, "--query", "token")
	if err == nil || !strings.Contains(err.Error(), "links simbólicos") ||
		strings.Contains(output.String(), "token-externo-secreto") {
		t.Fatalf("busca não deve atravessar link: %v / %q", err, output.String())
	}
}

func TestSearchRejectsSocketAsLog(t *testing.T) {
	// Cenário: LOG-SEARCH-017 — Recusa socket Unix como origem de logs
	// Dado um socket Unix no caminho selecionado para a pesquisa
	// Quando a busca local tentar usar a origem
	// Então deve rejeitar a entrada por não ser arquivo regular ou diretório

	socket := filepath.Join(t.TempDir(), "service.sock")

	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Skipf("socket Unix indisponível: %v", err)
	}

	defer func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	}()

	var output bytes.Buffer

	err = runLocalSearch(t, &output, "--path", socket, "--query", "ERROR")
	if err == nil || !strings.Contains(err.Error(), "arquivo comum ou um diretório") {
		t.Fatalf("entrada não regular não pode ser aberta como log: %v", err)
	}
}

func TestSearchTextHonorsMatchLimit(t *testing.T) {
	// Cenário: LOG-SEARCH-004 — Exibe somente a primeira ocorrência ao atingir o limite
	// Dado um log com duas linhas correspondentes e limite de um resultado
	// Quando a busca textual for executada
	// Então deve mostrar somente a primeira ocorrência
	// E deve informar que o limite foi alcançado

	filename := createLocalSearchLog(t, "ERROR primeira\nINFO normal\nERROR segunda\n")

	var output bytes.Buffer

	err := runLocalSearch(t, &output, "--path", filename, "--query", "ERROR", "--max-results", "1")
	if err != nil || !strings.Contains(output.String(), "ERROR primeira") ||
		strings.Contains(output.String(), "ERROR segunda") ||
		!strings.Contains(output.String(), "Limite alcançado") {
		t.Fatalf("limite deve parar pesquisa no primeiro resultado: %v / %q", err, output.String())
	}
}

func TestSearchJSONOutputsMatchesAndSummary(t *testing.T) {
	// Cenário: LOG-SEARCH-003 — Emite correspondência e resumo em JSON sem cabeçalho
	// Dado um log com uma linha correspondente ao termo buscado
	// Quando a busca for executada em modo JSON
	// Então deve emitir uma correspondência e um resumo estruturados
	// E não deve incluir cabeçalho decorativo de terminal

	filename := createLocalSearchLog(t, "ERROR item\nINFO ignorado\n")

	var output bytes.Buffer

	err := runLocalSearch(t, &output, "--path", filename, "--query", "ERROR", "--json")
	if err != nil || !strings.Contains(output.String(), `"type":"match"`) ||
		!strings.Contains(output.String(), `"type":"summary"`) ||
		strings.Contains(output.String(), "Logs · Search") {
		t.Fatalf("NDJSON deve emitir resultado e resumo sem cabeçalho: %v / %q", err, output.String())
	}
}

func TestSearchNoMatchesHasNoLimitWarning(t *testing.T) {
	// Cenário: Não emite aviso de limite quando a busca não encontra resultados
	filename := createLocalSearchLog(t, "INFO verificação saudável\n")

	var output bytes.Buffer

	err := runLocalSearch(t, &output, "--path", filename, "--query", "ERROR")
	if err != nil || !strings.Contains(output.String(), "0 ocorrência(s)") ||
		strings.Contains(output.String(), "Limite alcançado") {
		t.Fatalf("consulta vazia não pode apresentar falso limite: %v / %q", err, output.String())
	}
}

func runLocalSearch(t *testing.T, outWriter *bytes.Buffer, args ...string) error {
	t.Helper()
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("no-input", true, "")
	root.PersistentFlags().Bool("verbose", false, "")
	root.AddCommand(New())
	root.SetOut(outWriter)
	root.SetErr(outWriter)
	root.SetArgs(append([]string{"search"}, args...))

	return root.Execute()
}

func createLocalSearchLog(t *testing.T, lines string) string {
	t.Helper()

	name := filepath.Join(t.TempDir(), "SystemOut.log")
	if err := os.WriteFile(name, []byte(lines), 0600); err != nil {
		t.Fatal(err)
	}

	return name
}
