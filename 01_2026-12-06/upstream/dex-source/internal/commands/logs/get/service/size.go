package service

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// sizePattern aceita os sufixos IEC e os aliases legados de base 1024.
var sizePattern = regexp.MustCompile(`(?i)^([0-9]+(?:[.,][0-9]+)?)\s*(b|kib|mib|gib|kb|mb|gb)$`)

// ParseSize converte limites de tamanho em bytes, usando base 1024.
// Os aliases kb, mb e gb continuam binários para preservar a compatibilidade.
func ParseSize(value string) (int64, error) {
	match := sizePattern.FindStringSubmatch(strings.TrimSpace(value))
	if match == nil {
		return 0, errors.New("use um tamanho como 500kib, 50mib ou 1gib (kb, mb e gb também são aceitos)")
	}

	number, err := strconv.ParseFloat(strings.ReplaceAll(match[1], ",", "."), 64)
	if err != nil || number <= 0 {
		return 0, errors.New("tamanho deve ser positivo")
	}

	multipliers := map[string]float64{
		"b": 1, "kb": 1024, "kib": 1024,
		"mb": 1024 * 1024, "mib": 1024 * 1024,
		"gb": 1024 * 1024 * 1024, "gib": 1024 * 1024 * 1024,
	}

	count := number * multipliers[strings.ToLower(match[2])]
	if math.IsInf(count, 0) || count > math.MaxInt64 || count < 1 {
		return 0, fmt.Errorf("tamanho fora do intervalo permitido: %s", value)
	}

	return int64(count), nil
}
