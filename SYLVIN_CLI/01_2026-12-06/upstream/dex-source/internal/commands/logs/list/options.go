package list

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"dex/internal/commands/kit"
	"dex/internal/commands/logs/shared"
	"dex/internal/commands/logs/shared/contract"
	"dex/internal/shared/inventory"
)

type Options struct {
	// O resolvedor injetável permite simular falhas do diálogo interativo
	// mantendo o contrato de seleção do inventário em produção.
	resolveSelection     func(*cobra.Command) (inventory.Context, []inventory.Source, error)
	interactiveSelection func() bool
	connectRemote        connector
	onServerStart        func(string)
	onServerConnected    func(string)
	onServer             func(string, int, int, time.Duration)
	onSummaryStart       func()
	onSummaryDone        func()
	Selection            shared.Selection
	Path                 string
	Format               string
	DryRun               bool
	DemoProgress         bool
	Depth                int
	MaxResults           int
	AllowInsecure        bool
	Category             string
	Name                 string
	Last                 string
	Since                string
	Until                string

	namePattern *regexp.Regexp
	period      *contract.Period
}

func (o *Options) validate() error {
	if o.DemoProgress && !o.DryRun {
		return fmt.Errorf("--demo-progress exige --dry-run")
	}

	if o.DemoProgress && o.Format != "table" {
		return fmt.Errorf("--demo-progress exige saída table")
	}

	if err := kit.ValidateFormat(o.Format); err != nil {
		return err
	}

	if !contract.ValidDepth(o.Depth) {
		return fmt.Errorf("--depth deve estar entre 0 e 3")
	}

	if o.MaxResults < 1 || o.MaxResults > 2000 {
		return fmt.Errorf("--max-results deve estar entre 1 e 2000")
	}

	return o.validateFilters()
}

func (o *Options) validateFilters() error {
	if o.Category == "" {
		o.Category = "all"
	}

	if !contract.ValidCategory(o.Category) {
		return fmt.Errorf("--category deve ser all, app, jvm, ffdc ou nodeagent")
	}

	o.namePattern = nil
	if strings.TrimSpace(o.Name) != "" {
		rx, err := contract.CompileNamePattern(o.Name)
		if err != nil {
			return fmt.Errorf("--name contém expressão regular inválida: %w", err)
		}

		o.namePattern = rx
	}

	o.period = nil
	if o.Last != "" || o.Since != "" || o.Until != "" {
		period, err := contract.ParsePeriod(time.Now(), o.Last, o.Since, o.Until)
		if err != nil {
			return err
		}

		o.period = &period
	}

	return nil
}
