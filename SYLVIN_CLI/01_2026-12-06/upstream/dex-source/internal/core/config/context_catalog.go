package config

import (
	"errors"
	"fmt"

	v5 "dex/internal/shared/inventory/v5"
)

// ListContexts resolves the declared project/environment associations of all
// organizations. It does not infer contexts from servers or provider resources.
func ListContexts() ([]v5.ContextView, error) {
	catalog, err := Load()
	if err != nil {
		return nil, err
	}

	return v5.ListContexts(catalog), nil
}

// Resolve reads the active selection only when no explicit name was given.
// It rejects undeclared contexts before commands persist or act on them.
func Resolve(name string) (v5.ContextView, error) {
	if name == "" {
		var err error

		name, err = Active()
		if err != nil {
			return v5.ContextView{}, err
		}
	}

	if name == "" {
		return v5.ContextView{}, errors.New("nenhum contexto ativo: execute 'dex env use <organização/projeto/ambiente>'")
	}

	if err := validateName(name); err != nil {
		return v5.ContextView{}, err
	}

	catalog, err := Load()
	if err != nil {
		return v5.ContextView{}, err
	}

	ctx, found := v5.FindContext(catalog, name)
	if !found {
		return v5.ContextView{}, fmt.Errorf("contexto %q não encontrado na configuração v5", name)
	}

	return ctx, nil
}
