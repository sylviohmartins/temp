package generate

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

type failingDocumentWriter struct{ cause error }

func TestReferenceGenerationRejectsFileDestination(t *testing.T) {
	// Cenário: DOC-GEN-002 — Preserva arquivo existente no lugar do diretório de saída
	// Dado um arquivo regular no caminho configurado para saída
	// Quando a referência CLI for gerada
	// Então deve rejeitar o destino incompatível
	// E deve preservar os bytes existentes sem produzir publicação parcial

	directory := t.TempDir()
	destination := filepath.Join(directory, "referencia.md")

	const original = "documentação existente: não substituir"
	if err := os.WriteFile(destination, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.AddCommand(New())
	root.SetArgs([]string{"generate", "--output", destination})

	if err := root.Execute(); err == nil {
		t.Fatal("um arquivo existente não pode ser usado como diretório de geração")
	}

	content, err := os.ReadFile(destination)
	if err != nil || string(content) != original {
		t.Fatalf("falha na preparação não pode alterar documentação anterior: %q / %v", content, err)
	}

	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 || !strings.EqualFold(entries[0].Name(), filepath.Base(destination)) {
		t.Fatalf("nenhum arquivo parcial deve ser publicado: %+v / %v", entries, err)
	}
}

// Um conflito em uma página filha deve interromper a geração e preservar
// a referência existente, sem declarar sucesso para o operador.
func TestReferenceGenerationPropagatesChildPageFailure(t *testing.T) {
	// Cenário: DOC-GEN-003 — Não anuncia sucesso após falha de página filha
	// Dado um diretório que impede a criação de uma página Markdown
	// Quando a geração alcançar a página bloqueada
	// Então deve propagar o erro sem anunciar conclusão
	// E deve preservar o diretório preexistente

	dir := t.TempDir()

	blocked := filepath.Join(dir, "dex_logs.md")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}

	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.AddCommand(New())
	root.AddCommand(&cobra.Command{Use: "logs", Short: "Consultar logs", RunE: func(*cobra.Command, []string) error { return nil }})

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"generate", "--output", dir})

	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "não foi possível gerar") {
		t.Fatalf("conflito na página filha deve interromper geração: %v", err)
	}

	if strings.Contains(out.String(), "Referência gerada") {
		t.Fatalf("não pode declarar sucesso após publicação parcial: %s", out.String())
	}

	info, err := os.Stat(blocked)
	if err != nil || !info.IsDir() {
		t.Fatalf("destino existente precisa ser preservado: %v / %v", info, err)
	}
}

func TestDocsGenerateJSONPreservesOutputFailure(t *testing.T) {
	// Cenário: DOC-GEN-004 — Preserva documentos gerados após falha ao escrever JSON
	// Dado um destino de referência válido e uma saída JSON que falha ao escrever
	// Quando a publicação terminar e a resposta for emitida
	// Então deve preservar a causa de escrita
	// E deve manter a documentação já publicada

	destination := filepath.Join(t.TempDir(), "referencia")
	cause := errors.New("destino de stdout indisponível")
	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", true, "")
	root.AddCommand(New())
	root.SetOut(failingDocumentWriter{cause: cause})
	root.SetErr(io.Discard)
	root.SetArgs([]string{"generate", "--output", destination})

	err := root.Execute()
	if !errors.Is(err, cause) {
		t.Fatalf("falha ao emitir JSON precisa preservar erro de escrita: %v", err)
	}

	if info, statErr := os.Stat(filepath.Join(destination, "dex_generate.md")); statErr != nil || !info.Mode().IsRegular() {
		t.Fatalf("erro de stdout não deve apagar referência já gerada: %v", statErr)
	}
}

func TestDocsGenerateTextPreservesOutputFailure(t *testing.T) {
	// Cenário: Preserva a referência publicada quando a confirmação textual falha

	destination := filepath.Join(t.TempDir(), "referencia")
	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.AddCommand(New())
	root.SetArgs([]string{"generate", "--output", destination})
	root.SetOut(failingDocumentWriter{cause: io.ErrClosedPipe})
	root.SetErr(io.Discard)

	if err := root.Execute(); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("falha de confirmação não propagada: %v", err)
	}

	if info, err := os.Stat(filepath.Join(destination, "dex_generate.md")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("referência publicada deve permanecer: %v", err)
	}
}

func (w failingDocumentWriter) Write([]byte) (int, error) { return 0, w.cause }
