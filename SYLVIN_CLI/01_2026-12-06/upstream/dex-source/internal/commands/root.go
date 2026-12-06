package commands

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	configcmd "dex/internal/commands/config"
	credentialscmd "dex/internal/commands/credentials"
	docscmd "dex/internal/commands/docs"
	envcmd "dex/internal/commands/env"
	hostcmd "dex/internal/commands/host"
	"dex/internal/commands/kit"
	logscli "dex/internal/commands/logs"
)

// NewRoot monta a árvore pública de comandos. As operações permanecem nos pacotes internos.
func NewRoot(version, commit, built string) *cobra.Command {
	root := &cobra.Command{
		Use:          "dex",
		Short:        "Ferramentas para engenharia, DevOps e operações",
		Long:         "dex simplifica investigações e operações em diferentes projetos e ambientes.",
		SilenceUsage: true, SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRootAction(cmd, args, kit.Interactive(), promptRootAction)
		},
	}
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		if err := kit.RenderHelp(cmd); err != nil {
			cmd.PrintErrln(err)
		}
	})
	root.Version = version
	root.SetVersionTemplate("Dex CLI • Developer Experience {{.Version}}\n")
	root.PersistentFlags().Bool("json", false, "Emite saída estruturada (NDJSON nas pesquisas)")
	root.PersistentFlags().Bool("no-input", false, "Desativa prompts interativos")
	root.PersistentFlags().Bool("verbose", false, "Inclui detalhes técnicos")
	root.PersistentFlags().String("context", "", "Seleciona contexto sem alterar o contexto ativo (legado)")
	root.PersistentFlags().Lookup("context").Hidden = true
	root.AddGroup(
		&cobra.Group{ID: "main", Title: "COMANDOS PRINCIPAIS"},
		&cobra.Group{ID: "config", Title: "CONFIGURAÇÃO"},
		&cobra.Group{ID: "utilities", Title: "UTILITÁRIOS"},
	)

	for _, child := range []*cobra.Command{
		logscli.New(), hostcmd.New(), envcmd.New(), credentialscmd.New(), configcmd.New(), docscmd.New(),
	} {
		switch child.Name() {
		case "config", "credentials":
			child.GroupID = "config"
		case "docs":
			child.GroupID = "utilities"
		default:
			child.GroupID = "main"
		}

		root.AddCommand(child)
	}

	root.InitDefaultVersionFlag()

	if flag := root.Flags().Lookup("version"); flag != nil {
		flag.Usage = "Mostra a versão do Dex CLI"
	}

	root.InitDefaultCompletionCmd()

	configureCompletion(root)

	wrapOperations(root)

	_ = commit
	_ = built

	return root
}

// Execute preserva falhas de escrita da ajuda, pois HelpFunc do Cobra não retorna erro.
func Execute(ctx context.Context, root *cobra.Command) error {
	previous := root.HelpFunc()
	defer root.SetHelpFunc(previous)

	var helpErr error

	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		helpErr = kit.RenderHelp(cmd)
	})

	err := root.ExecuteContext(ctx)
	if helpErr != nil {
		return errors.Join(err, helpErr)
	}

	return err
}

func configureCompletion(root *cobra.Command) {
	for _, child := range root.Commands() {
		if child.Name() == "completion" {
			child.GroupID = "utilities"
		}
	}

	for _, child := range root.Commands() {
		if child.Name() != "completion" {
			continue
		}

		child.Short = "Gera scripts de autocompletar para o terminal"

		child.Long = "Gera scripts de autocompletar para Bash, Fish, PowerShell ou Zsh."
		for _, shell := range child.Commands() {
			// A biblioteca fornece textos de ajuda em inglês por padrão.
			// Preservamos as opções técnicas e traduzimos suas descrições.
			shell.Long = ""

			shell.Example = ""
			if option := shell.Flags().Lookup("no-descriptions"); option != nil {
				option.Usage = "Não inclui descrições nas sugestões"
			}

			switch shell.Name() {
			case "bash":
				shell.Short = "Gera o script de autocompletar para Bash"
			case "fish":
				shell.Short = "Gera o script de autocompletar para Fish"
			case "powershell":
				shell.Short = "Gera o script de autocompletar para PowerShell"
			case "zsh":
				shell.Short = "Gera o script de autocompletar para Zsh"
			}
		}
	}
}
