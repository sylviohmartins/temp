// Package service executa filtros e consultas remotas de logs sem dependência de Cobra.
package service

import (
	"path"
	"regexp"

	"dex/internal/commands/logs/shared/collect"
	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

// Filter reúne as condições operacionais já validadas pelo comando.
type Filter struct {
	Category    string
	NamePattern *regexp.Regexp
	Period      *contract.Period
}

// BuildMatchers aplica regras por projeto e plataforma antes de contar o limite.
// A listagem por metadados não abre conteúdo de arquivos.
func BuildMatchers(selected inventory.Context, source inventory.Source, filters Filter) (
	include func(remote.Entry) bool, descend func(remote.Entry) bool, err error,
) {
	isWAS := collect.IsWASProfile(selected.Logs, source.Kind)
	categoryAllowed := collect.SupportsCategory(selected.Logs, source.Kind, filters.Category)

	var matcher *collect.WASMatcher
	if isWAS {
		matcher, err = collect.NewWASMatcher(*selected.Logs)
		if err != nil {
			return nil, nil, err
		}
	}

	sourceRoot := func(filename string) string {
		return collect.MostSpecificRoot(filename, source.Paths)
	}
	allowed := func(entry remote.Entry) bool {
		if !isWAS {
			// Categorias WAS não podem atravessar para plataformas genéricas,
			// mesmo se a borda do comando não tiver executado o preflight.
			return categoryAllowed
		}

		root := sourceRoot(entry.Path)

		return root != "" && matcher.Matches(root, entry, filters.Category)
	}
	descend = func(entry remote.Entry) bool {
		if !entry.Directory || entry.Link || !allowed(entry) {
			return false
		}

		return true
	}
	include = func(entry remote.Entry) bool {
		if !allowed(entry) {
			return false
		}

		return matchesListFilter(entry, filters)
	}

	return include, descend, nil
}

func matchesListFilter(entry remote.Entry, filters Filter) bool {
	// As pastas permanecem navegáveis, porém não são confundidas com
	// arquivos que tenham passado por filtros de nome ou período.
	if entry.Directory {
		// Filtro por categoria lista arquivos, não pastas sem logs.
		// A navegação pelas pastas continua independente no descend.
		return (filters.Category == "" || filters.Category == "all") &&
			filters.Period == nil && filters.NamePattern == nil
	}

	if filters.NamePattern != nil && !filters.NamePattern.MatchString(path.Base(entry.Path)) {
		return false
	}

	// O período será verificado remotamente pelo conteúdo, após o
	// reconhecimento do tipo e nome, sem depender do mtime.
	return true
}
