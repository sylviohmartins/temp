package collect

import (
	"path"

	"dex/internal/providers/remote"
)

// MostSpecificRoot identifica a raiz autorizada mais longa, sem confundir
// prefixos de nomes de diretórios e sem aceitar componentes de travessia.
// A mesma raiz é utilizada pela classificação da listagem e pelo layout da coleta.
func MostSpecificRoot(filename string, roots []string) string {
	var best string

	for _, root := range roots {
		if remote.CheckAllowedPath([]string{root}, filename) != nil {
			continue
		}

		canonical := path.Clean(root)
		if len(canonical) > len(best) {
			best = canonical
		}
	}

	return best
}
