package size

import (
	"math"
	"testing"
)

func TestFormatUsesBinaryUnits(t *testing.T) {
	// Cenário: Apresenta tamanhos de arquivos em unidades binárias
	cases := []struct {
		bytes int64
		want  string
	}{
		{0, "0 B"},
		{999, "999 B"},
		{1000, "1000 B"},
		{1023, "1023 B"},
		{1024, "1.0 KiB"},
		{1536, "1.5 KiB"},
		{1 << 20, "1.0 MiB"},
		{1 << 30, "1.0 GiB"},
		{1 << 40, "1.0 TiB"},
		{1 << 50, "1.0 PiB"},
		{1 << 60, "1.0 EiB"},
	}
	for _, tc := range cases {
		if got := Format(tc.bytes); got != tc.want {
			t.Errorf("Format(%d) = %q, esperado %q", tc.bytes, got, tc.want)
		}
	}
}

func TestFormatHandlesExtremeByteCounts(t *testing.T) {
	// Cenário: Formata contagens extremas de bytes sem perder precisão
	for _, tc := range []struct {
		count int64
		want  string
	}{
		{-1, "-1 B"},
		{math.MaxInt64, "8.0 EiB"},
		{math.MaxInt64 - 1, "8.0 EiB"},
		{1024 - 1, "1023 B"},
		{1024, "1.0 KiB"},
	} {
		if got := Format(tc.count); got != tc.want {
			t.Fatalf("limite numérico de %d bytes: esperado %q, obtido %q", tc.count, tc.want, got)
		}
	}
}
