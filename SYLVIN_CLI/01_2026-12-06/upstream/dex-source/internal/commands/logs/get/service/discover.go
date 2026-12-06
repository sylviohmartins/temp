package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path"

	"dex/internal/commands/logs/shared/collect"
	"dex/internal/core/size"
	"dex/internal/providers/keyring"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

// discover localiza candidatos e verifica os limites antes da publicação.
func (c *collection) discover() error {
	for _, source := range c.sources {
		if err := c.discoverSource(source); err != nil {
			return err
		}
	}

	c.stage(true, "Conferindo quantidade e tamanho dos arquivos")

	c.plan.Files = len(c.files)
	if c.req.Mode == "files" && c.plan.SourceBytes > c.req.MaxTotalBytes {
		return fmt.Errorf("origem de %s excede --max-size (%s)", size.Format(c.plan.SourceBytes), size.Format(c.req.MaxTotalBytes))
	}

	label := "arquivos"
	if c.plan.Files == 1 {
		label = "arquivo"
	}

	c.stage(false, fmt.Sprintf("Limites verificados · %d %s, %s", c.plan.Files, label, size.Format(c.plan.SourceBytes)))
	c.result.Candidates = c.plan.Files
	c.result.SourceBytes = c.plan.SourceBytes

	return nil
}

// discoverSource coordena a conexão, o perfil e as raízes de um servidor.
func (c *collection) discoverSource(source inventory.Source) error {
	client, err := c.connectSource(source)
	if err != nil {
		return err
	}

	var matcher *collect.WASMatcher
	if collect.IsWASProfile(c.selectedContext.Logs, source.Kind) {
		matcher, err = collect.NewWASMatcher(*c.selectedContext.Logs)
		if err != nil {
			return err
		}
	}

	for _, root := range source.Paths {
		if err := c.discoverRoot(source, client, matcher, root); err != nil {
			return err
		}
	}

	return nil
}

// connectSource valida a origem e registra a conexão para encerramento em
// Collect, inclusive quando uma etapa posterior falhar ou for cancelada.
func (c *collection) connectSource(source inventory.Source) (remote.Client, error) {
	if err := c.ctx.Err(); err != nil {
		return nil, err
	}

	if !collect.SupportsCategory(c.selectedContext.Logs, source.Kind, c.req.Category) {
		return nil, errors.New("--category exige perfil WAS para todos os servidores selecionados")
	}

	if source.Auth == nil {
		return nil, fmt.Errorf("servidor %s: autenticação não configurada", source.Name)
	}

	if len(source.Paths) == 0 {
		return nil, fmt.Errorf("servidor %s: nenhuma raiz de logs autorizada", source.Name)
	}

	c.stage(true, "Conectando ao servidor "+source.Address)

	client, err := c.connector(c.ctx, source, keyring.Store{}, c.req.AllowInsecure)
	if err != nil {
		return nil, fmt.Errorf("servidor %s: conexão: %w", source.Name, err)
	}

	c.clients[source.Name] = client
	if err := c.ctx.Err(); err != nil {
		return nil, err
	}

	c.stage(false, "Conexão e autenticação validadas · "+source.Address)
	c.plan.Servers++
	c.result.Servers = append(c.result.Servers, Server{
		ID: source.Name, Address: source.Address, Protocol: source.Protocol,
	})

	return client, nil
}

// discoverRoot aplica os filtros do comando, delega a navegação segura a
// collect.DiscoverMatching e registra apenas candidatos já verificados.
func (c *collection) discoverRoot(source inventory.Source, client remote.Client, matcher *collect.WASMatcher, root string) error {
	c.stage(true, "Localizando logs em "+source.Address)

	include := func(_ context.Context, item remote.Entry) (bool, error) {
		if item.Directory || item.Link || !c.matchesRoot(root, matcher, item) {
			return false, nil
		}

		if c.namePattern != nil && !c.namePattern.MatchString(path.Base(item.Path)) {
			return false, nil
		}

		// O probe reduz candidatos, sem se apresentar como filtro exato.
		return collect.ProbePeriodForProtocol(c.ctx, client, item,
			source.Protocol, c.period, c.location)
	}
	descend := func(item remote.Entry) bool {
		return item.Directory && !item.Link && c.matchesRoot(root, matcher, item)
	}

	budget := c.req.MaxFiles - len(c.files)
	if budget == 0 {
		return fmt.Errorf("limite de %d arquivos atingido; refine --name, --category ou período", c.req.MaxFiles)
	}

	found, err := collect.DiscoverMatching(c.ctx, client, collect.DiscoveryOptions{
		Roots: source.Paths, Directory: root, MaxDepth: c.req.Depth, MaxEntries: budget,
		Include: include, Descend: descend,
	})
	if err != nil {
		return fmt.Errorf("servidor %s: %w", source.Name, err)
	}

	if found.Truncated {
		return errors.New("mais arquivos que --max-files; refine os filtros antes da coleta")
	}

	if err := c.appendCandidates(source, root, found.Entries); err != nil {
		return err
	}

	label := "arquivos encontrados"
	if len(found.Entries) == 1 {
		label = "arquivo encontrado"
	}

	c.stage(false, fmt.Sprintf("%d %s em %s", len(found.Entries), label, source.Address))

	return nil
}

// matchesRoot centraliza a classificação WAS usada tanto para descer em uma
// pasta quanto para selecionar arquivos; outras origens não usam perfil WAS.
func (c *collection) matchesRoot(root string, matcher *collect.WASMatcher, item remote.Entry) bool {
	if matcher == nil {
		return true
	}

	return matcher.Matches(root, item, c.req.Category)
}

// appendCandidates contabiliza o volume conhecido sem perder os limites de
// arquivo individual nem permitir overflow na soma do lote.
func (c *collection) appendCandidates(source inventory.Source, root string, entries []remote.Entry) error {
	for _, item := range entries {
		if item.Size < 0 {
			return fmt.Errorf("tamanho desconhecido: %s", item.Path)
		}

		if item.Size > c.req.MaxFileBytes {
			return fmt.Errorf("arquivo %s excede --max-file-size (%s)", item.Path, size.Format(c.req.MaxFileBytes))
		}

		if c.plan.SourceBytes > math.MaxInt64-item.Size {
			return errors.New("volume de origem excede limite numérico")
		}

		c.plan.SourceBytes += item.Size
		c.files = append(c.files, plannedFile{source: source, entry: item, root: root})
	}

	return nil
}
