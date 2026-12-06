package reporting

import (
	"path"
	"strings"
)

// Responsibility identifies the semantic location of a Go package in Dex.
type Responsibility struct {
	Namespace  string
	Command    string
	Capability string
}

// ClassifyPackage classifies module-relative packages without guessing from names
// outside the module. Unknown locations remain explicitly unclassified.
func ClassifyPackage(module, packagePath string) Responsibility {
	unknown := Responsibility{"other", "unclassified", path.Base(packagePath)}
	if module == "" {
		return unknown
	}

	if packagePath == module {
		return Responsibility{"cli", "root", "entrypoint"}
	}

	relative, ok := strings.CutPrefix(packagePath, module+"/")
	if !ok || relative == "" || path.Clean(relative) != relative {
		return unknown
	}

	return classifyRelativePackage(relative, unknown)
}

// CapabilityLabel translates known presentation labels without changing identifiers.
func CapabilityLabel(value string) string {
	switch value {
	case "entrypoint":
		return "entrada"
	case "command":
		return "comando"
	case "shared utility":
		return "utilitário compartilhado"
	case "provider":
		return "provedor"
	case "schema":
		return "esquema"
	case "inventory":
		return "inventário"
	case "validation":
		return "validação"
	case "reporting":
		return "relatórios"
	case "unclassified":
		return "não classificado"
	default:
		return value
	}
}

func classifyRelativePackage(relative string, unknown Responsibility) Responsibility {
	parts := strings.Split(relative, "/")
	switch {
	case relative == "internal/commands":
		return Responsibility{"cli", "root", "command"}
	case strings.HasPrefix(relative, "internal/commands/") && len(parts) >= 3:
		return classifyCommandPackage(parts)
	case strings.HasPrefix(relative, "internal/core/") && len(parts) >= 3:
		return Responsibility{"core", parts[2], "shared utility"}
	case strings.HasPrefix(relative, "internal/providers/") && len(parts) >= 3:
		return Responsibility{"providers", parts[2], "provider"}
	case strings.HasPrefix(relative, "internal/shared/inventory/") && len(parts) >= 4:
		return Responsibility{"inventory", parts[3], "inventory"}
	case strings.HasPrefix(relative, "schemas/") && len(parts) >= 2:
		return Responsibility{"inventory", parts[1], "schema"}
	}

	return classifyToolPackage(relative, parts, unknown)
}

func classifyCommandPackage(parts []string) Responsibility {
	command, capability := "root", "command"
	if len(parts) >= 4 {
		command = parts[3]
	}

	if len(parts) >= 5 {
		capability = strings.Join(parts[4:], "/")
	}

	return Responsibility{parts[2], command, capability}
}

func classifyToolPackage(relative string, parts []string, unknown Responsibility) Responsibility {
	switch {
	case strings.HasPrefix(relative, "internal/tools/") && len(parts) >= 3:
		switch parts[2] {
		case "testreport", "coverreport", "mutationreport", "lintreport", "reporting":
			return Responsibility{"tooling", parts[2], "reporting"}
		case "testorder":
			return Responsibility{"tooling", parts[2], "validation"}
		}
	case strings.HasPrefix(relative, "cmd/") && len(parts) >= 2:
		switch parts[1] {
		case "testreport", "coverreport", "mutationreport", "lintreport", "testorder":
			return Responsibility{"tooling", parts[1], "entrypoint"}
		}
	}

	return unknown
}
