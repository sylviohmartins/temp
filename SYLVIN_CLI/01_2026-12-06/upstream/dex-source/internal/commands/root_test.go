package commands

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	v5 "dex/internal/shared/inventory/v5"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"
	"github.com/spf13/cobra"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"dex/internal/commands/kit"
	getservice "dex/internal/commands/logs/get/service"
	"dex/internal/commands/logs/shared/testdata/testfixture"
	"dex/internal/core/config"
)

type searchRecord struct {
	Type  string `json:"type"`
	Match struct {
		File string `json:"file"`
		Line int    `json:"line"`
		Text string `json:"text"`
	} `json:"match"`
	Result struct {
		Files   int  `json:"files"`
		Matches int  `json:"matches"`
		Limited bool `json:"limited"`
	} `json:"result"`
}

type sftpTestEnvironment struct {
	listener    net.Listener
	server      *ssh.ServerConfig
	connections map[net.Conn]struct{}
	mu          sync.Mutex
	done        chan struct{}
	logs        string
	origin      string
	content     []byte
}

const inventoryWithEnvironments = `version: 2
servers:
  - name: app-dev-01
    protocol: sftp
    address: 192.0.2.10
    paths: [/var/log/app]
  - name: app-staging-01
    protocol: ftp
    address: 192.0.2.20
    allow_insecure: true
    paths: [/var/log/app]
contexts:
  - name: equipe/app/development
    source_refs: [app-dev-01]
  - name: equipe/app/staging
    source_refs: [app-staging-01]
`

func TestLogsNamespaceHelpSkipsRemoteIO(t *testing.T) {
	// Cenário: CLI-ROOT-001 — Mostra ações de logs sem consultar infraestrutura
	// Dado um namespace logs executado sem terminal interativo
	// Quando sua ajuda for solicitada
	// Então deve listar ações públicas sem acessar servidores

	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")

	root := NewRoot("test", "", "")

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"logs"})

	if err := root.Execute(); err != nil {
		t.Fatalf("consultar o namespace sem TTY não deve acessar infraestrutura: %v", err)
	}

	for _, action := range []string{"get", "list", "search"} {
		if !strings.Contains(output.String(), action) {
			t.Fatalf("ajuda do namespace deve apresentar %q: %q", action, output.String())
		}
	}
}

// Menus persistidos podem apontar para um namespace não registrado nesta versão.
// A navegação não deve substituí-lo por outro namespace.
func TestRootRejectsUnknownNamespace(t *testing.T) {
	// Cenário: CLI-ROOT-002 — Recusa namespace não registrado sem executar alternativa
	// Dado um comando desconhecido e outro namespace disponível
	// Quando o dispatcher receber a seleção inválida
	// Então deve informar comando desconhecido sem executar outra operação

	root := &cobra.Command{Use: "dex"}
	otherCalls := 0

	root.AddCommand(&cobra.Command{Use: "env", RunE: func(*cobra.Command, []string) error {
		otherCalls++
		return nil
	}})

	err := dispatchRootAction(root, "logs")
	if err == nil || otherCalls != 0 {
		t.Fatalf("namespace ausente não pode executar operação diferente: %v / execuções=%d", err, otherCalls)
	}

	if !strings.Contains(strings.ToLower(err.Error()), "unknown command") {
		t.Fatalf("deve informar uma ação não registrada: %v", err)
	}
}

func TestHostCommandsAdvertiseOnlyAvailableInspection(t *testing.T) {
	// Cenário: HOST-CLI-001 — Anuncia somente operações disponíveis do Host
	// Dado a árvore pública de comandos
	// Quando a ajuda do Host for consultada
	// Então somente inspect local deve estar disponível

	t.Setenv("NO_COLOR", "1")

	root := NewRoot("test", "", "")

	host, _, err := root.Find([]string{"host"})
	if err != nil || host.Name() != "host" {
		t.Fatalf("Host não registrado: %v", err)
	}

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetArgs([]string{"host", "--help"})

	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(output.String(), "inspect") || strings.Contains(output.String(), "doctor") || strings.Contains(output.String(), "processes") {
		t.Fatalf("ajuda incorreta: %q", output.String())
	}
}

// Um descritor de caractere permite exercitar a decisão de prompt sem abrir
// um formulário real. Nenhuma operação de cofre, rede ou configuração é feita.
func TestJSONCommandsRequireArguments(t *testing.T) {
	// Cenário: CLI-ROOT-003 — Não abre formulários em comandos JSON
	// Dado um terminal disponível e subcomando com saída JSON
	// Quando parâmetros obrigatórios não forem informados
	// Então deve retornar erro sem abrir formulário nem escrever texto

	t.Setenv("CI", "")
	t.Setenv("TERM", "xterm-256color")

	device, err := os.Open(os.DevNull)
	if err != nil {
		t.Skipf("dispositivo de caracteres indisponível: %v", err)
	}

	t.Cleanup(func() {
		if err := device.Close(); err != nil {
			t.Error(err)
		}
	})

	original := os.Stdin
	os.Stdin = device

	t.Cleanup(func() { os.Stdin = original })

	if !kit.Interactive() {
		t.Skip("ambiente não permite testar a decisão interativa")
	}

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		// Cenário: Recusa seleção JSON sem contexto obrigatório
		{"env use sem contexto", []string{"--json", "env", "use"}, "contexto obrigatório"},
		// Cenário: Recusa pesquisa JSON sem caminho e expressão
		{"logs search without arguments", []string{"--json", "logs", "search"}, "informe --path e --query"},
		// Cenário: Recusa remoção JSON sem confirmação
		{"credentials remove sem yes", []string{"--json", "credentials", "remove", "equipe/dev/user"}, "exige confirmação"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())

			root := NewRoot("v0.1.0", "", "")

			var output bytes.Buffer
			root.SetOut(&output)
			root.SetErr(&output)
			root.SetArgs(tc.args)

			err := root.Execute()
			if err == nil || !strings.Contains(err.Error(), tc.want) || output.Len() != 0 {
				t.Fatalf("--json não deve abrir formulário nem emitir texto: erro=%v saída=%q", err, output.String())
			}
		})
	}
}

func TestRootJSONRequiresSubcommand(t *testing.T) {
	// Cenário: CLI-ROOT-004 — Exige subcomando em JSON sem abrir menu principal
	// Dado uma invocação da raiz com --json sem ação explícita
	// Quando o executor tentar escolher a operação
	// Então deve recusar o pedido sem abrir menu ou emitir saída

	root := NewRoot("v0.1.0", "", "")
	if err := root.PersistentFlags().Set("json", "true"); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	root.SetOut(&output)

	asked := false

	err := runRootAction(root, nil, true, func(*string) error {
		asked = true
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "subcomando") || asked || output.Len() != 0 {
		t.Fatalf("modo JSON deve recusar menu antes de produzir saída: erro=%v, perguntou=%t, saída=%q", err, asked, output.String())
	}
}

func TestDocsJSONOmitsTerminalOutput(t *testing.T) {
	// Cenário: CLI-ROOT-005 — Emite somente JSON ao gerar documentação
	// Dado um destino válido para referência CLI com --json
	// Quando docs generate for executado
	// Então deve publicar resposta JSON válida sem texto de progresso

	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	destination := filepath.Join(t.TempDir(), "referencia")
	root := NewRoot("v0.1.0", "", "")

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"--json", "--verbose", "docs", "generate", "--output", destination})

	if err := root.Execute(); err != nil {
		t.Fatalf("geração de referência deveria concluir: %v", err)
	}

	var result map[string]string
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatalf("--json deve emitir somente objeto JSON: %q / %v", output.String(), err)
	}

	if len(result) != 1 || result["output"] != destination ||
		strings.Contains(output.String(), "Referência gerada em") ||
		strings.Contains(output.String(), "Auditoria") {
		t.Fatalf("saída estruturada não pode conter texto da operação: %q", output.String())
	}

	if file, err := os.Stat(filepath.Join(destination, "dex_logs_get.md")); err != nil || !file.Mode().IsRegular() {
		t.Fatalf("arquivo da referência precisa existir mesmo no modo JSON: %v", err)
	}
}

func TestDocsJSONRejectsInvalidDestination(t *testing.T) {
	// Cenário: CLI-ROOT-006 — Não anuncia documentação gerada após erro de destino
	// Dado uma geração de referência com destino inválido e saída JSON
	// Quando a publicação falhar
	// Então deve retornar erro sem objeto de sucesso

	t.Setenv("CI", "true")
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	destination := filepath.Join(t.TempDir(), "arquivo.md")
	if err := os.WriteFile(destination, []byte("preservar"), 0600); err != nil {
		t.Fatal(err)
	}

	root := NewRoot("v0.1.0", "", "")

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetArgs([]string{"--json", "docs", "generate", "--output", destination})

	if err := root.Execute(); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("destino inválido deve falhar: %v", err)
	}

	if output.Len() != 0 {
		t.Fatalf("erro JSON não pode emitir objeto de sucesso: %q", output.String())
	}

	data, err := os.ReadFile(destination)
	if err != nil || string(data) != "preservar" {
		t.Fatalf("arquivo existente deve ser preservado: %v", err)
	}
}

func TestNamespacesInCIShowHelpOnly(t *testing.T) {
	// Cenário: CLI-ROOT-007 — Exibe ajuda de namespace em CI sem executar ação
	// Dado um namespace acessado sem subcomando no ambiente CI
	// Quando sua execução for solicitada
	// Então deve apresentar ajuda pública sem modificar configurações

	for _, scenario := range []struct {
		name   string
		expect string
	}{
		// Cenário: Exibe ajuda de config sem inicializar inventário
		{name: "config", expect: "dex config init"},
		// Cenário: Exibe ajuda de env sem inicializar inventário
		{name: "env", expect: "dex env use"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			directory := prepareConfigExecution(t, "")

			output, err := executeDexConfig(t, "--no-input", scenario.name)
			if err != nil {
				t.Fatalf("um namespace sem ação em CI deve apresentar ajuda: %v", err)
			}

			if !bytes.Contains(output, []byte(scenario.expect)) {
				t.Fatalf("a ajuda do namespace deveria apresentar as ações públicas: %s", output)
			}

			if _, err := os.Stat(filepath.Join(directory, "config", "dex")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("consultar a ajuda não pode inicializar inventário: %v", err)
			}
		})
	}
}

func TestConfigPathReturnsXDGJSON(t *testing.T) {
	// Cenário: CLI-ROOT-008 — Retorna caminhos XDG em JSON válido
	// Dado uma configuração de caminhos do projeto
	// Quando config path for executado com JSON
	// Então deve produzir os caminhos resolvidos sem mensagens de terminal

	directory := prepareConfigExecution(t, "")

	raw, err := executeDexConfig(t, "--json", "--no-input", "config", "path")
	if err != nil {
		t.Fatalf("consulta dos caminhos deve funcionar: %v", err)
	}

	var paths map[string]string
	if err := json.Unmarshal(raw, &paths); err != nil {
		t.Fatalf("o comando deve imprimir somente JSON válido: %v; %q", err, raw)
	}

	expected := map[string]string{
		"orgs":  filepath.Join(directory, "config", "dex", "orgs"),
		"state": filepath.Join(directory, "state", "dex"),
		"data":  filepath.Join(directory, "data", "dex"),
		"audit": filepath.Join(directory, "state", "dex", "audit.log"),
	}
	for field, want := range expected {
		if got := paths[field]; got != want {
			t.Errorf("campo %s: esperado %q, recebido %q", field, want, got)
		}
	}

	if len(paths) != len(expected) {
		t.Fatalf("contrato JSON inesperado: %+v", paths)
	}

	if _, err := os.Stat(paths["orgs"]); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("consultar os caminhos não pode criar inventário: %v", err)
	}
}

func TestConfigInitPreservesExistingManifests(t *testing.T) {
	// Cenário: CLI-ROOT-009 — Cria manifestos privados e recusa reinicialização destrutiva
	// Dado uma organização nova com destino disponível
	// Quando config init for executado e repetido
	// Então deve criar manifestos privados sem sobrescrever os existentes

	directory := prepareConfigExecution(t, "")
	orgs := filepath.Join(directory, "orgs")
	t.Setenv("DEX_ORGS_DIR", orgs)

	raw, err := executeDexConfig(t, "--json", "--no-input", "config", "init", "equipe", "--label", "Equipe de desenvolvimento")
	if err != nil {
		t.Fatalf("inicialização da organização deve funcionar: %v", err)
	}

	var result config.InitResult
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("a inicialização deve retornar JSON válido: %v; %q", err, raw)
	}

	if result.Directory != filepath.Join(orgs, "equipe") || len(result.Files) != 4 {
		t.Fatalf("manifestos esperados não foram criados: %+v", result)
	}

	for _, file := range result.Files {
		if !strings.HasPrefix(file, result.Directory+string(filepath.Separator)) {
			t.Fatalf("manifesto fora do diretório autorizado: %s", file)
		}

		info, err := os.Stat(file)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("manifesto deve possuir permissão 0600: %s, %v", file, err)
		}
	}

	original, err := os.ReadFile(filepath.Join(result.Directory, "index.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(original, []byte("Equipe de desenvolvimento")) {
		t.Fatalf("o manifesto deve preservar o nome informado: %s", original)
	}

	if _, err := executeDexConfig(t, "--json", "--no-input", "config", "init", "equipe", "--label", "Outra equipe"); err == nil {
		t.Fatal("a inicialização repetida deve recusar sobrescrita")
	}

	actual, err := os.ReadFile(filepath.Join(result.Directory, "index.yaml"))
	if err != nil || !bytes.Equal(actual, original) {
		t.Fatalf("a inicialização recusada não pode alterar o manifesto existente: %v", err)
	}
}

func TestV5InitAndValidateWithoutServers(t *testing.T) {
	// Cenário: CLI-ROOT-010 — Inicializa e valida v5 sem consultar servidores
	// Dado um projeto sem servidores e com organização configurável
	// Quando o fluxo config init e validate for executado
	// Então deve criar os manifestos v5 e validar offline

	base := prepareConfigExecution(t, "")
	t.Setenv("DEX_ORGS_DIR", filepath.Join(base, "orgs"))

	created, err := executeDexConfig(t, "--json", "--no-input", "config", "init", "equipe", "--label", "Equipe")
	if err != nil {
		t.Fatal(err)
	}

	var result config.InitResult
	if err := json.Unmarshal(created, &result); err != nil {
		t.Fatalf("resultado da inicialização inválido: %v", err)
	}

	if len(result.Files) != 4 {
		t.Fatalf("init v5 deveria criar quatro manifestos: %+v", result)
	}

	for _, filename := range []string{"index.yaml", "projects.yaml", "environments.yaml", "contexts.yaml"} {
		if _, err := os.Stat(filepath.Join(result.Directory, filename)); err != nil {
			t.Fatalf("manifesto %s não foi criado: %v", filename, err)
		}
	}

	if _, err := os.Stat(filepath.Join(result.Directory, "servers")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("v5 não deve criar uma entidade servidor fictícia: %v", err)
	}

	validated, err := executeDexConfig(t, "--json", "--no-input", "config", "validate")
	if err != nil {
		t.Fatalf("init deve criar schema que validate aceita: %v", err)
	}

	var stats struct {
		Version       int `json:"version"`
		Organizations int `json:"organizations"`
		Projects      int `json:"projects"`
		Resources     int `json:"resources"`
		Contexts      int `json:"contexts"`
	}
	if err := json.Unmarshal(validated, &stats); err != nil {
		t.Fatalf("validate retornou JSON inválido: %s / %v", validated, err)
	}

	if stats.Version != 5 || stats.Organizations != 1 || stats.Projects != 0 ||
		stats.Resources != 0 || stats.Contexts != 0 {
		t.Fatalf("o inicializador não pode inventar recursos operacionais: %+v", stats)
	}
}

func TestConfigInitRequiresOrgInCI(t *testing.T) {
	// Cenário: CLI-ROOT-011 — Exige identificador de organização em CI
	// Dado uma inicialização sem ID de organização e sem interação
	// Quando config init for executado
	// Então deve pedir identificador sem criar diretórios

	directory := prepareConfigExecution(t, "")
	t.Setenv("DEX_ORGS_DIR", filepath.Join(directory, "orgs"))

	_, err := executeDexConfig(t, "--no-input", "config", "init")
	if err == nil || !strings.Contains(err.Error(), "informe a organização") {
		t.Fatalf("identificador ausente deve ser informado antes de criar arquivos: %v", err)
	}

	if _, err := os.Stat(filepath.Join(directory, "orgs")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("nenhuma organização deve ser criada sem identificador: %v", err)
	}
}

func TestConfigValidateReportsInsecureFTP(t *testing.T) {
	// Cenário: CLI-ROOT-012 — Reporta inventário v5 e riscos FTP em JSON
	// Dado um catálogo v5 válido com conexão FTP insegura declarada
	// Quando config validate produzir o diagnóstico
	// Então deve preservar o resumo e a indicação da conexão insegura

	prepareV5Execution(t, "ftp-nonproduction")

	raw, err := executeDexConfig(t, "--json", "--no-input", "config", "validate")
	if err != nil {
		t.Fatalf("inventário v5 válido deveria ser aceito: %v", err)
	}

	var result struct {
		Version       int `json:"version"`
		Organizations int `json:"organizations"`
		Projects      int `json:"projects"`
		Resources     int `json:"resources"`
		Connections   int `json:"connections"`
		Contexts      int `json:"contexts"`
		FTPInsecure   int `json:"ftp_insecure"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("validação deveria produzir JSON válido: %v; %q", err, raw)
	}

	if result.Version != 5 || result.Organizations != 1 || result.Projects != 1 ||
		result.Resources != 1 || result.Connections != 1 || result.Contexts != 1 || result.FTPInsecure != 1 {
		t.Fatalf("resumo v5 não representa o inventário: %+v", result)
	}
}

func TestConfigValidateRejectsMissingResource(t *testing.T) {
	// Cenário: CLI-ROOT-013 — Recusa referência a recurso inexistente em v5
	// Dado um inventário que aponta para recurso não cadastrado
	// Quando config validate for executado
	// Então deve informar o ID ausente em vez de declarar sucesso

	root := prepareV5Execution(t, "ftp-nonproduction")
	copyDir := t.TempDir()

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}

	for _, item := range entries {
		content, err := os.ReadFile(filepath.Join(root, item.Name()))
		if err != nil {
			t.Fatal(err)
		}

		if item.Name() == "logs.yaml" {
			content = bytes.Replace(content, []byte("host/portal-test"), []byte("host/nao-cadastrado"), 1)
		}

		if err := os.WriteFile(filepath.Join(copyDir, item.Name()), content, 0600); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("DEX_CONFIG", filepath.Join(copyDir, "index.yaml"))

	raw, err := executeDexConfig(t, "--json", "--no-input", "config", "validate")
	if err == nil || !strings.Contains(err.Error(), "nao-cadastrado") {
		t.Fatalf("recurso inexistente deve impedir validação: %v", err)
	}

	if len(bytes.TrimSpace(raw)) != 0 {
		t.Fatalf("validação reprovada não pode emitir JSON de sucesso: %q", raw)
	}
}

func TestEnvUseListShowPreservesJSONState(t *testing.T) {
	// Cenário: CLI-ROOT-014 — Preserva seleção ativa ao usar, listar e mostrar contexto
	// Dado um inventário v5 com contextos válidos
	// Quando env use, list e show forem executados em JSON
	// Então deve manter o contexto selecionado e o contrato estruturado

	prepareV5Contexts(t, "equipe", "app", "development", "staging")

	const selected = "equipe/app/development"

	raw, err := executeDexConfig(t, "--json", "--no-input", "env", "use", selected)
	if err != nil {
		t.Fatalf("contexto cadastrado deve ser ativado: %v", err)
	}

	var use struct {
		Active string `json:"active"`
	}
	if err := json.Unmarshal(raw, &use); err != nil || use.Active != selected {
		t.Fatalf("seleção JSON incorreta: %q / %v", raw, err)
	}

	assertEnvListing(t, selected)

	raw, err = executeDexConfig(t, "--json", "--no-input", "env", "show")
	if err != nil {
		t.Fatal(err)
	}

	var current v5.ContextView
	if err := json.Unmarshal(raw, &current); err != nil ||
		current.Name != selected || current.Environment != "development" ||
		current.Resources[0] != "host/host-development" || current.LogBindings != 1 {
		t.Fatalf("env show v5 não corresponde à seleção: %+v / %v", current, err)
	}

	raw, err = executeDexConfig(t, "--json", "--no-input", "env", "show", "equipe/app/staging")
	if err != nil {
		t.Fatal(err)
	}

	if err := json.Unmarshal(raw, &current); err != nil || current.Name != "equipe/app/staging" {
		t.Fatalf("seleção explícita incorreta: %+v / %v", current, err)
	}

	if active, err := config.Active(); err != nil || active != selected {
		t.Fatalf("env show não pode alterar estado ativo: %q / %v", active, err)
	}
}

func TestEnvShowPrefersExplicitContext(t *testing.T) {
	// Cenário: CLI-ROOT-015 — Prioriza contexto explícito sobre estado ativo
	// Dado um contexto informado explicitamente e um estado ativo inválido
	// Quando env show resolver a seleção
	// Então deve usar o contexto informado sem depender do estado anterior

	prepareV5Contexts(t, "equipe", "app", "development", "staging")

	state := filepath.Join(os.Getenv("XDG_STATE_HOME"), "dex", "context.json")
	if err := os.MkdirAll(filepath.Dir(state), 0700); err != nil {
		t.Fatal(err)
	}

	original := []byte("{\"name\":")
	if err := os.WriteFile(state, original, 0600); err != nil {
		t.Fatal(err)
	}

	for _, scenario := range []struct {
		name, want string
		args       []string
	}{
		// Cenário: Prioriza contexto informado por argumento sobre estado ativo inválido
		{"explicit context argument", "equipe/app/development", []string{"--json", "--no-input", "env", "show", "equipe/app/development"}},
		// Cenário: Prioriza contexto informado por flag sobre estado ativo inválido
		{"flag --context", "equipe/app/staging", []string{"--json", "--no-input", "--context", "equipe/app/staging", "env", "show"}},
		// Cenário: Prioriza argumento explícito sobre a flag de contexto
		{"argumento prevalece sobre flag", "equipe/app/development", []string{"--json", "--no-input", "--context", "equipe/app/staging", "env", "show", "equipe/app/development"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			assertExplicitContext(t, scenario.want, scenario.args)
		})
	}

	t.Run("without explicit selection", func(t *testing.T) {
		// Cenário: Reporta estado ativo corrompido sem seleção explícita
		raw, err := executeDexConfig(t, "--json", "--no-input", "env", "show")
		if err == nil || !strings.Contains(err.Error(), "unexpected end of JSON input") {
			t.Fatalf("contexto ativo corrompido deve ser reportado: %v", err)
		}

		var success v5.ContextView
		if json.Unmarshal(raw, &success) == nil && success.Name != "" {
			t.Fatalf("falha não pode gerar resultado JSON de sucesso: %s", raw)
		}
	})

	after, err := os.ReadFile(state)
	if err != nil || !bytes.Equal(original, after) {
		t.Fatalf("env show não deve reescrever estado persistido: %q / %v", after, err)
	}
}

func TestEnvUsePreservesStateOnUnknownContext(t *testing.T) {
	// Cenário: CLI-ROOT-016 — Preserva seleção quando env use recebe contexto ausente
	// Dado uma seleção ativa válida e contexto não cadastrado
	// Quando env use tentar ativar o nome inválido
	// Então deve retornar erro sem modificar a seleção anterior

	prepareV5Contexts(t, "equipe", "app", "development", "staging")

	const selected = "equipe/app/development"
	if err := config.SetActive(selected); err != nil {
		t.Fatal(err)
	}

	_, err := executeDexConfig(t, "--json", "--no-input", "env", "use", "equipe/app/production")
	if err == nil || !strings.Contains(err.Error(), "não encontrado na configuração") {
		t.Fatalf("ambiente não cadastrado não pode ser ativado: %v", err)
	}

	active, err := config.Active()
	if err != nil || active != selected {
		t.Fatalf("seleção inválida não pode sobrescrever a anterior: %q / %v", active, err)
	}
}

func TestEnvUseRequiresContextInCI(t *testing.T) {
	// Cenário: CLI-ROOT-017 — Recusa env use sem contexto no ambiente CI
	// Dado uma execução automatizada sem nome de contexto
	// Quando env use for executado
	// Então deve exigir seleção explícita sem persistir alterações

	prepareV5Contexts(t, "equipe", "app", "development", "staging")

	_, err := executeDexConfig(t, "--json", "--no-input", "env", "use")
	if err == nil || !strings.Contains(err.Error(), "contexto obrigatório") {
		t.Fatalf("automação deve exigir o contexto explicitamente: %v", err)
	}

	active, err := config.Active()
	if err != nil || active != "" {
		t.Fatalf("um comando inválido não pode selecionar ambiente: %q / %v", active, err)
	}
}

func TestEnvListReturnsEmptyContexts(t *testing.T) {
	// Cenário: CLI-ROOT-018 — Não inventa contextos para projeto somente SCM
	// Dado um projeto v5 sem contextos de execução
	// Quando env list produzir JSON
	// Então deve retornar lista vazia e nenhum contexto ativo

	prepareV5Execution(t, "repo-only")

	raw, err := executeDexConfig(t, "--json", "--no-input", "env", "list")
	if err != nil {
		t.Fatalf("projeto sem contexto deve ser válido: %v", err)
	}

	var result struct {
		Active   string           `json:"active"`
		Contexts []v5.ContextView `json:"contexts"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || result.Active != "" || len(result.Contexts) != 0 {
		t.Fatalf("projeto apenas SCM não pode criar contexto artificial: %s / %v", raw, err)
	}
}

func TestConfigValidateShowsFTPWarning(t *testing.T) {
	// Cenário: CLI-ROOT-019 — Apresenta risco FTP em saída textual sem ANSI
	// Dado um inventário com FTP sem TLS explicitamente configurado
	// Quando config validate produzir a saída textual
	// Então deve informar os avisos de segurança sem controles ANSI

	prepareV5Execution(t, "ftp-nonproduction")

	output, err := executeDexConfig(t, "--no-input", "config", "validate")
	if err != nil {
		t.Fatalf("validação v5 textual deve funcionar: %v", err)
	}

	for _, expected := range []string{
		"Inventário válido",
		"1 recursos",
		"1 contextos",
		"1 vínculo",
		"1 conexão(ões) FTP sem TLS",
		"allow_insecure",
	} {
		if !bytes.Contains(output, []byte(expected)) {
			t.Errorf("informação %q deveria aparecer na validação: %s", expected, output)
		}
	}

	if bytes.Contains(output, []byte("\x1b[")) {
		t.Fatal("a execução em CI com NO_COLOR não pode emitir códigos ANSI")
	}
}

func TestConfigValidateVerboseAddsDetails(t *testing.T) {
	// Cenário: CLI-ROOT-020 — Restringe detalhes de validação ao modo verbose
	// Dado um inventário válido e dois modos de saída
	// Quando config validate for executado normal e verbose
	// Então deve mostrar detalhes adicionais somente no modo verbose

	prepareV5Execution(t, "ftp-nonproduction")

	normal, err := executeDexConfig(t, "--no-input", "config", "validate")
	if err != nil {
		t.Fatal(err)
	}

	verbose, err := executeDexConfig(t, "--verbose", "--no-input", "config", "validate")
	if err != nil {
		t.Fatal(err)
	}

	if bytes.Contains(normal, []byte("Formato v5")) {
		t.Fatalf("detalhes devem permanecer opcionais: %s", normal)
	}

	if !bytes.Contains(verbose, []byte("Formato v5")) ||
		!bytes.Contains(verbose, []byte("1 projetos")) {
		t.Fatalf("--verbose deve apresentar detalhes v5: %s", verbose)
	}

	for _, output := range [][]byte{normal, verbose} {
		if bytes.Count(output, []byte("1 recursos")) != 1 ||
			bytes.Count(output, []byte("1 contextos")) != 1 ||
			bytes.Count(output, []byte("allow_insecure")) != 1 {
			t.Fatalf("totais e avisos devem aparecer uma vez: %s", output)
		}
	}
}

func TestEnvListMarksActiveWithoutWrites(t *testing.T) {
	// Cenário: CLI-ROOT-021 — Marca contexto ativo sem modificar catálogo
	// Dado um inventário com seleção ativa persistida
	// Quando env list gerar a saída textual
	// Então deve identificar a seleção atual sem alterar a configuração

	prepareV5Contexts(t, "equipe", "app", "development", "staging")

	const selected = "equipe/app/development"
	if err := config.SetActive(selected); err != nil {
		t.Fatal(err)
	}

	output, err := executeDexConfig(t, "--no-input", "env", "list")
	if err != nil {
		t.Fatalf("a listagem textual deveria funcionar: %v", err)
	}

	if !bytes.Contains(output, []byte("* "+selected)) ||
		!bytes.Contains(output, []byte("equipe/app/staging")) ||
		!bytes.Contains(output, []byte("1 recurso(s) · 1 vínculo(s)")) {
		t.Fatalf("a listagem deveria mostrar os contextos e destacar o selecionado: %s", output)
	}

	active, err := config.Active()
	if err != nil || active != selected {
		t.Fatalf("a listagem não deve alterar o contexto: %q / %v", active, err)
	}
}

func TestEnvShowDisplaysSelectedResources(t *testing.T) {
	// Cenário: CLI-ROOT-022 — Mostra somente recursos do contexto selecionado
	// Dado um inventário com recursos de contextos diferentes
	// Quando env show apresentar a seleção atual
	// Então deve listar os vínculos autorizados sem incluir recursos de outro ambiente

	prepareV5Contexts(t, "equipe", "app", "development", "staging")

	output, err := executeDexConfig(t, "--no-input", "env", "show", "equipe/app/development")
	if err != nil {
		t.Fatal(err)
	}

	for _, expected := range []string{"equipe/app/development", "Ambiente", "development", "host/host-development", "Vínculos"} {
		if !bytes.Contains(output, []byte(expected)) {
			t.Errorf("recurso ou vínculo não apresentado (%q): %s", expected, output)
		}
	}

	if bytes.Contains(output, []byte("host-staging")) {
		t.Fatalf("contexto não deve exibir recursos de outro ambiente: %s", output)
	}
}

func TestEnvShowRequiresActiveContext(t *testing.T) {
	// Cenário: CLI-ROOT-023 — Exige contexto ativo para env show sem nome
	// Dado um catálogo sem seleção ativa
	// Quando env show for executado sem contexto explícito
	// Então deve retornar erro solicitando seleção

	prepareV5Contexts(t, "equipe", "app", "development", "staging")

	_, err := executeDexConfig(t, "--json", "--no-input", "env", "show")
	if err == nil || !strings.Contains(err.Error(), "nenhum contexto ativo") {
		t.Fatalf("o comando deve solicitar um contexto antes de apresentar detalhes: %v", err)
	}
}

func TestConfigPathTextDoesNotWrite(t *testing.T) {
	// Cenário: CLI-ROOT-024 — Consulta caminhos em texto sem criar arquivos
	// Dado uma instalação sem diretório de configuração criado
	// Quando config path for exibido em texto
	// Então deve apresentar locais resolvidos sem inicializar o projeto

	base := prepareConfigExecution(t, "")

	output, err := executeDexConfig(t, "--no-input", "config", "path")
	if err != nil {
		t.Fatal(err)
	}

	for _, piece := range []string{"Config · Path", "catálogo v5", "Organizações", "State", "Data", "Audit",
		filepath.Join(base, "config", "dex", "orgs"), filepath.Join(base, "state", "dex")} {
		if !bytes.Contains(output, []byte(piece)) {
			t.Fatalf("ajuda de localização deveria incluir %q: %s", piece, output)
		}
	}

	if _, err := os.Stat(filepath.Join(base, "config", "dex")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("config path não pode inicializar diretório no primeiro uso: %v", err)
	}
}

func TestConfigPathHonorsOrgDirOverride(t *testing.T) {
	// Cenário: CLI-ROOT-025 — Respeita override explícito da pasta de organizações
	// Dado uma variável DEX_ORGS_DIR apontando para caminho alternativo
	// Quando config path resolver o destino
	// Então deve priorizar o override sem criar o diretório

	base := prepareConfigExecution(t, "")
	override := filepath.Join(base, "catalogos", "operacao")
	t.Setenv("DEX_ORGS_DIR", override)

	raw, err := executeDexConfig(t, "--json", "--no-input", "config", "path")
	if err != nil {
		t.Fatal(err)
	}

	var result map[string]string
	if err := json.Unmarshal(raw, &result); err != nil || result["orgs"] != override {
		t.Fatalf("DEX_ORGS_DIR deve prevalecer sobre XDG, sem reescrever paths: %+v / %v", result, err)
	}

	if _, err := os.Stat(override); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("apenas consultar caminhos não deve criar organização: %v", err)
	}
}

func TestConfigInitTextUsesDefaultLabel(t *testing.T) {
	// Cenário: CLI-ROOT-026 — Inicializa organização com rótulo padrão em texto
	// Dado um identificador válido sem nome amigável personalizado
	// Quando config init criar a organização
	// Então deve persistir o rótulo padrão e apresentar o destino criado

	base := prepareConfigExecution(t, "")
	orgs := filepath.Join(base, "orgs")
	t.Setenv("DEX_ORGS_DIR", orgs)

	output, err := executeDexConfig(t, "--verbose", "--no-input", "config", "init", "engenharia")
	if err != nil {
		t.Fatal(err)
	}

	for _, piece := range []string{"Config · Init", "Estrutura criada", "Organize projetos, ambientes e contextos", "engenharia"} {
		if !bytes.Contains(output, []byte(piece)) {
			t.Fatalf("mensagem de criação deveria conter %q: %s", piece, output)
		}
	}

	data, err := os.ReadFile(filepath.Join(orgs, "engenharia", "index.yaml"))
	if err != nil || !bytes.Contains(data, []byte("label: \"engenharia\"")) {
		t.Fatalf("sem --label o manifesto deve usar identificador amigável: %s / %v", data, err)
	}
}

func TestConfigInitDefaultsToXDG(t *testing.T) {
	// Cenário: CLI-ROOT-027 — Usa XDG ao inicializar organização sem override
	// Dado um ambiente com HOME e sem DEX_ORGS_DIR
	// Quando config init for executado
	// Então deve criar a organização no caminho XDG esperado

	base := prepareConfigExecution(t, "")

	output, err := executeDexConfig(t, "--json", "--no-input", "config", "init", "time-platform")
	if err != nil {
		t.Fatal(err)
	}

	var result config.InitResult
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatal(err)
	}

	expected := filepath.Join(base, "config", "dex", "orgs", "time-platform")
	if result.Directory != expected {
		t.Fatalf("caminho padrão de organizações incorreto: %s; esperado %s", result.Directory, expected)
	}

	info, err := os.Stat(expected)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatalf("organização deve ser criada no padrão XDG com privacidade: %v / %v", info, err)
	}
}

func TestConfigInitRejectsInvalidOrgID(t *testing.T) {
	// Cenário: CLI-ROOT-028 — Recusa identificador inválido antes de criar manifestos
	// Dado um ID de organização com caracteres ou formato proibidos
	// Quando config init validar a entrada
	// Então deve retornar erro sem criar diretório ou manifesto

	base := prepareConfigExecution(t, "")
	orgs := filepath.Join(base, "orgs")
	t.Setenv("DEX_ORGS_DIR", orgs)

	for _, id := range []string{"../fora", "Time Platform", "_projeto", "acentuação"} {
		_, err := executeDexConfig(t, "--json", "--no-input", "config", "init", id)
		if err == nil || !strings.Contains(err.Error(), "ID da organização") {
			t.Fatalf("identificador inseguro %q deve ser rejeitado: %v", id, err)
		}
	}

	if _, err := os.Stat(orgs); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("validação de ID deve acontecer antes de criar diretórios: %v", err)
	}
}

func TestV5LogsPreviewStaysOffline(t *testing.T) {
	// Cenário: CLI-ROOT-029 — Mantém prévia de logs offline no fluxo v5
	// Dado um contexto v5 selecionado com origem de logs declarada
	// Quando a prévia de coleta for solicitada
	// Então deve apresentar fonte e raiz sem abrir conexões

	prepareV5Contexts(t, "acme", "api", "development", "production")
	// Regressão temporária do consumidor de logs ainda não migrado.
	// A seleção de contextos do novo comando env já usa somente v5.
	const active = "acme/api/development"
	if err := config.SetActive(active); err != nil {
		t.Fatal(err)
	}

	out, err := executeDexConfig(t, "--json", "--no-input", "logs", "list",
		"--project", "api", "--env", "development", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}

	var planned struct {
		Status        string `json:"status"`
		RemoteChecked bool   `json:"remote_checked"`
		Entries       []struct {
			Server string `json:"server"`
			Path   string `json:"path"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(out, &planned); err != nil ||
		planned.Status != "planned" || planned.RemoteChecked ||
		len(planned.Entries) != 1 ||
		planned.Entries[0].Server != "host-development" ||
		planned.Entries[0].Path != "/var/log/app" {
		t.Fatalf("prévia não deve estabelecer conexão e precisa preservar fonte e raiz: %s / %v", out, err)
	}

	out, err = executeDexConfig(t, "--json", "--no-input", "logs", "get",
		"--project", "api", "--env", "development", "--last", "1d",
		"--mode", "files", "--archive", "zip", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(out, []byte(`"dry_run": true`)) ||
		!bytes.Contains(out, []byte(`"archive": "zip"`)) ||
		!bytes.Contains(out, []byte("host-development.example.org")) {
		t.Fatalf("prévia da coleta deve preservar opções sem ler servidor: %s", out)
	}

	if got, err := config.Active(); err != nil || got != active {
		t.Fatalf("consultas e prévias não devem alterar contexto ativo: %q / %v", got, err)
	}
}

func TestV5EnvSwitchDoesNotRewriteCatalog(t *testing.T) {
	// Cenário: CLI-ROOT-030 — Troca contexto sem reescrever catálogo v5
	// Dado um catálogo v5 com múltiplos ambientes
	// Quando env use selecionar outro contexto
	// Então deve atualizar o estado ativo sem alterar manifestos

	directory := prepareV5Contexts(t, "acme", "api", "development", "production")
	manifest := filepath.Join(directory, "resources.yaml")

	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := executeDexConfig(t, "--no-input", "env", "use", "acme/api/development"); err != nil {
		t.Fatal(err)
	}

	if _, err := executeDexConfig(t, "--no-input", "env", "use", "acme/api/production"); err != nil {
		t.Fatal(err)
	}

	after, err := os.ReadFile(manifest)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("troca de contexto não deve modificar catálogo v5: %v", err)
	}

	if active, err := config.Active(); err != nil || active != "acme/api/production" {
		t.Fatalf("produção deveria estar ativa: %q / %v", active, err)
	}

	out, err := executeDexConfig(t, "--json", "--no-input", "env", "show")
	if err != nil {
		t.Fatal(err)
	}

	var selected v5.ContextView
	if err := json.Unmarshal(out, &selected); err != nil ||
		selected.Tier != "production" || selected.Name != "acme/api/production" ||
		len(selected.Resources) != 1 || selected.Resources[0] != "host/host-production" {
		t.Fatalf("produção não deve herdar recursos de development: %v / %s", err, out)
	}
}

func TestV5EnvSwitchRejectsUnknownContext(t *testing.T) {
	// Cenário: CLI-ROOT-031 — Preserva estado ativo após seleção v5 inválida
	// Dado um contexto ativo válido e nomes não cadastrados
	// Quando a seleção inválida for tentada
	// Então deve recusar a troca e manter o contexto anterior

	prepareV5Contexts(t, "acme", "api", "development", "production")

	if _, err := executeDexConfig(t, "--no-input", "env", "use", "acme/api/development"); err != nil {
		t.Fatal(err)
	}

	for _, attempt := range []string{"acme/api/homologation", "acme/outro/development", "../segredo"} {
		if _, err := executeDexConfig(t, "--json", "--no-input", "env", "use", attempt); err == nil {
			t.Fatalf("contexto inválido ou ausente não pode ser ativado: %s", attempt)
		}

		if name, err := config.Active(); err != nil || name != "acme/api/development" {
			t.Fatalf("seleção inválida não pode substituir estado ativo: %q / %v", name, err)
		}
	}
}

func TestV5LogsGetRejectsCorruptCatalog(t *testing.T) {
	// Cenário: CLI-ROOT-032 — Bloqueia coleta quando inventário v5 está corrompido
	// Dado um manifesto que não corresponde ao schema v5
	// Quando um comando de coleta ou prévia validar o catálogo
	// Então deve rejeitar a operação sem emitir resultado de sucesso

	directory := prepareV5Contexts(t, "acme", "api", "development", "production")
	if err := os.WriteFile(filepath.Join(directory, "contexts.yaml"), []byte("contexts: [\n"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"logs", "list", "--project", "api", "--env", "development", "--dry-run"},
		{"logs", "get", "--project", "api", "--env", "development", "--last", "1d", "--dry-run"},
	} {
		full := append([]string{"--json", "--no-input"}, args...)

		out, err := executeDexConfig(t, full...)
		if err == nil || !strings.Contains(err.Error(), "schema") || bytes.Contains(out, []byte(`"status": "success"`)) {
			t.Fatalf("inventário corrompido deve bloquear comando %v: %v / %s", args, err, out)
		}
	}
}

func TestV5ReinitPreservesManifests(t *testing.T) {
	// Cenário: CLI-ROOT-033 — Preserva manifestos na repetição de init v5
	// Dado uma organização previamente criada e personalizada
	// Quando a inicialização for solicitada novamente
	// Então deve recusar a substituição e preservar arquivos existentes

	directory := prepareV5Contexts(t, "acme", "api", "development", "production")
	manifest := filepath.Join(directory, "projects.yaml")

	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := executeDexConfig(t, "--json", "--no-input", "config", "init", "acme"); err == nil {
		t.Fatal("inicialização repetida não pode sobrescrever organização")
	}

	after, err := os.ReadFile(manifest)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("config init repetido não pode modificar projeto cadastrado: %v", err)
	}

	if _, err := os.Stat(manifest); errors.Is(err, os.ErrNotExist) {
		t.Fatal("manifesto existente não pode ser excluído")
	}
}

func TestV5EnvRejectsCorruptCatalog(t *testing.T) {
	// Cenário: CLI-ROOT-034 — Impede comandos env com inventário v5 inválido
	// Dado um catálogo v5 com schema corrompido
	// Quando comandos de ambiente forem executados
	// Então deve propagar a falha sem produzir seleção parcial

	directory := prepareV5Contexts(t, "acme", "api", "development", "production")

	manifest := filepath.Join(directory, "contexts.yaml")
	if err := os.WriteFile(manifest, []byte("contexts: [\n"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"env", "list"}, {"env", "show", "acme/api/development"}, {"env", "use", "acme/api/development"},
	} {
		raw, err := executeDexConfig(t, append([]string{"--json", "--no-input"}, args...)...)
		if err == nil || !strings.Contains(err.Error(), "schema") || len(bytes.TrimSpace(raw)) != 0 {
			t.Fatalf("schema v5 corrompido deve bloquear %v: %v / %s", args, err, raw)
		}
	}

	if active, err := config.Active(); err != nil || active != "" {
		t.Fatalf("falha não pode persistir contexto: %q / %v", active, err)
	}
}

func TestDocsGenerateOnlyPublicCommands(t *testing.T) {
	// Cenário: CLI-ROOT-035 — Publica documentação apenas de comandos públicos
	// Dado uma CLI com comandos públicos e executores operacionais
	// Quando docs generate criar a referência
	// Então deve gerar páginas públicas sem executar as operações

	t.Setenv("NO_COLOR", "1")
	t.Setenv("CI", "true")
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	directory := filepath.Join(t.TempDir(), "reference")
	root := NewRoot("v0.1.0", "", "")

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"docs", "generate", "--output", directory, "--no-input"})

	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(output.String(), "Referência gerada em "+directory) {
		t.Fatalf("o comando deve indicar a pasta gerada: %s", output.String())
	}

	for _, name := range []string{
		"dex.md", "dex_logs.md", "dex_logs_get.md", "dex_logs_list.md",
		"dex_logs_search.md", "dex_config.md", "dex_config_validate.md",
		"dex_env.md", "dex_credentials.md", "dex_credentials_status.md",
		"dex_credentials_remove.md",
	} {
		raw, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			t.Fatalf("%s não foi gerado: %v", name, err)
		}

		if len(raw) == 0 || !strings.HasPrefix(string(raw), "# dex") ||
			bytes.Contains(raw, []byte("\x1b[")) {
			t.Fatalf("%s deve possuir documentação em Markdown sem ANSI", name)
		}
	}

	if _, err := os.Stat(filepath.Join(directory, "dex_logs_doctor.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("comando removido não deve aparecer na referência: %v", err)
	}
}

func TestDocsGenerateIsIdempotent(t *testing.T) {
	// Cenário: CLI-ROOT-036 — Preserva conteúdo na regeneração da referência
	// Dado uma referência CLI gerada anteriormente sem alterações
	// Quando docs generate for executado novamente
	// Então deve manter documentos e referências com conteúdo idêntico

	t.Setenv("NO_COLOR", "1")
	t.Setenv("CI", "true")
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	directory := filepath.Join(t.TempDir(), "reference")

	executar := func() error {
		root := NewRoot("v0.1.0", "", "")

		var output bytes.Buffer
		root.SetOut(&output)
		root.SetErr(&output)
		root.SetArgs([]string{"docs", "generate", "--output", directory, "--no-input"})

		return root.Execute()
	}
	if err := executar(); err != nil {
		t.Fatal(err)
	}

	before, err := os.ReadFile(filepath.Join(directory, "dex_logs_get.md"))
	if err != nil {
		t.Fatal(err)
	}

	if err := executar(); err != nil {
		t.Fatal(err)
	}

	after, err := os.ReadFile(filepath.Join(directory, "dex_logs_get.md"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("regeração sem mudanças deve manter o mesmo conteúdo: %v", err)
	}
}

func TestDocsGenerateRejectsFileDestination(t *testing.T) {
	// Cenário: CLI-ROOT-037 — Recusa sobrescrever arquivo existente na geração de docs
	// Dado um arquivo regular ocupando o diretório de documentação
	// Quando docs generate for executado
	// Então deve rejeitar o destino e preservar o conteúdo existente

	t.Setenv("XDG_STATE_HOME", t.TempDir())
	original := filepath.Join(t.TempDir(), "arquivo.md")

	content := []byte("não sobrescrever arquivo fora de um diretório")
	if err := os.WriteFile(original, content, 0600); err != nil {
		t.Fatal(err)
	}

	root := NewRoot("v0.1.0", "", "")

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"docs", "generate", "--output", original, "--no-input"})

	if err := root.Execute(); err == nil {
		t.Fatal("destino não é um diretório")
	}

	after, err := os.ReadFile(original)
	if err != nil || !bytes.Equal(content, after) {
		t.Fatalf("geração reprovada não pode alterar arquivo existente: %v", err)
	}
}

func TestLogsGetValidatesPeriodBeforeInventory(t *testing.T) {
	// Cenário: CLI-ROOT-038 — Valida período antes de carregar o inventário
	// Dado um pedido logs get com período inválido
	// Quando o comando iniciar a coleta
	// Então deve rejeitar a opção antes de consultar o catálogo

	t.Setenv("DEX_CONFIG", filepath.Join(t.TempDir(), "missing.yaml"))

	_, err := executeLogsTest(t, "logs", "get", "--project", "app", "--env", "development",
		"--last", "invalid", "--dry-run", "--no-input")
	if err == nil || !strings.Contains(err.Error(), "período") {
		t.Fatalf("expected an invalid period before inventory loading, got %v", err)
	}
}

func TestLogsListRejectsUnauthorizedPath(t *testing.T) {
	// Cenário: CLI-ROOT-039 — Recusa listagem fora das raízes autorizadas
	// Dado um pedido logs list com caminho externo ao inventário
	// Quando a origem for validada
	// Então deve rejeitar o acesso sem consultar servidor

	localLogsFixture(t)

	_, err := executeLogsTest(t, "logs", "list", "--project", "app", "--env", "development",
		"--path", "/var/log/unknown", "--dry-run", "--no-input")
	if err == nil || !strings.Contains(err.Error(), "não está autorizado") {
		t.Fatalf("esperada rejeição de caminho fora do inventário, recebido: %v", err)
	}
}

func TestLogsSearchValidatesRegexBeforePath(t *testing.T) {
	// Cenário: CLI-ROOT-040 — Valida regex de pesquisa antes de verificar o caminho
	// Dado um padrão de busca regular inválido
	// Quando logs search processar os argumentos
	// Então deve reportar erro da regex antes de abrir arquivos

	_, err := executeLogsTest(t, "logs", "search", "--path",
		filepath.Join(t.TempDir(), "missing.log"), "--query", "[",
		"--regex", "--no-input")
	if err == nil || !strings.Contains(err.Error(), "error parsing regexp") {
		t.Fatalf("expected regex validation before checking path, got %v", err)
	}
}

func TestLogsSearchRejectsMissingFile(t *testing.T) {
	// Cenário: CLI-ROOT-041 — Recusa arquivo de pesquisa local inexistente
	// Dado um caminho para arquivo local ausente
	// Quando logs search tentar consultar a origem
	// Então deve retornar erro de arquivo inexistente

	path := filepath.Join(t.TempDir(), "missing.log")

	_, err := executeLogsTest(t, "logs", "search", "--path", path, "--query", "ERROR", "--no-input")
	if err == nil || !os.IsNotExist(err) {
		t.Fatalf("expected a missing local file error, got %v", err)
	}
}

func TestLogsGetDryRunReportsPendingRemoteAuth(t *testing.T) {
	// Cenário: CLI-ROOT-042 — Informa autenticação pendente na prévia estruturada
	// Dado um inventário com credenciais remotas ainda indisponíveis
	// Quando logs get executar dry-run em JSON
	// Então deve indicar que nenhuma conexão ou transferência ocorreu

	localLogsFixture(t)

	out, err := executeLogsTest(t, "logs", "get", "--project", "app", "--env", "development",
		"--last", "1h", "--dry-run", "--json", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out, `"dry_run": true`) ||
		!strings.Contains(out, "Nenhuma conexão ou transferência foi executada.") {
		t.Fatalf("prévia JSON deve manter os avisos do contrato estruturado: %s", out)
	}
}

func TestLogsGetRequiresRemoteAuth(t *testing.T) {
	// Cenário: CLI-ROOT-043 — Recusa coleta real sem autenticação configurada
	// Dado um inventário com origem que exige credencial ausente
	// Quando logs get tentar executar realmente
	// Então deve rejeitar a conexão antes de publicar dados

	invalidateV5FixtureAuth(t, localLogsFixture(t))

	_, err := executeLogsTest(t, "logs", "get",
		"--project", "app", "--env", "development", "--last", "1h",
		"--output", t.TempDir(), "--json", "--no-input")
	if err == nil || !strings.Contains(err.Error(), "schema") {
		t.Fatalf("a coleta real deve recusar fonte sem autenticação antes de conectar: %v", err)
	}
}

func TestLogsGetRejectsUnsupportedRemoteDestination(t *testing.T) {
	// Cenário: CLI-ROOT-044 — Recusa destino remoto não disponível no contrato da CLI
	// Dado um pedido de logs get com opção remota ainda não suportada
	// Quando o comando validar o destino
	// Então deve informar indisponibilidade sem iniciar transferência

	localLogsFixture(t)

	_, err := executeLogsTest(t, "logs", "get",
		"--project", "app", "--env", "development", "--last", "1h",
		"--to", "host-02", "--json", "--no-input")
	if err == nil || !strings.Contains(err.Error(), "--to ainda não disponível") {
		t.Fatalf("a transferência remota deve permanecer indisponível: %v", err)
	}
}

func TestLogsGetWarningsAvoidVerboseDuplication(t *testing.T) {
	// Cenário: CLI-ROOT-045 — Mostra avisos úteis sem rótulos repetidos
	// Dado uma prévia de coleta com avisos para o operador
	// Quando logs get renderizar a saída normal
	// Então deve mostrar informações compreensíveis sem repetir rótulos vazios

	localLogsFixture(t)

	output, err := executeLogsTest(t, "logs", "get", "--project", "app", "--env", "development",
		"--last", "1h", "--dry-run", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(output, "Observação") {
		t.Fatalf("não deve exibir rótulos genéricos sem mensagem: %s", output)
	}

	for _, expected := range []string{
		"Plano pronto · 1 servidor · sem conexão remota ou transferência",
	} {
		if !strings.Contains(output, expected) {
			t.Fatalf("informação %q não foi exibida: %s", expected, output)
		}
	}

	if strings.Count(output, "sem conexão remota ou transferência") != 1 ||
		strings.Contains(output, "Nenhuma conexão ou transferência foi executada.") {
		t.Fatalf("a prévia deve informar ausência de conexão apenas na conclusão, sem aviso duplicado: %s", output)
	}
}

func TestLogsListDryRunSkipsRemoteIO(t *testing.T) {
	// Cenário: CLI-ROOT-046 — Não consulta servidor ao executar prévia de listagem
	// Dado uma origem remota declarada no inventário
	// Quando logs list usar dry-run
	// Então deve apresentar planejamento sem efetuar conexão

	localLogsFixture(t)

	capturedOutput, err := executeLogsTest(t, "logs", "list", "--project", "app", "--env", "development",
		"--dry-run", "--json", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	for _, expected := range []string{`"remote_checked": false`, `"status": "planned"`, "/var/log/app"} {
		if !strings.Contains(capturedOutput, expected) {
			t.Errorf("prévia não contém %q: %s", expected, capturedOutput)
		}
	}
}

func TestLogsListRequiresAuthProfile(t *testing.T) {
	// Cenário: CLI-ROOT-047 — Recusa listagem remota sem perfil de autenticação
	// Dado um servidor remoto sem credencial requerida
	// Quando logs list tentar executar a consulta
	// Então deve rejeitar o schema antes da conexão

	invalidateV5FixtureAuth(t, localLogsFixture(t))

	_, err := executeLogsTest(t, "logs", "list", "--project", "app", "--env", "development",
		"--format", "json", "--no-input")
	if err == nil || !strings.Contains(err.Error(), "schema") {
		t.Fatalf("esperada validação de autenticação antes da conexão, recebido: %v", err)
	}
}

func TestLogsListDryRunShowsPlannedSteps(t *testing.T) {
	// Cenário: CLI-ROOT-048 — Distingue etapas reais de prévia offline
	// Dado uma listagem com modo dry-run habilitado
	// Quando os detalhes forem mostrados no terminal
	// Então deve apresentar etapas planejadas sem anunciar conexão concluída

	t.Setenv("NO_COLOR", "1")
	localLogsFixture(t)

	capturedOutput, err := executeLogsTest(t, "logs", "list",
		"--project", "app", "--env", "development",
		"--dry-run", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(capturedOutput, "  ● Listando logs · app / development\n") {
		t.Fatalf("tópico deve ser uma única linha, sem subtítulo:\n%s", capturedOutput)
	}

	stages := []string{
		"Parâmetros validados",
		"Projeto e ambiente selecionados",
		"Permissões de leitura verificadas",
		"Caminhos de logs autorizados",
		"Prévia validada",
	}
	anterior := -1

	for _, stage := range stages {
		position := strings.Index(capturedOutput, stage)
		if position <= anterior {
			t.Errorf("etapa ausente ou fora de ordem: %q\n%s", stage, capturedOutput)
		}

		anterior = position
	}

	for _, unwanted := range []string{
		"Conectado ao servidor", "Tamanhos dos arquivos conferidos",
		"Autenticação configurada", "● Logs · List",
	} {
		if strings.Contains(capturedOutput, unwanted) {
			t.Errorf("prévia não pode afirmar %q:\n%s", unwanted, capturedOutput)
		}
	}
}

func TestLogsListDemoStaysOffline(t *testing.T) {
	// Cenário: CLI-ROOT-049 — Não conecta durante demonstração do progresso
	// Dado um pedido de demonstração visual de listagem
	// Quando o progresso de exemplo for exibido
	// Então deve manter a execução offline sem consultas remotas

	t.Setenv("NO_COLOR", "1")
	localLogsFixture(t)

	capturedOutput, err := executeLogsTest(t, "logs", "list",
		"--project", "app", "--env", "development",
		"--dry-run", "--demo-progress", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	for _, expected := range []string{
		"Listando logs · app / development · demonstração",
		"Parâmetros validados",
		"Permissões de leitura verificadas",
		"Prévia validada · 1 fonte, sem conexão remota",
	} {
		if !strings.Contains(capturedOutput, expected) {
			t.Errorf("demonstração deveria conter %q: %s", expected, capturedOutput)
		}
	}

	for _, prohibited := range []string{"Conectado ao servidor", "Tamanhos dos arquivos conferidos"} {
		if strings.Contains(capturedOutput, prohibited) {
			t.Errorf("prévia afirmou operação remota %q: %s", prohibited, capturedOutput)
		}
	}
}

func TestLogsSearchTraversesTextAndGzip(t *testing.T) {
	// Cenário: CLI-ROOT-050 — Pesquisa texto e gzip em subdiretórios preservando origem
	// Dado uma árvore local com logs comuns e arquivos gzip
	// Quando logs search procurar eventos
	// Então deve devolver correspondências com arquivo, linha e resumo corretos

	t.Setenv("NO_COLOR", "1")
	dir := t.TempDir()
	plain := filepath.Join(dir, "app.log")
	compressed := filepath.Join(dir, "archived", "app.log.gz")

	writeSearchLog(t, plain, []byte("INFO ok\nERROR id=31764866876\nWARN aguardando\n"))
	writeSearchGzip(t, compressed, []byte("INFO rotacionado\nERROR id=31764866876\n"))

	output, err := executeLogsTest(t, "logs", "search", "--path", dir, "--query", "31764866876", "--json", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	records := decodeSearchResults(t, output)
	if len(records) != 3 {
		t.Fatalf("duas correspondências e um resumo eram esperados: %+v", records)
	}

	matches := map[string]int{
		records[0].Match.File: records[0].Match.Line,
		records[1].Match.File: records[1].Match.Line,
	}
	if len(matches) != 2 || matches[plain] != 2 || matches[compressed] != 2 {
		t.Fatalf("a pesquisa deve preservar arquivo e número real da linha: %+v", records)
	}

	summary := records[2].Result
	if summary.Files != 2 || summary.Matches != 2 || summary.Limited {
		t.Fatalf("resumo deveria representar os dois arquivos examinados: %+v", summary)
	}

	if _, err := os.Stat(filepath.Join(dir, "audit.log")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a pesquisa não deve criar arquivos na pasta consultada: %v", err)
	}
}

func TestLogsSearchIgnoresCaseInGzipRegex(t *testing.T) {
	// Cenário: CLI-ROOT-051 — Aplica regex case-insensitive em gzip
	// Dado um log comprimido com variações de letras maiúsculas
	// Quando logs search usar regex com ignore-case
	// Então deve localizar apenas as ocorrências esperadas

	filename := filepath.Join(t.TempDir(), "sistema.log.gz")
	writeSearchGzip(t, filename, []byte("INFO healthy\nerror status=503\nERROR status=504\n"))

	output, err := executeLogsTest(t, "logs", "search", "-p", filename, "-q", "ERROR status=50[34]", "--regex", "-i", "--json", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	records := decodeSearchResults(t, output)
	if len(records) != 3 || records[0].Match.Line != 2 || records[1].Match.Line != 3 ||
		records[2].Result.Files != 1 || records[2].Result.Matches != 2 {
		t.Fatalf("regex RE2 com ignore-case deve localizar as linhas corretas: %+v", records)
	}
}

func TestLogsSearchHonorsGlobalLimit(t *testing.T) {
	// Cenário: CLI-ROOT-052 — Respeita limite global sem perder resumo da pesquisa
	// Dado múltiplos arquivos com mais ocorrências que o limite
	// Quando a pesquisa atingir o máximo global
	// Então deve parar antes dos arquivos restantes e informar resumo

	dir := t.TempDir()
	writeSearchLog(t, filepath.Join(dir, "a.log"), []byte("ERROR um\nERROR dois\nERROR tres\n"))
	writeSearchLog(t, filepath.Join(dir, "b.log"), []byte("ERROR quatro\n"))

	output, err := executeLogsTest(t, "logs", "search", "-p", dir, "-q", "ERROR", "--max-results", "2", "--json", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	records := decodeSearchResults(t, output)
	if len(records) != 3 || records[2].Result.Files != 1 || records[2].Result.Matches != 2 || !records[2].Result.Limited {
		t.Fatalf("a pesquisa deve parar no limite global sem ler arquivos posteriores: %+v", records)
	}
}

func TestLogsSearchReportsZeroMatches(t *testing.T) {
	// Cenário: CLI-ROOT-053 — Não inventa resultados em busca sem correspondências
	// Dado um log que não contém a expressão procurada
	// Quando logs search terminar em modo textual
	// Então deve informar zero ocorrências sem inventar linhas ou limites alcançados

	t.Setenv("NO_COLOR", "1")
	filename := filepath.Join(t.TempDir(), "sistema.log")
	writeSearchLog(t, filename, []byte("INFO inicialização\nWARN limite de memória\n"))

	output, err := executeLogsTest(t, "logs", "search", "--path", filename, "--query", "ERROR", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(output, "Pesquisa concluída · 1 arquivo(s) · 0 ocorrência(s)") ||
		strings.Contains(output, ":1  INFO") || strings.Contains(output, "Limite alcançado") ||
		strings.Contains(output, "\x1b[") {
		t.Fatalf("busca sem resultado deve emitir uma conclusão e nenhuma correspondência fictícia:\n%s", output)
	}
}

func TestLogsSearchSanitizesTextOutput(t *testing.T) {
	// Cenário: CLI-ROOT-054 — Sanitiza bytes inválidos na apresentação da pesquisa
	// Dado um log com bytes inválidos e caracteres de controle
	// Quando logs search apresentar correspondências
	// Então deve preservar conteúdo útil sem códigos que alterem o terminal

	filename := filepath.Join(t.TempDir(), "mainframe.log")

	content := append([]byte("INFO ok\n"), []byte{0xff, 0xfe, '\t', 0x00, 0x1b}...)
	content = append(content, []byte(" ERROR 31764866876\n")...)
	writeSearchLog(t, filename, content)

	output, err := executeLogsTest(t, "logs", "search", "--path", filename, "--query", "31764866876", "--json", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	records := decodeSearchResults(t, output)
	if len(records) != 2 || records[0].Match.Line != 2 ||
		!strings.Contains(records[0].Match.Text, "31764866876") ||
		strings.ContainsRune(records[0].Match.Text, '\x1b') ||
		strings.ContainsRune(records[0].Match.Text, '\x00') ||
		!utf8.ValidString(records[0].Match.Text) {
		t.Fatalf("saída de logs com bytes inválidos deve ser legível e segura: %+v", records)
	}
}

func TestLogsSearchSkipsSymlinks(t *testing.T) {
	// Cenário: CLI-ROOT-055 — Ignora links internos na pesquisa recursiva
	// Dado uma árvore de logs com link simbólico para arquivo externo
	// Quando logs search percorrer os diretórios
	// Então deve ignorar o link sem expor conteúdo fora da raiz

	root := t.TempDir()
	outside := t.TempDir()
	writeSearchLog(t, filepath.Join(root, "app.log"), []byte("ERROR permitido\n"))
	writeSearchLog(t, filepath.Join(outside, "restrito.log"), []byte("ERROR protegido\n"))

	if err := os.Symlink(outside, filepath.Join(root, "atalho")); err != nil {
		t.Skipf("links simbólicos indisponíveis: %v", err)
	}

	output, err := executeLogsTest(t, "logs", "search", "--path", root, "--query", "ERROR", "--json", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	records := decodeSearchResults(t, output)
	if len(records) != 2 || records[1].Result.Files != 1 || records[1].Result.Matches != 1 ||
		records[0].Match.Text != "ERROR permitido" {
		t.Fatalf("a pesquisa deve ignorar links sem vazar arquivos externos: %+v", records)
	}
}

func TestLogsSearchRejectsSymlinkRoot(t *testing.T) {
	// Cenário: CLI-ROOT-056 — Recusa raiz de pesquisa simbólica antes de ler
	// Dado uma origem que é link simbólico para log protegido
	// Quando logs search validar o caminho
	// Então deve rejeitar o link sem exibir dados do alvo

	dir := t.TempDir()
	filename := filepath.Join(dir, "original.log")
	writeSearchLog(t, filename, []byte("ERROR protegido\n"))

	link := filepath.Join(dir, "atalho.log")
	if err := os.Symlink(filename, link); err != nil {
		t.Skip(err)
	}

	out, err := executeLogsTest(t, "logs", "search", "--path", link, "--query", "ERROR", "--json", "--no-input")
	if err == nil || !strings.Contains(err.Error(), "links simbólicos") || strings.Contains(out, "ERROR protegido") {
		t.Fatalf("caminho simbólico explícito deve ser recusado: %v / %q", err, out)
	}
}

func TestLogsSearchRejectsSymlinkAncestor(t *testing.T) {
	// Cenário: CLI-ROOT-057 — Recusa caminho com diretório ancestral simbólico
	// Dado um log cuja pasta ancestral é link simbólico
	// Quando logs search resolver a origem
	// Então deve bloquear travessia sem revelar conteúdo protegido

	dir := t.TempDir()
	actual := filepath.Join(dir, "origem")
	filename := filepath.Join(actual, "restrito.log")
	writeSearchLog(t, filename, []byte("ERROR protegido\n"))

	alias := filepath.Join(dir, "atalho")
	if err := os.Symlink(actual, alias); err != nil {
		t.Skip(err)
	}

	out, err := executeLogsTest(t, "logs", "search", "--path", filepath.Join(alias, "restrito.log"),
		"--query", "ERROR", "--json", "--no-input")
	if err == nil || !strings.Contains(err.Error(), "links simbólicos") || strings.Contains(out, "ERROR protegido") {
		t.Fatalf("a pesquisa não deve atravessar link em diretório ancestral: %v / %q", err, out)
	}
}

func TestLogsSearchRejectsInvalidOptions(t *testing.T) {
	// Cenário: CLI-ROOT-058 — Valida opções de pesquisa antes da leitura
	// Dado uma combinação inválida de parâmetros do logs search
	// Quando o comando validar o pedido
	// Então deve recusar a busca sem emitir resumo de sucesso

	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		// Cenário: Recusa pesquisa sem caminho
		{name: "missing path", args: []string{"--query", "ERROR"}, want: "informe --path e --query"},
		// Cenário: Recusa pesquisa sem expressão
		{name: "missing query", args: []string{"--path", "/nao-existe"}, want: "informe --path e --query"},
		// Cenário: Recusa expressão regular inválida antes da leitura
		{name: "invalid regex", args: []string{"--path", "/nao-existe", "--query", "[", "--regex"}, want: "error parsing regexp"},
		// Cenário: Recusa limite de resultados igual a zero
		{name: "zero result limit", args: []string{"--path", "/nao-existe", "--query", "ERROR", "--max-results", "0"}, want: "--max-results"},
		// Cenário: Recusa limite de resultados acima do máximo
		{name: "excessive result limit", args: []string{"--path", "/nao-existe", "--query", "ERROR", "--max-results", "100001"}, want: "--max-results"},
	} {
		t.Run(test.name, func(t *testing.T) {
			args := append([]string{"logs", "search"}, test.args...)
			args = append(args, "--json", "--no-input")

			out, err := executeLogsTest(t, args...)
			if err == nil || !strings.Contains(err.Error(), test.want) || strings.Contains(out, "\"type\":\"summary\"") {
				t.Fatalf("entradas inválidas devem ser rejeitadas sem gerar resultados: %v / %q", err, out)
			}
		})
	}
}

func TestLogsSearchRejectsCorruptGzip(t *testing.T) {
	// Cenário: CLI-ROOT-059 — Não considera sucesso a busca em gzip corrompido
	// Dado um arquivo gzip cuja compressão é inválida
	// Quando logs search tentar examinar o arquivo
	// Então deve propagar erro sem emitir resumo concluído

	filename := filepath.Join(t.TempDir(), "falho.log.gz")
	writeSearchLog(t, filename, []byte("conteúdo que não está compactado"))

	output, err := executeLogsTest(t, "logs", "search", "--path", filename,
		"--query", "ERROR", "--json", "--no-input")
	if err == nil || strings.Contains(output, "\"type\":\"summary\"") {
		t.Fatalf("gzip inválido não pode produzir resumo de pesquisa bem-sucedida: %v / %q", err, output)
	}
}

func TestLogsSearchRejectsOversizedLine(t *testing.T) {
	// Cenário: CLI-ROOT-060 — Recusa linha excessiva sem consumo irrestrito
	// Dado um arquivo com linha maior que o máximo permitido
	// Quando logs search ler o arquivo
	// Então deve devolver erro de limite sem informar pesquisa concluída

	filename := filepath.Join(t.TempDir(), "linha-excessiva.log")
	// Exercita o limite efetivo do scanner (8 MiB), sem depender de um arquivo externo.
	payload := bytes.Repeat([]byte("A"), 8*1024*1024+1)
	writeSearchLog(t, filename, payload)

	output, err := executeLogsTest(t, "logs", "search", "--path", filename,
		"--query", "ERROR", "--json", "--no-input")
	if err == nil || !strings.Contains(err.Error(), "linha muito longa") ||
		strings.Contains(output, "\"type\":\"summary\"") {
		t.Fatalf("linha acima do limite deve falhar claramente, sem resultado falso: %v / %q", err, output)
	}
}

func TestLogsSearchReturnsEmptySummary(t *testing.T) {
	// Cenário: CLI-ROOT-061 — Emite somente resumo estruturado sem correspondências
	// Dado uma pesquisa em que nenhum arquivo atende ao filtro
	// Quando logs search retornar dados estruturados
	// Então deve apresentar contagem zero sem registros fictícios

	filename := filepath.Join(t.TempDir(), "vazio.log")
	writeSearchLog(t, filename, []byte("INFO pronto\nWARN saudável\n"))

	output, err := executeLogsTest(t, "logs", "search", "--path", filename,
		"--query", "ERROR", "--json", "--no-input")
	if err != nil {
		t.Fatal(err)
	}

	records := decodeSearchResults(t, output)
	if len(records) != 1 || records[0].Result.Files != 1 ||
		records[0].Result.Matches != 0 || records[0].Result.Limited {
		t.Fatalf("nenhuma correspondência deve produzir apenas resumo com zero ocorrências: %+v", records)
	}
}

func TestLogsSearchHonorsCancellation(t *testing.T) {
	// Cenário: CLI-ROOT-062 — Não abre arquivos nem emite dados após cancelamento
	// Dado um pedido de pesquisa cancelado antes da leitura
	// Quando logs search iniciar
	// Então deve retornar context.Canceled sem expor conteúdo

	filename := filepath.Join(t.TempDir(), "consulta.log")
	writeSearchLog(t, filename, []byte("ERROR 31764866876\n"))
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	root := NewRoot("test", "", "")

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"logs", "search", "--path", filename, "--query", "ERROR", "--json", "--no-input"})

	err := root.ExecuteContext(ctx)
	if !errors.Is(err, context.Canceled) || strings.Contains(out.String(), "31764866876") {
		t.Fatalf("uma execução cancelada não deve publicar conteúdo: %v / %q", err, out.String())
	}
}

func TestLogsGetDryRunIsOfflineAndStructured(t *testing.T) {
	// Cenário: CLI-ROOT-063 — Mantém dry-run de coleta offline e em JSON puro
	// Dado uma origem remota cadastrada e a opção de prévia estruturada
	// Quando logs get executar dry-run
	// Então deve apresentar dados JSON de planejamento sem texto de terminal nem conexão

	directory := t.TempDir()
	configFile := testfixture.Write(t, "example", "gefor", "production", testfixture.Server{
		ID: "prd-118", Host: "127.0.0.1", Port: 22, Roots: []string{"/var/log/app"},
	})
	t.Setenv("DEX_CONFIG", configFile)
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("XDG_STATE_HOME", directory)

	root := NewRoot("test", "", "")

	var b bytes.Buffer
	root.SetOut(&b)
	root.SetErr(&b)
	root.SetArgs([]string{"logs", "get", "--project", "gefor", "--env", "production",
		"--server", "127.0.0.1", "--last", "1d", "--search", "ERROR", "--dry-run", "--no-input", "--json"})

	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	got := b.String()
	for _, s := range []string{`"status": "planned"`, `"dry_run": true`, `"project": "gefor"`, `"search": "ERROR"`} {
		if !strings.Contains(got, s) {
			t.Errorf("missing %s from %s", s, got)
		}
	}

	if strings.Contains(got, "Logs · Get") || strings.Contains(got, "✓") {
		t.Fatal("JSON output must not contain terminal UI")
	}
}
func TestLogsGetRequiresAuthWithoutOutput(t *testing.T) {
	// Cenário: CLI-ROOT-064 — Não ignora autenticação ao usar destino temporário
	// Dado um pedido logs get sem --output e origem sem credencial válida
	// Quando a coleta real tentar iniciar
	// Então deve recusar a autenticação mesmo que o destino seja temporário

	invalidateV5FixtureAuth(t, localLogsFixture(t))

	root := NewRoot("test", "", "")
	root.SetArgs([]string{"logs", "get", "--project", "app", "--env", "development", "--last", "1h", "--no-input"})
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "schema") {
		t.Fatalf("a ausência de --output deve usar temporário, sem ignorar autenticação: %v", err)
	}
}

func TestCLILogsListReadsSFTPMetadataOnly(t *testing.T) {
	// Cenário: CLI-ROOT-065 — Lista SFTP real sem modificar ou baixar logs
	// Dado um servidor SFTP local com arquivos de log conhecidos
	// Quando a CLI executar logs list
	// Então deve devolver metadados exatos e preservar os arquivos de origem

	lab := newSFTPTestEnvironment(t)

	out, err := runPublicSFTPCommand(t, "logs", "list", "--project", "api", "--env", "development",
		"--depth", "0", "--name", "SystemOut\\.log", "--format", "json")
	if err != nil {
		t.Fatal(err)
	}

	var result struct {
		Status        string `json:"status"`
		RemoteChecked bool   `json:"remote_checked"`
		Files         int    `json:"files"`
		Entries       []struct {
			Path  string `json:"path"`
			Bytes int64  `json:"bytes"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(out, &result); err != nil || result.Status != "success" ||
		!result.RemoteChecked || result.Files != 1 || len(result.Entries) != 1 ||
		result.Entries[0].Bytes != int64(len(lab.content)) ||
		result.Entries[0].Path != lab.origin {
		t.Fatalf("listagem deve consultar servidor local e preservar metadados exatos: %+v / %v / %s", result, err, out)
	}

	if data, err := os.ReadFile(lab.origin); err != nil || !bytes.Equal(data, lab.content) {
		t.Fatalf("consulta SFTP não pode alterar log de origem: %v", err)
	}
}

func TestCLILogsGetPreservesSFTPFileIntegrity(t *testing.T) {
	// Cenário: CLI-ROOT-066 — Transfere log SFTP com integridade e sem sobrescrita
	// Dado um servidor SFTP real com arquivo de conteúdo conhecido
	// Quando a CLI coletar o log integral e tentar repetir a publicação
	// Então deve preservar os bytes transferidos e impedir sobrescrita do destino

	lab := newSFTPTestEnvironment(t)
	output := filepath.Join(t.TempDir(), "coletas")

	out, err := runPublicSFTPCommand(t, "logs", "get", "--project", "api", "--env", "development",
		"--last", "1d", "--mode", "files", "--archive", "raw", "--output", output, "--format", "json")
	if err != nil {
		t.Fatal(err)
	}

	var result getservice.Result
	if err := json.Unmarshal(out, &result); err != nil || result.Status != "success" ||
		result.Completed != 1 || result.WrittenBytes != int64(len(lab.content)) || len(result.Files) != 1 {
		t.Fatalf("CLI deve publicar log integral transferido por SFTP real: %+v / %v / %s", result, err, out)
	}

	data, err := os.ReadFile(result.Files[0].Destination)
	if err != nil || !bytes.Equal(data, lab.content) {
		t.Fatalf("bytes transferidos não correspondem à origem: %v", err)
	}

	if _, err := runPublicSFTPCommand(t, "logs", "get", "--project", "api", "--env", "development",
		"--last", "1d", "--mode", "files", "--archive", "raw", "--output", output); err == nil {
		t.Fatal("uma segunda operação não pode sobrescrever a coleta anterior")
	}
}

func TestCLILogsGetZipsFilteredSFTPEvents(t *testing.T) {
	// Cenário: CLI-ROOT-067 — Compacta somente eventos filtrados de SFTP real
	// Dado um log remoto SFTP com eventos selecionados e descartados
	// Quando logs get produzir ZIP de eventos local
	// Então deve publicar arquivo com apenas as ocorrências autorizadas

	lab := newSFTPTestEnvironment(t)
	output := t.TempDir()

	out, err := runPublicSFTPCommand(t, "logs", "get", "--project", "api", "--env", "development",
		"--last", "1d", "--mode", "events", "--search", "ocorrência selecionada",
		"--archive", "zip", "--output", output, "--format", "json")
	if err != nil {
		t.Fatal(err)
	}

	var result getservice.Result
	if err := json.Unmarshal(out, &result); err != nil || result.Status != "success" ||
		result.ArchivePath == "" || result.Completed != 1 || result.Events != 1 || result.ArchiveSHA256 == "" {
		t.Fatalf("coleta de evento em ZIP via SSH não concluiu: %+v / %v / %s", result, err, out)
	}

	archive, err := zip.OpenReader(result.ArchivePath)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := archive.Close(); err != nil {
			t.Error(err)
		}
	}()

	if len(archive.File) != 1 || !strings.HasSuffix(archive.File[0].Name, ".events.log") {
		t.Fatalf("arquivo ZIP não contém a única entrada filtrada: %+v", archive.File)
	}

	if data, err := os.ReadFile(lab.origin); err != nil || !bytes.Equal(data, lab.content) {
		t.Fatalf("coleta de eventos não pode alterar arquivo do servidor: %v", err)
	}
}

func TestCLILogsGetRejectsUnknownHostKey(t *testing.T) {
	// Cenário: CLI-ROOT-068 — Recusa identidade SSH alterada antes de publicar
	// Dado um servidor SFTP cuja identidade não corresponde à chave confiável
	// Quando a CLI tentar coletar logs
	// Então deve rejeitar autenticação e não produzir arquivos

	lab := newSFTPTestEnvironment(t)

	known := filepath.Join(os.Getenv("HOME"), ".ssh", "known_hosts")
	if err := os.WriteFile(known, []byte(""), 0600); err != nil {
		t.Fatal(err)
	}

	output := t.TempDir()

	out, err := runPublicSFTPCommand(t, "logs", "get", "--project", "api", "--env", "development",
		"--last", "1d", "--mode", "files", "--output", output)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "chave do servidor") ||
		bytes.Contains(out, []byte(`"status": "success"`)) {
		t.Fatalf("identidade não confiável deve bloquear download pela CLI: %v / %s", err, out)
	}

	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 0 {
		t.Fatalf("falha de identidade SSH não pode publicar arquivos: %v / %+v", err, entries)
	}

	if data, err := os.ReadFile(lab.origin); err != nil || !bytes.Equal(data, lab.content) {
		t.Fatalf("falha de autenticação não deve tocar origem: %v", err)
	}
}

func TestCLILogsPreviewSkipsSFTPConnection(t *testing.T) {
	// Cenário: CLI-ROOT-069 — Exibe prévia sem known_hosts nem conexão SFTP
	// Dado um inventário com host remoto sem autenticação disponível
	// Quando a CLI executar prévia de logs
	// Então deve informar dry-run e não consultar o servidor

	newSFTPTestEnvironment(t)

	known := filepath.Join(os.Getenv("HOME"), ".ssh", "known_hosts")
	if err := os.Remove(known); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"logs", "list", "--project", "api", "--env", "development", "--dry-run"},
		{"logs", "get", "--project", "api", "--env", "development", "--last", "1d", "--dry-run"},
	} {
		out, err := runPublicSFTPCommand(t, args...)
		if err != nil || !bytes.Contains(out, []byte(`"remote_checked": false`)) &&
			!bytes.Contains(out, []byte(`"dry_run": true`)) {
			t.Fatalf("prévia deve funcionar mesmo sem known_hosts: %v / %s", err, out)
		}
	}
}

func TestCLILogsGetCancellationSkipsPublish(t *testing.T) {
	// Cenário: CLI-ROOT-070 — Não publica log SFTP após cancelamento de execução
	// Dado uma coleta SFTP cancelada antes de transferir
	// Quando a CLI tentar iniciar a operação
	// Então deve preservar o cancelamento sem publicar destino nem alterar origem

	lab := newSFTPTestEnvironment(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	root := NewRoot("test", "", "")
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)

	output := t.TempDir()
	root.SetArgs([]string{"--json", "--no-input", "logs", "get", "--project", "api",
		"--env", "development", "--last", "1d", "--mode", "files", "--output", output})

	err := root.ExecuteContext(ctx)
	if err == nil {
		t.Fatal("contexto cancelado deve impedir a operação")
	}

	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 0 {
		t.Fatalf("cancelamento não pode publicar logs: %+v / %v", entries, err)
	}

	if data, err := os.ReadFile(lab.origin); err != nil || !bytes.Equal(data, lab.content) {
		t.Fatalf("cancelamento não pode alterar origem: %v", err)
	}
}

func TestCLILogsListShowsRealSFTPSteps(t *testing.T) {
	// Cenário: CLI-ROOT-071 — Mostra etapas de listagem SFTP real no terminal
	// Dado um servidor SFTP local e um terminal de texto
	// Quando logs list consultar arquivos
	// Então deve exibir etapas reais e manter os logs somente para leitura

	lab := newSFTPTestEnvironment(t)

	output, err := executeDexConfig(t, "--no-input", "logs", "list", "--project", "api", "--env", "development",
		"--depth", "0", "--format", "table")
	if err != nil {
		t.Fatal(err)
	}

	for _, part := range []string{
		"Listando logs", "Parâmetros validados", "Projeto e ambiente selecionados",
		"Conectado ao servidor 127.0.0.1",
		"Tamanhos dos arquivos conferidos", "SystemOut.log", "Listagem concluída",
	} {
		if !bytes.Contains(output, []byte(part)) {
			t.Fatalf("consulta real deve informar etapa %q e os dados retornados: %s", part, output)
		}
	}

	if data, err := os.ReadFile(lab.origin); err != nil || !bytes.Equal(data, lab.content) {
		t.Fatalf("listar logs deve permanecer somente leitura: %v", err)
	}
}

func TestCLILogsListShowsEmptySFTPContext(t *testing.T) {
	// Cenário: CLI-ROOT-072 — Exibe contexto de SFTP sem inventar tabela vazia
	// Dado uma origem SFTP real sem arquivos correspondentes
	// Quando a listagem produzir saída de terminal
	// Então deve informar o contexto sem criar uma tabela de arquivos fictícios

	lab := newSFTPTestEnvironment(t)

	output, err := executeDexConfig(t, "--no-input", "logs", "list", "--project", "api", "--env", "development",
		"--name", "arquivo-inexistente", "--format", "table")
	if err != nil {
		t.Fatal(err)
	}

	for _, part := range []string{"Nenhum arquivo deste projeto corresponde aos filtros", "servidor:", "127.0.0.1", "Listagem concluída"} {
		if !bytes.Contains(output, []byte(part)) {
			t.Fatalf("nenhum resultado remoto deve preservar o contexto real: falta %q: %s", part, output)
		}
	}

	if strings.Contains(string(output), "ARQUIVO / CAMINHO") {
		t.Fatalf("sem resultado a CLI não pode inventar tabela de arquivos: %s", output)
	}

	if data, err := os.ReadFile(lab.origin); err != nil || !bytes.Equal(data, lab.content) {
		t.Fatalf("filtrar listagem não pode alterar origem: %v", err)
	}
}

func TestCLILogsListSFTPKeepsCSVMarkdownClean(t *testing.T) {
	// Cenário: CLI-ROOT-073 — Mantém CSV e Markdown sem spinner de terminal
	// Dado uma listagem SFTP real com saída CSV ou Markdown
	// Quando os resultados forem emitidos
	// Então deve preservar metadados dos arquivos sem misturar texto de progresso

	for _, format := range []string{
		// Cenário: Preserva metadados SFTP no CSV sem mensagens de progresso
		"csv",
		// Cenário: Preserva metadados SFTP no Markdown sem mensagens de progresso
		"md",
	} {
		t.Run(format, func(t *testing.T) {
			lab := newSFTPTestEnvironment(t)

			output, err := executeDexConfig(t, "--no-input", "logs", "list",
				"--project", "api", "--env", "development", "--format", format)
			if err != nil {
				t.Fatal(err)
			}

			if !bytes.Contains(output, []byte("SystemOut.log")) ||
				!bytes.Contains(output, []byte(lab.origin)) ||
				!bytes.Contains(output, []byte("SERVIDOR")) ||
				bytes.Contains(output, []byte("Conectando ao servidor")) {
				t.Fatalf("listagem estruturada deve preservar paths remotos sem mensagens decorativas: %s", output)
			}
		})
	}
}

func TestCLILogsGetShowsRealSFTPProgress(t *testing.T) {
	// Cenário: CLI-ROOT-074 — Mostra coleta SFTP real e publica arquivo íntegro
	// Dado um servidor SFTP real com log autorizado
	// Quando logs get coletar o arquivo em modo tabela
	// Então deve apresentar etapas efetivas e preservar origem e conteúdo baixado

	lab := newSFTPTestEnvironment(t)
	outputDir := t.TempDir()

	output, err := executeDexConfig(t, "--no-input", "logs", "get", "--project", "api", "--env", "development",
		"--last", "1d", "--mode", "files", "--archive", "raw", "--output", outputDir, "--format", "table")
	if err != nil {
		t.Fatal(err)
	}

	for _, part := range []string{
		"Coletando logs", "Parâmetros validados", "Projeto, servidores e acessos verificados",
		"Coleta concluída", "1 de 1 coletados", "Volume", "SHA-256",
	} {
		if !bytes.Contains(output, []byte(part)) {
			t.Fatalf("coleta real precisa apresentar %q: %s", part, output)
		}
	}

	original, err := os.ReadFile(lab.origin)
	if err != nil || !bytes.Equal(original, lab.content) {
		t.Fatalf("coleta em tabela não pode alterar origem: %v", err)
	}

	downloaded := filepath.Join(outputDir, "127.0.0.1", "SystemOut.log")

	got, err := os.ReadFile(downloaded)
	if err != nil || !bytes.Equal(got, lab.content) {
		t.Fatalf("coleta real deve criar arquivo integral validado: %s / %v", downloaded, err)
	}
}

func TestCLILogsGetKeepsCSVMarkdownClean(t *testing.T) {
	// Cenário: CLI-ROOT-075 — Não mistura progresso nas saídas CSV e Markdown da coleta
	// Dado uma coleta SFTP real com formato estruturado
	// Quando a CLI publicar os resultados
	// Então deve preservar dados estruturados sem mensagens de progresso do terminal

	for _, format := range []string{
		// Cenário: Preserva resultado da coleta CSV sem mensagens de progresso
		"csv",
		// Cenário: Preserva resultado da coleta Markdown sem mensagens de progresso
		"md",
	} {
		t.Run(format, func(t *testing.T) {
			lab := newSFTPTestEnvironment(t)
			outputDir := t.TempDir()

			output, err := executeDexConfig(t, "--no-input", "logs", "get", "--project", "api", "--env", "development",
				"--last", "1d", "--mode", "files", "--archive", "raw", "--output", outputDir, "--format", format)
			if err != nil {
				t.Fatal(err)
			}

			for _, part := range []string{"ORIGEM", "GRAVADO (B)", "SystemOut.log", lab.origin} {
				if !bytes.Contains(output, []byte(part)) {
					t.Fatalf("saída %s não contém %q: %s", format, part, output)
				}
			}

			if bytes.Contains(output, []byte("Coletando logs")) || bytes.Contains(output, []byte("Coleta concluída")) {
				t.Fatalf("formato estruturado não pode trazer progresso de terminal: %s", output)
			}
		})
	}
}

func TestCLILogsGetSkipsEmptySFTPPackage(t *testing.T) {
	// Cenário: CLI-ROOT-076 — Não publica ZIP ou temporário sem eventos SFTP elegíveis
	// Dado um log remoto com zero eventos que atendem ao filtro
	// Quando logs get coletar eventos em ZIP
	// Então deve informar ausência de correspondências sem gerar pacote nem temporários

	newSFTPTestEnvironment(t)
	outputDir := t.TempDir()

	output, err := executeDexConfig(t, "--no-input", "logs", "get", "--project", "api", "--env", "development",
		"--last", "1d", "--mode", "events", "--search", "termo-ausente", "--archive", "zip",
		"--output", outputDir, "--format", "table")
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(output, []byte("sem correspondências")) ||
		!bytes.Contains(output, []byte("ZIP não gerado")) {
		t.Fatalf("busca sem eventos deve concluir sem arquivo ZIP fictício: %s", output)
	}

	entries, err := os.ReadDir(outputDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("consulta sem correspondências não pode publicar temporários: %+v / %v", entries, err)
	}
}

func TestLogsRegistersPublicCommands(t *testing.T) {
	// Cenário: Registra os comandos públicos do namespace logs
	root := NewRoot("test", "", "")
	for _, name := range []string{"get", "list", "search"} {
		cmd, remaining, err := root.Find([]string{"logs", name})
		if err != nil || cmd == nil || len(remaining) != 0 || cmd.RunE == nil {
			t.Fatalf("logs %s not registered: command=%v remaining=%v err=%v", name, cmd, remaining, err)
		}
	}

	logs, remaining, err := root.Find([]string{"logs"})
	if err != nil || logs == nil || len(remaining) != 0 {
		t.Fatalf("namespace logs indisponível: %v / %v", remaining, err)
	}

	assertLegacyLogsAbsent(t, logs)

	get, remaining, err := root.Find([]string{"logs", "get"})
	if err != nil || get == nil || len(remaining) != 0 {
		t.Fatalf("comando logs get indisponível: %v / %v", remaining, err)
	}

	for _, name := range []string{
		"project", "env", "server", "last", "since", "until",
		"category", "name", "search", "level", "mode", "archive",
		"depth", "max-files", "max-file-size", "max-size",
		"output", "to", "format", "dry-run", "allow-insecure",
	} {
		if get.Flags().Lookup(name) == nil {
			t.Errorf("logs get missing --%s", name)
		}
	}

	if get.Flags().Lookup("org") != nil {
		t.Error("logs get não deve expor --org; a organização vem do contexto selecionado")
	}
}

func TestLogsHelpHasNoSideEffects(t *testing.T) {
	// Subteste: "--help" — Apresenta ajuda principal com grupos de comandos esperados
	// Subteste: "logs_--help" — Apresenta ajuda de logs sem comandos legados
	// Subteste: "logs_get_--help" — Apresenta ajuda de coleta com opções e exemplos esperados
	cases := []struct {
		args      []string
		required  []string
		forbidden []string
	}{
		{[]string{"--help"}, []string{"COMANDOS PRINCIPAIS", "CONFIGURAÇÃO", "UTILITÁRIOS", "logs", "credentials", "config"}, nil},
		{[]string{"logs", "--help"}, []string{"Dex CLI • Developer Experience", "COMANDOS", "dex logs get [flags]", "dex logs list [flags]", "dex logs search [flags]", "OPÇÕES"}, []string{"COMMANDS", "doctor", "fetch", "inspect", "sources"}},
		{[]string{"logs", "get", "--help"}, []string{"USO", "SELEÇÃO", "FILTROS", "SAÍDA", "OPÇÕES", "--project <name>", "--env <name>", "--last <duration>", "--search <text>", "EXEMPLOS"}, nil},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, "_"), func(t *testing.T) {
			root := NewRoot("test", "", "")

			var b bytes.Buffer
			root.SetOut(&b)
			root.SetErr(&b)
			root.SetArgs(tc.args)

			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}

			assertHelpWords(t, b.String(), tc.required, tc.forbidden)
		})
	}
}

func TestRootHelpRendersVersionFromBuildMetadata(t *testing.T) {
	for _, version := range []string{
		// Cenário: Exibe versão v0.1.0 no cabeçalho da ajuda
		"v0.1.0",
		// Cenário: Exibe versão v2.4.1 no cabeçalho da ajuda
		"v2.4.1",
	} {
		t.Run(version, func(t *testing.T) {
			t.Setenv("NO_COLOR", "1")

			root := NewRoot(version, "abc123", "2026-11-19")

			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetArgs([]string{"--help"})

			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}

			first := strings.SplitN(out.String(), "\n", 2)[0]

			want := "Dex CLI • Developer Experience " + version
			if first != want {
				t.Fatalf("unexpected help identity: got %q, want %q", first, want)
			}
		})
	}
}

func TestNestedCommandsRemainRegistered(t *testing.T) {
	// Cenário: Mantém subcomandos registrados na árvore do CLI
	root := NewRoot("test", "", "")
	for _, path := range [][]string{
		{"logs", "get"}, {"logs", "list"}, {"logs", "search"},
		{"config", "path"}, {"config", "init"}, {"config", "validate"},
		{"env", "list"}, {"env", "show"}, {"env", "use"},
		{"credentials", "set"}, {"credentials", "status"}, {"credentials", "remove"},
		{"docs", "generate"},
	} {
		cmd, remaining, err := root.Find(path)
		if err != nil || cmd == nil || len(remaining) != 0 {
			t.Errorf("command %v missing: %v remaining=%v", path, err, remaining)
			continue
		}

		if cmd.RunE == nil {
			t.Errorf("command %v has no handler", path)
		}
	}
}

func TestVersionDisplaysProductIdentity(t *testing.T) {
	// Cenário: Exibe a identidade do produto no comando de versão
	t.Setenv("NO_COLOR", "1")

	root := NewRoot("v3.2.1", "", "")

	var capturedOutput bytes.Buffer
	root.SetOut(&capturedOutput)
	root.SetArgs([]string{"--version"})

	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	expected := "Dex CLI • Developer Experience v3.2.1\n"
	if capturedOutput.String() != expected {
		t.Fatalf("versão inesperada: obtida %q, esperada %q", capturedOutput.String(), expected)
	}
}

func TestRemovedNamespacesStayHidden(t *testing.T) {
	// Cenário: Não expõe namespaces removidos na ajuda do CLI
	root := NewRoot("test", "", "")
	for _, name := range []string{"history", "orgs", "projects", "servers"} {
		for _, command := range root.Commands() {
			if command.Name() == name {
				t.Errorf("namespace %q não deve estar registrado", name)
			}
		}
	}
}

// TestNamespaceLayout protege a estrutura de todos os namespaces públicos:
// command.go na raiz e somente diretórios de comandos ou shared.
func TestRegistersExpectedNamespaceLayout(t *testing.T) {
	root := NewRoot("test", "", "")

	for _, namespace := range []string{
		// Cenário: Confere correspondência entre comandos e diretórios de config
		"config",
		// Cenário: Confere correspondência entre comandos e diretórios de credentials
		"credentials",
		// Cenário: Confere correspondência entre comandos e diretórios de docs
		"docs",
		// Cenário: Confere correspondência entre comandos e diretórios de env
		"env",
		// Cenário: Confere correspondência entre comandos e diretórios de logs
		"logs",
	} {
		t.Run(namespace, func(t *testing.T) {
			parent, remaining, err := root.Find([]string{namespace})
			if err != nil || parent == nil || len(remaining) != 0 {
				t.Fatalf("namespace %q ausente: %v / restantes=%v", namespace, err, remaining)
			}

			commands := map[string]bool{}
			for _, child := range parent.Commands() {
				commands[child.Name()] = true
			}

			assertNamespaceFiles(t, namespace, commands)
		})
	}
}

func TestLogsHelpAlignsCommandsAndDescriptions(t *testing.T) {
	// Cenário: Alinha comandos e descrições na ajuda de logs sem cores
	t.Setenv("NO_COLOR", "1")

	root := NewRoot("v0.1.0", "", "")

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs([]string{"logs", "--help"})

	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	helpText := output.String()
	if !strings.HasPrefix(helpText, "Dex CLI • Developer Experience v0.1.0\n") {
		t.Fatalf("cabeçalho inesperado:\n%s", helpText)
	}

	if strings.Contains(helpText, "\x1b[") {
		t.Fatalf("NO_COLOR deve desativar cores na ajuda: %q", helpText)
	}

	commandsIndex := strings.Index(helpText, "COMANDOS")

	optionsIndex := strings.Index(helpText, "OPÇÕES")
	if commandsIndex < 0 || optionsIndex <= commandsIndex {
		t.Fatalf("seções da ajuda ausentes ou fora de ordem:\n%s", helpText)
	}

	if strings.Contains(helpText, "FONTES E COLETA") || strings.Contains(helpText, "PESQUISA LOCAL") {
		t.Fatalf("o namespace pequeno não deve possuir agrupamentos redundantes:\n%s", helpText)
	}

	items := []struct{ signature, description string }{
		{"dex logs get [flags]", "Coleta arquivos ou eventos dos logs"},
		{"dex logs list [flags]", "Lista arquivos e metadados dos servidores"},
		{"dex logs search [flags]", "Pesquisa texto ou regex"},
		{"--json", "Emite saída estruturada"},
		{"--no-input", "Desativa prompts interativos"},
		{"--verbose", "Inclui detalhes técnicos"},
		{"--help", "Mostra a ajuda"},
	}

	assertHelpAlignment(t, helpText, items, "assinatura ou descrição ausente para %q:\n%s", "descrições devem compartilhar a mesma coluna: %v")
}

func TestRootHelpAlignsCommandsAndOptions(t *testing.T) {
	// Cenário: Alinha comandos e opções na ajuda principal
	t.Setenv("NO_COLOR", "1")

	root := NewRoot("v0.1.0", "", "")

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetArgs([]string{"--help"})

	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	helpText := output.String()

	items := []struct{ signature, description string }{
		{"dex logs", "Consultar, coletar e analisar logs"},
		{"dex env", "Seleciona ambientes e contextos"},
		{"--json", "Emite saída estruturada"},
		{"--no-input", "Desativa prompts interativos"},
		{"--version", "Mostra a versão do Dex CLI"},
	}

	assertHelpAlignment(t, helpText, items, "descrição ausente para %q:\n%s", "comandos e opções devem ter o mesmo alinhamento: %v")

	if strings.Contains(helpText, "Generate the autocompletion") ||
		strings.Contains(helpText, "version for dex") {
		t.Fatalf("descrições em inglês encontradas:\n%s", helpText)
	}
}

func prepareConfigExecution(t *testing.T, manifest string) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")

	inventoryFile := filepath.Join(root, "inventario.yaml")
	if manifest != "" {
		if err := os.WriteFile(inventoryFile, []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}

		t.Setenv("DEX_CONFIG", inventoryFile)
	} else {
		t.Setenv("DEX_CONFIG", "")
	}

	return root
}

func prepareV5Execution(t *testing.T, name string) string {
	t.Helper()
	prepareConfigExecution(t, "")

	manifest := filepath.Join("..", "..", "testdata", "inventory", "v5", "valid", name, "index.yaml")
	t.Setenv("DEX_CONFIG", manifest)

	return filepath.Dir(manifest)
}

func prepareV5Contexts(t *testing.T, org, project string, environments ...string) string {
	t.Helper()
	base := prepareConfigExecution(t, "")

	directory := filepath.Join(base, "orgs", org)
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DEX_ORGS_DIR", filepath.Join(base, "orgs"))
	t.Setenv("DEX_CONFIG", "")

	index := "version: 5\norganization:\n  id: " + org + "\n  label: " + org +
		"\nincludes: [projects.yaml, environments.yaml, contexts.yaml, resources.yaml, connections.yaml, logs.yaml]\n"
	files := map[string]string{
		"index.yaml":        index,
		"projects.yaml":     "projects:\n  - id: " + project + "\n    label: Aplicação\n",
		"environments.yaml": "environments:\n",
		"contexts.yaml":     "contexts:\n",
		"resources.yaml":    "resources:\n",
		"connections.yaml":  "connections:\n",
		"logs.yaml":         "log_bindings:\n",
	}

	for _, env := range environments {
		tier := "nonproduction"
		if env == "production" {
			tier = "production"
		}

		host := "host-" + env
		address := host + ".example.org"
		files["environments.yaml"] += fmt.Sprintf("  - id: %s\n    label: %s\n    tier: %s\n", env, env, tier)
		files["contexts.yaml"] += fmt.Sprintf("  - project_ref: %s\n    environment_ref: %s\n    label: %s\n", project, env, env)
		files["resources.yaml"] += fmt.Sprintf("  - id: %s\n    kind: host\n    spec: {hostname: %s}\n", host, address)
		files["connections.yaml"] += fmt.Sprintf(
			"  - id: ssh-%s\n    transport: sftp\n    target_ref: host/%s\n    endpoint: {host: %s, port: 22}\n    auth: {method: ssh-agent, user: operador}\n",
			env, host, address)
		files["logs.yaml"] += fmt.Sprintf(
			"  - id: logs-%s\n    context_ref: %s/%s/%s\n    actions: [list, get, search]\n"+
				"    sources:\n      - kind: filesystem\n        resource_ref: host/%s\n"+
				"        connection_ref: ssh-%s\n        roots: [/var/log/app]\n"+
				"    profile: {format: was, app_prefixes: [%s], jvm_regex: '^Srv[[:alnum:]]+$'}\n",
			env, org, project, env, host, env, project)
	}

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	return directory
}

func executeDexConfig(t *testing.T, args ...string) ([]byte, error) {
	t.Helper()

	root := NewRoot("v0.1.0", "", "")

	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs(args)
	err := root.Execute()

	return output.Bytes(), err
}

func executeLogsTest(t *testing.T, args ...string) (string, error) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	root := NewRoot("test", "", "")

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.Execute()

	return out.String(), err
}

func localLogsFixture(t *testing.T) string {
	t.Helper()
	path := testfixture.Write(t, "example", "app", "development", testfixture.Server{
		ID: "host-01", Host: "192.0.2.1", Roots: []string{"/var/log/app"},
	})
	t.Setenv("DEX_CONFIG", path)
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")

	return path
}

// invalidateV5FixtureAuth invalida a autenticação exigida para verificar
// que a validação do schema falha antes de tentar conectar.
func invalidateV5FixtureAuth(t *testing.T, index string) {
	t.Helper()

	path := filepath.Join(filepath.Dir(index), "connections.yaml")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(string(data), "\n")
	changed := false

	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "auth: ") {
			lines[i] = strings.Replace(line, "auth: ", "credential: ", 1)
			changed = true
		}
	}

	if !changed {
		t.Fatal("fixture não declarou autenticação")
	}

	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0600); err != nil {
		t.Fatal(err)
	}
}

func writeSearchLog(t *testing.T, filename string, content []byte) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filename, content, 0600); err != nil {
		t.Fatal(err)
	}
}

func writeSearchGzip(t *testing.T, filename string, content []byte) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}

	file, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}

	zip := gzip.NewWriter(file)
	if _, err := zip.Write(content); err != nil {
		t.Fatal(err)
	}

	if err := zip.Close(); err != nil {
		t.Fatal(err)
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func decodeSearchResults(t *testing.T, output string) []searchRecord {
	t.Helper()

	decoder := json.NewDecoder(strings.NewReader(output))

	var records []searchRecord

	for {
		var record searchRecord
		if err := decoder.Decode(&record); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}

			t.Fatalf("stdout deve conter exclusivamente NDJSON válido: %v\n%s", err, output)
		}

		if record.Type != "match" && record.Type != "summary" {
			t.Fatalf("tipo de registro inesperado: %+v", record)
		}

		records = append(records, record)
	}

	if len(records) == 0 || records[len(records)-1].Type != "summary" {
		t.Fatalf("resultado deve terminar com um resumo: %+v", records)
	}

	for _, record := range records[:len(records)-1] {
		if record.Type != "match" {
			t.Fatalf("resumo deve ser o último registro do fluxo: %+v", records)
		}
	}

	return records
}

func newSFTPTestEnvironment(t *testing.T) *sftpTestEnvironment {
	t.Helper()
	base := prepareConfigExecution(t, "")

	home := filepath.Join(base, "home")
	for _, dir := range []string{home, filepath.Join(home, ".ssh")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}

	logs := filepath.Join(base, "servidor", "logs")
	if err := os.MkdirAll(logs, 0700); err != nil {
		t.Fatal(err)
	}

	origin := filepath.Join(logs, "SystemOut.log")
	now := time.Now().UTC()

	content := []byte(fmt.Sprintf("%s ERROR ocorrência selecionada\n%s INFO saudável\n",
		now.Add(-time.Hour).Format(time.RFC3339), now.Format(time.RFC3339)))
	if err := os.WriteFile(origin, content, 0600); err != nil {
		t.Fatal(err)
	}

	serverSigner, clientSigner, keyfile := createSFTPKeys(t, home)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("o ambiente não oferece socket loopback: %v", err)
	}

	addr := listener.Addr().(*net.TCPAddr)
	knownAddress := net.JoinHostPort(addr.IP.String(), strconv.Itoa(addr.Port))

	line := knownhosts.Line([]string{knownhosts.Normalize(knownAddress)}, serverSigner.PublicKey()) + "\n"
	if err := os.WriteFile(filepath.Join(home, ".ssh", "known_hosts"), []byte(line), 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", home)

	cfg := &ssh.ServerConfig{PublicKeyCallback: func(metadata ssh.ConnMetadata, public ssh.PublicKey) (*ssh.Permissions, error) {
		if metadata.User() != "usuario" || !bytes.Equal(public.Marshal(), clientSigner.PublicKey().Marshal()) {
			return nil, fmt.Errorf("acesso rejeitado")
		}

		return nil, nil
	}}
	cfg.AddHostKey(serverSigner)

	lab := &sftpTestEnvironment{listener: listener, server: cfg, connections: map[net.Conn]struct{}{},
		done: make(chan struct{}), logs: logs, origin: origin, content: content}
	go lab.run(t)

	t.Cleanup(func() {
		checkRootFixtureShutdown(t, listener.Close())

		lab.mu.Lock()
		for conn := range lab.connections {
			checkRootFixtureShutdown(t, conn.Close())
		}

		lab.mu.Unlock()
		<-lab.done
	})
	filename := testfixture.Write(t, "equipe", "api", "development", testfixture.Server{
		ID: "servidor-qa", Host: "127.0.0.1", Port: addr.Port, Roots: []string{logs},
		AuthMethod: "ssh-key", User: "usuario", KeyFile: keyfile, Format: "generic",
	})
	t.Setenv("DEX_CONFIG", filename)

	return lab
}

func (lab *sftpTestEnvironment) run(t *testing.T) {
	defer close(lab.done)

	var wg sync.WaitGroup

	for {
		conn, err := lab.listener.Accept()
		if err != nil {
			break
		}

		lab.mu.Lock()
		lab.connections[conn] = struct{}{}
		lab.mu.Unlock()

		wg.Add(1)
		go func(raw net.Conn) {
			defer wg.Done()

			lab.serveConnection(t, raw)
		}(conn)
	}

	wg.Wait()
}

func runPublicSFTPCommand(t *testing.T, args ...string) ([]byte, error) {
	t.Helper()

	all := append([]string{"--json", "--no-input"}, args...)

	return executeDexConfig(t, all...)
}

// checkRootFixtureShutdown aceita apenas os retornos normais de encerramento do transporte.
func checkRootFixtureShutdown(t *testing.T, err error) {
	t.Helper()

	if err != nil && !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
		t.Errorf("falha na fixture de conexão: %v", err)
	}
}

func assertEnvListing(t *testing.T, selected string) {
	t.Helper()

	raw, err := executeDexConfig(t, "--json", "--no-input", "env", "list")
	if err != nil {
		t.Fatal(err)
	}

	var listing struct {
		Active   string           `json:"active"`
		Contexts []v5.ContextView `json:"contexts"`
	}
	if err := json.Unmarshal(raw, &listing); err != nil {
		t.Fatalf("JSON inválido: %v / %s", err, raw)
	}

	if listing.Active != selected || len(listing.Contexts) != 2 ||
		listing.Contexts[0].Name != selected ||
		listing.Contexts[1].Name != "equipe/app/staging" ||
		listing.Contexts[0].Resources[0] != "host/host-development" {
		t.Fatalf("contextos v5 e vínculos incorretos: %+v", listing)
	}
}

func assertExplicitContext(t *testing.T, want string, args []string) {
	t.Helper()

	raw, err := executeDexConfig(t, args...)
	if err != nil {
		t.Fatalf("seleção explícita não deve depender de context.json: %v", err)
	}

	var context v5.ContextView
	if err := json.Unmarshal(raw, &context); err != nil || context.Name != want {
		t.Fatalf("resolução explícita deve preservar precedência: %+v / %v", context, err)
	}
}

func assertLegacyLogsAbsent(t *testing.T, logs *cobra.Command) {
	t.Helper()

	for _, name := range []string{"doctor", "fetch", "ls", "plan", "sources", "space", "inspect"} {
		for _, child := range logs.Commands() {
			if child.Name() == name {
				t.Errorf("legacy command logs %s still public", name)
			}
		}
	}
}

func assertHelpWords(t *testing.T, result string, required, forbidden []string) {
	t.Helper()

	for _, word := range required {
		if !strings.Contains(result, word) {
			t.Errorf("help missing %q:\n%s", word, result)
		}
	}

	for _, word := range forbidden {
		if strings.Contains(result, word) {
			t.Errorf("help unexpectedly includes %q:\n%s", word, result)
		}
	}
}

func assertNamespaceFiles(t *testing.T, namespace string, commands map[string]bool) {
	t.Helper()

	entries, err := os.ReadDir(namespace)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			if entry.Name() != "shared" && !commands[entry.Name()] {
				t.Errorf("diretório %q deve ser comando público ou shared", entry.Name())
			}

			continue
		}

		if entry.Name() != "command.go" && !strings.HasSuffix(entry.Name(), "_test.go") {
			t.Errorf("arquivo de produção %q não deve ficar na raiz do namespace %s", entry.Name(), namespace)
		}
	}

	for name := range commands {
		if info, err := os.Stat(namespace + "/" + name); err != nil || !info.IsDir() {
			t.Errorf("comando público %q deve possuir diretório correspondente", name)
		}
	}
}

func assertHelpAlignment(t *testing.T, helpText string, items []struct{ signature, description string }, missing, alignment string) {
	t.Helper()

	var columnPositions []int

	for _, item := range items {
		found := false

		for _, line := range strings.Split(helpText, "\n") {
			if strings.Contains(line, item.signature) && strings.Contains(line, item.description) {
				columnPositions = append(columnPositions, strings.Index(line, item.description))
				found = true

				break
			}
		}

		if !found {
			t.Errorf(missing, item.signature, helpText)
		}
	}

	if len(columnPositions) == len(items) {
		for _, column := range columnPositions[1:] {
			if column != columnPositions[0] {
				t.Fatalf(alignment, columnPositions)
			}
		}
	}
}

func createSFTPKeys(t *testing.T, home string) (ssh.Signer, ssh.Signer, string) {
	t.Helper()

	_, serverPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	serverSigner, err := ssh.NewSignerFromKey(serverPrivate)
	if err != nil {
		t.Fatal(err)
	}

	_, clientPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	clientSigner, err := ssh.NewSignerFromKey(clientPrivate)
	if err != nil {
		t.Fatal(err)
	}

	keyBlock, err := ssh.MarshalPrivateKey(clientPrivate, "")
	if err != nil {
		t.Fatal(err)
	}

	keyfile := filepath.Join(home, ".ssh", "id_ed25519")
	if err := os.WriteFile(keyfile, pem.EncodeToMemory(keyBlock), 0600); err != nil {
		t.Fatal(err)
	}

	return serverSigner, clientSigner, keyfile
}

func serveRootSFTPSession(t *testing.T, ch ssh.Channel, reqs <-chan *ssh.Request) {
	t.Helper()

	for req := range reqs {
		var subsystem struct{ Name string }
		if req.Type != "subsystem" || ssh.Unmarshal(req.Payload, &subsystem) != nil || subsystem.Name != "sftp" {
			if err := req.Reply(false, nil); err != nil {
				checkRootFixtureShutdown(t, err)
			}

			continue
		}

		if err := req.Reply(true, nil); err != nil {
			checkRootFixtureShutdown(t, err)
			return
		}

		server, err := sftp.NewServer(ch)
		if err != nil {
			t.Error(err)
			return
		}

		checkRootFixtureShutdown(t, server.Serve())
		checkRootFixtureShutdown(t, server.Close())

		return
	}
}

func (lab *sftpTestEnvironment) serveConnection(t *testing.T, raw net.Conn) {
	t.Helper()

	defer func() { checkRootFixtureShutdown(t, raw.Close()) }()
	defer func() {
		lab.mu.Lock()
		delete(lab.connections, raw)
		lab.mu.Unlock()
	}()

	if err := raw.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Error(err)
		return
	}

	serverConn, channels, requests, err := ssh.NewServerConn(raw, lab.server)
	if err != nil {
		return
	}

	defer func() { checkRootFixtureShutdown(t, serverConn.Close()) }()

	if err := raw.SetDeadline(time.Time{}); err != nil {
		t.Error(err)
		return
	}

	go ssh.DiscardRequests(requests)

	var sessions sync.WaitGroup

	for channelReq := range channels {
		if channelReq.ChannelType() != "session" {
			if err := channelReq.Reject(ssh.UnknownChannelType, "apenas SFTP"); err != nil {
				checkRootFixtureShutdown(t, err)
			}

			continue
		}

		ch, reqs, err := channelReq.Accept()
		if err != nil {
			continue
		}

		sessions.Add(1)
		go func() {
			defer sessions.Done()
			defer func() { checkRootFixtureShutdown(t, ch.Close()) }()

			serveRootSFTPSession(t, ch, reqs)
		}()
	}

	sessions.Wait()
}
