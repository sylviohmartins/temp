package files

import (
	"errors"
	"io"
	"io/fs"
	"math"
)

// ReadRegularLimited lê um arquivo regular até o limite informado, sem
// devolver conteúdo parcial em caso de erro. Confere os metadados antes
// e depois da abertura e limita também a leitura efetiva.
// A autorização dos caminhos cabe ao filesystem fornecido (por exemplo,
// os.Root.FS). A inspeção anterior à abertura pressupõe suporte a fs.StatFS;
// não elimina corridas de substituição do arquivo nem garante um snapshot.
func ReadRegularLimited(fsys fs.FS, name string, maxBytes int64) (result []byte, resultErr error) {
	if maxBytes < 0 || maxBytes == math.MaxInt64 {
		return nil, errors.New("invalid file size limit")
	}

	info, err := fs.Stat(fsys, name)
	if err != nil {
		return nil, err
	}

	if !regularWithinLimit(info, maxBytes) {
		return nil, errors.New("file is not regular or exceeds size limit")
	}

	file, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}

	defer func() {
		if err := file.Close(); err != nil {
			result = nil
			resultErr = errors.Join(resultErr, err)
		}
	}()

	info, err = file.Stat()
	if err != nil {
		return nil, err
	}

	if !regularWithinLimit(info, maxBytes) {
		return nil, errors.New("file is not regular or exceeds size limit")
	}

	content, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, err
	}

	if int64(len(content)) > maxBytes {
		return nil, errors.New("file exceeds size limit")
	}

	return content, nil
}

func regularWithinLimit(info fs.FileInfo, maxBytes int64) bool {
	return info.Mode().IsRegular() && info.Size() <= maxBytes
}
