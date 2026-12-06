package collect

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"dex/internal/core/storage"
)

func TestFiveGiBReserveIsNeverSpent(t *testing.T) {
	// Cenário: LOG-SPACE-001 — Preserva margem mínima de cinco GiB
	// Dado um orçamento local que ultrapassa a margem mínima
	// Quando a capacidade da coleta for avaliada
	// Então deve recusar a operação por espaço insuficiente

	batch := int64(1 << 30)

	r, err := evaluateSpace(6*storage.GiB, batch, 5, "staged")
	if err != nil {
		t.Fatal(err)
	}

	if r.Allowed || r.UsableBytes != storage.GiB || r.ReserveBytes != 5*storage.GiB {
		t.Fatalf("expected low-disk block, got %+v", r)
	}
}
func TestBudgetRequiresSpaceAboveReserve(t *testing.T) {
	// Cenário: LOG-SPACE-003 — Não consome a reserva ao atingir exatamente seu limite
	// Dado um destino cujo espaço livre iguala a margem reservada
	// Quando o orçamento local for calculado
	// Então deve rejeitar a transferência

	for _, available := range []int64{0, 5 * storage.GiB, 5*storage.GiB - 1} {
		snapshot, err := evaluateSpace(available, storage.GiB, 5, "staged")
		if err != nil {
			t.Fatal(err)
		}

		if snapshot.Allowed || snapshot.UsableBytes != 0 ||
			snapshot.ReserveBytes != 5*storage.GiB ||
			!strings.Contains(snapshot.Reason, "espaço livre insuficiente") {
			t.Fatalf("reserva mínima nunca pode ser consumida, mesmo parcialmente: %+v", snapshot)
		}
	}
}

func TestSpaceCheckRejectsUnsafeDestination(t *testing.T) {
	// Cenário: LOG-SPACE-004 — Propaga erro de ancestral que não é diretório
	// Dado um workspace cujo ancestral é um arquivo regular
	// Quando a verificação de espaço for solicitada
	// Então deve preservar o erro de diretório incompatível

	root := t.TempDir()

	blocked := filepath.Join(root, "blocked.txt")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := checkSpace(filepath.Join(blocked, "logs"), storage.GiB, 5, "staged"); !errors.Is(err, syscall.ENOTDIR) {
		t.Fatalf("destino com ancestral não diretório deve ser explicitamente recusado: %v", err)
	}
}

func TestDiskBudgetRejectsIntegerOverflow(t *testing.T) {
	// Cenário: LOG-SPACE-005 — Recusa cálculo de orçamento com estouro numérico
	// Dado um lote cujo tamanho excede o limite representável
	// Quando seu orçamento de armazenamento for calculado
	// Então deve rejeitar o lote sem aceitar o valor inválido

	_, err := evaluateSpace(math.MaxInt64, math.MaxInt64/2, 5, "staged")
	if err == nil || !strings.Contains(err.Error(), "lote grande demais") {
		t.Fatalf("orçamento não pode gerar estouro de int64: %v", err)
	}
}

func TestDirectTransferDoesNotClaimRemoteSpaceCheck(t *testing.T) {
	// Cenário: LOG-SPACE-006 — Não presume espaço remoto seguro no modo direto
	// Dada uma transferência direta sem medição do destino remoto
	// Quando a prévia de orçamento for construída
	// Então deve preservar a exigência de verificação remota

	snapshot, err := evaluateSpace(40*storage.GiB, storage.GiB, 5, "direct")
	if err != nil {
		t.Fatal(err)
	}

	if snapshot.Allowed || snapshot.RequiredBytes != 0 ||
		snapshot.Mode != "direct" || !strings.Contains(snapshot.Reason, "espaço livre remoto") {
		t.Fatalf("modo direto não pode afirmar segurança sem sondagem remota: %+v", snapshot)
	}
}
func TestStagedBatchBudgetWithHeadroom(t *testing.T) {
	// Cenário: Mantém margem de segurança no orçamento da coleta em lotes
	r, err := evaluateSpace(10*storage.GiB, 1*storage.GiB, 5, "staged")
	if err != nil {
		t.Fatal(err)
	}

	if !r.Allowed || r.RequiredBytes < 2*storage.GiB {
		t.Fatalf("expected safe budget, got %+v", r)
	}
}
func TestCannotReduceReserveBelowFiveGiB(t *testing.T) {
	// Cenário: Impede reduzir a reserva mínima de disco abaixo de cinco GiB
	if _, err := evaluateSpace(100*storage.GiB, 1*storage.GiB, 4, "staged"); err == nil {
		t.Fatal("expected reserve floor")
	}
}

func TestDiskBudgetAccountsForCompressedFiles(t *testing.T) {
	// Cenário: Considera arquivos compactados no orçamento de disco
	const batch = 1 * storage.GiB

	snapshot, err := evaluateSpace(10*storage.GiB, batch, 5, "staged")
	if err != nil {
		t.Fatal(err)
	}

	want := 2*batch + batch/100 + (1 << 20)
	if snapshot.RequiredBytes != want ||
		snapshot.ReserveBytes != 5*storage.GiB ||
		snapshot.UsableBytes != 5*storage.GiB ||
		!snapshot.Allowed || snapshot.BatchBytes != batch {
		t.Fatalf("a coleta intermediária precisa reservar lote, compactação e margem: %+v", snapshot)
	}
}

func TestDiskBudgetRejectsInvalidParameters(t *testing.T) {
	for _, scenario := range []struct {
		name             string
		available, batch int64
		reserve          int
		mode, want       string
	}{
		// Cenário: Recusa espaço livre negativo
		{"negative free space", -1, 1, 5, "staged", "parâmetros de disco inválidos"},
		// Cenário: Recusa tamanho de lote zerado
		{"tamanho de lote vazio", storage.GiB, 0, 5, "staged", "parâmetros de disco inválidos"},
		// Cenário: Recusa reserva inferior ao mínimo de cinco GiB
		{"reserva abaixo de 5 storage.GiB", 20 * storage.GiB, storage.GiB, 4, "staged", "parâmetros de disco inválidos"},
		// Cenário: Recusa reserva acima do limite de um TiB
		{"reserva maior que 1 TiB", 2000 * storage.GiB, storage.GiB, 1025, "staged", "parâmetros de disco inválidos"},
		// Cenário: Recusa modo desconhecido de uso de disco
		{"modo desconhecido", 20 * storage.GiB, storage.GiB, 5, "untrusted", "modo"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			_, err := evaluateSpace(scenario.available, scenario.batch, scenario.reserve, scenario.mode)
			if err == nil || !strings.Contains(err.Error(), scenario.want) {
				t.Fatalf("política inválida deve recusar operação: %v", err)
			}
		})
	}
}

func TestSpaceCheckEnforcesLocalReserve(t *testing.T) {
	// Cenário: Exige reserva local mínima antes de coletar
	root := t.TempDir()

	available, _, err := storage.Probe(root)
	if err != nil {
		t.Fatal(err)
	}

	report, err := checkSpace(root, storage.GiB, 5, "staged")
	if err != nil {
		t.Fatal(err)
	}

	if report.Path != root || report.AvailableBytes < 0 ||
		report.ReserveBytes != 5*storage.GiB ||
		report.BatchBytes != storage.GiB ||
		report.RequiredBytes != 2*storage.GiB+storage.GiB/100+(1<<20) {
		t.Fatalf("a avaliação precisa usar o espaço efetivo do destino: %+v", report)
	}

	// O espaço pode mudar em pequenas quantidades entre as sondagens,
	// portanto não comparamos os bytes livres por igualdade.
	if available < 0 {
		t.Fatal("capacidade de disco não pode ser negativa")
	}
}

func TestSpaceCheckPropagatesProbeFailure(t *testing.T) {
	// Cenário: Propaga falha na consulta de espaço livre
	path := filepath.Join(t.TempDir(), "artefato.log")
	if err := os.WriteFile(path, []byte("arquivo"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := checkSpace(path, storage.GiB, 5, "staged"); err == nil {
		t.Fatal("um arquivo regular não pode ser usado como pasta de coleta")
	}

	if _, err := checkSpace(t.TempDir(), 0, 5, "staged"); err == nil {
		t.Fatal("limite de lote inválido não pode permitir execução")
	}
}
