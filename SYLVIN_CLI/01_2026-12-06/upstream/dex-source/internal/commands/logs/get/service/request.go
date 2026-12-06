package service

import "dex/internal/commands/logs/shared/contract"

// Request descreve os parâmetros de uma coleta, sem depender de Cobra.
type Request struct {
	Selection     contract.Selection
	Last          string
	Since         string
	Until         string
	Search        string
	Output        string
	To            string
	DryRun        bool
	Mode          string
	Archive       string
	Category      string
	Name          string
	Level         string
	Depth         int
	MaxFiles      int
	MaxFileBytes  int64
	MaxTotalBytes int64
	AllowInsecure bool
}
