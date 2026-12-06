package files

import "errors"

// syncCloser é a capacidade mínima de um arquivo temporário que precisa
// confirmar seus dados e encerrar o descritor antes da publicação.
type syncCloser interface {
	Sync() error
	Close() error
}

// SyncAndClose confirma os dados e fecha o arquivo uma única vez, mesmo
// quando Sync falha. Preserva ambas as causas para que o chamador decida
// se deve descartar o temporário ou tentar publicá-lo.
// A função não publica nem remove arquivos e não deve ser chamada novamente
// sobre o mesmo descritor.
func SyncAndClose(file syncCloser) error {
	if file == nil {
		return errors.New("arquivo temporário não informado")
	}

	syncErr := file.Sync()
	closeErr := file.Close()

	return errors.Join(syncErr, closeErr)
}
