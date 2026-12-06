package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"dex/internal/core/files"
	"dex/internal/core/paths"
)

func Active() (string, error) {
	path, err := paths.ContextFile()
	if err != nil {
		return "", err
	}

	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", err
	}

	var value struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", err
	}

	return value.Name, nil
}

// SetActive valida e persiste a seleção em arquivo privado, substituindo o
// contexto anterior somente após gravação, sincronização e fechamento.
func SetActive(name string) error {
	if err := validateName(name); err != nil {
		return err
	}

	path, err := paths.ContextFile()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}

	value := struct {
		Name string `json:"name"`
	}{name}
	raw, _ := json.Marshal(value) //nolint:errcheck // Estrutura fechada com apenas string não possui erro de serialização.
	mode := os.FileMode(0600)

	return files.ReplaceAtomic(path, files.AtomicOptions{
		Pattern: ".context-*", Label: "contexto ativo", Mode: &mode, Sync: true,
	}, func(w io.Writer) error {
		_, err := w.Write(raw)
		return err
	})
}

// validateName é utilizada pela validação do inventário e pela persistência
// do contexto ativo, preservando o mesmo contrato de nomes.
func validateName(name string) error {
	parts := strings.Split(name, "/")
	if len(parts) != 3 {
		return fmt.Errorf("contexto %q deve seguir organização/projeto/ambiente", name)
	}

	for _, p := range parts {
		if p == "" || p == "." || p == ".." || strings.ContainsAny(p, " \\:\t\n") {
			return fmt.Errorf("contexto %q inválido", name)
		}
	}

	return nil
}
