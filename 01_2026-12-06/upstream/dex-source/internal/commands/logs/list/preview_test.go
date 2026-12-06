package list

import (
	"testing"

	"dex/internal/shared/inventory"
)

// A prévia deve respeitar o orçamento sem consultar servidores.
func TestListPreviewLimitsSourcesOffline(t *testing.T) {
	// Cenário: Limita origens na prévia sem acesso remoto
	o := &Options{DryRun: true, MaxResults: 2}
	sources := []inventory.Source{
		{Name: "s1", Protocol: "sftp", Paths: []string{"/logs/app", "/logs/jvm"}},
		{Name: "s2", Protocol: "sftp", Paths: []string{"/logs/other"}},
	}

	got := o.preview(inventory.Context{Environment: "development"}, sources, Result{Entries: []Entry{}})
	if got.Status != "planned" || got.RemoteChecked || !got.Truncated {
		t.Fatalf("prévia inesperada: %+v", got)
	}

	if got.Servers != 2 || len(got.Entries) != 2 {
		t.Fatalf("prévia deve preservar o limite e a contagem de fontes: %+v", got)
	}
}
