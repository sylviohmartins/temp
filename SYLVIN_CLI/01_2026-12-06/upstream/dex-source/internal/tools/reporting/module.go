package reporting

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"dex/internal/core/files"
)

// MaxSourceBytes limita a leitura individual de arquivos Go pelos relatórios.
const MaxSourceBytes = 8 << 20

// ReadModule reads the module directive in the selected project root.
func ReadModule(root string) (result string, retErr error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}

	defer func() { retErr = files.JoinClose(retErr, dir) }()

	f, err := dir.Open("go.mod")
	if err != nil {
		return "", err
	}

	defer func() { retErr = files.JoinClose(retErr, f) }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && fields[0] == "module" {
			return fields[1], nil
		}
	}

	if err := scanner.Err(); err != nil {
		return "", err
	}

	return "", fmt.Errorf("no module directive in go.mod")
}
