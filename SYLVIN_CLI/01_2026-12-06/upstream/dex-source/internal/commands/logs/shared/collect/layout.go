package collect

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

// RelativeLogPath mantém somente o caminho abaixo da raiz autorizada.
// Se há raízes sobrepostas, usa a mais específica.
func RelativeLogPath(filename string, roots []string) (string, error) {
	best := MostSpecificRoot(filename, roots)
	if best == "" {
		return "", errors.New("arquivo fora das raízes de logs")
	}

	relative := strings.TrimPrefix(strings.TrimPrefix(path.Clean(filename), best), "/")
	if relative == "" || relative == "." || strings.HasPrefix(relative, "../") || strings.Contains(relative, "\\") {
		return "", errors.New("caminho relativo de log inválido")
	}

	return relative, nil
}

// ServerFolder usa o IP da origem e acrescenta o hostname quando cadastrado.
func ServerFolder(server inventory.Source) (string, error) {
	folder := server.Address
	if server.Hostname != "" {
		folder += "-" + server.Hostname
	}

	if !remote.ValidEntryName(folder) {
		return "", fmt.Errorf("IP/hostname não pode ser usado como pasta de destino: %q", folder)
	}

	return folder, nil
}

// localDownloadDestination resolve o caminho de publicação conforme o
// layout de logs escolhido; a verificação de espaço e a publicação pertencem
// à etapa de transferência, não à composição do nome.
func localDownloadDestination(workspace string, req DownloadRequest) (directory, filename string, err error) {
	relative := filepath.FromSlash(strings.TrimPrefix(path.Clean(req.RemoteFile), "/"))
	if req.CompactLayout {
		name, err := RelativeLogPath(req.RemoteFile, []string{req.RelativeRoot})
		if err != nil {
			return "", "", err
		}

		relative = filepath.FromSlash(name)
	}

	directory = filepath.Join(workspace, req.Org, req.Project, req.Environment, req.Server, filepath.Dir(relative))
	if req.CompactLayout {
		directory = filepath.Join(workspace, req.Server, filepath.Dir(relative))
	}

	return directory, filepath.Base(relative), nil
}
