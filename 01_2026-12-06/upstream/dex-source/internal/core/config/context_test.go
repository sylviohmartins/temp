package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"dex/internal/core/paths"
)

func TestActiveContextPersistsWithPrivatePermissions(t *testing.T) {
	// Cenário: CORE-CONFIG-008 — Persiste contexto com acesso privado
	// Dado um ambiente sem seleção ativa e com diretório válido
	// Quando o contexto for ativado e depois substituído
	// Então deve recuperar a seleção persistida em arquivo privado 0600

	isolateConfigEnvironment(t)

	active, err := Active()
	if err != nil || active != "" {
		t.Fatalf("sem seleção anterior, não deve haver contexto ativo: %q / %v", active, err)
	}

	first := "equipe/projeto/development"
	if err := SetActive(first); err != nil {
		t.Fatalf("primeira seleção deveria funcionar: %v", err)
	}

	stateFile, err := paths.ContextFile()
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(stateFile)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("contexto ativo deve ser privado (0600): %v / %v", info, err)
	}

	active, err = Active()
	if err != nil || active != first {
		t.Fatalf("contexto ativo gravado não foi recuperado: %q / %v", active, err)
	}

	second := "equipe/projeto/staging"
	if err := SetActive(second); err != nil {
		t.Fatalf("substituição atômica do contexto deveria funcionar: %v", err)
	}

	active, err = Active()
	if err != nil || active != second {
		t.Fatalf("a segunda seleção deve substituir a anterior: %q / %v", active, err)
	}

	entries, err := os.ReadDir(filepath.Dir(stateFile))
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 || entries[0].Name() != "context.json" {
		t.Fatalf("a troca de contexto não pode deixar arquivos temporários: %v", entries)
	}
}

func TestInvalidContextPreservesPreviousSelection(t *testing.T) {
	// Cenário: CORE-CONFIG-009 — Preserva contexto anterior após seleção inválida
	// Dado um contexto ativo previamente persistido
	// Quando uma seleção inválida tentar substituí-lo
	// Então deve recusar a entrada e manter o contexto anterior
	// Subteste: "#00" — Recusa contexto vazio preservando seleção anterior
	// Subteste: "equipe/../development" — Recusa referência de projeto com travessia de diretório
	// Subteste: "equipe//development" — Recusa contexto sem identificador de projeto
	// Subteste: "equipe/projeto/ambiente/extra" — Recusa contexto com segmento excedente
	// Subteste: "equipe/projeto/ambiente_de_teste" — Recusa ambiente com espaços no identificador
	// Subteste: "equipe/projeto\\invalido/development" — Recusa separador invertido no identificador de projeto

	isolateConfigEnvironment(t)

	const valid = "equipe/projeto/development"
	if err := SetActive(valid); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{
		"", "equipe", "equipe/projeto", "equipe/projeto/ambiente/extra",
		"equipe//development", "equipe/../development",
		"equipe/projeto/ambiente de teste", "equipe/projeto\\invalido/development",
	} {
		t.Run(name, func(t *testing.T) {
			if err := SetActive(name); err == nil {
				t.Fatalf("contexto inválido deve ser recusado: %q", name)
			}

			active, err := Active()
			if err != nil || active != valid {
				t.Fatalf("seleção inválida não pode alterar contexto anterior: %q / %v", active, err)
			}
		})
	}
}

func TestInvalidActiveContextPreservesStateFile(t *testing.T) {
	// Cenário: CORE-CONFIG-010 — Preserva arquivo de contexto ativo inválido
	// Dado um estado ativo persistido que não pode ser validado
	// Quando a seleção for consultada
	// Então deve retornar erro sem apagar o arquivo

	isolateConfigEnvironment(t)

	stateFile, err := paths.ContextFile()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Dir(stateFile), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(stateFile, []byte("{este conteúdo não é JSON válido"), 0600); err != nil {
		t.Fatal(err)
	}

	_, err = Active()
	if err == nil {
		t.Fatal("um contexto corrompido não pode ser tratado como ausência de seleção")
	}

	raw, readErr := os.ReadFile(stateFile)
	if readErr != nil || string(raw) != "{este conteúdo não é JSON válido" {
		t.Fatalf("um contexto corrompido não deve ser removido ou alterado: %v", readErr)
	}
}

func TestAtomicContextPersistenceReplacesValidState(t *testing.T) {
	// Cenário: CORE-CONFIG-001 — Substitui contexto ativo válido por outro contexto
	// Dado um contexto de aplicação ativo
	// Quando outro contexto válido for persistido
	// Então a consulta do contexto ativo deve retornar a nova seleção

	isolateConfigEnvironment(t)

	if err := SetActive("alpha/app/development"); err != nil {
		t.Fatal(err)
	}

	filename, err := paths.ContextFile()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(filename, 0644); err != nil {
		t.Fatal(err)
	}

	if err := SetActive("alpha/app/production"); err != nil {
		t.Fatal(err)
	}

	active, err := Active()
	if err != nil || active != "alpha/app/production" {
		t.Fatalf("alteração confirmada deve atualizar somente a seleção ativa: %q / %v", active, err)
	}

	if info, err := os.Stat(filename); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("substituição deve restabelecer permissões privadas: %v / %v", info, err)
	}

	if raw, err := os.ReadFile(filename); err != nil || string(raw) != `{"name":"alpha/app/production"}` {
		t.Fatalf("formato persistido deve permanecer compatível: %q / %v", raw, err)
	}
}

func TestContextActivationPreservesStateOnPermissionError(t *testing.T) {
	// Cenário: CORE-CONFIG-012 — Não substitui contexto sem permissão de escrita
	// Dado um estado ativo protegido contra gravação
	// Quando a ativação tentar persistir outra seleção
	// Então deve preservar o contexto e não deixar temporários

	if os.Geteuid() == 0 {
		t.Skip("root pode ignorar a proteção de escrita Unix")
	}

	isolateConfigEnvironment(t)

	const previous = "equipe/app/development"
	if err := SetActive(previous); err != nil {
		t.Fatal(err)
	}

	state, err := paths.ContextFile()
	if err != nil {
		t.Fatal(err)
	}

	directory := filepath.Dir(state)
	if err := os.Chmod(directory, 0500); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(directory, 0700); err != nil {
			t.Error(err)
		}
	})

	if err := SetActive("equipe/app/production"); err == nil {
		t.Fatal("sem permissão de escrita, o contexto não pode ser alterado")
	}

	active, err := Active()
	if err != nil || active != previous {
		t.Fatalf("falha de persistência não pode substituir contexto anterior: %q / %v", active, err)
	}

	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 || entries[0].Name() != "context.json" {
		t.Fatalf("falha de gravação não pode deixar arquivos temporários: %+v / %v", entries, err)
	}
}

func TestContextSwitchRejectsExternalSymlink(t *testing.T) {
	// Cenário: CORE-CONFIG-002 — Troca contexto sem seguir link para estado externo
	// Dado um estado de contexto que aponta por link para arquivo de outra aplicação
	// Quando um novo contexto ativo for persistido
	// Então deve substituir o link por um arquivo regular privado
	// E deve preservar o arquivo externo e retornar o novo contexto

	isolateConfigEnvironment(t)

	filename, err := paths.ContextFile()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}

	external := filepath.Join(t.TempDir(), "estado-de-outra-aplicacao.json")

	original := []byte("{\"name\":\"outra-aplicacao/projeto/production\"}")
	if err := os.WriteFile(external, original, 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(external, filename); err != nil {
		t.Skipf("symlink indisponível: %v", err)
	}

	if err := SetActive("equipe/app/staging"); err != nil {
		t.Fatalf("troca atômica deve substituir link, sem acessar seu alvo: %v", err)
	}

	saved, err := os.ReadFile(external)
	if err != nil || !bytes.Equal(saved, original) {
		t.Fatalf("estado externo não pode ser modificado: %q / %v", saved, err)
	}

	info, err := os.Lstat(filename)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		t.Fatalf("contexto ativo deve se tornar arquivo regular privado: %v / %v", info, err)
	}

	active, err := Active()
	if err != nil || active != "equipe/app/staging" {
		t.Fatalf("novo contexto deve ser persistido sem depender do symlink: %q / %v", active, err)
	}
}

func TestCorruptActiveContextIsInvalid(t *testing.T) {
	// Cenário: CORE-CONFIG-013 — Não interpreta JSON corrompido como seleção ausente
	// Dado um arquivo de contexto com JSON inválido
	// Quando a seleção ativa for lida
	// Então deve reportar corrupção em vez de aceitar estado vazio

	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", root)

	active, err := Active()
	if err != nil || active != "" {
		t.Fatalf("sem arquivo de contexto não deve haver seleção: %q / %v", active, err)
	}

	if err := SetActive("equipe/app/development"); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(root, "dex", "context.json")

	actual, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(actual, []byte("equipe/app/development")) {
		t.Fatalf("contexto ativo deve ser persistido em JSON: %q / %v", actual, err)
	}

	if err := os.WriteFile(path, []byte("{incompleto"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := Active(); err == nil {
		t.Fatal("estado JSON corrompido deve ser rejeitado")
	}
}

func TestContextActivationRejectsInvalidStateDirectory(t *testing.T) {
	// Cenário: CORE-CONFIG-014 — Recusa gravação com diretório de estado inválido
	// Dado um arquivo ocupando o diretório destinado ao estado
	// Quando outro contexto for ativado
	// Então deve retornar erro sem danificar o arquivo bloqueador

	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", root)

	marker := filepath.Join(root, "dex")
	if err := os.WriteFile(marker, []byte("não é diretório"), 0600); err != nil {
		t.Fatal(err)
	}

	err := SetActive("equipe/app/development")
	if err == nil {
		t.Fatal("diretório de estado inválido deve impedir alteração")
	}

	content, err := os.ReadFile(marker)
	if err != nil || string(content) != "não é diretório" {
		t.Fatalf("falha de gravação não pode danificar conteúdo existente: %v", err)
	}
}

func TestActiveContextReadRejectsDirectory(t *testing.T) {
	// Cenário: CORE-CONFIG-015 — Não trata diretório de estado como arquivo ausente
	// Dado um diretório no caminho esperado para o arquivo de contexto
	// Quando o estado ativo for lido
	// Então deve propagar erro de tipo em vez de ausência de seleção

	isolateConfigEnvironment(t)
	base := t.TempDir()
	state := filepath.Join(base, "state")
	t.Setenv("XDG_STATE_HOME", state)

	path := filepath.Join(state, "dex", "context.json")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}

	_, err := Active()
	if err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("diretório no lugar do estado ativo deve ser erro, não seleção vazia: %v", err)
	}
}

func TestActiveContextDoesNotOverwriteDirectory(t *testing.T) {
	// Cenário: CORE-CONFIG-016 — Preserva diretório que ocupa caminho do estado
	// Dado um diretório preexistente no destino da seleção ativa
	// Quando a ativação tentar substituí-lo
	// Então deve rejeitar a publicação e limpar apenas temporários próprios

	isolateConfigEnvironment(t)

	path, err := paths.ContextFile()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}

	err = SetActive("acme/app/production")
	if err == nil {
		t.Fatal("substituição atômica não deve sobrescrever diretório")
	}

	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		t.Fatalf("conteúdo preexistente deve ser preservado: %v", err)
	}

	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 || entries[0].Name() != "context.json" {
		t.Fatalf("falha de persistência deve remover somente arquivos temporários: %+v / %v", entries, err)
	}
}

// Nome inválido deve ser recusado antes de criar a pasta de estado ou
// qualquer arquivo temporário de persistência.
func TestInvalidActivationDoesNotInitializeDirectories(t *testing.T) {
	// Cenário: CORE-CONFIG-017 — Valida contexto antes de criar diretórios de estado
	// Dado um identificador de contexto sem organização, projeto ou ambiente
	// Quando a ativação for solicitada
	// Então deve recusar a seleção sem criar diretório

	isolateConfigEnvironment(t)

	if err := SetActive("contexto-invalido"); err == nil {
		t.Fatal("contexto sem organização/projeto/ambiente deve ser recusado")
	}

	stateDir := filepath.Join(os.Getenv("XDG_STATE_HOME"), "dex")
	if _, err := os.Lstat(stateDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("validação inválida não pode inicializar o diretório de estado: %v", err)
	}
}

func TestContextActivationPreservesDirectoryWithoutTemporaryFiles(t *testing.T) {
	// Cenário: CORE-CONFIG-018 — Não substitui diretório nem deixa estado parcial
	// Dado um diretório ocupando o arquivo de contexto
	// Quando a persistência tentar publicar a seleção
	// Então deve preservar arquivos existentes e descartar temporários

	isolateConfigEnvironment(t)

	filename, err := paths.ContextFile()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filename, 0700); err != nil {
		t.Fatal(err)
	}

	marker := filepath.Join(filename, "arquivo-do-operador")

	original := []byte("dados preexistentes")
	if err := os.WriteFile(marker, original, 0600); err != nil {
		t.Fatal(err)
	}

	err = SetActive("equipe/app/production")
	if err == nil {
		t.Fatal("arquivo de estado representado por diretório não pode ser substituído")
	}

	current, readErr := os.ReadFile(marker)
	if readErr != nil || !bytes.Equal(current, original) {
		t.Fatalf("erro de persistência não pode modificar outros arquivos: %q / %v", current, readErr)
	}

	entries, readErr := os.ReadDir(filepath.Dir(filename))
	if readErr != nil || len(entries) != 1 || entries[0].Name() != "context.json" {
		t.Fatalf("temporário deve ser descartado quando a publicação falha: %+v / %v", entries, readErr)
	}
}

// isolateConfigEnvironment impede que testes consultem ou substituam o inventário
// e o contexto ativo reais da pessoa que executa a suíte.
func TestContextStateRequiresHome(t *testing.T) {
	// Cenário: Propaga falha de localização do estado sem inventar caminho
	isolateConfigEnvironment(t)
	t.Setenv("HOME", "")
	t.Setenv("XDG_STATE_HOME", "")

	if name, err := Active(); name != "" || err == nil {
		t.Fatalf("consulta sem diretório de estado deve falhar: %q / %v", name, err)
	}

	if err := SetActive("alfa/portal/production"); err == nil {
		t.Fatal("ativação sem diretório de estado deve falhar")
	}
}

func isolateConfigEnvironment(t *testing.T) {
	t.Helper()
	base := t.TempDir()
	t.Setenv("DEX_CONFIG", "")
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
}
