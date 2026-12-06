// Package contract reúne as regras públicas de seleção e período para logs.
// Não depende de Cobra, da apresentação no terminal nem de provedores de rede.
package contract

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type Selection struct {
	Project string
	Env     string
	Server  string
	Context string // v5 identity carried between command and service
}
type Period struct {
	From  time.Time `json:"from"`
	Until time.Time `json:"until"`
}

func ParseLast(value string) (time.Duration, error) {
	if value == "" {
		return 0, errors.New("informe --last 30m, 1h, 1d ou 7d")
	}

	raw := strings.TrimSpace(value)

	var duration time.Duration

	if strings.HasSuffix(raw, "d") {
		n := strings.TrimSuffix(raw, "d")

		var count int64

		_, err := fmt.Sscan(n, &count)
		if err != nil || count < 1 || fmt.Sprint(count) != n || count > 365 {
			return 0, fmt.Errorf("período %q inválido (use 1d a 365d)", value)
		}

		duration = time.Duration(count) * 24 * time.Hour
	} else {
		var err error

		duration, err = time.ParseDuration(raw)
		if err != nil {
			return 0, fmt.Errorf("período inválido %q; use 30m, 1h, 1d ou 7d", value)
		}
	}

	if duration <= 0 || duration > 365*24*time.Hour {
		return 0, errors.New("período deve ser positivo e no máximo 365d")
	}

	return duration, nil
}
func ParsePeriod(now time.Time, last, since, until string) (Period, error) {
	if last != "" && (since != "" || until != "") {
		return Period{}, errors.New("--last não pode ser combinado com --since ou --until")
	}

	if last == "" && since == "" {
		return Period{}, errors.New("informe --last ou --since para limitar a coleta")
	}

	if last != "" {
		duration, err := ParseLast(last)
		if err != nil {
			return Period{}, err
		}

		return Period{From: now.Add(-duration), Until: now}, nil
	}

	var (
		p   Period
		err error
	)

	p.From, err = time.Parse(time.RFC3339, since)
	if err != nil {
		return p, errors.New("--since deve estar em RFC3339 com fuso horário")
	}

	p.Until = now
	if until != "" {
		p.Until, err = time.Parse(time.RFC3339, until)
		if err != nil {
			return Period{}, errors.New("--until deve estar em RFC3339 com fuso horário")
		}
	}

	if p.From.After(p.Until) {
		return Period{}, errors.New("--since deve ser anterior a --until")
	}

	return p, nil
}
