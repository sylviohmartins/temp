package list

import (
	"fmt"
	"strings"
	"time"

	"dex/internal/core/size"
)

// displayModified apresenta a data local preservando a data completa nas saídas estruturadas.
func displayModified(value string) string {
	if value != "" {
		if at, err := time.Parse(time.RFC3339, value); err == nil {
			return at.Local().Format("02/01/06 15:04")
		}
	}

	return "—"
}

// serverKindLabel usa siglas conhecidas sem descartar outros tipos do inventário.
func serverKindLabel(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "ibm-was", "was":
		return "WAS"
	case "ibm-ihs", "ihs":
		return "IHS"
	case "linux":
		return "Linux"
	default:
		return strings.TrimSpace(kind)
	}
}

func limitText(value string, width int) string {
	var clean []rune

	for _, char := range value {
		if char < 32 || char == 127 || char >= 0x202a && char <= 0x202e ||
			char >= 0x2066 && char <= 0x2069 {
			continue
		}

		clean = append(clean, char)
	}

	if len(clean) > width {
		return string(clean[:width-1]) + "…"
	}

	return string(clean)
}

// countLabel ajusta o singular sem introduzir pluralização na camada de domínio.
func countLabel(value int, singular, plural string) string {
	if value == 1 {
		return "1 " + singular
	}

	return fmt.Sprintf("%d %s", value, plural)
}

// bytesLabel usa a mesma escala binária IEC exibida pelo logs get.
func bytesLabel(value int64) string { return size.Format(value) }

// serverResultLabel distingue arquivos das demais entradas sem inventar tipos.
func serverResultLabel(total, files int, address string) string {
	switch {
	case total == 0:
		return "Nenhum arquivo encontrado em " + address
	case files == total && total == 1:
		return "1 arquivo encontrado em " + address
	case files == total:
		return fmt.Sprintf("%d arquivos encontrados em %s", files, address)
	case total == 1:
		return "1 entrada listada em " + address
	default:
		return fmt.Sprintf("%d entradas listadas em %s", total, address)
	}
}
