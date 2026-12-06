package kit

import (
	"encoding/json"
	"errors"

	"github.com/spf13/cobra"
)

func WriteJSON(cmd *cobra.Command, value any) error {
	encoder := json.NewEncoder(cmd.OutOrStdout())
	encoder.SetIndent("", "  ")

	return encoder.Encode(value)
}
func ValidateFormat(format string) error {
	switch format {
	case "table", "json", "csv", "md":
		return nil
	default:
		return errors.New("--format deve ser table, json, csv ou md")
	}
}
