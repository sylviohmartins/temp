package files

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func TestReadRegularRejectsKernelReadFailure(t *testing.T) {
	// Cenário: Preserva a falha de leitura do kernel após abrir um arquivo regular

	// No procfs, mem representa o espaço de endereçamento do próprio processo.
	// A leitura começa no endereço zero, normalmente não mapeado; não buscamos
	// outros endereços nem consumimos qualquer conteúdo da memória do processo.
	root, err := os.OpenRoot("/proc/self")
	if err != nil {
		t.Skipf("procfs indisponível: %v", err)
	}

	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()

	info, err := root.Stat("mem")
	if err != nil || !info.Mode().IsRegular() || info.Size() != 0 {
		t.Skipf("arquivo virtual de teste indisponível: %v", err)
	}

	probe, err := root.Open("mem")
	if err != nil {
		t.Skipf("abertura de procfs indisponível: %v", err)
	}

	var first [1]byte

	n, readErr := probe.Read(first[:])
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}

	if n != 0 || !errors.Is(readErr, unix.EIO) {
		t.Skip("o endereço zero não produz a falha de leitura esperada")
	}

	content, err := ReadRegularLimited(root.FS(), "mem", 8<<20)

	var cause *os.PathError
	if content != nil || !errors.Is(err, unix.EIO) ||
		!errors.As(err, &cause) || cause.Op != "read" {
		t.Fatalf("read failure must preserve the cause without returning content: %d bytes / %v", len(content), err)
	}
}
