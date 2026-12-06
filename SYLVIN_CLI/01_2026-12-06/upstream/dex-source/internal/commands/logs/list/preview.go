package list

import "dex/internal/shared/inventory"

// preview monta a seleção offline sem abrir conexões remotas.
func (o *Options) preview(selected inventory.Context, sources []inventory.Source, result Result) Result {
	result.Status = "planned"
	for _, source := range sources {
		result.Servers++
		for _, dir := range o.directories(source) {
			if len(result.Entries) >= o.MaxResults {
				result.Truncated = true
				break
			}

			result.Entries = append(result.Entries, Entry{
				Server: source.Name, Protocol: source.Protocol, Path: dir, Type: "fonte",
				environment: selected.Environment, address: source.Address, kind: source.Kind, root: dir,
			})
		}

		if result.Truncated {
			break
		}
	}

	return result
}
