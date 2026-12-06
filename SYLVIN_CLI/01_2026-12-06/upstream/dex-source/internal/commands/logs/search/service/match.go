package service

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf8"
)

// matcher concentra a correspondência literal ou regular, com opção de ignorar caixa.
type matcher struct {
	regex      *regexp.Regexp
	needle     []byte
	ignoreCase bool
}

func newMatcher(opts Options) (matcher, error) {
	m := matcher{ignoreCase: opts.IgnoreCase}
	if opts.Regex {
		pattern := opts.Query
		if opts.IgnoreCase {
			pattern = "(?i)" + pattern
		}

		rx, err := regexp.Compile(pattern)
		if err != nil {
			return matcher{}, err
		}

		m.regex = rx

		return m, nil
	}

	m.needle = []byte(opts.Query)
	if opts.IgnoreCase {
		m.needle = bytes.ToLower(m.needle)
	}

	return m, nil
}

func (m matcher) matches(line []byte) bool {
	if m.regex != nil {
		return m.regex.Match(line)
	}

	if m.ignoreCase {
		return bytes.Contains(bytes.ToLower(line), m.needle)
	}

	return bytes.Contains(line, m.needle)
}

// previewLine limita a exibição sem alterar os bytes originais dos logs.
func previewLine(line []byte) string {
	if len(line) > 500 {
		line = line[:500]
	}

	rendered := strings.ToValidUTF8(string(line), "�")

	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}

		if r < 32 || r == 127 || !utf8.ValidRune(r) {
			return ' '
		}

		return r
	}, rendered)
}
