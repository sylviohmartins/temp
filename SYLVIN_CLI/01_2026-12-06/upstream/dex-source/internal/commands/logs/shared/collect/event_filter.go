package collect

import (
	"time"

	"dex/internal/commands/logs/shared/contract"
)

// EventFilter reúne os critérios de seleção de eventos nos fluxos local,
// remoto e ZIP. Os limites de transferência pertencem à operação que o utiliza.
type EventFilter struct {
	Period   contract.Period
	Location *time.Location
	Search   string
	Level    string
}

// EventDownloadOptions define a seleção e o limite da saída de um download
// de eventos. O limite da origem permanece em DownloadRequest.MaxBytes.
type EventDownloadOptions struct {
	Filter    EventFilter
	MaxOutput int64
}
