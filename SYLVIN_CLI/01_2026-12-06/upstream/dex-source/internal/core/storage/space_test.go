package storage

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestDiskProbePropagatesSystemFailures(t *testing.T) {
	// Cenário: CORE-STORAGE-004 — Não declara espaço disponível após erro de sondagem
	// Dado uma consulta ao volume que retorna erro de sistema
	// Quando a disponibilidade for calculada
	// Então deve preservar a causa sem informar espaço utilizável

	root := t.TempDir()
	cause := errors.New("sistema de arquivos indisponível")

	tests := []struct {
		name   string
		abs    func(string) (string, error)
		lstat  func(string) (os.FileInfo, error)
		statfs func(string, *syscall.Statfs_t) error
		want   error
		part   string
	}{
		// Cenário: Propaga falha ao resolver diretório de trabalho
		{
			name:   "inaccessible working directory",
			abs:    func(string) (string, error) { return "", cause },
			lstat:  os.Lstat,
			statfs: syscall.Statfs,
			want:   cause,
		},
		// Cenário: Propaga falha de inspeção do caminho
		{
			name:   "inspection permission revoked",
			abs:    filepath.Abs,
			lstat:  func(string) (os.FileInfo, error) { return nil, cause },
			statfs: syscall.Statfs,
			want:   cause,
		},
		// Cenário: Informa ausência de diretório ancestral existente
		{
			name:   "no existing ancestor",
			abs:    filepath.Abs,
			lstat:  func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
			statfs: syscall.Statfs,
			part:   "nenhum diretório ancestral existente",
		},
		// Cenário: Propaga indisponibilidade das estatísticas do volume
		{
			name:   "volume statistics unavailable",
			abs:    filepath.Abs,
			lstat:  os.Lstat,
			statfs: func(string, *syscall.Statfs_t) error { return cause },
			want:   cause,
		},
		// Cenário: Recusa tamanho de bloco inválido
		{
			name:  "invalid block size",
			abs:   filepath.Abs,
			lstat: os.Lstat,
			statfs: func(_ string, info *syscall.Statfs_t) error {
				info.Bsize = 0
				return nil
			},
			part: "tamanho do sistema de arquivos excede o intervalo suportado",
		},
		// Cenário: Recusa capacidade do volume acima do limite numérico
		{
			name:  "volume exceeds int64 range",
			abs:   filepath.Abs,
			lstat: os.Lstat,
			statfs: func(_ string, info *syscall.Statfs_t) error {
				info.Bsize = 4096
				info.Bavail = math.MaxUint64

				return nil
			},
			part: "tamanho do sistema de arquivos excede o intervalo suportado",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			free, parent, err := probeWithIO(root, tc.abs, tc.lstat, tc.statfs)
			if free != 0 || parent != "" || err == nil {
				t.Fatalf("falha de volume não pode informar espaço utilizável: %d / %q / %v", free, parent, err)
			}

			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("erro original precisa ser preservado: %v", err)
			}

			if tc.part != "" && !strings.Contains(err.Error(), tc.part) {
				t.Fatalf("erro de volume deve identificar sua condição: %v", err)
			}
		})
	}
}

func TestDiskProbeRequiresValidStatistics(t *testing.T) {
	// Cenário: CORE-STORAGE-005 — Calcula espaço por ancestral real e estatísticas válidas
	// Dado um destino futuro dentro de volume existente
	// Quando a sondagem de espaço for executada
	// Então deve usar o ancestral real e bytes disponíveis do filesystem

	root := t.TempDir()
	called := 0

	free, existing, err := probeWithIO(filepath.Join(root, "a", "b"),
		filepath.Abs, os.Lstat,
		func(path string, info *syscall.Statfs_t) error {
			called++

			if path != root {
				t.Fatalf("a consulta deve usar o ancestral real, não a pasta futura: %s", path)
			}

			info.Bsize = 4096
			info.Bavail = 100

			return nil
		})
	if err != nil || free != 409600 || existing != root || called != 1 {
		t.Fatalf("sondagem deve usar bytes disponíveis do sistema de arquivos: %d / %q / %d / %v",
			free, existing, called, err)
	}
}

func TestSpaceProbeRejectsSymlinkAncestor(t *testing.T) {
	// Cenário: CORE-STORAGE-001 — Recusa sondagem de espaço por ancestral simbólico
	// Dado um destino ainda inexistente abaixo de um link para pasta externa
	// Quando a sondagem de espaço for solicitada
	// Então deve retornar erro sem fornecer espaço ou ancestral confiável
	// E não deve criar pastas no diretório externo

	root := t.TempDir()
	outside := t.TempDir()

	link := filepath.Join(root, "outro-destino")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("links simbólicos indisponíveis: %v", err)
	}

	destination := filepath.Join(link, "2026", "logs")

	free, parent, err := Probe(destination)
	if err == nil || free != 0 || parent != "" ||
		!strings.Contains(err.Error(), "links simbólicos") {
		t.Fatalf("sondagem não pode atravessar link em pasta ancestral: %d / %q / %v", free, parent, err)
	}

	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("sondagem não pode criar pastas no alvo externo: %+v / %v", entries, err)
	}
}

func TestSpaceProbeRejectsFileAsParent(t *testing.T) {
	// Cenário: CORE-STORAGE-006 — Recusa caminho cujo ancestral é arquivo comum
	// Dado um arquivo regular ocupando caminho pai do destino
	// Quando a sondagem procurar um volume
	// Então deve retornar ENOTDIR sem modificar o arquivo bloqueador

	root := t.TempDir()
	blocked := filepath.Join(root, "bloqueio")

	original := []byte("conteúdo de outro processo")
	if err := os.WriteFile(blocked, original, 0600); err != nil {
		t.Fatal(err)
	}

	free, parent, err := Probe(filepath.Join(blocked, "logs"))
	if !errors.Is(err, syscall.ENOTDIR) || free != 0 || parent != "" {
		t.Fatalf("não calcular espaço em caminho cujo ancestral é arquivo: %d / %q / %v", free, parent, err)
	}

	data, readErr := os.ReadFile(blocked)
	if readErr != nil || string(data) != string(original) {
		t.Fatalf("sondagem não pode alterar componente existente: %q / %v", data, readErr)
	}
}

func TestSpaceProbeRejectsNullBytePath(t *testing.T) {
	// Cenário: CORE-STORAGE-007 — Recusa caminho com byte nulo sem criar arquivos
	// Dado um destino de armazenamento com caractere NUL
	// Quando o espaço livre for consultado
	// Então deve rejeitar o caminho sem criar entradas

	dir := t.TempDir()
	target := filepath.Join(dir, "caractere\x00nulo", "coleta")

	available, root, err := Probe(target)
	if err == nil || available != 0 || root != "" {
		t.Fatalf("caminho rejeitado não pode gerar capacidade falsa: %d / %q / %v", available, root, err)
	}

	contents, err := os.ReadDir(dir)
	if err != nil || len(contents) != 0 {
		t.Fatalf("sondagem não pode criar entradas parciais: %+v / %v", contents, err)
	}
}

func TestSpaceProbeRejectsUntraversableDirectory(t *testing.T) {
	// Cenário: CORE-STORAGE-008 — Não atravessa pasta sem permissão para sondagem
	// Dado um diretório sem acesso do operador
	// Quando a medição de espaço for solicitada
	// Então deve propagar permissão negada sem apresentar capacidade

	if os.Geteuid() == 0 {
		t.Skip("teste exige usuário sem privilégios")
	}

	dir := t.TempDir()

	blocked := filepath.Join(dir, "acesso-negado")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(blocked, 0000); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(blocked, 0700); err != nil {
			t.Error(err)
		}
	})

	available, root, err := Probe(filepath.Join(blocked, "coleta"))
	if !errors.Is(err, os.ErrPermission) || available != 0 || root != "" {
		t.Fatalf("diretório sem permissão não pode ser sondado como sucesso: %d / %q / %v", available, root, err)
	}
}

func TestSpaceCheckUsesExistingAncestor(t *testing.T) {
	// Cenário: CORE-STORAGE-002 — Consulta espaço pelo ancestral real sem criar pastas
	// Dado um destino futuro abaixo de um diretório existente
	// Quando o espaço disponível for consultado
	// Então deve usar o ancestral existente e retornar espaço positivo
	// E não deve criar pastas para realizar a medição

	root := t.TempDir()
	destination := filepath.Join(root, "coletas", "2026", "novembro")

	available, parent, err := Probe(destination)
	if err != nil {
		t.Fatal(err)
	}

	if parent != root || available <= 0 {
		t.Fatalf("a sondagem deve considerar o filesystem do ancestral existente: path=%q bytes=%d", parent, available)
	}

	if _, err := os.Stat(filepath.Join(root, "coletas")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Probe não pode criar diretórios para medir espaço: %v", err)
	}
}

func TestSpaceCheckRejectsInvalidPaths(t *testing.T) {
	// Cenário: CORE-STORAGE-009 — Recusa destinos inseguros na verificação de espaço
	// Dado uma localização ausente, regular ou simbólica incompatível
	// Quando o destino de coleta for verificado
	// Então deve rejeitar a entrada insegura

	root := t.TempDir()

	file := filepath.Join(root, "artefato.log")
	if err := os.WriteFile(file, []byte("log"), 0600); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(root, "atalho")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("links indisponíveis: %v", err)
	}

	for _, scenario := range []struct{ name, path, want string }{
		// Cenário: Recusa verificação de espaço sem caminho
		{"caminho vazio", "", "caminho do diretório de trabalho obrigatório"},
		// Cenário: Recusa arquivo regular como diretório de trabalho
		{"file is not directory", file, "deve indicar uma pasta"},
		// Cenário: Recusa link simbólico como destino de coleta
		{"symlink not allowed", link, "links simbólicos não são permitidos"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			_, _, err := Probe(scenario.path)
			if err == nil || !strings.Contains(err.Error(), scenario.want) {
				t.Fatalf("destino não seguro deve ser rejeitado: %v", err)
			}
		})
	}
}

func TestProbeExistingDirectory(t *testing.T) {
	// Cenário: Consulta espaço disponível de diretório existente
	available, _, err := Probe(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if available < 0 {
		t.Fatal("negative disk availability")
	}
}
