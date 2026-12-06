package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
)

func TestPlanPreviewRejectsLegacyInventoryFallback(t *testing.T) {
	// Cenário: LOG-GET-045 — Exige plano de inventário v5 explícito para prévia
	// Dado uma prévia sem escopo injetado e arquivo legado no disco
	// Quando o planejamento tentar resolver o inventário
	// Então deve recusar fallback implícito

	manifest := "version: 2\nservers:\n  - name: app-01\n    protocol: sftp\n    address: 192.0.2.10\n    paths: [/var/log/app]\ncontexts:\n  - name: equipe/app/development\n    source_refs: [app-01]\n"

	path := filepath.Join(t.TempDir(), "inventory.yaml")
	if err := os.WriteFile(path, []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DEX_CONFIG", path)

	result, err := (Collector{}).Preview(context.Background(), Request{
		Selection: contract.Selection{Project: "app", Env: "development"},
		Last:      "1h", DryRun: true, Mode: "events",
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "inventário v5: plano de inventário não fornecido") {
		t.Fatalf("prévia sem plano não pode carregar YAML legado do disco: %+v / %v", result, err)
	}
}

func TestPlanExecutionRequiresExplicitScope(t *testing.T) {
	// Cenário: LOG-GET-046 — Exige plano autorizado antes da execução real
	// Dado uma coleta sem inventário v5 carregado
	// Quando o serviço tentar executar
	// Então deve recusar a operação antes de conectar

	t.Setenv("DEX_CONFIG", filepath.Join(t.TempDir(), "inexistente.yaml"))
	request := Request{
		Selection: contract.Selection{Project: "app", Env: "development"},
		Last:      "1h", Output: t.TempDir(), Mode: "events", Archive: "raw",
		Depth: 1, MaxFiles: 10, MaxFileBytes: 1 << 20, MaxTotalBytes: 1 << 20,
	}

	_, err := (Collector{}).Collect(context.Background(), request, nil)
	if err == nil || !strings.Contains(err.Error(), "inventário v5: plano de inventário não fornecido") {
		t.Fatalf("coleta sem plano deve falhar antes de conectar: %v", err)
	}
}

func TestPlanPrefersInjectedScope(t *testing.T) {
	// Cenário: LOG-GET-047 — Prioriza escopo injetado e propaga sua falha
	// Dado um carregador de inventário explicitamente injetado
	// Quando a prévia for calculada ou o carregador falhar
	// Então deve utilizar somente a fonte injetada, sem fallback para disco

	t.Setenv("DEX_CONFIG", filepath.Join(t.TempDir(), "inexistente.yaml"))

	calls := 0
	service := Collector{ResolveScope: func(context.Context, Request) (CollectionScope, error) {
		calls++
		return fixture(), nil
	}}

	result, err := service.Preview(context.Background(), Request{
		Selection: contract.Selection{Project: "gefor", Env: "production"},
		Last:      "1h", DryRun: true,
	}, nil)
	if err != nil || result.Status != "planned" || calls != 1 {
		t.Fatalf("carregador injetado deve ser a única fonte da prévia: %+v / %v / chamadas=%d", result, err, calls)
	}

	reason := errors.New("indisponibilidade simulada")
	service.ResolveScope = func(context.Context, Request) (CollectionScope, error) { return CollectionScope{}, reason }
	request := Request{
		Selection: contract.Selection{Project: "gefor", Env: "production"},
		Last:      "1h", Output: t.TempDir(), Mode: "events", Archive: "raw",
		Depth: 1, MaxFiles: 10, MaxFileBytes: 1 << 20, MaxTotalBytes: 1 << 20,
	}

	_, err = service.Collect(context.Background(), request, nil)
	if !errors.Is(err, reason) {
		t.Fatalf("erro injetado deve ser preservado sem fallback para o disco: %v", err)
	}
}

func TestDisplayNameDistingueArquivosHomônimosPorCaminhoRelativo(t *testing.T) {
	// Cenário: Diferencia arquivos homônimos pelo caminho relativo
	for _, tc := range []struct {
		root, source, expected string
	}{
		{"/srv/logs", "/srv/logs/nodeagent/SystemOut.log", "nodeagent/SystemOut.log"},
		{"/srv/logs", "/srv/logs/Srv02No01CNH/SystemOut.log", "Srv02No01CNH/SystemOut.log"},
		{"/", "/var/log/app.log", "var/log/app.log"},
		{"/srv/logs", "/srv/other/other.log", "other.log"},
	} {
		file := plannedFile{root: tc.root, entry: remote.Entry{Path: tc.source}}
		if got := file.displayName(); got != tc.expected {
			t.Errorf("displayName(%q,%q): obtido %q, esperado %q", tc.root, tc.source, got, tc.expected)
		}
	}
}
