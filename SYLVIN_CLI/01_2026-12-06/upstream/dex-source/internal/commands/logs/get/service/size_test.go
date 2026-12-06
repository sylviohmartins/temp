package service

import "testing"

func TestParseSizeWithReadableUnits(t *testing.T) {
	// Cenário: Interpreta tamanhos com unidades legíveis
	for _, tc := range []struct {
		input string
		want  int64
	}{
		{"1kb", 1024}, {"1kib", 1024}, {"1 mb", 1 << 20}, {"1mib", 1 << 20}, {"1 gb", 1 << 30}, {"1gib", 1 << 30},
		{"0.5mb", 1 << 19}, {"1,5 kib", 1536}, {"512b", 512},
	} {
		got, err := ParseSize(tc.input)
		if err != nil || got != tc.want {
			t.Errorf("%q: %d (erro %v), esperado %d", tc.input, got, err, tc.want)
		}
	}

	for _, value := range []string{"", "1", "-1gb", "0mb", "muito", "100tb", "999999999999999999999999gb"} {
		if _, err := ParseSize(value); err == nil {
			t.Errorf("tamanho inválido %q aceito", value)
		}
	}
}
