package ftpfs

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/jlaffaye/ftp"
)

// checkSymlinkParents impede percorrer links simbólicos anunciados por servidores FTP
// mesmo quando o usuário informa explicitamente o caminho do diretório.
// FTP não oferece as garantias de caminhos canônicos do SFTP. Servidores sem
// metadados reconhecíveis de links no LIST/MLSD ainda podem expor caminhos alternativos.
func (c *Client) checkSymlinkParents(ctx context.Context, candidate string, includeLast bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	clean := path.Clean(candidate)
	if !strings.HasPrefix(clean, "/") {
		return errors.New("caminhos FTP devem ser absolutos")
	}

	if !includeLast {
		clean = path.Dir(clean)
	}

	if clean == "/" {
		return ctx.Err()
	}

	parts := strings.Split(strings.TrimPrefix(clean, "/"), "/")
	if len(parts) > 32 {
		return errors.New("caminho de diretório FTP excede a profundidade permitida")
	}

	parent := "/"

	for _, name := range parts {
		if err := ctx.Err(); err != nil {
			return err
		}

		items, err := c.conn.List(parent)
		if err := ctx.Err(); err != nil {
			return err
		}

		if err != nil {
			return fmt.Errorf("falha ao verificar diretório FTP em %s: %w", parent, err)
		}

		if err := validateDirectoryEntry(items, parent, name); err != nil {
			return err
		}

		parent = path.Join(parent, name)
	}

	return ctx.Err()
}

func validateDirectoryEntry(items []*ftp.Entry, parent, name string) error {
	found := false

	for _, item := range items {
		if item == nil || item.Name != name {
			continue
		}

		if item.Type == ftp.EntryTypeLink {
			return fmt.Errorf("diretório simbólico FTP não permitido: %s", path.Join(parent, name))
		}

		if item.Type != ftp.EntryTypeFolder {
			return fmt.Errorf("não é um diretório: %s", path.Join(parent, name))
		}

		found = true

		break
	}

	if !found {
		return fmt.Errorf("componente de diretório FTP não listado: %s", path.Join(parent, name))
	}

	return nil
}
