package list

import "fmt"

// Entry representa um arquivo ou diretório remoto com metadados de origem.
type Entry struct {
	Server   string `json:"server"`
	Protocol string `json:"protocol"`
	Path     string `json:"path"`
	Type     string `json:"type"`
	Bytes    int64  `json:"bytes"`
	Modified string `json:"modified,omitempty"`
	// Metadados internos: usados apenas na apresentação, sem alterar JSON/CSV/MD.
	root        string
	environment string
	address     string
	kind        string
}

type Result struct {
	Status        string  `json:"status"`
	Context       string  `json:"context"`
	RemoteChecked bool    `json:"remote_checked"`
	Truncated     bool    `json:"truncated"`
	Servers       int     `json:"servers"`
	Files         int     `json:"files"`
	Directories   int     `json:"directories"`
	TotalBytes    int64   `json:"total_bytes"`
	DurationMS    int64   `json:"duration_ms"`
	Entries       []Entry `json:"entries"`
	// Raízes consultadas, inclusive quando nenhum arquivo corresponde ao filtro.
	checkedRoots []Entry
	multiServer  bool
}

// summarizeEntries confere os tamanhos recebidos e consolida o resultado.
func summarizeEntries(result *Result) error {
	result.Files, result.Directories, result.TotalBytes = 0, 0, 0
	for _, entry := range result.Entries {
		switch entry.Type {
		case "diretório":
			result.Directories++
		case "arquivo":
			if entry.Bytes < 0 {
				return fmt.Errorf("arquivo com tamanho inválido: %s", entry.Path)
			}

			if entry.Bytes > (1<<63-1)-result.TotalBytes {
				return fmt.Errorf("tamanho total dos arquivos excede o limite permitido")
			}

			result.Files++
			result.TotalBytes += entry.Bytes
		}
	}

	return nil
}
