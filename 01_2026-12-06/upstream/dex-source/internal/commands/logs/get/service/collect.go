package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
	v5 "dex/internal/shared/inventory/v5"
)

// collection mantém o estado de uma coleta durante uma única execução.
type collection struct {
	ctx               context.Context
	req               Request
	selectedContext   inventory.Context
	policy            v5.TransferPolicy
	sources           []inventory.Source
	connector         Connector
	writeConnector    Connector
	namePattern       *regexp.Regexp
	period            contract.Period
	location          *time.Location
	output            Destination
	destinationSource *inventory.Source
	clients           map[string]remote.Client
	remoteWriter      remote.WriteClient
	files             []plannedFile
	plan              CollectionPlan
	result            Result
	stage             func(bool, string)
}

// Collect coordena preparação, descoberta, aprovação e publicação de logs.
func (s Collector) Collect(ctx context.Context, req Request, approve func(CollectionPlan) error) (result Result, retErr error) {
	state := collection{ctx: ctx, req: req, clients: map[string]remote.Client{}}
	// A coleção mantém as conexões abertas até concluir a transferência.
	// Uma falha no fechamento deve ser reportada, inclusive após a publicação,
	// sem substituir o erro original de cancelamento, descoberta ou escrita.
	defer func() {
		retErr = state.closeConnections(retErr)
		if retErr != nil {
			result.Status = "failed"
			result.Error = retErr.Error()
		}
	}()

	if err := state.prepare(s); err != nil {
		return Result{}, err
	}

	if err := state.discover(); err != nil {
		return Result{}, err
	}

	if err := state.approvePlan(approve); err != nil {
		return Result{}, err
	}

	if err := state.prepareTemporaryDestination(); err != nil {
		return state.result, err
	}

	if err := state.publishCollection(); err != nil {
		return state.result, err
	}

	// O cancelamento na última etapa não pode ser reportado como sucesso.
	if err := ctx.Err(); err != nil {
		return state.result, err
	}

	return state.successfulResult(), nil
}

func (c *collection) closeConnections(cause error) error {
	// Ordem estável evita mensagens de erro imprevisíveis com vários servidores.
	names := make([]string, 0, len(c.clients))
	for name := range c.clients {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		if err := c.clients[name].Close(); err != nil {
			if name == "__destination__" {
				name = "destino remoto"
			}

			cause = errors.Join(cause, fmt.Errorf("servidor %s: falha ao encerrar conexão: %w", name, err))
		}
	}

	return cause
}

func (c *collection) approvePlan(approve func(CollectionPlan) error) error {
	if c.plan.RequireConfirmation && c.plan.Files > 0 && approve == nil {
		return errors.New("política v5 exige confirmação explícita da coleta")
	}

	if approve != nil {
		if err := approve(c.plan); err != nil {
			return err
		}
	}

	// A aprovação pode cancelar a operação mesmo sem arquivos candidatos.
	if err := c.ctx.Err(); err != nil {
		return err
	}

	return nil
}

func (c *collection) prepareTemporaryDestination() error {
	if c.result.Temporary && c.plan.Files > 0 {
		c.stage(true, "Criando diretório temporário privado")

		directory, err := os.MkdirTemp("", "dex-logs-")
		if err != nil {
			return fmt.Errorf("não foi possível preparar destino temporário: %w", err)
		}

		c.output.Path = directory
		c.result.Output = directory
		c.stage(false, "Diretório temporário criado com acesso restrito")
	}

	return nil
}

func (c *collection) publishCollection() error {
	if c.req.Archive == "zip" && c.plan.Files > 0 {
		if err := c.zip(); err != nil {
			return err
		}
	} else if c.req.Archive == "raw" {
		if err := c.transfer(); err != nil {
			return err
		}
	}

	return nil
}

func (c *collection) successfulResult() Result {
	result := c.result

	result.Status = "success"
	if c.result.Temporary && result.Output != "" {
		result.Warnings = append(result.Warnings, "Destino temporário: o sistema operacional pode remover estes arquivos automaticamente; informe --output para conservá-los.")
	}

	if result.UnknownDates > 0 {
		warning := fmt.Sprintf("%d eventos sem data identificável foram mantidos", result.UnknownDates)
		if result.UnknownDates == 1 {
			warning = "1 evento sem data identificável foi mantido"
		}

		result.Warnings = append(result.Warnings, warning)
	}

	if c.req.Mode == "files" {
		result.Warnings = append(result.Warnings, "Arquivos completos selecionados por amostragem temporal; o conteúdo não foi filtrado por evento.")
	}

	return result
}
