package remote

import (
	"context"
	"fmt"
	"path"
)

// VerifyEntryStable confirma, por metadados, que uma entrada remota não foi
// substituída, removida ou alterada entre duas etapas de leitura.
// Não garante detecção de alterações que preservem tamanho e modificação.
func VerifyEntryStable(ctx context.Context, client Client, before Entry) error {
	entries, err := client.List(ctx, path.Dir(before.Path))
	if err != nil {
		return fmt.Errorf("não foi possível verificar a estabilidade da origem: %w", err)
	}

	for _, current := range entries {
		if current.Name != before.Name {
			continue
		}

		if current.Directory || current.Link || current.Size != before.Size ||
			(!before.Modified.IsZero() && !current.Modified.Equal(before.Modified)) {
			return fmt.Errorf("arquivo remoto alterado durante a coleta: %s", before.Path)
		}

		return nil
	}

	return fmt.Errorf("arquivo remoto desapareceu durante a coleta: %s", before.Path)
}
