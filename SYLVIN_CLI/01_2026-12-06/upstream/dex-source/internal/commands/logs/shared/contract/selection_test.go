package contract

import (
	"strings"
	"testing"
	"time"
)

func TestParsePeriodConflictsAndBoundaries(t *testing.T) {
	// Cenário: LOG-CONTRACT-002 — Recusa períodos sem limites ou com seleções conflitantes
	// Dado um intervalo relativo e opções explícitas de início
	// Quando o período de coleta for analisado
	// Então deve calcular corretamente um intervalo relativo válido
	// E deve rejeitar parâmetros conflitantes e períodos sem limites

	now := time.Date(2026, 11, 19, 18, 0, 0, 0, time.FixedZone("-03", -3*3600))

	p, err := ParsePeriod(now, "7d", "", "")
	if err != nil || p.Until != now || p.From != now.Add(-7*24*time.Hour) {
		t.Fatalf("bad period %+v %v", p, err)
	}

	_, err = ParsePeriod(now, "1h", "2026-11-18T00:00:00-03:00", "")
	if err == nil || !strings.Contains(err.Error(), "--last") {
		t.Fatalf("expected conflict: %v", err)
	}

	_, err = ParsePeriod(now, "", "", "")
	if err == nil {
		t.Fatal("unbounded period accepted")
	}
}

func TestAbsolutePeriodRejectsInvalidDates(t *testing.T) {
	// Cenário: LOG-CONTRACT-003 — Rejeita intervalos absolutos malformados ou invertidos
	// Dado um conjunto de datas sem fuso, invertidas ou no futuro
	// Quando um período absoluto for validado
	// Então cada intervalo inválido deve produzir a causa esperada

	now := time.Date(2026, 11, 21, 15, 0, 0, 0, time.UTC)

	for _, scenario := range []struct {
		name, since, until, want string
	}{
		// Cenário: Recusa início sem fuso horário
		{"inicio sem fuso", "2026-11-19 11:00", "", "--since deve estar em RFC3339"},
		// Cenário: Recusa fim sem fuso horário
		{"fim sem fuso", "2026-11-19T11:00:00Z", "2026-11-20 15:00", "--until deve estar em RFC3339"},
		// Cenário: Recusa início posterior ao fim do período
		{"inicio depois do fim", "2026-11-20T18:00:00Z", "2026-11-20T12:00:00Z", "--since deve ser anterior"},
		// Cenário: Recusa início de período no futuro
		{"inicio depois do momento atual", "2026-11-22T12:00:00Z", "", "--since deve ser anterior"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			_, err := ParsePeriod(now, "", scenario.since, scenario.until)
			if err == nil || !strings.Contains(err.Error(), scenario.want) {
				t.Fatalf("período absoluto inválido deve ser recusado: %v", err)
			}
		})
	}
}

func TestParseLastCommonDurations(t *testing.T) {
	// Cenário: Interpreta durações relativas usuais
	cases := map[string]time.Duration{
		"30m": 30 * time.Minute, "1h": time.Hour, "1d": 24 * time.Hour,
		"7d": 7 * 24 * time.Hour, "365d": 365 * 24 * time.Hour, "8760h": 365 * 24 * time.Hour,
	}
	for input, want := range cases {
		got, err := ParseLast(input)
		if err != nil || got != want {
			t.Fatalf("last %s: %v %v", input, got, err)
		}
	}

	for _, v := range []string{"", "0m", "0d", "-1d", "366d", "8760h1ns", "hello", "1w", "1.5d"} {
		if _, err := ParseLast(v); err == nil {
			t.Errorf("invalid duration accepted: %s", v)
		}
	}
}

func TestParsePeriodRejectsInvalidRelativeDuration(t *testing.T) {
	// Cenário: Preserva validação do período relativo sem retornar intervalo parcial
	now := time.Date(2026, 11, 21, 15, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name, last, want string
	}{
		// Cenário: Recusa duração relativa malformada
		{"malformed", "invalid-value", "período inválido"},
		// Cenário: Recusa duração relativa igual a zero
		{"zero", "0h", "período deve ser positivo"},
		// Cenário: Recusa duração superior ao máximo permitido
		{"above-maximum", "8761h", "no máximo 365d"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParsePeriod(now, tc.last, "", "")
			if err == nil || !strings.Contains(err.Error(), tc.want) || got != (Period{}) {
				t.Fatalf("período inválido não pode devolver intervalo parcial: %+v / %v", got, err)
			}
		})
	}
}
