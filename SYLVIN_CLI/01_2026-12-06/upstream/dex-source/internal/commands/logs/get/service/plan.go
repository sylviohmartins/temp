package service

import (
	"path"
	"strings"

	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

// CollectionPlan apresenta somente metadados verificados remotamente; não promete
// quantidade de eventos ou bytes filtrados antes da leitura completa.
type CollectionPlan struct {
	Files               int   `json:"files"`
	Servers             int   `json:"servers"`
	SourceBytes         int64 `json:"source_bytes"`
	Truncated           bool  `json:"truncated"`
	RequireConfirmation bool  `json:"require_confirmation,omitempty"`
}

type plannedFile struct {
	source inventory.Source
	entry  remote.Entry
	root   string
}

// displayName identifica a origem dentro da raiz autorizada, sem repetir
// o caminho absoluto. Distingue arquivos homônimos de subpastas diferentes.
func (f plannedFile) displayName() string {
	full := path.Clean(f.entry.Path)
	root := path.Clean(f.root)

	prefix := root + "/"
	if root == "/" {
		prefix = "/"
	}

	if strings.HasPrefix(full, prefix) {
		return strings.TrimPrefix(full, prefix)
	}

	return path.Base(full)
}
