package files

import (
	"errors"
	"reflect"
	"testing"
)

type syncableTestFile struct {
	steps      []string
	syncError  error
	closeError error
}

func TestSyncAndCloseRunsInOrderOnce(t *testing.T) {
	// Cenário: CORE-FILES-015 — Sincroniza antes de fechar exatamente uma vez
	// Dado um arquivo aberto para confirmação
	// Quando SyncAndClose finalizar a gravação
	// Então deve sincronizar e fechar na ordem correta uma vez

	file := &syncableTestFile{}
	if err := SyncAndClose(file); err != nil {
		t.Fatalf("arquivo íntegro deve ser confirmado: %v", err)
	}

	if !reflect.DeepEqual(file.steps, []string{"sync", "close"}) {
		t.Fatalf("deve confirmar antes de fechar, uma única vez: %v", file.steps)
	}
}

func TestSyncAndClosePreservesSyncAndCloseErrors(t *testing.T) {
	// Cenário: CORE-FILES-005 — Preserva falhas ao sincronizar e fechar arquivos
	// Dado um arquivo que pode falhar na sincronização ou no fechamento
	// Quando a operação de confirmação for solicitada
	// Então deve preservar cada erro ocorrido, inclusive quando ambos falharem
	// E deve executar sincronização e fechamento uma única vez e nessa ordem

	syncFailure := errors.New("sincronização indisponível")

	closeFailure := errors.New("fechamento indisponível")
	for _, tc := range []struct {
		name       string
		syncError  error
		closeError error
	}{
		// Cenário: Preserva falha de sincronização e executa fechamento
		{"sync", syncFailure, nil},
		// Cenário: Preserva falha de fechamento após sincronização
		{"close", nil, closeFailure},
		// Cenário: Preserva ambas as falhas de sincronização e fechamento
		{"ambos", syncFailure, closeFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := &syncableTestFile{
				syncError: tc.syncError, closeError: tc.closeError,
			}

			err := SyncAndClose(file)
			if err == nil {
				t.Fatal("falha de persistência deve impedir a publicação")
			}

			if tc.syncError != nil && !errors.Is(err, tc.syncError) {
				t.Fatalf("falha de sincronização perdida: %v", err)
			}

			if tc.closeError != nil && !errors.Is(err, tc.closeError) {
				t.Fatalf("falha de fechamento perdida: %v", err)
			}

			if !reflect.DeepEqual(file.steps, []string{"sync", "close"}) {
				t.Fatalf("mesmo com falhas, cada etapa deve ocorrer uma vez: %v", file.steps)
			}
		})
	}
}

func TestSyncAndCloseRejectsMissingFile(t *testing.T) {
	// Cenário: CORE-FILES-016 — Recusa confirmar arquivo inexistente
	// Dado um descritor de arquivo ausente
	// Quando SyncAndClose tentar confirmar a persistência
	// Então deve retornar erro em vez de informar sucesso

	if err := SyncAndClose(nil); err == nil {
		t.Fatal("arquivo ausente não pode ser considerado confirmado")
	}
}

func (f *syncableTestFile) Sync() error {
	f.steps = append(f.steps, "sync")
	return f.syncError
}

func (f *syncableTestFile) Close() error {
	f.steps = append(f.steps, "close")
	return f.closeError
}
