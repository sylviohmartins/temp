package collect

import (
	"errors"
	"os"

	"dex/internal/core/files"
	"dex/internal/core/storage"
)

// downloadTemp é a menor superfície de I/O necessária para garantir que uma
// publicação local só aconteça após gravação, chmod, sync e close completos.
// Mantemos os arquivos reais em produção; testes podem reproduzir falhas do
// sistema de arquivos sem alterar permissões globais nem depender de root.
type downloadTemp interface {
	Write([]byte) (int, error)
	Chmod(os.FileMode) error
	Sync() error
	Close() error
	Name() string
}

type downloadIO struct {
	check      func(string, int64, int, string) (spaceSnapshot, error)
	probe      func(string) (int64, string, error)
	mkdir      func(string) error
	lstat      func(string) (os.FileInfo, error)
	createTemp func(string, string) (downloadTemp, error)
	publish    func(string, string) error
	remove     func(string) error
}

func systemDownloadIO() downloadIO {
	return downloadIO{
		check: checkSpace,
		probe: storage.Probe,
		mkdir: files.MkdirAllSafe,
		lstat: os.Lstat,
		createTemp: func(dir, pattern string) (downloadTemp, error) {
			return os.CreateTemp(dir, pattern)
		},
		publish: files.PublishExclusive,
		remove:  os.Remove,
	}
}

// discardUntrackedTemp encerra o arquivo cuja posse não pôde ser registrada.
// A remoção permanece confinada ao nome retornado pelo arquivo recém-criado.
func discardUntrackedTemp(cause error, file downloadTemp, remove func(string) error) error {
	name := file.Name()
	cause = files.JoinClose(cause, file)

	if remove == nil {
		remove = os.Remove
	}

	if err := remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.Join(cause, err)
	}

	return cause
}
