package remote

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// CheckAllowedPath limita caminhos lexicamente. O SFTP também verifica o caminho
// canônico do servidor; FTP rejeita diretórios que incluam links simbólicos.
func CheckAllowedPath(roots []string, candidate string) error {
	_, err := MostSpecificRoot(roots, candidate)
	return err
}

// MostSpecificRoot valida o caminho e seleciona a raiz segura mais específica.
// Raízes inválidas não participam da seleção, mesmo após normalização.
func MostSpecificRoot(roots []string, candidate string) (string, error) {
	if candidate == "" || !strings.HasPrefix(candidate, "/") || unsafeName(candidate) {
		return "", errors.New("caminho remoto deve ser absoluto e seguro")
	}

	if hasRelativeComponents(candidate) {
		return "", errors.New("componentes relativos não são permitidos em caminhos remotos")
	}

	clean := path.Clean(candidate)

	var selected string

	for _, root := range roots {
		if !strings.HasPrefix(root, "/") || unsafeName(root) || hasRelativeComponents(root) {
			continue
		}

		base := path.Clean(root)
		if (clean == base || base == "/" || strings.HasPrefix(clean, base+"/")) && len(base) > len(selected) {
			selected = base
		}
	}

	if selected == "" {
		return "", fmt.Errorf("caminho remoto %q está fora das raízes autorizadas", candidate)
	}

	return selected, nil
}

func ValidEntryName(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > 255 || strings.ContainsAny(name, "/\\") {
		return false
	}

	return !unsafeName(name)
}

// hasRelativeComponents recusa travessia tanto no caminho solicitado quanto
// na raiz configurada, antes de qualquer normalização feita por path.Clean.
func hasRelativeComponents(candidate string) bool {
	for _, component := range strings.Split(candidate, "/") {
		if component == "." || component == ".." {
			return true
		}
	}

	return false
}
func unsafeName(s string) bool {
	for _, r := range s {
		if r < 32 || r == 127 || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			return true
		}
	}

	return false
}
