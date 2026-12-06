package get

import (
	"github.com/spf13/cobra"

	getservice "dex/internal/commands/logs/get/service"
	"dex/internal/commands/logs/shared/contract"
)

// prepare verifica os pré-requisitos locais depois da validação das opções.
// A prévia não exige credenciais remotas nem verifica a conectividade.
func (o *Options) prepare(cmd *cobra.Command) (getservice.Request, getservice.CollectionScope, error) {
	var remoteHost, remoteDirectory string

	if o.Output != "" {
		destination, err := getservice.ParseDestination(o.Output)
		if err != nil {
			return getservice.Request{}, getservice.CollectionScope{}, err
		}

		if destination.Remote {
			remoteHost, remoteDirectory = destination.Host, destination.Path
		}
	}

	logPlan, err := o.Selection.ResolvePlan(cmd, "get", remoteHost, remoteDirectory)
	if err != nil {
		return getservice.Request{}, getservice.CollectionScope{}, err
	}

	selectedContext, sources := logPlan.Context, logPlan.Sources

	request := getservice.Request{
		Selection: contract.Selection{
			Project: selectedContext.Project, Env: selectedContext.Environment,
			Server: o.Selection.Server, Context: selectedContext.Name,
		},
		Last: o.Last, Since: o.Since, Until: o.Until,
		Search: o.Search, Output: o.Output, To: o.To, DryRun: o.DryRun,
		Mode: o.Mode, Archive: o.Archive, Category: o.Category, Name: o.Name, Level: o.Level, Depth: o.Depth,
		MaxFiles: o.MaxFiles, MaxFileBytes: o.maxFileBytes, MaxTotalBytes: o.maxTotalBytes,
		AllowInsecure: o.AllowInsecure,
	}
	if err := getservice.CheckPreconditions(request, sources); err != nil {
		return getservice.Request{}, getservice.CollectionScope{}, err
	}

	return request, getservice.CollectionScope{
		Context: logPlan.Context, Sources: logPlan.Sources,
		Destination: logPlan.Destination, Policy: logPlan.Policy,
	}, nil
}
