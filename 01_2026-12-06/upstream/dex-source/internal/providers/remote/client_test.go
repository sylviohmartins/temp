package remote_test

import (
	"testing"

	"dex/internal/providers/ftpfs"
	"dex/internal/providers/remote"
	"dex/internal/providers/sshfs"
)

// As interfaces de leitura e publicação não se misturam: FTP não adquire
// escrita por um contrato universal, e SFTP mantém as duas capacidades.
var (
	_ remote.Client      = (*ftpfs.Client)(nil)
	_ remote.Client      = (*sshfs.Client)(nil)
	_ remote.WriteClient = (*sshfs.Client)(nil)
)

func TestFTPClientRemainsReadOnly(t *testing.T) {
	// Cenário: PROV-REMOTE-005 — Não oferece métodos de publicação em FTP/FTPS
	// Dado um cliente remoto de leitura FTP ou FTPS
	// Quando sua interface de capacidades for inspecionada
	// Então não deve expor operações de escrita no destino

	var reader remote.Client = (*ftpfs.Client)(nil)
	if _, ok := reader.(remote.WriteClient); ok {
		t.Fatal("FTP/FTPS não pode expor métodos de publicação remota")
	}
}
