package search

import (
	"errors"
	"os"
)

// checkPath verifica os pré-requisitos sem abrir nem ler os arquivos de logs.
func (o *Options) checkPath() error {
	info, err := os.Lstat(o.Path)
	if err != nil {
		return err
	}

	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("caminhos com links simbólicos não são permitidos")
	}

	if !info.Mode().IsRegular() && !info.IsDir() {
		return errors.New("--path deve indicar um arquivo comum ou um diretório")
	}

	return nil
}
