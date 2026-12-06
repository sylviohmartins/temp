package generate

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestReferenceExcludesHiddenCommands(t *testing.T) {
	// Cenário: DOC-REF-001 — Exclui comandos ocultos da referência pública
	// Dado um namespace com comandos visíveis e ocultos
	// Quando a documentação for gerada
	// Então não deve criar páginas de comandos ocultos
	// E não deve citá-los na lista pública de comandos

	root := &cobra.Command{Use: "dex", Short: "Ferramentas de engenharia"}
	logs := &cobra.Command{Use: "logs", Short: "Consultar logs"}
	public := &cobra.Command{Use: "list", Short: "Listar", RunE: func(*cobra.Command, []string) error { return nil }}
	hidden := &cobra.Command{Use: "internal", Hidden: true, RunE: func(*cobra.Command, []string) error { return nil }}
	logs.AddCommand(public, hidden)
	root.AddCommand(logs)

	directory := t.TempDir()
	if err := generateReference(root, directory); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(directory, "dex_logs_internal.md")); !os.IsNotExist(err) {
		t.Fatalf("comando oculto não deve ser publicado: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(directory, "dex_logs.md"))
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(raw), "dex logs internal") {
		t.Fatal("a ajuda e a lista de comandos não devem mostrar comandos ocultos")
	}
}

// Uma falha ao gerar uma página filha não pode ser relatada como geração
// concluída; páginas que ainda não foram alcançadas também não são criadas.
func TestReferencePropagatesSubcommandPublicationFailure(t *testing.T) {
	// Cenário: DOC-REF-002 — Propaga falha de publicação sem executar subcomando
	// Dado um comando público com executor e um destino de página bloqueado
	// Quando sua referência for gerada
	// Então deve retornar erro sem invocar a ação registrada
	// E não deve publicar a página filha bloqueada

	root := &cobra.Command{Use: "dex"}
	logs := &cobra.Command{Use: "logs", Short: "Consulta de logs"}
	executed := false
	list := &cobra.Command{
		Use: "list", Short: "Lista metadados",
		RunE: func(*cobra.Command, []string) error {
			executed = true
			return errors.New("comando não deve executar ao documentar")
		},
	}
	logs.AddCommand(list)
	root.AddCommand(logs)

	dir := t.TempDir()
	// Bloqueia apenas a página intermediária, depois que a raiz já foi
	// gerada, exercitando propagação de erro na visita recursiva.
	blocked := filepath.Join(dir, "dex_logs.md")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}

	err := generateReference(root, dir)
	if err == nil || !strings.Contains(err.Error(), "não foi possível gerar") {
		t.Fatalf("erro na página filha precisa interromper a geração: %v", err)
	}

	if executed {
		t.Fatal("a documentação nunca deve executar comandos registrados")
	}

	if _, err := os.Stat(filepath.Join(dir, "dex.md")); err != nil {
		t.Fatalf("página da raiz deve ter sido gerada antes da falha: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "dex_logs_list.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("comando filho não pode ser gerado após a falha de seu namespace: %v", err)
	}

	if info, err := os.Stat(blocked); err != nil || !info.IsDir() {
		t.Fatalf("diretório preexistente deve ser preservado: %v", err)
	}
}

func TestReferenceGenerationDoesNotOverwriteFileDestination(t *testing.T) {
	// Cenário: DOC-REF-003 — Recusa sobrescrita de documento usado como diretório
	// Dado um documento existente no caminho de saída
	// Quando a geração de referência for solicitada
	// Então deve rejeitar a publicação
	// E deve preservar o conteúdo original e não anunciar sucesso

	rootDir := t.TempDir()
	target := filepath.Join(rootDir, "documentacao")

	original := []byte("anotação do operador que não deve ser substituída")
	if err := os.WriteFile(target, original, 0600); err != nil {
		t.Fatal(err)
	}

	root := &cobra.Command{Use: "dex"}
	cmd := New()
	root.AddCommand(cmd)

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"generate", "--output", target})

	err := root.Execute()
	if err == nil {
		t.Fatal("diretório de referência não pode substituir documento existente")
	}

	after, readErr := os.ReadFile(target)
	if readErr != nil || !bytes.Equal(after, original) ||
		strings.Contains(output.String(), "Referência gerada em") {
		t.Fatalf("geração com destino inválido não pode alterar arquivos nem declarar sucesso: %q / %v / %q", after, readErr, output.String())
	}
}

func TestDocsGenerateFailsWhenMarkdownCannotBeCreated(t *testing.T) {
	// Cenário: DOC-REF-004 — Não informa sucesso quando Markdown não pode ser criado
	// Dado um diretório com um caminho de página já ocupado por outra pasta
	// Quando docs generate tentar criar a página
	// Então deve retornar erro sem confirmar geração
	// E deve preservar o diretório que bloqueia o arquivo

	directory := t.TempDir()

	blockedPage := filepath.Join(directory, "dex.md")
	if err := os.Mkdir(blockedPage, 0700); err != nil {
		t.Fatal(err)
	}

	root := &cobra.Command{Use: "dex", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(New())

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"generate", "--output", directory})

	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "não foi possível gerar") ||
		strings.Contains(output.String(), "Referência gerada") {
		t.Fatalf("erro ao criar Markdown deve impedir mensagem de geração concluída: %v / %q", err, output.String())
	}

	info, statErr := os.Stat(blockedPage)
	if statErr != nil || !info.IsDir() {
		t.Fatalf("arquivo do operador não pode ser substituído pelo gerador: %v", statErr)
	}
}

func TestReferencePreservesExistingPageDirectory(t *testing.T) {
	// Cenário: DOC-REF-005 — Preserva diretório com o nome da página de referência
	// Dado um diretório preexistente com nome terminado em .md
	// Quando o gerador tentar publicar a página de mesmo nome
	// Então deve recusar o destino
	// E deve manter a pasta preexistente

	root := &cobra.Command{Use: "dex"}
	directory := t.TempDir()

	page := filepath.Join(directory, "dex.md")
	if err := os.Mkdir(page, 0700); err != nil {
		t.Fatal(err)
	}

	err := generateReference(root, directory)
	if err == nil || !strings.Contains(err.Error(), "não foi possível gerar") {
		t.Fatalf("página Markdown cujo destino é um diretório deve falhar: %v", err)
	}

	info, statErr := os.Stat(page)
	if statErr != nil || !info.IsDir() {
		t.Fatalf("falha deve preservar diretório anterior: %v", statErr)
	}
}

func TestReferenceShowsDescriptionAndPublicOptions(t *testing.T) {
	// Cenário: DOC-REF-006 — Oculta opções privadas sem remover descrição pública
	// Dado um comando com descrição longa e flags públicas e ocultas
	// Quando a referência do comando for gerada
	// Então deve preservar as informações de uso permitidas
	// E não deve publicar a opção oculta

	root := &cobra.Command{Use: "dex"}
	cmd := &cobra.Command{
		Use: "inspect", Short: "Inspeciona arquivos",
		Long: "Examina metadados de arquivos\nsem alterar os dados armazenados",
		RunE: func(*cobra.Command, []string) error { return nil },
	}
	cmd.Flags().StringP("output", "o", "table", "Formato de saída | seguro")
	cmd.Flags().Bool("experimental", false, "Uso interno")

	if err := cmd.Flags().MarkHidden("experimental"); err != nil {
		t.Fatal(err)
	}

	root.AddCommand(cmd)

	got := renderReference(cmd)
	for _, required := range []string{
		"## Descrição", "sem alterar os dados armazenados",
		"| `--output, -o` |", "Formato de saída \\| seguro", "padrão: table",
	} {
		if !strings.Contains(got, required) {
			t.Fatalf("referência incompleta, faltou %q:\n%s", required, got)
		}
	}

	if strings.Contains(got, "experimental") {
		t.Fatalf("flags ocultas não podem aparecer na referência:\n%s", got)
	}
}

func TestReferenceIncludesPublicCommandsWithoutExecuting(t *testing.T) {
	// Cenário: DOC-REF-007 — Documenta somente comandos públicos sem executar ações
	// Dado um conjunto de comandos públicos e ocultos com executores registrados
	// Quando a referência completa for gerada
	// Então deve criar somente as páginas públicas
	// E não deve executar nenhuma ação registrada

	root := &cobra.Command{Use: "dex", Short: "Ferramentas para engenharia"}
	executed := false

	visible := &cobra.Command{
		Use: "status", Short: "Inspeciona serviços",
		RunE: func(*cobra.Command, []string) error {
			executed = true
			return errors.New("documentação não pode executar comandos")
		},
	}
	hidden := &cobra.Command{
		Use: "interno", Short: "Ação reservada", Hidden: true,
		Run: func(*cobra.Command, []string) { executed = true },
	}
	unavailable := &cobra.Command{Use: "desativado", Short: "Ação futura"}
	root.AddCommand(visible, hidden, unavailable)

	directory := t.TempDir()
	if err := generateReference(root, directory); err != nil {
		t.Fatal(err)
	}

	for _, filename := range []string{"dex.md", "dex_status.md"} {
		if _, err := os.Stat(filepath.Join(directory, filename)); err != nil {
			t.Fatalf("documentação pública ausente: %s / %v", filename, err)
		}
	}

	for _, filename := range []string{"dex_interno.md", "dex_desativado.md"} {
		if _, err := os.Stat(filepath.Join(directory, filename)); !os.IsNotExist(err) {
			t.Fatalf("comando oculto ou indisponível foi publicado: %s / %v", filename, err)
		}
	}

	if executed {
		t.Fatal("geração de documentação não pode executar comandos")
	}

	index, err := os.ReadFile(filepath.Join(directory, "dex.md"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(index), "dex_status.md") ||
		strings.Contains(string(index), "dex_interno.md") ||
		strings.Contains(string(index), "dex_desativado.md") {
		t.Fatalf("índice deve conter apenas comandos públicos: %s", index)
	}
}

func TestOptionReferenceShowsDefaultWithoutReservedFlag(t *testing.T) {
	// Cenário: DOC-REF-008 — Explica opções públicas sem expor flag reservada
	// Dado um comando com formato padrão e opção sensível oculta
	// Quando a referência de opções for gerada
	// Então deve documentar a opção pública com seu valor padrão
	// E não deve revelar nome nem valor da opção interna

	root := &cobra.Command{Use: "dex"}
	cmd := &cobra.Command{
		Use: "export", Short: "Exporta relatórios",
		Run: func(*cobra.Command, []string) {},
	}
	cmd.Flags().StringP("format", "f", "csv", "Formato CSV | Markdown")
	cmd.Flags().String("secret-token", "exemplo-restrito", "Não exibir")

	if err := cmd.Flags().MarkHidden("secret-token"); err != nil {
		t.Fatal(err)
	}

	root.AddCommand(cmd)

	page := renderReference(cmd)
	for _, expected := range []string{
		"--format, -f", "CSV \\| Markdown", "(padrão: csv)", "--help",
	} {
		if !strings.Contains(page, expected) {
			t.Fatalf("flag pública incompleta (%q): %s", expected, page)
		}
	}

	if strings.Contains(page, "secret-token") || strings.Contains(page, "exemplo-restrito") {
		t.Fatal("referência não pode divulgar flags internas nem valores sensíveis")
	}
}

func TestCommandReferenceWritesOnlyToSelectedDestination(t *testing.T) {
	// Cenário: DOC-REF-009 — Publica referência no destino explícito
	// Dado um caminho de documentação informado ao comando
	// Quando docs generate for executado
	// Então deve produzir as páginas esperadas no destino
	// E deve indicar a localização efetiva da publicação

	t.Setenv("NO_COLOR", "1")
	directory := filepath.Join(t.TempDir(), "manual", "reference")
	root := &cobra.Command{Use: "dex", Short: "CLI para engenharia"}
	root.AddCommand(New())

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"generate", "--output", directory})

	if err := root.Execute(); err != nil {
		t.Fatalf("comando deve gerar páginas de referência no destino escolhido: %v", err)
	}

	for _, filename := range []string{"dex.md", "dex_generate.md"} {
		info, err := os.Stat(filepath.Join(directory, filename))
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("referência esperada não foi criada: %s / %v", filename, err)
		}
	}

	if !strings.Contains(output.String(), "Referência gerada em") {
		t.Fatalf("saída deve informar o diretório efetivo da referência: %q", output.String())
	}
}

func TestReferenceGenerationRejectsFileAsDirectory(t *testing.T) {
	// Cenário: DOC-REF-010 — Não substitui arquivo existente por diretório de referência
	// Dado um arquivo regular no caminho de saída da documentação
	// Quando a geração for solicitada
	// Então deve rejeitar o caminho inválido
	// E deve preservar integralmente os bytes do arquivo

	root := t.TempDir()
	blocker := filepath.Join(root, "arquivo-existente")

	content := []byte("arquivo do operador que deve ser preservado")
	if err := os.WriteFile(blocker, content, 0600); err != nil {
		t.Fatal(err)
	}

	cmd := &cobra.Command{Use: "dex"}
	cmd.AddCommand(New())
	cmd.SetArgs([]string{"generate", "--output", blocker})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("diretório de saída inválido deve bloquear geração")
	}

	after, readErr := os.ReadFile(blocker)
	if readErr != nil || !bytes.Equal(after, content) {
		t.Fatalf("falha de geração não pode danificar arquivo do operador: %q / %v", after, readErr)
	}
}

func TestReferencePropagatesWriteFailure(t *testing.T) {
	// Cenário: DOC-REF-011 — Propaga falha de escrita sem declarar conclusão
	// Dada uma página Markdown cujo caminho está ocupado por diretório
	// Quando o gerador tentar gravar a referência
	// Então deve retornar erro de publicação
	// E deve preservar o diretório impeditivo

	root := &cobra.Command{Use: "dex", Short: "Ferramenta de engenharia"}
	directory := t.TempDir()

	blocker := filepath.Join(directory, "dex.md")
	if err := os.Mkdir(blocker, 0700); err != nil {
		t.Fatal(err)
	}

	err := generateReference(root, directory)
	if err == nil || !strings.Contains(err.Error(), "não foi possível gerar") {
		t.Fatalf("erro de escrita da documentação deve preservar causa: %v", err)
	}

	info, statErr := os.Stat(blocker)
	if statErr != nil || !info.IsDir() {
		t.Fatalf("arquivo impeditivo não pode ser alterado: %v", statErr)
	}
}

func TestReferenceIncludesRealHelpAndNamespaceCommands(t *testing.T) {
	// Cenário: Gera referência de namespace a partir da ajuda real dos comandos
	t.Setenv("NO_COLOR", "1")

	root := &cobra.Command{Use: "dex", Short: "Ferramentas de engenharia", Version: "v0.1.0"}
	logs := &cobra.Command{Use: "logs", Short: "Consultar logs de aplicações"}
	list := &cobra.Command{Use: "list", Short: "Lista arquivos remotos", RunE: func(*cobra.Command, []string) error { return nil }}
	list.Flags().String("path", "", "Caminho local")
	logs.AddCommand(list)
	root.AddCommand(logs)

	directory := t.TempDir()
	if err := generateReference(root, directory); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(directory, "dex_logs.md"))
	if err != nil {
		t.Fatal(err)
	}

	document := string(raw)
	for _, expected := range []string{
		"# dex logs",
		"Consultar logs de aplicações",
		"## Ajuda no terminal",
		"Dex CLI • Developer Experience v0.1.0",
		"dex logs  Consultar logs de aplicações",
		"COMANDOS",
		"## Comandos",
		"[`dex logs list`](dex_logs_list.md)",
		"[Voltar para `dex`](dex.md)",
	} {
		if !strings.Contains(document, expected) {
			t.Errorf("referência do namespace não contém %q:\n%s", expected, document)
		}
	}

	if strings.Contains(document, "\x1b[") {
		t.Fatal("a referência não deve conter códigos ANSI")
	}

	if strings.Contains(document, "## Opções\n") {
		t.Fatal("a referência do namespace não deve duplicar a tabela de opções da ajuda")
	}
}

func TestCommandReferencePreservesUsageExamplesAndOptions(t *testing.T) {
	// Cenário: Preserva exemplos de uso e opções na referência dos comandos
	t.Setenv("NO_COLOR", "1")

	root := &cobra.Command{Use: "dex", Short: "Ferramentas de engenharia"}
	root.PersistentFlags().Bool("no-input", false, "Desativa perguntas")

	logs := &cobra.Command{Use: "logs", Short: "Consultar logs"}
	list := &cobra.Command{
		Use:     "list",
		Short:   "Lista arquivos remotos",
		Example: "dex logs list --path ./logs",
		RunE:    func(*cobra.Command, []string) error { return nil },
	}
	list.Flags().String("path", "", "Caminho local")
	list.Flags().Int("depth", 1, "Profundidade")
	logs.AddCommand(list)
	root.AddCommand(logs)

	directory := t.TempDir()
	if err := generateReference(root, directory); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(directory, "dex_logs_list.md"))
	if err != nil {
		t.Fatal(err)
	}

	document := string(raw)
	for _, expected := range []string{
		"# dex logs list", "## Uso", "dex logs list",
		"## Exemplos", "dex logs list --path ./logs",
		"## Opções", "| `--path` | Caminho local |",
		"| `--depth` | Profundidade (padrão: 1) |",
		"## Opções herdadas", "| `--no-input` | Desativa perguntas |",
		"| `--help` | Mostra a ajuda |",
		"[dex logs](dex_logs.md)",
	} {
		if !strings.Contains(document, expected) {
			t.Errorf("referência do comando não contém %q:\n%s", expected, document)
		}
	}

	for _, english := range []string{"### Synopsis", "### Options", "### SEE ALSO", "help for"} {
		if strings.Contains(document, english) {
			t.Errorf("texto em inglês encontrado: %q", english)
		}
	}
}

func TestReferencePropagatesCommandFileWriteFailure(t *testing.T) {
	// Cenário: Propaga falha ao gravar documentação em diretório inexistente
	root := &cobra.Command{Use: "dex"}
	root.AddCommand(&cobra.Command{Use: "logs", RunE: func(*cobra.Command, []string) error { return nil }})

	directory := filepath.Join(t.TempDir(), "nao-criado")

	err := generateReference(root, directory)
	if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "não foi possível gerar") {
		t.Fatalf("não publicar documentação fora do diretório explicitamente preparado: %v", err)
	}
}

func TestSubgroupReferencePreservesLinksAndEscapesTable(t *testing.T) {
	// Cenário: Preserva links e escapa tabelas na documentação dos subgrupos
	root := &cobra.Command{Use: "dex", Short: "Ferramentas de engenharia"}
	group := &cobra.Command{Use: "logs", Short: "Diagnóstico de logs"}
	child := &cobra.Command{
		Use: "list", Short: "Lista arquivos | pastas",
		Run: func(*cobra.Command, []string) {},
	}
	group.AddCommand(child)
	root.AddCommand(group)

	page := renderReference(group)
	for _, expected := range []string{
		"## Comandos",
		"dex_logs_list.md",
		"Lista arquivos \\| pastas",
		"[Voltar para `dex`](dex.md)",
	} {
		if !strings.Contains(page, expected) {
			t.Fatalf("subgrupo deve manter links e tabelas válidos (%q): %s", expected, page)
		}
	}

	if strings.Contains(page, "## Uso") {
		t.Fatalf("página de grupo deve priorizar os comandos: %s", page)
	}
}

func TestReferenceShowsFlagShorthandsWithoutInternalOptions(t *testing.T) {
	// Cenário: Exibe atalhos de opções sem expor configurações internas
	root := &cobra.Command{Use: "dex", Short: "CLI de engenharia"}
	root.PersistentFlags().String("organization", "", "Organização ativa")

	cmd := &cobra.Command{Use: "logs", Short: "Consulta de logs",
		Long:    "Investiga eventos de aplicações com acesso controlado.",
		Example: "dex logs --path ./logs"}
	cmd.Flags().StringP("path", "p", "", "Caminho autorizado")
	cmd.Flags().String("internal-token", "", "Não publicar")

	if err := cmd.Flags().MarkHidden("internal-token"); err != nil {
		t.Fatal(err)
	}

	cmd.Flags().String("legacy-mode", "", "Opção legada")

	if err := cmd.Flags().MarkDeprecated("legacy-mode", "use --path"); err != nil {
		t.Fatal(err)
	}

	root.AddCommand(cmd)

	content := renderReference(cmd)
	for _, part := range []string{
		"## Descrição", "Investiga eventos de aplicações",
		"## Exemplos", "dex logs --path ./logs",
		"--path, -p", "## Opções herdadas", "--organization",
	} {
		if !strings.Contains(content, part) {
			t.Fatalf("referência precisa conter %q: %s", part, content)
		}
	}

	for _, hidden := range []string{"--internal-token", "--legacy-mode"} {
		if strings.Contains(content, hidden) {
			t.Fatalf("opção interna/depreciada não deve ser sugerida: %s", hidden)
		}
	}
}
