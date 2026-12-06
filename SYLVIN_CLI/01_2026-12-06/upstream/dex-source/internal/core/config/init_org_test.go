package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type failingScaffoldFile struct {
	*os.File
	cause      error
	stage      string
	closeCalls *int
}

func TestInitOrganizationCreatesPrivateScaffoldWithoutOverwriting(t *testing.T) {
	// Cenário: CORE-CONFIG-019 — Cria estrutura privada de organização sem sobrescrever arquivos
	// Dado um identificador válido e diretório de organização vazio
	// Quando a inicialização preparar os manifestos v5
	// Então deve publicar arquivos privados preservando dados existentes

	base := filepath.Join(t.TempDir(), "orgs")

	result, err := InitOrganization(base, "example", "Minha organização")
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range []string{"index.yaml", "projects.yaml", "environments.yaml", "contexts.yaml"} {
		path := filepath.Join(result.Directory, file)

		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}

		if info.Mode().Perm() != 0600 {
			t.Fatalf("file %s has permissions %o", file, info.Mode().Perm())
		}
	}

	content, err := os.ReadFile(filepath.Join(result.Directory, "index.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(content), "version: 5") || !strings.Contains(string(content), "label: \"Minha organização\"") {
		t.Fatalf("unexpected manifest: %s", content)
	}

	if _, err := InitOrganization(base, "example", "Another"); err == nil {
		t.Fatal("should refuse to overwrite")
	}
}

func TestInitOrganizationRejectsUnsafeIdentifiers(t *testing.T) {
	// Cenário: CORE-CONFIG-020 — Recusa identificador de organização inseguro
	// Dado um nome de organização com caracteres ou componentes proibidos
	// Quando o identificador for validado
	// Então deve rejeitar a entrada

	for _, name := range []string{"", "../outside", "My Org", "a/b", ".", "org:prod"} {
		if _, err := InitOrganization(t.TempDir(), name, ""); err == nil {
			t.Errorf("accepted unsafe org %q", name)
		}
	}
}

func TestOrganizationInitPropagatesPersistenceFailures(t *testing.T) {
	// Cenário: CORE-CONFIG-021 — Propaga falhas sem publicar manifestos incompletos
	// Dado falhas injetadas na abertura, escrita ou fechamento de arquivos
	// Quando a inicialização criar a organização
	// Então deve preservar a causa e identificar somente artefatos concluídos

	for _, stage := range []string{
		// Cenário: Não anuncia criação quando a raiz de organizações falha
		"mkdir-base",
		// Cenário: Não anuncia criação quando o diretório da organização falha
		"mkdir-organization",
		// Cenário: Não anuncia manifesto quando a abertura do índice falha
		"open-index",
		// Cenário: Não anuncia índice incompleto quando a escrita falha
		"write-index",
		// Cenário: Não anuncia índice incompleto quando o fechamento falha
		"close-index",
		// Cenário: Preserva somente índice concluído se a abertura de projetos falhar
		"open-projects",
		// Cenário: Preserva manifestos concluídos se a abertura de ambientes falhar
		"open-environments",
	} {
		t.Run(stage, func(t *testing.T) {
			base := filepath.Join(t.TempDir(), "orgs")
			directory := filepath.Join(base, "alpha")
			cause := errors.New("volume bloqueou inicialização da organização")
			fs := systemScaffoldIO()
			closed := 0

			configureScaffoldFailure(t, &fs, stage, directory, cause, &closed)

			result, err := initOrganizationWithIO(base, "alpha", "Alpha", fs)
			if !errors.Is(err, cause) {
				t.Fatalf("erro de %s deve ser propagado sem mascarar a causa: %v", stage, err)
			}

			assertScaffoldFailure(t, result, stage, directory, closed)
		})
	}
}

func TestOrganizationInitPreservesExistingFiles(t *testing.T) {
	// Cenário: CORE-CONFIG-022 — Recusa inicialização sobre manifesto existente
	// Dado uma organização com arquivo de manifesto já criado
	// Quando a inicialização for repetida
	// Então deve rejeitar sobrescrita e preservar os bytes originais

	base := filepath.Join(t.TempDir(), "orgs")

	first, err := InitOrganization(base, "equipe", "Equipe")
	if err != nil {
		t.Fatal(err)
	}

	manifest := filepath.Join(first.Directory, "index.yaml")

	original := []byte("conteúdo editado manualmente pelo operador\n")
	if err := os.WriteFile(manifest, original, 0600); err != nil {
		t.Fatal(err)
	}

	second, err := InitOrganization(base, "equipe", "Outro nome")
	if !errors.Is(err, os.ErrExist) || second.Directory != "" || len(second.Files) != 0 {
		t.Fatalf("segunda inicialização deve recusar sobrescrita sem apresentar arquivos criados: %+v / %v", second, err)
	}

	after, readErr := os.ReadFile(manifest)
	if readErr != nil || !bytes.Equal(after, original) {
		t.Fatalf("manifesto do operador precisa permanecer intacto: %q / %v", after, readErr)
	}
}

func TestOrganizationInitRejectsUnsafeIDBeforeCreation(t *testing.T) {
	// Cenário: CORE-CONFIG-023 — Valida identificador antes de criar pasta de organização
	// Dado um identificador de organização com travessia ou nome inválido
	// Quando a inicialização for solicitada
	// Então deve falhar sem criar diretórios
	// Subteste: "\"\"" — Recusa identificador de organização vazio
	// Subteste: "\"-equipe\"" — Recusa identificador iniciado por hífen
	// Subteste: "\"../outra-equipe\"" — Recusa identificador com travessia de diretório
	// Subteste: "\"Equipe\"" — Recusa identificador com letras maiúsculas
	// Subteste: "\"_equipe\"" — Recusa identificador iniciado por sublinhado
	// Subteste: "\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\"" — Recusa identificador acima do comprimento máximo
	// Subteste: "\"equipe\\nservidor\"" — Recusa identificador com quebra de linha
	// Subteste: "\"equipe_produção\"" — Recusa identificador com espaços e caracteres fora do padrão

	for _, id := range []string{
		"", "-equipe", "_equipe", "../outra-equipe", "Equipe", "equipe produção",
		"equipe\nservidor", strings.Repeat("a", 65),
	} {
		t.Run(strconv.Quote(id), func(t *testing.T) {
			base := filepath.Join(t.TempDir(), "orgs")

			result, err := InitOrganization(base, id, "Equipe")
			if err == nil || result.Directory != "" || len(result.Files) != 0 {
				t.Fatalf("identificador inseguro deve ser recusado antes de gravar arquivos: %q / %+v / %v", id, result, err)
			}

			if _, statErr := os.Lstat(base); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("identificador recusado não pode criar diretório de organização: %v", statErr)
			}
		})
	}
}

func TestOrganizationInitEscapesDisplayNameInYAML(t *testing.T) {
	// Cenário: CORE-CONFIG-024 — Escapa rótulo sem injetar campos YAML
	// Dado um nome amigável contendo caracteres especiais
	// Quando a inicialização serializar o manifesto
	// Então deve manter o rótulo como dado sem criar novas chaves de permissão

	label := "Equipe \"Produção\"\naccess: {write: true}"

	result, err := InitOrganization(filepath.Join(t.TempDir(), "orgs"), "equipe", label)
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(result.Directory, "index.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(data, []byte("label: "+strconv.Quote(label))) ||
		bytes.Contains(data, []byte("\naccess: {write: true}\n")) {
		t.Fatalf("rótulo não pode injetar campos de permissão no manifesto: %s", data)
	}
}

func TestOrganizationInitRejectsNonDirectoryBase(t *testing.T) {
	// Cenário: CORE-CONFIG-025 — Não substitui arquivo regular pelo diretório de organizações
	// Dado um arquivo ocupando a pasta base
	// Quando a inicialização tentar criar manifestos
	// Então deve falhar e preservar o arquivo original

	root := t.TempDir()

	filename := filepath.Join(root, "orgs")
	if err := os.WriteFile(filename, []byte("conteúdo existente"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := InitOrganization(filename, "alpha", "Alpha"); err == nil {
		t.Fatal("base de organização não pode ser arquivo regular")
	}

	original, err := os.ReadFile(filename)
	if err != nil || string(original) != "conteúdo existente" {
		t.Fatalf("falha não pode apagar o arquivo original: %v", err)
	}
}

func TestOrganizationInitUsesPrivateXDGDirectory(t *testing.T) {
	// Cenário: CORE-CONFIG-026 — Usa diretório XDG privado na inicialização padrão
	// Dado um ambiente sem caminho base explícito
	// Quando uma organização for inicializada
	// Então deve criar os manifestos v5 em localização XDG com permissões privadas

	isolateConfigEnvironment(t)

	result, err := InitOrganization("", "equipe-qa", "Equipe de Qualidade")
	if err != nil {
		t.Fatal(err)
	}

	configBase, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}

	expected := filepath.Join(configBase, "dex", "orgs", "equipe-qa")
	if result.Directory != expected || len(result.Files) != 4 {
		t.Fatalf("inicialização sem base deve usar caminho XDG e quatro manifestos: %+v", result)
	}

	for _, name := range result.Files {
		info, err := os.Stat(name)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("arquivo da organização deve ser privado: %s / %v", name, err)
		}
	}
}

func TestOrganizationInitDefaultsLabelToID(t *testing.T) {
	// Cenário: Usa o identificador como rótulo quando a descrição não é informada
	result, err := InitOrganization(filepath.Join(t.TempDir(), "orgs"), "minha-org", "")
	if err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(filepath.Join(result.Directory, "index.yaml"))
	if err != nil || !strings.Contains(string(content), "label: \"minha-org\"") {
		t.Fatalf("o rótulo padrão deve coincidir com identificador: %q / %v", content, err)
	}
}

func TestOrganizationIDAcceptsSixtyFourCharacters(t *testing.T) {
	// Cenário: Aceita identificadores de até 64 caracteres e recusa valores maiores
	for _, id := range []string{"9empresa", "empresa_servicos", strings.Repeat("a", 64)} {
		result, err := InitOrganization(t.TempDir(), id, "")
		if err != nil || filepath.Base(result.Directory) != id {
			t.Fatalf("organização válida no limite de identificação deve funcionar: %q / %v", id, err)
		}
	}

	if _, err := InitOrganization(t.TempDir(), strings.Repeat("a", 65), ""); err == nil {
		t.Fatal("identificador acima do limite deve ser rejeitado")
	}
}

func TestOrganizationInitRequiresConfigDirectory(t *testing.T) {
	// Cenário: Recusa inicialização padrão sem diretório de configuração disponível
	isolateConfigEnvironment(t)
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	got, err := InitOrganization("", "alfa", "Alfa")
	if err == nil || got.Directory != "" || len(got.Files) != 0 {
		t.Fatalf("inicialização sem localização deve falhar sem resultado parcial: %+v / %v", got, err)
	}
}

func (f *failingScaffoldFile) WriteString(content string) (int, error) {
	if f.stage == "write-index" {
		return 0, f.cause
	}

	return f.File.WriteString(content)
}

func (f *failingScaffoldFile) Close() error {
	*f.closeCalls++

	err := f.File.Close()
	if f.stage == "close-index" {
		return f.cause
	}

	return err
}

func configureScaffoldFailure(t *testing.T, fs *scaffoldIO, stage, directory string, cause error, closed *int) {
	t.Helper()

	if stage == "mkdir-base" {
		fs.mkdirAll = func(string, os.FileMode) error { return cause }
	}

	if stage == "mkdir-organization" {
		fs.mkdir = func(path string, mode os.FileMode) error {
			if stage == "mkdir-organization" && path == directory {
				return cause
			}

			return os.Mkdir(path, mode)
		}
	}

	if stage == "open-index" || stage == "write-index" || stage == "close-index" || stage == "open-projects" || stage == "open-environments" {
		configureScaffoldOpenFailure(t, fs, stage, directory, cause, closed)
	}
}

func configureScaffoldOpenFailure(t *testing.T, fs *scaffoldIO, stage, directory string, cause error, closed *int) {
	t.Helper()

	fs.openFile = func(path string, flags int, perm os.FileMode) (scaffoldFile, error) {
		if flags != os.O_WRONLY|os.O_CREATE|os.O_EXCL || perm != 0600 {
			t.Fatalf("arquivos iniciais devem usar criação exclusiva e privada: %d / %o", flags, perm)
		}

		index := filepath.Join(directory, "index.yaml")
		if scaffoldOpenDenied(path, index, directory, stage) {
			return nil, cause
		}

		file, err := os.OpenFile(path, flags, perm)
		if err != nil {
			return nil, err
		}

		if path == index && (stage == "write-index" || stage == "close-index") {
			return &failingScaffoldFile{File: file, stage: stage, cause: cause, closeCalls: closed}, nil
		}

		return file, nil
	}
}

func assertScaffoldFailure(t *testing.T, result InitResult, stage, directory string, closed int) {
	t.Helper()

	if stage == "mkdir-base" || stage == "mkdir-organization" {
		if result.Directory != "" || len(result.Files) != 0 {
			t.Fatalf("falha anterior à organização não pode anunciar arquivos criados: %+v", result)
		}
	} else {
		if result.Directory != directory {
			t.Fatalf("diretório criado deve continuar identificado no resultado parcial: %+v", result)
		}
	}

	expectedFiles := 0
	if stage == "open-projects" {
		expectedFiles = 1
	}

	if stage == "open-environments" {
		expectedFiles = 2
	}

	if len(result.Files) != expectedFiles {
		t.Fatalf("falha em %s não pode declarar arquivo incompleto como concluído: %+v", stage, result)
	}

	if stage == "write-index" || stage == "close-index" {
		if closed != 1 {
			t.Fatalf("descritor de arquivo precisa ser fechado mesmo quando escrita falha: %d", closed)
		}
	}

	assertScaffoldFiles(t, result.Files)
}

func assertScaffoldFiles(t *testing.T, files []string) {
	t.Helper()

	for _, name := range files {
		info, statErr := os.Stat(name)
		if statErr != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("arquivo concluído precisa existir com permissão restrita: %s / %v", name, statErr)
		}
	}
}

func scaffoldOpenDenied(path, index, directory, stage string) bool {
	return path == index && stage == "open-index" ||
		path == filepath.Join(directory, "projects.yaml") && stage == "open-projects" ||
		path == filepath.Join(directory, "environments.yaml") && stage == "open-environments"
}
