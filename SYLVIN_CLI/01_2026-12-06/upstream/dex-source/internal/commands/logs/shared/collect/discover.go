package collect

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"time"

	"dex/internal/providers/remote"
)

type Discovery struct {
	Directory string         `json:"directory"`
	Entries   []remote.Entry `json:"entries"`
	Truncated bool           `json:"truncated"`
}

// DiscoveryOptions define os limites, as raízes e os predicados da descoberta
// remota. A aplicação decide quais arquivos incluir e quais pastas percorrer.
type DiscoveryOptions struct {
	Roots      []string
	Directory  string
	MaxDepth   int
	MaxEntries int
	Include    func(context.Context, remote.Entry) (bool, error)
	Descend    func(remote.Entry) bool
}

type discoveryJob struct {
	dir   string
	depth int
}

// DiscoverMatching avalia o predicado antes de consumir o limite. Ele pode
// realizar inspeções remotas limitadas e propaga falhas de leitura.
func DiscoverMatching(ctx context.Context, client remote.Client, options DiscoveryOptions) (Discovery, error) {
	if err := validateDiscoveryOptions(options); err != nil {
		return Discovery{}, err
	}

	queue := []discoveryJob{{dir: options.Directory, depth: 0}}
	seen := map[string]bool{}
	result := Discovery{Directory: options.Directory, Entries: []remote.Entry{}}

	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return Discovery{}, err
		}

		curr := queue[0]
		queue = queue[1:]

		if seen[curr.dir] {
			continue
		}

		seen[curr.dir] = true

		entries, err := listDiscoveryEntries(ctx, client, curr.dir)
		if err != nil {
			return Discovery{}, err
		}

		if err := collectDiscoveryEntries(ctx, options, curr, entries, &queue, &result); err != nil {
			return Discovery{}, err
		}

		if result.Truncated {
			return result, nil
		}
	}

	return result, nil
}

func FilterModified(items []remote.Entry, since, until time.Time) []remote.Entry {
	result := make([]remote.Entry, 0, len(items))
	for _, v := range items {
		if v.Directory {
			result = append(result, v)
			continue
		}

		// Datas e horários desconhecidos não podem ser tratados como correspondências exatas.
		if v.Modified.IsZero() && (!since.IsZero() || !until.IsZero()) {
			continue
		}

		if !since.IsZero() && v.Modified.Before(since) {
			continue
		}

		if !until.IsZero() && v.Modified.After(until) {
			continue
		}

		result = append(result, v)
	}

	return result
}

func validateDiscoveryOptions(options DiscoveryOptions) error {
	if options.MaxDepth < 0 || options.MaxDepth > 3 {
		return errors.New("a profundidade deve estar entre 0 e 3")
	}

	if options.MaxEntries < 1 || options.MaxEntries > 2000 {
		return errors.New("o limite de entradas deve estar entre 1 e 2000")
	}

	return remote.CheckAllowedPath(options.Roots, options.Directory)
}

func listDiscoveryEntries(ctx context.Context, client remote.Client, directory string) ([]remote.Entry, error) {
	entries, err := client.List(ctx, directory)
	if err != nil {
		return nil, fmt.Errorf("falha ao listar diretório %s: %w", directory, err)
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Directory != entries[j].Directory {
			return entries[i].Directory
		}

		return entries[i].Name < entries[j].Name
	})

	return entries, nil
}

func collectDiscoveryEntries(ctx context.Context, options DiscoveryOptions, curr discoveryJob, entries []remote.Entry, queue *[]discoveryJob, result *Discovery) error {
	for _, item := range entries {
		if !remote.ValidEntryName(item.Name) {
			continue
		}

		if err := remote.CheckAllowedPath(options.Roots, item.Path); err != nil {
			continue
		}

		if item.Directory && !item.Link && curr.depth < options.MaxDepth &&
			(options.Descend == nil || options.Descend(item)) {
			*queue = append(*queue, discoveryJob{dir: path.Clean(item.Path), depth: curr.depth + 1})
		}

		matched, err := matchesDiscoveryEntry(ctx, options, item)
		if err != nil {
			return err
		}

		if !matched {
			continue
		}

		if len(result.Entries) >= options.MaxEntries {
			result.Truncated = true
			return nil
		}

		result.Entries = append(result.Entries, item)
	}

	return nil
}

func matchesDiscoveryEntry(ctx context.Context, options DiscoveryOptions, item remote.Entry) (bool, error) {
	if options.Include == nil {
		return true, nil
	}

	matched, err := options.Include(ctx, item)
	if err != nil {
		return false, fmt.Errorf("falha ao verificar arquivo %s: %w", item.Path, err)
	}

	return matched, nil
}
