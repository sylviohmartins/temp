package files

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMkdirAllSafeCreatesPrivateDirectories(t *testing.T) {
	// Cenário: CORE-FILES-006 — Cria diretórios privados de forma idempotente
	// Dado um caminho válido de armazenamento privado
	// Quando MkdirAllSafe for executado e repetido
	// Então deve criar as pastas com segurança sem falhar na repetição

	root := t.TempDir()

	target := filepath.Join(root, "logs", "app")
	if err := MkdirAllSafe(target); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		t.Fatalf("diretório não criado: %v", err)
	}

	if err := MkdirAllSafe(target); err != nil {
		t.Fatalf("operação repetida deve funcionar: %v", err)
	}
}

func TestMkdirAllSafeRejectsSymlinks(t *testing.T) {
	// Cenário: CORE-FILES-001 — Recusa criação de diretórios por link simbólico
	// Dado um caminho cujo componente intermediário é um link simbólico
	// Quando a criação segura de uma subpasta for solicitada
	// Então deve recusar o caminho

	root := t.TempDir()

	real := filepath.Join(root, "real")
	if err := os.Mkdir(real, 0700); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("links simbólicos indisponíveis: %v", err)
	}

	if err := MkdirAllSafe(filepath.Join(link, "sub")); err == nil {
		t.Fatal("um caminho com link simbólico não deve ser aceito")
	}
}

func TestPublishExclusiveRejectsExistingFile(t *testing.T) {
	// Cenário: CORE-FILES-002 — Publica exclusivamente sem sobrescrever destino existente
	// Dado um arquivo temporário e uma publicação já existente
	// Quando a publicação exclusiva for solicitada
	// Então deve recusar a sobrescrita e preservar o conteúdo anterior
	// E deve permitir publicar o temporário após a remoção do destino antigo

	root := t.TempDir()
	temp := filepath.Join(root, "temp")
	output := filepath.Join(root, "output")

	if err := os.WriteFile(temp, []byte("novo"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(output, []byte("antigo"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := PublishExclusive(temp, output); err == nil {
		t.Fatal("a publicação não pode substituir um arquivo existente")
	}

	actual, err := os.ReadFile(output)
	if err != nil || string(actual) != "antigo" {
		t.Fatalf("arquivo original foi modificado: %s (%v)", actual, err)
	}

	if err := os.Remove(output); err != nil {
		t.Fatal(err)
	}

	if err := PublishExclusive(temp, output); err != nil {
		t.Fatal(err)
	}

	actual, err = os.ReadFile(output)
	if err != nil || string(actual) != "novo" {
		t.Fatalf("arquivo publicado incorretamente: %s (%v)", actual, err)
	}
}

func TestPrivateDirectoriesRejectInvalidPathComponents(t *testing.T) {
	// Cenário: CORE-FILES-007 — Recusa componentes inseguros sem alterar arquivos vizinhos
	// Dado um diretório com componente de nome inválido
	// Quando a criação segura de pastas for solicitada
	// Então deve recusar o caminho e preservar os arquivos existentes

	root := t.TempDir()
	marker := filepath.Join(root, "existente.txt")

	original := []byte("conteúdo do operador")
	if err := os.WriteFile(marker, original, 0600); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(root, "subpasta\x00invalida", "logs")
	if err := MkdirAllSafe(target); err == nil {
		t.Fatal("nome inválido de diretório não pode ser criado")
	}

	current, err := os.ReadFile(marker)
	if err != nil || !bytes.Equal(current, original) {
		t.Fatalf("recusa não pode modificar arquivos vizinhos: %q / %v", current, err)
	}
}

func TestPrivateDirectoriesRespectPermissions(t *testing.T) {
	// Cenário: CORE-FILES-008 — Não cria subpasta em diretório sem permissão
	// Dado um diretório sem permissão de escrita ou travessia
	// Quando MkdirAllSafe tentar criar subpastas
	// Então deve propagar permissão negada sem deixar pasta parcial

	if os.Geteuid() == 0 {
		t.Skip("superusuário pode ignorar as permissões do diretório")
	}

	root := t.TempDir()

	blocked := filepath.Join(root, "sem-escrita")
	if err := os.Mkdir(blocked, 0500); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(blocked, "logs", "2026")
	if err := MkdirAllSafe(target); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("falta de acesso deve impedir criação de subpastas: %v", err)
	}

	if _, err := os.Stat(filepath.Join(blocked, "logs")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("nenhum diretório parcial deve ser publicado: %v", err)
	}
}

func TestPublishExclusiveRejectsMissingTemporaryFile(t *testing.T) {
	// Cenário: CORE-FILES-009 — Não publica destino vazio se o temporário desapareceu
	// Dado um arquivo temporário removido antes de PublishExclusive
	// Quando a publicação exclusiva for solicitada
	// Então deve propagar os.ErrNotExist sem criar destino

	root := t.TempDir()
	source := filepath.Join(root, "coleta-parcial-rotacionada")
	destination := filepath.Join(root, "coleta-final.log")

	if err := PublishExclusive(source, destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporário removido não pode ser publicado: %v", err)
	}

	if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("falha não pode criar destino vazio: %v", err)
	}
}

func TestConcurrentDirectoryCreationIsValidated(t *testing.T) {
	// Cenário: CORE-FILES-003 — Revalida diretório criado concorrentemente
	// Dado um diretório seguro criado entre a inspeção e a operação de criação
	// Quando a criação idempotente encontrar esse diretório
	// Então deve concluir sem falha
	// E deve inspecionar novamente o diretório existente

	root := t.TempDir()

	directory := filepath.Join(root, "compartilhado")
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}

	inspections := 0
	lstat := func(filename string) (os.FileInfo, error) {
		if filename == directory {
			inspections++
			if inspections == 1 {
				// Outro processo criou a pasta depois da inspeção inicial.
				return nil, os.ErrNotExist
			}
		}

		return os.Lstat(filename)
	}

	mkdir := func(filename string, mode os.FileMode) error {
		if filename == directory {
			return os.ErrExist
		}

		return os.Mkdir(filename, mode)
	}
	if err := mkdirAllSafeWithIO(directory, lstat, mkdir); err != nil {
		t.Fatalf("condição de corrida legítima não pode falhar após confirmar a pasta segura: %v", err)
	}

	if inspections != 2 {
		t.Fatalf("a pasta criada por outro processo deve ser inspecionada novamente: %d", inspections)
	}
}

func TestDirectoryCreationPropagatesRealFailure(t *testing.T) {
	// Cenário: CORE-FILES-010 — Não interpreta falha real como diretório criado por concorrente
	// Dado uma criação de diretório que falha por permissão
	// Quando MkdirAllSafe processar o erro
	// Então deve preservar a causa sem considerar a pasta existente

	root := t.TempDir()
	directory := filepath.Join(root, "sem-acesso")
	cause := os.ErrPermission

	err := mkdirAllSafeWithIO(directory, os.Lstat, func(filename string, mode os.FileMode) error {
		if filename == directory {
			return cause
		}

		return os.Mkdir(filename, mode)
	})
	if !errors.Is(err, cause) {
		t.Fatalf("permissão insuficiente precisa impedir criação: %v", err)
	}

	if _, statErr := os.Lstat(directory); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("tentativa recusada não deve criar pasta: %v", statErr)
	}
}

func TestDirectoryCreationPropagatesReinspectionFailure(t *testing.T) {
	// Cenário: CORE-FILES-011 — Exige revalidação do diretório recém-criado
	// Dado um componente cuja inspeção posterior à criação falha
	// Quando a construção da árvore prosseguir
	// Então deve propagar o erro e não aceitar uma pasta não verificada

	root := t.TempDir()
	directory := filepath.Join(root, "reinspecao")
	seen := 0
	cause := os.ErrPermission
	lstat := func(filename string) (os.FileInfo, error) {
		if filename == directory {
			seen++
			if seen == 2 {
				return nil, cause
			}
		}

		return os.Lstat(filename)
	}

	err := mkdirAllSafeWithIO(directory, lstat, os.Mkdir)
	if !errors.Is(err, cause) {
		t.Fatalf("após criar, não é seguro considerar válida uma pasta que não pode ser inspecionada: %v", err)
	}

	if seen != 2 {
		t.Fatalf("segurança exige validar componente recém-criado: %d", seen)
	}
}

func TestDirectoryCreationRejectsIntermediateFile(t *testing.T) {
	// Cenário: CORE-FILES-012 — Preserva arquivo regular no caminho de diretório
	// Dado um arquivo comum ocupando componente intermediário
	// Quando a criação segura tentar construir subdiretórios
	// Então deve rejeitar a operação e preservar o conteúdo bloqueador

	root := t.TempDir()
	blocker := filepath.Join(root, "acesso")

	content := []byte("dados pertencentes a outro processo")
	if err := os.WriteFile(blocker, content, 0600); err != nil {
		t.Fatal(err)
	}

	err := MkdirAllSafe(filepath.Join(blocker, "logs", "2026"))
	if err == nil || !strings.Contains(err.Error(), "não é seguro") {
		t.Fatalf("componente regular existente não pode ser usado como diretório: %v", err)
	}

	after, err := os.ReadFile(blocker)
	if err != nil || !bytes.Equal(after, content) {
		t.Fatalf("arquivo intermediário deve permanecer intacto: %q / %v", after, err)
	}
}

func TestDirectoryCreationRejectsDanglingSymlink(t *testing.T) {
	// Cenário: CORE-FILES-013 — Não atravessa link simbólico órfão durante criação
	// Dado um link simbólico sem destino no caminho solicitado
	// Quando a criação segura tentar prosseguir
	// Então deve recusar a origem sem criar dados externos

	root := t.TempDir()

	link := filepath.Join(root, "atalho")
	if err := os.Symlink(filepath.Join(root, "pasta-ausente"), link); err != nil {
		t.Skipf("symlink indisponível: %v", err)
	}

	err := MkdirAllSafe(filepath.Join(link, "arquivo"))
	if err == nil {
		t.Fatal("link órfão não pode receber arquivos fora do diretório autorizado")
	}

	if _, statErr := os.Stat(filepath.Join(root, "pasta-ausente")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("recusa não deve criar destino simbólico: %v", statErr)
	}
}

// Um destino relativo não deve ser criado quando o diretório de trabalho
// deixou de existir. O diretório original é restaurado ao concluir o teste.
func TestSafeDirectoryRejectsRemovedWorkingTree(t *testing.T) {
	// Cenário: CORE-FILES-014 — Recusa caminho relativo com diretório corrente removido
	// Dado um processo cujo diretório de trabalho foi excluído
	// Quando MkdirAllSafe resolver um destino relativo
	// Então deve rejeitar a criação sem inventar diretório

	if runtime.GOOS != "linux" {
		t.Skip("remoção de cwd ativo exercitada em Linux")
	}

	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	dir, err := os.MkdirTemp("", "dex-destino-removido-")
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chdir(original); err != nil {
			t.Errorf("diretório original deve ser restaurado: %v", err)
		}
	})

	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Getwd(); err == nil {
		t.Fatal("a pré-condição exige diretório de trabalho removido")
	}

	if err := MkdirAllSafe("logs/coletados"); err == nil {
		t.Fatal("destino relativo sem cwd não deve ser criado")
	}
}

func TestSafeDirectoryAcceptsExistingRoot(t *testing.T) {
	// Cenário: Preserva o diretório raiz existente sem recriá-lo
	mkdirCalled := false

	err := mkdirAllSafeWithIO(string(filepath.Separator), os.Lstat,
		func(string, os.FileMode) error {
			mkdirCalled = true
			return os.ErrPermission
		})
	if err != nil || mkdirCalled {
		t.Fatalf("a raiz existente não deve ser recriada nem modificada: %v / mkdir=%t", err, mkdirCalled)
	}
}

func TestValidPathComponentRejectsTraversal(t *testing.T) {
	// Subteste: "#00" — Recusa componente de caminho vazio
	// Subteste: "app/../segredo" — Recusa componente que tenta acessar diretório pai
	// Subteste: "app/logs" — Recusa componente com separador de diretório
	// Subteste: "nulo\\x00nome" — Recusa componente com caractere nulo
	// Subteste: "quebra_nome" — Recusa componente com quebra de linha
	// Subteste: "retorno_nome" — Recusa componente com retorno de carro
	for _, tc := range []struct {
		name string
		ok   bool
	}{
		{"app", true},
		// Cenário: Aceita componente com hífen e números
		{"servidor-01", true},
		// Cenário: Aceita ponto interno no componente
		{"grupo.dev", true},
		// Cenário: Aceita dois-pontos no componente
		{"srv:dev", true},
		{"", false},
		// Cenário: Recusa componente de diretório atual
		{".", false},
		// Cenário: Recusa componente de diretório pai
		{"..", false},
		{"app/logs", false},
		// Cenário: Recusa separador de caminho invertido
		{"app\\logs", false},
		{"app/../segredo", false},
		{"nulo\x00nome", false},
		{"quebra\nnome", false},
		{"retorno\rnome", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidPathComponent(tc.name); got != tc.ok {
				t.Fatalf("componente %q: válido=%t, esperado=%t", tc.name, got, tc.ok)
			}
		})
	}
}
