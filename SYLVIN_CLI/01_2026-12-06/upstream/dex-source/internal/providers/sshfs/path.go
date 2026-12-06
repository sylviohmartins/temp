package sshfs

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"dex/internal/providers/remote"
)

func (c *Client) canonicalAllowed(candidate string) error {
	root, err := remote.MostSpecificRoot(c.roots, candidate)
	if err != nil {
		return err
	}

	// Alguns servidores SFTP normalizam RealPath sem resolver links simbólicos.
	// Conferir cada componente com Lstat evita atravessar links intermediários.
	current := "/"

	for _, component := range strings.Split(strings.TrimPrefix(path.Clean(candidate), "/"), "/") {
		if component == "" {
			continue
		}

		current = path.Join(current, component)

		info, err := c.sftp.Lstat(current)
		if err != nil {
			return fmt.Errorf("falha ao verificar componente do caminho SFTP %s: %w", current, err)
		}

		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("componente simbólico não permitido no caminho SFTP: %s", current)
		}
	}

	real, err := c.sftp.RealPath(candidate)
	if err != nil {
		return fmt.Errorf("falha ao resolver caminho canônico SFTP: %w", err)
	}

	// A raiz canônica deve corresponder à mesma autorização lexical.
	// Outras raízes não podem bloquear a consulta nem ampliar seu escopo.
	realRoot, err := c.sftp.RealPath(root)
	if err != nil {
		return fmt.Errorf("falha ao resolver raiz de origem SFTP: %w", err)
	}

	if err := remote.CheckAllowedPath([]string{realRoot}, real); err != nil {
		return errors.New("caminho resolvido fora da raiz SFTP autorizada")
	}

	return nil
}
