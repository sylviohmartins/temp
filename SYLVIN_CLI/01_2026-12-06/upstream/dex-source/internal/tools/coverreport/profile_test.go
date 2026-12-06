package coverreport

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

func TestReadProfile(t *testing.T) {
	// Cenário: Lê o perfil oficial e mantém os intervalos e contadores

	path := filepath.Join(t.TempDir(), "coverage.out")

	input := "mode: set\ndex/b.go:2.1,3.1 1 0\ndex/a.go:5.3,7.2 3 1\ndex/a.go:2.1,2.8 0 1\n"
	if err := os.WriteFile(path, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}

	got, err := readProfile(path)
	if err != nil {
		t.Fatal(err)
	}

	want := Profile{Mode: "set", Files: []FileProfile{
		{Path: "dex/a.go", Blocks: []Block{
			{Range: SourceRange{Start: Position{Line: 2, Column: 1}, End: Position{Line: 2, Column: 8}}, Statements: 0, Count: 1},
			{Range: SourceRange{Start: Position{Line: 5, Column: 3}, End: Position{Line: 7, Column: 2}}, Statements: 3, Count: 1},
		}},
		{Path: "dex/b.go", Blocks: []Block{
			{Range: SourceRange{Start: Position{Line: 2, Column: 1}, End: Position{Line: 3, Column: 1}}, Statements: 1, Count: 0},
		}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestMergeDuplicateBlocks(t *testing.T) {
	// Cenário: Consolida ocorrências do mesmo bloco conforme o modo de cobertura

	cases := []struct {
		mode string
		hits string
		want int64
	}{
		// Cenário: Preserva a execução de um bloco repetido no modo set
		{"set", "0\ndex/a.go:1.1,2.1 3 1\ndex/a.go:1.1,2.1 3 1", 1},
		// Cenário: Soma os contadores repetidos no modo count
		{"count", "2\ndex/a.go:1.1,2.1 3 5", 7},
		// Cenário: Soma os contadores repetidos no modo atomic
		{"atomic", "3\ndex/a.go:1.1,2.1 3 4", 7},
	}
	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			profile, err := parseProfile(strings.NewReader("mode: " + tc.mode + "\ndex/a.go:1.1,2.1 3 " + tc.hits + "\n"))
			if err != nil {
				t.Fatal(err)
			}

			if profile.Mode != tc.mode || len(profile.Files) != 1 || len(profile.Files[0].Blocks) != 1 {
				t.Fatalf("unexpected normalized profile: %+v", profile)
			}

			block := profile.Files[0].Blocks[0]
			if block.Count != tc.want || block.Statements != 3 {
				t.Fatalf("unexpected merged block: %+v", block)
			}
		})
	}
}

func TestRejectInvalidProfile(t *testing.T) {
	// Cenário: Recusa perfis malformados sem publicar dados parciais

	cases := []struct {
		name  string
		input string
	}{
		// Cenário: Recusa perfil vazio sem declaração de modo
		{"empty", ""},
		// Cenário: Recusa perfil sem cabeçalho de modo
		{"missing mode", "dex/a.go:1.1,2.1 3 1\n"},
		// Cenário: Recusa modo de cobertura desconhecido
		{"unknown mode", "mode: bogus\n"},
		// Cenário: Recusa registro de cobertura malformado
		{"malformed block", "mode: set\ninvalid\n"},
		// Cenário: Recusa linha inicial igual a zero
		{"zero line", "mode: set\ndex/a.go:0.1,2.1 3 1\n"},
		// Cenário: Recusa coluna inicial igual a zero
		{"zero column", "mode: set\ndex/a.go:1.0,2.1 3 1\n"},
		// Cenário: Recusa intervalo com linhas invertidas
		{"reversed lines", "mode: set\ndex/a.go:3.1,2.1 3 1\n"},
		// Cenário: Recusa intervalo com colunas invertidas
		{"reversed columns", "mode: set\ndex/a.go:2.5,2.1 3 1\n"},
		// Cenário: Recusa contador negativo
		{"negative count", "mode: count\ndex/a.go:1.1,2.1 3 -1\n"},
		// Cenário: Recusa quantidade negativa de instruções
		{"negative statements", "mode: set\ndex/a.go:1.1,2.1 -3 1\n"},
		// Cenário: Recusa contador maior que um no modo set
		{"invalid set count", "mode: set\ndex/a.go:1.1,2.1 3 2\n"},
		// Cenário: Recusa blocos repetidos com quantidades incompatíveis
		{"conflicting duplicate", "mode: set\ndex/a.go:1.1,2.1 3 0\ndex/a.go:1.1,2.1 4 1\n"},
		// Cenário: Não retorna o primeiro bloco quando outro registro é inválido
		{"partial data", "mode: set\ndex/a.go:1.1,2.1 3 1\ninvalid\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			profile, err := parseProfile(strings.NewReader(tc.input))
			if err == nil || profile.Mode != "" || len(profile.Files) != 0 {
				t.Fatalf("expected failure without partial profile, got %+v, %v", profile, err)
			}
		})
	}
}

func TestReadProfileWithoutBlocks(t *testing.T) {
	// Cenário: Preserva o modo quando o perfil não possui blocos instrumentados

	profile, err := parseProfile(strings.NewReader("mode: set\n"))
	if err != nil || profile.Mode != "set" || len(profile.Files) != 0 {
		t.Fatalf("unexpected empty profile: %+v, %v", profile, err)
	}
}

func TestReadMissingProfile(t *testing.T) {
	// Cenário: Informa que o perfil de cobertura não existe

	_, err := readProfile(filepath.Join(t.TempDir(), "missing.out"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing profile error, got %v", err)
	}
}

func TestProfileReadError(t *testing.T) {
	// Cenário: Propaga falha de leitura do perfil

	cause := errors.New("read failure")

	_, err := parseProfile(iotest.ErrReader(cause))
	if !errors.Is(err, cause) {
		t.Fatalf("expected read failure, got %v", err)
	}
}
