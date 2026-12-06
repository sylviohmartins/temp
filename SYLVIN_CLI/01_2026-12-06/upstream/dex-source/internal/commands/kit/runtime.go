package kit

import (
	"os"

	"github.com/spf13/cobra"
)

// Interactive verifica se a execução permite perguntas no terminal.
func Interactive() bool {
	if os.Getenv("CI") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}

	st, err := os.Stdin.Stat()

	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
func JSONEnabled(cmd *cobra.Command) bool {
	return globalBool(cmd, "json")
}

func NoInput(cmd *cobra.Command) bool {
	return globalBool(cmd, "no-input")
}

func Verbose(cmd *cobra.Command) bool {
	return globalBool(cmd, "verbose")
}

// ContextSelection conserva o padrão vazio para comandos isolados sem a opção global.
func ContextSelection(cmd *cobra.Command) string {
	value, err := cmd.Root().PersistentFlags().GetString("context")
	if err != nil {
		return ""
	}

	return value
}

// globalBool conserva o padrão desativado para comandos isolados sem opções globais.
func globalBool(cmd *cobra.Command, name string) bool {
	enabled, err := cmd.Root().PersistentFlags().GetBool(name)

	return err == nil && enabled
}
