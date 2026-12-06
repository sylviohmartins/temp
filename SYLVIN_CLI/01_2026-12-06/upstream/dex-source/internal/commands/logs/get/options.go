package get

import (
	"fmt"
	"strings"
	"time"

	"dex/internal/commands/kit"
	getservice "dex/internal/commands/logs/get/service"
	"dex/internal/commands/logs/shared"
	"dex/internal/commands/logs/shared/contract"
)

type Options struct {
	Selection     shared.Selection
	Last          string
	Search        string
	Since         string
	Until         string
	Category      string
	Name          string
	Level         string
	Mode          string
	Archive       string
	Output        string
	To            string
	Format        string
	DryRun        bool
	AllowInsecure bool
	Depth         int
	MaxFiles      int
	MaxFileSize   string
	MaxSize       string
	maxFileBytes  int64
	maxTotalBytes int64
}

// validate não acessa rede nem inventário. Opções inválidas falham primeiro.
func (o *Options) validate() error {
	if err := kit.ValidateFormat(o.Format); err != nil {
		return err
	}

	if _, err := contract.ParsePeriod(time.Now(), o.Last, o.Since, o.Until); err != nil {
		return err
	}

	if err := o.validateDestination(); err != nil {
		return err
	}

	if err := o.validateLimits(); err != nil {
		return err
	}

	return o.validateFilters()
}

func (o *Options) validateDestination() error {
	if o.Mode != "events" && o.Mode != "files" {
		return fmt.Errorf("--mode deve ser events ou files")
	}

	if o.Archive != "raw" && o.Archive != "zip" {
		return fmt.Errorf("--archive deve ser raw ou zip")
	}

	if o.Output != "" && o.To != "" {
		return fmt.Errorf("--output e --to são destinos mutuamente exclusivos")
	}

	if o.Output != "" {
		if _, err := getservice.ParseDestination(o.Output); err != nil {
			return fmt.Errorf("--output: %w", err)
		}
	}

	return nil
}

func (o *Options) validateLimits() error {
	// Sem --output, a coleta real usa uma pasta temporária privada,
	// criada somente após a confirmação do plano.
	if !contract.ValidDepth(o.Depth) {
		return fmt.Errorf("--depth deve estar entre 0 e 3")
	}

	if o.MaxFiles < 1 || o.MaxFiles > 2000 {
		return fmt.Errorf("--max-files deve estar entre 1 e 2000")
	}

	fileBytes, err := getservice.ParseSize(o.MaxFileSize)
	if err != nil || fileBytes > 10<<30 {
		return fmt.Errorf("--max-file-size: use tamanho entre 1b e 10gb")
	}

	totalBytes, err := getservice.ParseSize(o.MaxSize)
	if err != nil || totalBytes > 100<<30 {
		return fmt.Errorf("--max-size: use tamanho entre 1b e 100gb")
	}

	o.maxFileBytes, o.maxTotalBytes = fileBytes, totalBytes

	return nil
}

func (o *Options) validateFilters() error {
	if !contract.ValidCategory(o.Category) {
		return fmt.Errorf("--category deve ser all, app, jvm, ffdc ou nodeagent")
	}

	if o.Name != "" {
		if _, err := contract.CompileNamePattern(o.Name); err != nil {
			return fmt.Errorf("--name inválido: %w", err)
		}
	}

	o.Level = strings.ToLower(strings.TrimSpace(o.Level))
	switch o.Level {
	case "", "error", "warn", "info", "debug", "trace":
	default:
		return fmt.Errorf("--level deve ser error, warn, info, debug ou trace")
	}

	if o.Mode == "files" && (o.Search != "" || o.Level != "") {
		return fmt.Errorf("--search e --level exigem --mode events")
	}

	return nil
}
