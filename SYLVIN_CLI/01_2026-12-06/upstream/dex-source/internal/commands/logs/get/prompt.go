package get

import (
	"errors"
	"fmt"
	"time"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	getservice "dex/internal/commands/logs/get/service"
	"dex/internal/commands/logs/shared/contract"
	"dex/internal/core/output"
	"dex/internal/core/size"
	"dex/internal/core/ui"
)

// confirmCollect exibe o plano e solicita autorização antes da transferência.
func confirmCollect(cmd *cobra.Command, progress *ui.Progress, plan getservice.CollectionPlan, req getservice.Request, terminal bool) error {
	return confirmCollectWith(cmd, progress, plan, req, terminal, kit.Interactive(), promptCollectDecision)
}

// confirmCollectWith mantém a confirmação obrigatória e a renderização do plano,
// permitindo testar aprovações e recusas sem abrir o terminal de CI.
func confirmCollectWith(
	cmd *cobra.Command, progress *ui.Progress, plan getservice.CollectionPlan, req getservice.Request,
	terminal, interactive bool, ask func() (bool, error),
) error {
	if terminal {
		if err := renderCollectPlan(cmd, progress, plan, req); err != nil {
			return err
		}
	}

	if plan.RequireConfirmation && plan.Files > 0 && (!terminal || !interactive || kit.NoInput(cmd)) {
		return errors.New("política v5 exige confirmação interativa; não execute com --json ou --no-input")
	}

	if plan.Files > 0 && terminal && interactive && !kit.NoInput(cmd) {
		if err := applyCollectConfirmation(ask, func(duration time.Duration) {
			// A confirmação positiva permanece visível antes da próxima etapa.
			progress.RecordSuccessDuration("Coleta confirmada", duration)
		}); err != nil {
			return err
		}

		return progress.Err()
	}

	return nil
}

func renderCollectPlan(cmd *cobra.Command, progress *ui.Progress, plan getservice.CollectionPlan, req getservice.Request) error {
	// O formulário escreve novas linhas no terminal; congelar o
	// cabeçalho impede que o próximo spinner apague essas linhas.
	progress.FreezeHeading()

	if err := progress.Err(); err != nil {
		return err
	}

	printer := output.NewPrinter(cmd.OutOrStdout())

	count := fmt.Sprintf("%d arquivos", plan.Files)
	if plan.Files == 1 {
		count = "1 arquivo"
	}

	printer.Printf("\n  Plano de coleta · %s · %s na origem\n", count, size.Format(plan.SourceBytes))
	printer.Printf("    %-14s%s\n", "Período", periodLabel(req))

	content := "Eventos filtrados"
	if req.Mode == "files" {
		content = "Arquivos completos"
	}

	printer.Printf("    %-14s%s\n", "Conteúdo", content)

	packageLabel := "Nenhuma (arquivos individuais)"
	if req.Archive == "zip" {
		packageLabel = "ZIP"
	}

	printer.Printf("    %-14s%s\n", "Compactação", packageLabel)
	printer.Printf("    %-14s%s\n", "Limite", size.Format(req.MaxTotalBytes))

	destination := req.Output
	if destination == "" {
		destination = "Pasta temporária privada (criada após a confirmação)"
	}

	printer.Printf("    %-14s%s\n", "Destino", destination)

	if err := printer.Err(); err != nil {
		return fmt.Errorf("não foi possível apresentar plano de coleta: %w", err)
	}

	return nil
}

// periodLabel traduz o período solicitado sem alterar o intervalo calculado pelo serviço.
func periodLabel(req getservice.Request) string {
	if req.Last == "" {
		if req.Until == "" {
			return "Desde " + req.Since
		}

		return "De " + req.Since + " até " + req.Until
	}

	duration, err := contract.ParseLast(req.Last)
	if err != nil {
		return req.Last
	}

	for _, unit := range []struct {
		duration time.Duration
		singular string
		plural   string
	}{
		{24 * time.Hour, "Último dia", "Últimos %d dias"},
		{time.Hour, "Última hora", "Últimas %d horas"},
		{time.Minute, "Último minuto", "Últimos %d minutos"},
	} {
		if duration >= unit.duration && duration%unit.duration == 0 {
			count := int(duration / unit.duration)
			if count == 1 {
				return unit.singular
			}

			return fmt.Sprintf(unit.plural, count)
		}
	}

	return "Últimos " + req.Last
}

// applyCollectConfirmation valida a decisão do operador de forma independente
// do formulário. A decisão positiva só registra sucesso após o retorno do prompt.
func applyCollectConfirmation(ask func() (bool, error), record func(time.Duration)) error {
	started := time.Now()

	accepted, err := ask()
	if err != nil {
		return err
	}

	if !accepted {
		return errors.New("coleta cancelada antes da transferência")
	}

	if record != nil {
		record(time.Since(started))
	}

	return nil
}

func promptCollectDecision() (bool, error) {
	if !kit.Interactive() {
		return false, errors.New("a confirmação da coleta exige um terminal interativo")
	}

	var confirmed bool

	err := collectDecisionForm(&confirmed).Run()

	return confirmed, err
}

func collectDecisionForm(confirmed *bool) *huh.Form {
	return ui.NewForm(huh.NewGroup(
		huh.NewConfirm().Title("Confirmar a coleta no destino informado?").
			Affirmative("Coletar").Negative("Cancelar").Value(confirmed),
	))
}
