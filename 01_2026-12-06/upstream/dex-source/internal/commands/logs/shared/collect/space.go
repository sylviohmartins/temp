package collect

import (
	"errors"
	"fmt"
	"math"

	"dex/internal/core/storage"
)

// spaceSnapshot descreve o orçamento definido pelo domínio de logs.
// A sondagem de disco continua genérica em core/storage.
type spaceSnapshot struct {
	Path           string `json:"path"`
	AvailableBytes int64  `json:"available_bytes"`
	ReserveBytes   int64  `json:"reserve_bytes"`
	BatchBytes     int64  `json:"batch_bytes"`
	RequiredBytes  int64  `json:"required_bytes"`
	UsableBytes    int64  `json:"usable_bytes"`
	Mode           string `json:"mode"`
	Allowed        bool   `json:"allowed"`
	Reason         string `json:"reason,omitempty"`
}

// evaluateSpace é determinística e não altera arquivos nem consulta o sistema de arquivos.
// O modo intermediário reserva espaço para o lote descompactado, o ZIP e 1%
// adicional, além de 1 MiB. A função não limpa nem exclui arquivos de origem.
func evaluateSpace(available, batch int64, minFreeGiB int, mode string) (spaceSnapshot, error) {
	if available < 0 || batch <= 0 || minFreeGiB < 5 || minFreeGiB > 1024 {
		return spaceSnapshot{}, errors.New("parâmetros de disco inválidos (reserva deve ser de pelo menos 5 GiB)")
	}

	if mode != "staged" && mode != "direct" {
		return spaceSnapshot{}, fmt.Errorf("modo %q não suportado", mode)
	}

	reserve := int64(minFreeGiB) * storage.GiB

	report := spaceSnapshot{AvailableBytes: available, ReserveBytes: reserve, BatchBytes: batch, Mode: mode}
	if available > reserve {
		report.UsableBytes = available - reserve
	}

	if mode == "direct" {
		report.Reason = "espaço livre remoto deve ser verificado antes do streaming; indisponível na inspeção apenas local"
		return report, nil
	}

	if batch > (math.MaxInt64-(1<<20))/3 {
		return spaceSnapshot{}, errors.New("lote grande demais para calcular o orçamento de disco com segurança")
	}

	// Reserva duas vezes a entrada, mais 1% de metadados e 1 MiB.
	report.RequiredBytes = batch*2 + batch/100 + (1 << 20)

	report.Allowed = report.UsableBytes >= report.RequiredBytes
	if !report.Allowed {
		report.Reason = "espaço livre insuficiente para um lote intermediário mantendo a reserva mínima"
	}

	return report, nil
}

func checkSpace(path string, batch int64, minFreeGiB int, mode string) (spaceSnapshot, error) {
	available, parent, err := storage.Probe(path)
	if err != nil {
		return spaceSnapshot{}, err
	}

	report, err := evaluateSpace(available, batch, minFreeGiB, mode)
	if err != nil {
		return spaceSnapshot{}, err
	}

	report.Path = parent

	return report, nil
}
