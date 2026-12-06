package list

import (
	"context"
	"strings"
	"testing"

	"dex/internal/shared/inventory"
)

func TestListConnectRejectsUnauthorizedFTP(t *testing.T) {
	// Cenário: Usa o conector padrão e recusa FTP sem autorização explícita antes da rede
	source := inventory.Source{
		Name: "ftp-01", Protocol: "ftp", Environment: "staging", AllowInsecure: true,
		Access: &inventory.Access{Read: true}, Auth: &inventory.AuthProfile{Method: "password"},
	}
	o := &Options{}

	client, err := o.connect(context.Background(), source)
	if client != nil || err == nil || !strings.Contains(err.Error(), "allow_insecure no YAML e --allow-insecure") {
		t.Fatalf("conector padrão deve exigir autorização antes de resolver credenciais: %v / %v", client, err)
	}
}
