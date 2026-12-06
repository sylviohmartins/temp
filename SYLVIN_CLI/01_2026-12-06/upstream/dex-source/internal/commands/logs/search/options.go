package search

import (
	"errors"
	"regexp"
	"strings"
)

// Options reúne as entradas do usuário, independentemente das opções do Cobra.
type Options struct {
	Path       string
	Query      string
	Regex      bool
	IgnoreCase bool
	MaxResults int
}

func (o *Options) validate() error {
	if strings.TrimSpace(o.Path) == "" || o.Query == "" {
		return errors.New("--path e --query não podem ser vazios")
	}

	if o.MaxResults < 1 || o.MaxResults > 100000 {
		return errors.New("--max-results deve estar entre 1 e 100000")
	}

	if o.Regex {
		pattern := o.Query
		if o.IgnoreCase {
			pattern = "(?i)" + pattern
		}

		if _, err := regexp.Compile(pattern); err != nil {
			return err
		}
	}

	return nil
}
