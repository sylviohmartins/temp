package collect

import (
	"os"

	"dex/internal/core/files"
	"dex/internal/core/storage"
)

// zipLocalFile permite simular falhas de persistência depois da escrita do ZIP
// sem trocar o arquivo real por um buffer nem reduzir a reserva de disco.
type zipLocalFile interface {
	downloadTemp
}

type zipLocalIO struct {
	probe      func(string) (int64, string, error)
	mkdir      func(string) error
	createTemp func(string, string) (zipLocalFile, error)
	publish    func(string, string) error
	remove     func(string) error
}

func systemZipLocalIO() zipLocalIO {
	return zipLocalIO{
		probe: storage.Probe,
		mkdir: files.MkdirAllSafe,
		createTemp: func(directory, pattern string) (zipLocalFile, error) {
			return os.CreateTemp(directory, pattern)
		},
		publish: files.PublishExclusive,
		remove:  os.Remove,
	}
}
