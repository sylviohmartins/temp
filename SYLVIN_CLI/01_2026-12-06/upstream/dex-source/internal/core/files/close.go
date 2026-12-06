package files

import (
	"errors"
	"io"
)

// JoinClose encerra o recurso e preserva a causa anterior quando o fechamento
// também falha. Um recurso opcional ausente não altera o resultado.
func JoinClose(cause error, resource io.Closer) error {
	if resource == nil {
		return cause
	}

	if err := resource.Close(); err != nil {
		return errors.Join(cause, err)
	}

	return cause
}
