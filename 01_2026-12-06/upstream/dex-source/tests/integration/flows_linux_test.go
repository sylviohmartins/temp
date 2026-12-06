//go:build integration && linux

package integration

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIHelpWorksInPTYWithoutConfig(t *testing.T) {
	// Cenário: PTY-FLOW-001 — Apresenta ajuda no terminal sem configurar inventário
	// Dado um terminal real isolado sem configuração operacional
	// Quando o Dex iniciar em modo no-input
	// Então deve apresentar a ajuda e finish sem erro
	// E deve listar os namespaces principais

	env, _ := isolatedEnvironment(t)
	tty := openTestTerminal(t, env, "--no-input")
	tty.waitFor("COMANDOS PRINCIPAIS")

	if err := tty.finish(); err != nil {
		t.Fatalf("a ajuda sem entrada deve encerrar normalmente: %v\n%s", err, tty.transcript())
	}

	output := tty.transcript()
	for _, expected := range []string{"logs", "config", "credentials"} {
		if !strings.Contains(output, expected) {
			t.Fatalf("ajuda deve apresentar %q: %s", expected, output)
		}
	}
}

// Cancelar o menu principal sem selecionar um namespace não pode executar
// operações nem registrar auditoria; o processo deve encerrar por conta própria.
func TestRootMenuCancellationRunsNothing(t *testing.T) {
	// Cenário: PTY-FLOW-002 — Cancela o menu principal sem iniciar operações
	// Dado um terminal real com o menu principal aberto
	// Quando o operador interromper a seleção
	// Então deve encerrar sem declarar sucesso
	// E não deve iniciar operações nem registrar auditoria de comando

	env, base := isolatedEnvironment(t)
	tty := openTestTerminalAt(t, base, env)
	tty.waitForReadyScreen(0, "↑ up • ↓ down • / filter • enter submit")
	tty.sendKeys("\x03")

	if err := tty.finish(); err == nil {
		t.Fatalf("cancelamento do menu principal não deve retornar sucesso: %s", tty.transcript())
	}

	for _, unexpected := range []string{"Conectando ao servidor", "Coleta concluída", "Pesquisa concluída"} {
		if strings.Contains(tty.transcript(), unexpected) {
			t.Fatalf("menu cancelado não pode executar operações (%q): %s", unexpected, tty.transcript())
		}
	}

	if _, err := os.Stat(filepath.Join(base, "state", "dex", "audit.log")); err == nil {
		t.Fatal("cancelar menu principal não pode registrar operação")
	} else if !os.IsNotExist(err) {
		t.Fatalf("não foi possível verificar ausência de auditoria: %v", err)
	}
}

// Cancelar diretamente o namespace Logs evita a transição temporal de dois
// formulários e exercita o mesmo comportamento com o binário real.
func TestLogsMenuCancellationSkipsCollection(t *testing.T) {
	// Cenário: PTY-FLOW-008 — Cancela menu de logs sem iniciar coleta
	// Dado um terminal real no menu de logs
	// Quando o operador interromper o menu
	// Então deve encerrar sem sucesso
	// E não deve conectar ao servidor nem finish uma coleta

	env, base := isolatedEnvironment(t)
	tty := openTestTerminalAt(t, base, env, "logs")
	tty.waitForReadyScreen(0, "↑ up • ↓ down • / filter • enter submit")
	tty.sendKeys("\x03")

	if err := tty.finish(); err == nil {
		t.Fatalf("cancelamento do namespace Logs não deve retornar sucesso: %s", tty.transcript())
	}

	if strings.Contains(tty.transcript(), "Conectando ao servidor") || strings.Contains(tty.transcript(), "Coleta concluída") {
		t.Fatalf("cancelar o menu não pode iniciar coleta: %s", tty.transcript())
	}
}

// Navegar até o namespace não deve executar uma operação remota nem gravar
// auditoria. O processo permanece aguardando a escolha do operador e será
// encerrado pelo cleanup do PTY; cancelamentos são testados separadamente.
func TestRootMenuOpensLogsOffline(t *testing.T) {
	// Cenário: PTY-FLOW-009 — Navega para logs sem executar operação nem auditoria
	// Dado um terminal real com o menu principal aberto
	// Quando o operador escolher o namespace de logs
	// Então deve exibir as opções disponíveis
	// E não deve iniciar conexões nem registrar execução auditada

	env, base := isolatedEnvironment(t)
	tty := openTestTerminalAt(t, base, env)
	tty.waitForReadyScreen(0, "O que deseja fazer?")
	mark := tty.mark()
	tty.sendKeys("\r") // Logs é a primeira opção do menu principal.
	tty.waitForReadyScreen(mark, "Logs · O que deseja fazer?")

	output := tty.transcript()
	for _, expected := range []string{"Coletar logs dos servidores", "Lista arquivos e metadados dos servidores", "Pesquisar logs locais"} {
		if !strings.Contains(output, expected) {
			t.Fatalf("o namespace Logs deve apresentar a opção %q: %s", expected, output)
		}
	}

	for _, unexpected := range []string{"Conectando ao servidor", "Coleta concluída", "Pesquisa concluída"} {
		if strings.Contains(output, unexpected) {
			t.Fatalf("navegação sem escolha não pode executar operações (%q): %s", unexpected, output)
		}
	}

	if _, err := os.Stat(filepath.Join(base, "state", "dex", "audit.log")); err == nil {
		t.Fatal("abrir o menu não pode registrar uma operação como executada")
	} else if !os.IsNotExist(err) {
		t.Fatalf("não foi possível verificar ausência de auditoria: %v", err)
	}
}

// Testa a busca de ponta a ponta no binário real, sem depender dos detalhes
// de renderização do formulário para preencher parâmetros conhecidos.
func TestSearchFindsLocalMatchInPTY(t *testing.T) {
	// Cenário: PTY-FLOW-010 — Encontra ocorrência em arquivo local pelo terminal
	// Dado um arquivo de logs real em diretório isolado
	// Quando logs search pesquisar uma expressão existente
	// Então deve apresentar a linha correspondente
	// E não deve tentar conexão remota

	env, base := isolatedEnvironment(t)

	const nomeArquivo = "incidente.log"

	path := filepath.Join(base, nomeArquivo)
	if err := os.WriteFile(path, []byte("INFO inicialização\nERROR falha de integração\n"), 0600); err != nil {
		t.Fatal(err)
	}

	tty := openTestTerminalAt(t, base, env, "logs", "search", "--path", nomeArquivo, "--query", "ERROR")
	tty.waitFor("Pesquisa concluída")

	if err := tty.finish(); err != nil {
		t.Fatalf("pesquisa local deve terminar com sucesso: %v\n%s", err, tty.transcript())
	}

	if !strings.Contains(tty.transcript(), "ERROR falha de integração") {
		t.Fatalf("busca deve localizar o erro real no arquivo: %s", tty.transcript())
	}

	if strings.Contains(tty.transcript(), "Conectando ao servidor") {
		t.Fatalf("busca local não deve abrir conexão remota: %s", tty.transcript())
	}
}

// Exercita a entrada do Huh no processo real. Cancelar antes do preenchimento
// não pode iniciar uma busca ou produzir sucesso falso.
func TestSearchPromptCancellationSkipsSearch(t *testing.T) {
	// Cenário: PTY-FLOW-011 — Cancela pesquisa no formulário sem declarar resultado
	// Dado um terminal real com formulário de busca aberto
	// Quando o operador interromper a entrada
	// Então a operação deve encerrar sem sucesso
	// E não deve avançar para validação dos argumentos ou anunciar pesquisa concluída

	env, base := isolatedEnvironment(t)
	tty := openTestTerminalAt(t, base, env, "logs", "search")
	tty.waitForReadyScreen(0, "enter next")
	tty.sendKeys("\x03")

	if err := tty.finish(); err == nil {
		t.Fatalf("formulário cancelado não pode concluir busca: %s", tty.transcript())
	}

	for _, prohibited := range []string{"--path e --query não podem ser vazios", "Logs · Search", "Pesquisa concluída"} {
		if strings.Contains(tty.transcript(), prohibited) {
			t.Fatalf("cancelamento não pode avançar para validação ou pesquisa (%q): %s", prohibited, tty.transcript())
		}
	}
}

func TestInitInteractiveCreatesSelectedOrg(t *testing.T) {
	// Cenário: PTY-FLOW-003 — Cria organização escolhida no terminal interativo
	// Dado um terminal real com a inicialização de organização aberta
	// Quando o operador informar o identificador solicitado
	// Então deve criar os arquivos esperados para a organização
	// E o manifesto deve preservar a identidade informada

	env, base := isolatedEnvironment(t)
	tty := openTestTerminal(t, env, "config", "init", "--label", "Equipe de Integração")
	tty.waitFor("Identificador da organização")
	tty.sendKeys("equipe-integracao\r")
	tty.waitFor("Estrutura criada")

	if err := tty.finish(); err != nil {
		t.Fatalf("a organização informada deve ser criada: %v\n%s", err, tty.transcript())
	}

	dir := filepath.Join(base, "orgs", "equipe-integracao")
	for _, filename := range []string{"index.yaml", "projects.yaml", "environments.yaml", "contexts.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, filename)); err != nil {
			t.Fatalf("o comando precisa criar %s: %v\n%s", filename, err, tty.transcript())
		}
	}

	raw, err := os.ReadFile(filepath.Join(dir, "index.yaml"))
	if err != nil || !strings.Contains(string(raw), "equipe-integracao") {
		t.Fatalf("manifesto deve registrar a identidade criada: %v / %s", err, raw)
	}
}

func TestUseInteractivePersistsAcrossRuns(t *testing.T) {
	// Cenário: PTY-FLOW-004 — Persiste contexto ativado entre processos da CLI
	// Dado um inventário v5 isolado e o formulário de seleção de contexto
	// Quando o operador confirmar a escolha no terminal
	// Então deve ativar o contexto escolhido
	// E uma nova invocação da CLI deve recuperar a seleção persistida

	env, base := isolatedEnvironment(t)
	path := isolatedV5Inventory(t, base)
	env = withEnvironmentVariable(env, "DEX_CONFIG", path)
	tty := openTestTerminal(t, env, "env", "use")
	tty.waitFor("Qual contexto deseja ativar?")
	tty.sendKeys("\r")
	tty.waitFor("Contexto ativo:")

	if err := tty.finish(); err != nil {
		t.Fatalf("a seleção do contexto deve concluir: %v\n%s", err, tty.transcript())
	}

	if !strings.Contains(tty.transcript(), "equipe/app/development") {
		t.Fatalf("o contexto selecionado não corresponde ao inventário: %s", tty.transcript())
	}

	// Uma segunda execução verifica o estado persistido, não somente a mensagem.
	cmd := exec.Command(dexBinary, "--json", "env", "show")
	cmd.Env = env

	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("a próxima execução não reconheceu o contexto ativo: %v\n%s", err, raw)
	}

	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil || result["name"] != "equipe/app/development" {
		t.Fatalf("o contexto não foi persistido para o próximo processo: %+v / %v / %s", result, err, raw)
	}
}

// A seleção de período é obrigatória em modo interativo. Cancelá-la deve
// interromper a operação antes de consultar inventário ou iniciar coleta.
func TestGetPeriodCancellationSkipsRemoteIO(t *testing.T) {
	// Cenário: PTY-FLOW-007 — Cancela escolha de período antes da coleta
	// Dado um terminal real na seleção de período de logs em dry-run
	// Quando o operador cancelar a escolha
	// Então deve interromper a operação
	// E não deve avançar para validação, coleta ou prévia de servidor

	env, base := isolatedEnvironment(t)
	tty := openTestTerminalAt(t, base, env, "logs", "get", "--dry-run")
	tty.waitForReadyScreen(0, "Período dos logs")
	tty.sendKeys("\x03")

	if err := tty.finish(); err == nil {
		t.Fatalf("cancelar período deve interromper a operação: %s", tty.transcript())
	}

	for _, prohibited := range []string{"Validando parâmetros", "Planejando coleta offline", "Prévia offline concluída", "Conectando ao servidor", "Coleta concluída"} {
		if strings.Contains(tty.transcript(), prohibited) {
			t.Fatalf("cancelamento não pode iniciar coleta nem prévia (%q): %s", prohibited, tty.transcript())
		}
	}
}

func TestGetPreviewSelectsPeriodOffline(t *testing.T) {
	// Cenário: PTY-FLOW-012 — Conclui prévia offline sem transferir arquivos
	// Dado um inventário de logs v5 e a escolha de período em dry-run
	// Quando o operador confirmar o período pelo terminal
	// Então deve finish a prévia sem conexão ou transferência
	// E não deve criar temporários de coleta

	env, base := isolatedEnvironment(t)
	env = withEnvironmentVariable(env, "DEX_CONFIG", isolatedV5LogsInventory(t, base))
	tty := openTestTerminal(t, env, "logs", "get", "--project", "app", "--env", "development", "--dry-run")
	tty.waitFor("Período dos logs")
	tty.sendKeys("\r")
	tty.waitFor("Prévia offline concluída")

	if err := tty.finish(); err != nil {
		t.Fatalf("prévia offline deve concluir sem conectar: %v\n%s", err, tty.transcript())
	}

	output := tty.transcript()
	if strings.Contains(output, "Conectando ao servidor") || strings.Contains(output, "Arquivo transferido") {
		t.Fatalf("prévia não pode abrir conexão ou afirmar transferência: %s", output)
	}

	entries, err := os.ReadDir(filepath.Join(base, "tmp"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("prévia não pode criar arquivos temporários de coleta: %v / %+v", err, entries)
	}
}

func TestSecretPromptInterruptionHidesSecret(t *testing.T) {
	// Cenário: PTY-FLOW-005 — Interrompe captura de senha sem anunciar armazenamento
	// Dado um terminal real com o formulário de credenciais aberto
	// Quando o operador interromper a entrada de senha
	// Então a operação deve terminar sem sucesso
	// E não deve apresentar confirmação de credencial armazenada

	env, _ := isolatedEnvironment(t)
	tty := openTestTerminal(t, env, "credentials", "set", "equipe/development/usuario")
	tty.waitFor("Senha de acesso")
	tty.sendKeys("\x03")

	if err := tty.finish(); err == nil {
		t.Fatalf("interrupção não pode registrar credencial: %s", tty.transcript())
	}

	if strings.Contains(tty.transcript(), "Credencial armazenada") {
		t.Fatalf("cancelamento não pode declarar que armazenou um segredo: %s", tty.transcript())
	}
}

func TestRemovePromptInterruptionPreservesSecret(t *testing.T) {
	// Cenário: PTY-FLOW-006 — Interrompe confirmação sem anunciar remoção
	// Dado um terminal real com a confirmação de remoção aberta
	// Quando o operador interromper o formulário
	// Então deve encerrar sem autorizar a exclusão
	// E não deve informar referência removida

	env, _ := isolatedEnvironment(t)
	tty := openTestTerminal(t, env, "credentials", "remove", "equipe/development/usuario")
	tty.waitFor("Remover a credencial")
	tty.sendKeys("\x03")

	if err := tty.finish(); err == nil {
		t.Fatalf("confirmação interrompida não pode autorizar exclusão: %s", tty.transcript())
	}

	if strings.Contains(tty.transcript(), "Referência removida") {
		t.Fatalf("cancelamento não pode anunciar remoção: %s", tty.transcript())
	}
}

// Quando o ambiente é fornecido, o Dex precisa solicitar somente o projeto.
// O resultado deve ser uma prévia real, sem qualquer conexão remota.
func TestListPreviewSelectsProjectInPTY(t *testing.T) {
	// Cenário: Seleciona projeto na prévia sem conectar ao servidor
	env, base := isolatedEnvironment(t)
	env = withEnvironmentVariable(env, "DEX_CONFIG", isolatedV5LogsInventory(t, base))
	tty := openTestTerminal(t, env, "logs", "list", "--env", "development", "--dry-run")
	tty.waitForReadyScreen(0, "┃ Projeto")
	tty.sendKeys("\r")
	tty.waitFor("192.0.2.10")

	if err := tty.finish(); err != nil {
		t.Fatalf("a seleção do projeto deve produzir uma prévia: %v\n%s", err, tty.transcript())
	}

	if strings.Contains(tty.transcript(), "Conectando ao servidor") {
		t.Fatalf("prévia após selecionar projeto não deve conectar: %s", tty.transcript())
	}
}

// Quando o projeto é conhecido, o Dex solicita somente o ambiente.
// Esta execução independente exercita o segundo formulário no PTY real.
func TestListPreviewSelectsEnvironmentInPTY(t *testing.T) {
	// Cenário: Seleciona ambiente na prévia sem conectar ao servidor
	env, base := isolatedEnvironment(t)
	env = withEnvironmentVariable(env, "DEX_CONFIG", isolatedV5LogsInventory(t, base))
	tty := openTestTerminal(t, env, "logs", "list", "--project", "app", "--dry-run")
	tty.waitForReadyScreen(0, "┃ Ambiente")
	tty.sendKeys("\r")
	tty.waitFor("192.0.2.10")

	if err := tty.finish(); err != nil {
		t.Fatalf("a seleção do ambiente deve produzir uma prévia: %v\n%s", err, tty.transcript())
	}

	if strings.Contains(tty.transcript(), "Conectando ao servidor") {
		t.Fatalf("prévia após selecionar ambiente não deve conectar: %s", tty.transcript())
	}
}
