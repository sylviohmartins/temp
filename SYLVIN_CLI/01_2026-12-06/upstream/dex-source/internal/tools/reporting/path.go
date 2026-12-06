package reporting

import (
	"io/fs"
	"path/filepath"
	"strings"
)

// PortableSourcePath aceita caminhos relativos de fontes que possam ser
// interpretados em Linux e Windows sem aliases de dispositivos ou componentes.
// Não substitui o confinamento de acesso por os.Root.
func PortableSourcePath(name string) bool {
	if name == "." || !fs.ValidPath(name) {
		return false
	}

	for _, component := range strings.Split(name, "/") {
		if !portableSourceComponent(component) {
			return false
		}
	}

	return filepath.IsLocal(filepath.FromSlash(name))
}

func portableSourceComponent(component string) bool {
	if strings.ContainsAny(component, "\\:<>\"|?*") ||
		strings.HasSuffix(component, ".") || strings.HasSuffix(component, " ") {
		return false
	}

	for _, r := range component {
		if r < 32 {
			return false
		}
	}

	return portableSourceDeviceName(component)
}

func portableSourceDeviceName(component string) bool {
	base, _, _ := strings.Cut(component, ".")

	base = strings.ToUpper(strings.TrimRight(base, " "))
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return false
	}

	if strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT") {
		switch base[3:] {
		case "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³":
			return false
		}
	}

	return true
}
