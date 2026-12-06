// Package size apresenta contagens de bytes em unidades binárias inequívocas.
package size

import "fmt"

// Format apresenta bytes usando múltiplos de 1024 e os símbolos IEC (KiB, MiB, GiB).
// A contagem original continua em bytes nos contratos e saídas estruturadas.
// Valores negativos são mantidos em bytes, sem converter a unidade.
func Format(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}

	units := [...]string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	value := float64(bytes)

	index := 0
	for value >= 1024 && index < len(units) {
		value /= 1024
		index++
	}

	return fmt.Sprintf("%.1f %s", value, units[index-1])
}
