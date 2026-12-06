package files

import (
	"errors"
	"os"
	"reflect"
	"testing"
)

type trackedTempFixture struct {
	name     string
	steps    []string
	syncErr  error
	closeErr error
}

func TestTemporaryFinalizesAndCleansUpOnce(t *testing.T) {
	// Cenário: CORE-FILES-017 — Confirma e remove temporário sem repetir operações
	// Dado um arquivo temporário com callbacks de sync, close e remove
	// Quando sua confirmação e limpeza forem executadas
	// Então deve chamar cada operação permitida uma vez sem atingir outros arquivos

	temp := &trackedTempFixture{name: "parte"}
	removed := 0

	owned, err := TrackTemporary(temp, func(name string) error {
		if name != "parte" {
			t.Fatalf("removendo outro arquivo: %s", name)
		}

		removed++

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := owned.SyncAndClose(); err != nil {
		t.Fatal(err)
	}

	if err := owned.Cleanup(); err != nil {
		t.Fatal(err)
	}

	if err := owned.Cleanup(); err != nil {
		t.Fatal(err)
	}

	if removed != 1 || !reflect.DeepEqual(temp.steps, []string{"sync", "close"}) {
		t.Fatalf("temporário deve sincronizar, fechar e remover uma vez: passos=%v remoções=%d", temp.steps, removed)
	}

	if err := owned.SyncAndClose(); err == nil {
		t.Fatal("não pode sincronizar descritor já fechado")
	}
}

func TestTemporaryPreservesErrorsAndCleansUpOnce(t *testing.T) {
	// Cenário: CORE-FILES-004 — Preserva falhas de temporário sem repetir limpeza
	// Dado um arquivo temporário com erros de sincronização, fechamento e remoção
	// Quando a confirmação e o descarte forem solicitados
	// Então deve preservar as causas de erro correspondentes
	// E não deve repetir a remoção nem o fechamento

	syncErr, closeErr, removeErr := errors.New("sync"), errors.New("close"), errors.New("remove")
	temp := &trackedTempFixture{name: "parte", syncErr: syncErr, closeErr: closeErr}
	removed := 0

	owned, err := TrackTemporary(temp, func(string) error { removed++; return removeErr })
	if err != nil {
		t.Fatal(err)
	}

	first := owned.SyncAndClose()
	if !errors.Is(first, syncErr) || !errors.Is(first, closeErr) {
		t.Fatalf("sincronização e fechamento precisam preservar causas: %v", first)
	}

	second := owned.Cleanup()
	if !errors.Is(second, removeErr) || removed != 1 {
		t.Fatalf("remoção deve preservar sua falha: %v / %d", second, removed)
	}

	if err := owned.Cleanup(); err != nil || removed != 1 {
		t.Fatalf("falha anterior não autoriza tentar excluir novamente: %v / %d", err, removed)
	}

	if !reflect.DeepEqual(temp.steps, []string{"sync", "close"}) {
		t.Fatalf("o descritor não pode ser fechado novamente: %v", temp.steps)
	}
}

func TestTemporaryDiscardsAfterCloseErrorOnce(t *testing.T) {
	// Cenário: CORE-FILES-018 — Descarta temporário com erro preservado e sem repetição
	// Dado um temporário cujo fechamento falha
	// Quando a limpeza for executada e repetida
	// Então deve preservar a falha original sem tentar fechar novamente

	closeErr := errors.New("close")
	temp := &trackedTempFixture{name: "parte", closeErr: closeErr}

	owned, err := TrackTemporary(temp, func(string) error { return os.ErrNotExist })
	if err != nil {
		t.Fatal(err)
	}

	if err := owned.Cleanup(); !errors.Is(err, closeErr) {
		t.Fatalf("falha de fechamento não pode ser perdida: %v", err)
	}

	if err := owned.Cleanup(); err != nil {
		t.Fatalf("segundo descarte não deve falhar: %v", err)
	}

	if len(temp.steps) != 1 || temp.steps[0] != "close" {
		t.Fatalf("deve fechar uma única vez: %v", temp.steps)
	}
}

func TestTemporaryRejectsIncompleteDependencies(t *testing.T) {
	// Cenário: CORE-FILES-019 — Recusa temporário com dependências ausentes
	// Dado um arquivo temporário sem nome, descritor ou remoção configurados
	// Quando sua criação ou confirmação for solicitada
	// Então deve rejeitar a operação sem publicar artefatos

	if _, err := TrackTemporary(nil, func(string) error { return nil }); err == nil {
		t.Fatal("temporário ausente")
	}

	if _, err := TrackTemporary(&trackedTempFixture{name: "a"}, nil); err == nil {
		t.Fatal("remoção ausente")
	}

	if _, err := TrackTemporary(&trackedTempFixture{}, func(string) error { return nil }); err == nil {
		t.Fatal("temporário sem nome")
	}

	var absent *Temporary
	if err := absent.Cleanup(); err == nil {
		t.Fatal("temporário ausente não deve ser descartado")
	}

	if err := absent.Close(); err == nil {
		t.Fatal("fechamento em temporário ausente deve falhar")
	}

	if err := absent.SyncAndClose(); err == nil {
		t.Fatal("sincronização em temporário ausente deve falhar")
	}
}

func (f *trackedTempFixture) Name() string { return f.name }
func (f *trackedTempFixture) Sync() error {
	f.steps = append(f.steps, "sync")
	return f.syncErr
}
func (f *trackedTempFixture) Close() error {
	f.steps = append(f.steps, "close")
	return f.closeErr
}
