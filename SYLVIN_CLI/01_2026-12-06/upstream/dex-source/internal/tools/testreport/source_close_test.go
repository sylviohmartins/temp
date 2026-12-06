package testreport

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type sourceCloseFailure struct {
	*os.Root
	cause error
}

func TestSourcePreservesMetadataAndReportsCloseFailure(t *testing.T) {
	// Cenário: Conserva metadados já lidos e registra falha no fechamento da raiz
	// Dado uma raiz de fontes válida cujo fechamento retorna erro
	// Quando os comentários BDD forem coletados
	// Então deve manter os títulos e informar a falha como diagnóstico

	root := createModule(t)

	code := "package sample\nfunc TestExample() {\n// Cenário: Metadado preservado\n}\n"
	if err := os.WriteFile(filepath.Join(root, "example_test.go"), []byte(code), 0600); err != nil {
		t.Fatal(err)
	}

	cause := errors.New("fechamento indisponível")

	found, notices := loadScenariosWith(root, "sample", "sample", func(name string) (sourceRoot, error) {
		directory, err := os.OpenRoot(name)
		if err != nil {
			return nil, err
		}

		return &sourceCloseFailure{Root: directory, cause: cause}, nil
	})
	if len(found) != 1 || found["TestExample"].Title != "Metadado preservado" ||
		len(notices) != 1 || !strings.Contains(notices[0], "source close failed") || !strings.Contains(notices[0], cause.Error()) {
		t.Fatalf("metadado ou diagnóstico perdido: %+v / %v", found, notices)
	}
}

func (r *sourceCloseFailure) Close() error {
	return errors.Join(r.Root.Close(), r.cause)
}
