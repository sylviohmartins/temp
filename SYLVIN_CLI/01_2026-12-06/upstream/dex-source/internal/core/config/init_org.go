package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

type InitResult struct {
	Directory string   `json:"directory"`
	Files     []string `json:"files"`
}

// scaffoldFile representa apenas escrita e fechamento dos arquivos iniciais.
type scaffoldFile interface {
	WriteString(string) (int, error)
	Close() error
}

type scaffoldIO struct {
	mkdirAll func(string, os.FileMode) error
	mkdir    func(string, os.FileMode) error
	openFile func(string, int, os.FileMode) (scaffoldFile, error)
}

// InitOrganization cria o manifesto v5 mínimo sem sobrescrever arquivos.
func InitOrganization(base, id, label string) (InitResult, error) {
	return initOrganizationWithIO(base, id, label, systemScaffoldIO())
}

func systemScaffoldIO() scaffoldIO {
	return scaffoldIO{
		mkdirAll: os.MkdirAll,
		mkdir:    os.Mkdir,
		openFile: func(name string, flag int, mode os.FileMode) (scaffoldFile, error) {
			return os.OpenFile(name, flag, mode)
		},
	}
}

// initOrganizationWithIO permite testar recusas reais em cada etapa de
// persistência sem alterar permissões globais ou depender da máquina de CI.
func initOrganizationWithIO(base, id, label string, fs scaffoldIO) (InitResult, error) {
	if !validOrganizationID(id) {
		return InitResult{}, errors.New("ID da organização deve conter letras minúsculas, números, sublinhados ou hífens")
	}

	if label == "" {
		label = id
	}

	if base == "" {
		configDir, err := os.UserConfigDir()
		if err != nil {
			return InitResult{}, err
		}

		base = filepath.Join(configDir, "dex", "orgs")
	}

	if err := fs.mkdirAll(base, 0700); err != nil {
		return InitResult{}, err
	}

	directory := filepath.Join(base, id)
	if err := fs.mkdir(directory, 0700); err != nil {
		return InitResult{}, fmt.Errorf("diretório da organização já existe ou não pôde ser criado: %w", err)
	}

	result := InitResult{Directory: directory}
	files := map[string]string{
		"index.yaml": "# Inventário v5 da organização; adicione recursos e vínculos conforme o uso.\n" +
			"version: 5\norganization:\n  id: " + id + "\n  label: " + strconv.Quote(label) + "\n" +
			"includes:\n  - projects.yaml\n  - environments.yaml\n  - contexts.yaml\n",
		"projects.yaml":     "# Projetos lógicos; hospedar não é obrigatório para registrar um projeto.\nprojects: []\n",
		"environments.yaml": "# Ambientes com tier production ou nonproduction.\nenvironments: []\n",
		"contexts.yaml":     "# Associação projeto + ambiente; vínculos operacionais ficam em arquivos próprios.\ncontexts: []\n",
	}

	for _, relative := range []string{"index.yaml", "projects.yaml", "environments.yaml", "contexts.yaml"} {
		path := filepath.Join(directory, relative)

		f, err := fs.openFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return result, err
		}

		_, writeErr := f.WriteString(files[relative])
		closeErr := f.Close()

		if writeErr != nil {
			return result, writeErr
		}

		if closeErr != nil {
			return result, closeErr
		}

		result.Files = append(result.Files, path)
	}

	return result, nil
}
func validOrganizationID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}

	first := id[0]
	if (first < 'a' || first > 'z') && (first < '0' || first > '9') {
		return false
	}

	for _, c := range id {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' && c != '_' {
			return false
		}
	}

	return true
}
