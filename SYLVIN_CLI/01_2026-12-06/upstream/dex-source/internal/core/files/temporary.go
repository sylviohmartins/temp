package files

import (
	"errors"
	"os"
)

// TemporaryFile expõe apenas as capacidades necessárias para encerrar e
// descartar um arquivo temporário. O chamador continua responsável por
// decidir quando sincronizar, publicar ou descartar.
type TemporaryFile interface {
	Name() string
	Sync() error
	Close() error
}

// Temporary controla a posse de um temporário local sem fechá-lo duas vezes.
// Não é seguro para uso concorrente. Cleanup remove somente o nome registrado.
type Temporary struct {
	file    TemporaryFile
	name    string
	remove  func(string) error
	closed  bool
	cleaned bool
}

// TrackTemporary assume a responsabilidade pelo fechamento e descarte.
// A remoção injetável permite testar falhas sem modificar arquivos globais.
func TrackTemporary(file TemporaryFile, remove func(string) error) (*Temporary, error) {
	if file == nil || remove == nil {
		return nil, errors.New("arquivo temporário e remoção são obrigatórios")
	}

	name := file.Name()
	if name == "" {
		return nil, errors.New("arquivo temporário sem nome")
	}

	return &Temporary{file: file, name: name, remove: remove}, nil
}

// Close encerra o descritor uma única vez, inclusive se Close falhar.
func (t *Temporary) Close() error {
	if t == nil {
		return errors.New("arquivo temporário ausente")
	}

	if t.closed {
		return nil
	}

	t.closed = true

	return t.file.Close()
}

// SyncAndClose sincroniza e fecha uma única vez. Mesmo quando Sync falha,
// o fechamento é tentado, sem permitir nova tentativa sobre o descritor.
func (t *Temporary) SyncAndClose() error {
	if t == nil {
		return errors.New("arquivo temporário ausente")
	}

	if t.closed {
		return errors.New("arquivo temporário já fechado")
	}

	t.closed = true

	return SyncAndClose(t.file)
}

// Cleanup fecha, se necessário, e remove o caminho criado pela operação.
// Chamadas seguintes não repetem a remoção, evitando excluir um sucessor.
// Um arquivo já ausente não é falha de descarte.
func (t *Temporary) Cleanup() error {
	if t == nil {
		return errors.New("arquivo temporário ausente")
	}

	closeErr := t.Close()
	if t.cleaned {
		return closeErr
	}

	t.cleaned = true

	removeErr := t.remove(t.name)
	if errors.Is(removeErr, os.ErrNotExist) {
		removeErr = nil
	}

	return errors.Join(closeErr, removeErr)
}
