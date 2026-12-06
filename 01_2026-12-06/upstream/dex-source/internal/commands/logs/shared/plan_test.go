package shared

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dex/internal/commands/logs/shared/testdata/testfixture"
	v5 "dex/internal/shared/inventory/v5"
)

func TestLogPlanPreservesReadScope(t *testing.T) {
	// Cenário: LOG-PLAN-004 — Preserva escopo mínimo e autenticação das fontes de logs
	// Dado um contexto de coleta v5 com fontes de leitura autorizadas
	// Quando o plano de logs for criado
	// Então deve preservar contexto, host, caminhos e permissão somente de leitura
	// E deve conservar os dados técnicos de autenticação da origem

	catalog := logRuntimeCatalog(t, false, "", "", "")

	plan, err := PlanLogs(catalog, v5.LogSelection{
		Project: "app", Environment: "development", Action: "get",
	}, "", "")
	if err != nil {
		t.Fatal(err)
	}

	assertLogReadScope(t, plan)
}

func TestLogPlanRequiresBoundRemoteDestination(t *testing.T) {
	// Cenário: LOG-PLAN-001 — Restringe publicação remota ao vínculo autorizado
	// Dado um catálogo v5 com vínculo de transferência direta e destino SFTP
	// Quando um plano de coleta com publicação remota for criado
	// Então deve preservar o destino, a raiz e a permissão somente de escrita
	// E deve rejeitar destinos fora do escopo autorizado

	catalog := logRuntimeCatalog(t, true, "/var/log/app", "/srv/backup", "direct")

	plan, err := PlanLogs(catalog, v5.LogSelection{Context: "equipe/app/development", Action: "get"},
		"192.0.2.20", "/srv/backup/coletas")
	if err != nil {
		t.Fatal(err)
	}

	assertBoundLogDestination(t, plan)

	for _, tc := range []struct{ host, dir, part string }{
		{"192.0.2.20", "/etc/secrets", "raízes"},
		{"192.0.2.99", "/srv/backup/coletas", "transfer_binding"},
		{"192.0.2.20", "/srv/backup/../etc", "absoluto normalizado"},
	} {
		_, err := PlanLogs(catalog, v5.LogSelection{Project: "app", Environment: "development", Action: "get"}, tc.host, tc.dir)
		if err == nil || !strings.Contains(err.Error(), tc.part) {
			t.Fatalf("destino %s:%s deve ser recusado (%s): %v", tc.host, tc.dir, tc.part, err)
		}
	}
}

func TestLogPlanRejectsUnboundTransfer(t *testing.T) {
	// Cenário: LOG-PLAN-002 — Recusa transferência sem vínculo, escopo ou modo direto
	// Dados catálogos v5 sem vínculo válido, com raiz de leitura incorreta ou modo não direto
	// Quando a publicação remota for planejada
	// Então cada tentativa deve falhar com a causa de autorização esperada

	for _, tc := range []struct {
		name                            string
		with                            bool
		readRoot, writeRoot, mode, want string
	}{
		// Cenário: Recusa destino sem vínculo de transferência
		{"missing binding", false, "", "", "", "transfer_binding"},
		// Cenário: Recusa raiz de leitura fora do vínculo autorizado
		{"leitura fora do escopo", true, "/outro", "/srv/backup", "direct", "transfer_binding"},
		// Cenário: Recusa modo de transferência sem autorização
		{"streaming unauthorized", true, "/var/log/app", "/srv/backup", "staged", "modo direct"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := logRuntimeCatalog(t, tc.with, tc.readRoot, tc.writeRoot, tc.mode)

			_, err := PlanLogs(catalog, v5.LogSelection{Project: "app", Environment: "development", Action: "get"}, "192.0.2.20", "/srv/backup/coletas")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("transferência sem autorização efetiva deve falhar: %v", err)
			}
		})
	}
}

func TestLogPlanRejectsCrossContextAccess(t *testing.T) {
	// Cenário: LOG-PLAN-005 — Recusa plano com contexto cruzado ou ação não autorizada
	// Dado um catálogo v5 com contextos e ações restritos
	// Quando a seleção usar outro escopo ou ação negada
	// Então não deve produzir plano de logs

	catalog := logRuntimeCatalog(t, false, "", "", "")
	for _, selection := range []v5.LogSelection{
		{Context: "outra/app/development", Action: "list"},
		{Context: "equipe/app/production", Action: "list"},
		{Context: "equipe/app/development", Action: "deploy"},
	} {
		if _, err := PlanLogs(catalog, selection, "", ""); err == nil {
			t.Fatalf("escopo ou ação inválida não podem criar plano: %+v", selection)
		}
	}
}

func TestFilesystemAuthOmitsSecrets(t *testing.T) {
	// Cenário: LOG-PLAN-006 — Converte autenticação técnica sem expor segredos
	// Dado um conjunto de perfis de autenticação de arquivos
	// Quando os parâmetros técnicos forem construídos
	// Então deve rejeitar métodos inválidos e preservar apenas os campos autorizados

	for _, tc := range []struct {
		name string
		auth v5.Auth
		want string
	}{
		// Cenário: Converte autenticação por agente SSH
		{"agente", v5.Auth{Method: "ssh-agent", User: "leitor"}, ""},
		// Cenário: Converte autenticação por arquivo de chave SSH
		{"chave", v5.Auth{Method: "ssh-key", User: "leitor", KeyFile: "/home/user/.ssh/id_ed25519"}, ""},
		// Cenário: Converte autenticação por referência de senha
		{"senha", v5.Auth{Method: "password", User: "leitor", Ref: "equipe/logs/reader"}, ""},
		// Cenário: Recusa agente SSH sem usuário
		{"SSH agent without user", v5.Auth{Method: "ssh-agent"}, "exige usuário"},
		// Cenário: Recusa autenticação por chave sem arquivo
		{"chave sem arquivo", v5.Auth{Method: "ssh-key", User: "leitor"}, "key_file"},
		// Cenário: Recusa senha sem referência de credencial
		{"password without credential ref", v5.Auth{Method: "password", User: "leitor"}, "referência"},
		// Cenário: Recusa método de autenticação desconhecido
		{"unsupported auth method", v5.Auth{Method: "none"}, "não suportado"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			converted, err := toFilesystemAuth(tc.auth)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("método inválido deve falhar: %v", err)
				}

				return
			}

			if err != nil || converted.Method != tc.auth.Method ||
				converted.User != tc.auth.User || converted.Ref != tc.auth.Ref ||
				converted.Key != tc.auth.KeyFile {
				t.Fatalf("auth técnica não corresponde à origem sem vazar segredo: %+v / %v", converted, err)
			}
		})
	}
}

func TestLogPlanMergesBindingsWithoutWideningRoots(t *testing.T) {
	// Cenário: LOG-PLAN-007 — Agrupa vínculos do mesmo host sem ampliar acesso
	// Dado um host com múltiplos vínculos de logs
	// Quando o plano consolidar perfis e raízes
	// Então deve preservar as origens autorizadas e rejeitar perfis incompatíveis

	for _, tc := range []struct {
		name, profile string
		fails         bool
	}{
		// Cenário: Agrupa origens com perfil de logs compatível
		{"compatible profile", "    profile: {format: generic}\n", false},
		// Cenário: Recusa agrupar origens com perfis de logs incompatíveis
		{"incompatible profiles", "    profile: {format: was, app_prefixes: [app], jvm_regex: '^Srv[[:alnum:]]+$'}\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := logBindingMergeInventory(t, tc.profile)

			plan, err := PlanLogs(map[string]*v5.Inventory{"equipe": inv},
				v5.LogSelection{Context: "equipe/app/development", Action: "get"}, "", "")
			assertMergedLogBindings(t, plan, err, tc.fails)
		})
	}
}

func TestLogPlanRejectsIncompleteConnections(t *testing.T) {
	// Cenário: LOG-PLAN-008 — Recusa plano com origem ou conexão incompleta
	// Dado um conjunto de inventários com endpoint ou autenticação inválidos
	// Quando o plano de logs for montado
	// Então deve rejeitar as fontes incompatíveis

	catalog := logRuntimeCatalog(t, false, "", "", "")
	inv := catalog["equipe"]

	cases := []struct {
		name string
		want string
	}{
		// Cenário: Recusa conexão sem endereço do servidor
		{"endpoint vazio", "endpoint"},
		// Cenário: Recusa conexão sem usuário de autenticação
		{"authentication without user", "exige usuário"},
		// Cenário: Recusa perfil de logs não cadastrado
		{"perfil desconhecido", "perfil de logs"},
		// Cenário: Recusa origem sem perfil de logs efetivo
		{"perfil ausente", "perfil efetivo ausente"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			copyInv := *inv
			copyInv.Connections = append([]v5.Connection(nil), inv.Connections...)
			copyInv.Logs = append([]v5.LogBinding(nil), inv.Logs...)

			copyInv.LogProfiles = map[string]v5.LogParams{}
			for k, v := range inv.LogProfiles {
				copyInv.LogProfiles[k] = v
			}

			one := map[string]*v5.Inventory{"equipe": &copyInv}
			// Mutate only this snapshot to verify fail-closed at the adapter boundary.
			switch tc.name {
			case "endpoint vazio":
				copyInv.Connections[0].Endpoint.Host = ""
			case "authentication without user":
				copyInv.Connections[0].Auth.User = ""
			case "perfil desconhecido":
				copyInv.LogProfiles[copyInv.Logs[0].ID] = v5.LogParams{Format: "other"}
			case "perfil ausente":
				delete(copyInv.LogProfiles, copyInv.Logs[0].ID)
			}

			_, err := PlanLogs(one, v5.LogSelection{Project: "app", Environment: "development", Action: "list"}, "", "")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("plano incompleto não pode ser executado: %v", err)
			}
		})
	}
}

func TestLogPlanRequiresExplicitDestinationBinding(t *testing.T) {
	// Cenário: LOG-PLAN-009 — Não infere permissão de publicação pelo IP
	// Dado um host com IP compartilhado e destino de transferência vinculado
	// Quando o plano de logs for resolvido
	// Então deve preservar somente o destino efetivamente autorizado
	// E não deve alterar as raízes declaradas no inventário

	catalog := logRuntimeCatalog(t, true, "/var/log/app", "/srv/backup", "direct", true)

	plan, err := PlanLogs(catalog,
		v5.LogSelection{Context: "equipe/app/development", Action: "get"},
		"192.0.2.20", "/srv/backup/coletas")
	if err != nil {
		t.Fatal(err)
	}

	if plan.Destination == nil || plan.Destination.Name != "destino" ||
		plan.Destination.Auth == nil || plan.Destination.Auth.User != "escritor" ||
		plan.Destination.Access == nil || plan.Destination.Access.Read ||
		!plan.Destination.Access.Write || len(plan.Sources) != 1 ||
		plan.Sources[0].Access == nil || plan.Sources[0].Access.Write {
		t.Fatalf("o IP compartilhado não pode conceder escrita a outro recurso: %+v", plan)
	}

	// O adapter pode consumir suas próprias raízes sem alterar o snapshot.
	plan.Destination.Paths[0] = "/outro-destino"

	plan.Destination.PublishPaths[0] = "/outro-destino"
	if catalog["equipe"].Transfers[0].Destination.PublishRoots[0] != "/srv/backup" {
		t.Fatal("adaptar o destino não pode modificar as raízes do inventário v5")
	}
}

func TestLogPlanRejectsInconsistentDestination(t *testing.T) {
	// Cenário: LOG-PLAN-010 — Recusa destino de transferência com política inconsistente
	// Dado um conjunto de destinos cujas conexões ou regras são incompatíveis
	// Quando o plano de logs for montado
	// Então deve retornar erro sem habilitar publicação

	for _, tc := range []struct {
		name   string
		change func(*v5.Inventory)
		want   string
	}{
		// Cenário: Recusa destino sem usuário de autenticação
		{"authentication missing user", func(inv *v5.Inventory) {
			for i := range inv.Connections {
				if inv.Connections[i].ID == "conn-destino" {
					inv.Connections[i].Auth.User = ""
				}
			}
		}, "exige usuário"},
		// Cenário: Recusa destino sem publicação segura por SSH ou SFTP
		{"protocol without secure publishing", func(inv *v5.Inventory) {
			for i := range inv.Connections {
				if inv.Connections[i].ID == "conn-destino" {
					inv.Connections[i].Transport = "ftp"
				}
			}
		}, "não oferece publicação SSH/SFTP"},
		// Cenário: Recusa múltiplos vínculos ambíguos para a origem
		{"ambiguous bindings for same source", func(inv *v5.Inventory) {
			duplicated := inv.Transfers[0]
			duplicated.ID = "copia-logs-repetida"
			inv.Transfers = append(inv.Transfers, duplicated)
			inv.TransferPolicies["transfer-binding/"+duplicated.ID] =
				inv.TransferPolicies["transfer-binding/copia-logs"]
		}, "múltiplos vínculos"},
		// Cenário: Recusa destino sem política efetiva de transferência
		{"missing effective policy", func(inv *v5.Inventory) {
			delete(inv.TransferPolicies, "transfer-binding/copia-logs")
		}, "política efetiva ausente"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := logRuntimeCatalog(t, true, "/var/log/app", "/srv/backup", "direct")
			tc.change(catalog["equipe"])

			plan, err := PlanLogs(catalog,
				v5.LogSelection{Context: "equipe/app/development", Action: "get"},
				"192.0.2.20", "/srv/backup/coletas")
			if err == nil || plan.Destination != nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("destino inconsistente não pode produzir plano: %+v / %v", plan, err)
			}
		})
	}
}

func TestLogPlanRejectsOtherOrganizationDestination(t *testing.T) {
	// Cenário: LOG-PLAN-003 — Não herda autorização remota de outra organização
	// Dado um catálogo com destino pertencente a outra organização
	// Quando a coleta tentar publicar no host desse destino
	// Então deve rejeitar a transferência por falta de vínculo autorizado
	// E o plano não deve incluir um destino publicável

	catalog := logRuntimeCatalog(t, true, "/var/log/app", "/srv/backup", "direct")
	index := testfixture.Write(t, "outra", "app", "development",
		testfixture.Server{ID: "backup-outra", Host: "192.0.2.99", Roots: []string{"/srv/backup"}})

	other, err := v5.Load(filepath.Dir(index))
	if err != nil {
		t.Fatal(err)
	}

	catalog["outra"] = other

	plan, err := PlanLogs(catalog,
		v5.LogSelection{Context: "equipe/app/development", Action: "get"},
		"192.0.2.99", "/srv/backup/coletas")
	if err == nil || plan.Destination != nil || !strings.Contains(err.Error(), "transfer_binding") {
		t.Fatalf("outra organização não concede publicação remota por possuir o host: %+v / %v", plan, err)
	}
}

func TestLogPlanRejectsContextualTransferDenial(t *testing.T) {
	// Cenário: Impede criação de plano remoto quando o vínculo organizacional viola política do contexto

	dir := logRuntimeFixture(t, true, "/var/log/app", "/srv/backup", "direct")
	transferFile := filepath.Join(dir, "transfers.yaml")

	raw, err := os.ReadFile(transferFile)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(transferFile, []byte(strings.Replace(string(raw), "scope: {kind: context, context_ref: equipe/app/development}", "scope: {kind: organization}", 1)), 0600); err != nil {
		t.Fatal(err)
	}

	index := filepath.Join(dir, "index.yaml")

	raw, err = os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(index, []byte(strings.Replace(string(raw), "transfers.yaml]", "transfers.yaml, policies.yaml]", 1)), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "policies.yaml"), []byte(`policies:
  - id: context-mode
    kind: transfer
    scope: {kind: context, ref: equipe/app/development}
    rules: {mode: staged}
`), 0600); err != nil {
		t.Fatal(err)
	}

	inv, err := v5.Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	catalog := map[string]*v5.Inventory{"equipe": inv}
	selection := v5.LogSelection{Context: "equipe/app/development", Action: "get"}

	local, err := PlanLogs(catalog, selection, "", "")
	if err != nil || local.Destination != nil || len(local.Sources) != 1 || local.Policy.Mode != "staged" {
		t.Fatalf("local collection must remain available: %+v / %v", local, err)
	}

	remote, err := PlanLogs(catalog, selection, "192.0.2.20", "/srv/backup/coletas")

	var finding *v5.ValidationError
	if !errors.As(err, &finding) || finding.Stage != "policy" || finding.Code != "transfer_mode" ||
		!reflect.DeepEqual(remote, LogPlan{}) {
		t.Fatalf("contextual denial must prevent operational plan: %+v / %v", remote, err)
	}
}

func TestLogPlanRejectsInvalidCatalogScope(t *testing.T) {
	// Cenário: Recusa catálogo recebido com identidade ou política efetiva inconsistente
	for _, tc := range []struct {
		name, context, want string
		change              func(map[string]*v5.Inventory)
	}{
		// Cenário: Recusa referência de contexto sem identidade completa
		{"malformed-context", "equipe/app", "contexto v5 inválido", func(c map[string]*v5.Inventory) {
			c["equipe"].Logs[0].ContextRef = "equipe/app"
		}},
		// Cenário: Recusa catálogo cuja chave não identifica a organização declarada
		{"missing-organization", "equipe/app/development", "organização não encontrada", func(c map[string]*v5.Inventory) {
			c["other"] = c["equipe"]
			delete(c, "equipe")
		}},
		// Cenário: Recusa contexto sem política efetiva de transferência
		{"missing-policy", "equipe/app/development", "política de transferência ausente", func(c map[string]*v5.Inventory) {
			delete(c["equipe"].TransferPolicies, "equipe/app/development")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := logRuntimeCatalog(t, false, "", "", "")
			tc.change(catalog)

			plan, err := PlanLogs(catalog, v5.LogSelection{Context: tc.context, Action: "get"}, "", "")
			if err == nil || !strings.Contains(err.Error(), tc.want) || plan.Context.Name != "" ||
				len(plan.Sources) != 0 || len(plan.Targets) != 0 || plan.Destination != nil {
				t.Fatalf("catálogo inconsistente não pode produzir plano parcial: %+v / %v", plan, err)
			}
		})
	}
}

func TestLogPlanMergesCompatibleConnections(t *testing.T) {
	// Cenário: Consolida raízes repetidas apenas quando conexões do mesmo recurso são compatíveis
	for _, tc := range []struct {
		name, user string
		port       int
		wantError  bool
	}{
		// Cenário: Consolida raízes repetidas sem ampliar permissões de leitura
		{"compatible", "leitor", 22, false},
		// Cenário: Recusa sessões com identidades de autenticação diferentes
		{"different-user", "outro", 22, true},
		// Cenário: Recusa sessões que utilizam portas diferentes
		{"different-port", "leitor", 2222, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := logConnectionMergeInventory(t, tc.port, tc.user)

			catalog := map[string]*v5.Inventory{"equipe": inv}
			selection := v5.LogSelection{Context: "equipe/app/development", Action: "get"}

			plan, err := PlanLogs(catalog, selection, "", "")
			if tc.wantError {
				assertConflictingLogConnections(t, catalog, selection, plan, err, tc.user, tc.port)
				return
			}

			assertCompatibleLogConnections(t, inv, plan, err)
		})
	}
}

func TestLogPlanRejectsMissingRoots(t *testing.T) {
	// Cenário: Recusa origem sem raízes após alteração de catálogo previamente validado
	catalog := logRuntimeCatalog(t, false, "", "", "")

	catalog["equipe"].Logs[0].Sources[0].Roots = nil
	for _, action := range []string{"list", "get"} {
		plan, err := PlanLogs(catalog, v5.LogSelection{Context: "equipe/app/development", Action: action}, "", "")
		if err == nil || !strings.Contains(err.Error(), "servidor app-dev não possui caminhos de logs configurados") ||
			plan.Context.Name != "" || len(plan.Sources) != 0 || len(plan.Targets) != 0 || plan.Destination != nil {
			t.Fatalf("ação %s não pode produzir plano sem raízes: %+v / %v", action, plan, err)
		}
	}
}

func logRuntimeCatalog(t *testing.T, withTransfer bool, transferSourceRoot, transferPublishRoot, mode string, sharedDestinationHost ...bool) map[string]*v5.Inventory {
	t.Helper()
	dir := logRuntimeFixture(t, withTransfer, transferSourceRoot, transferPublishRoot, mode, sharedDestinationHost...)

	inventory, err := v5.Load(dir)
	if err != nil {
		t.Fatalf("fixture v5 inválida: %v", err)
	}

	return map[string]*v5.Inventory{"equipe": inventory}
}

func logRuntimeFixture(t *testing.T, withTransfer bool, transferSourceRoot, transferPublishRoot, mode string, sharedDestinationHost ...bool) string {
	t.Helper()
	index := testfixture.Write(t, "equipe", "app", "development",
		testfixture.Server{ID: "app-dev", Host: "192.0.2.10", Roots: []string{"/var/log/app"}})
	dir := filepath.Dir(index)

	if withTransfer {
		writeLogTransferFixture(t, index, dir, transferSourceRoot, transferPublishRoot, mode, sharedDestinationHost)
	}

	return dir
}

func assertLogReadScope(t *testing.T, plan LogPlan) {
	t.Helper()

	if plan.Context.Name != "equipe/app/development" || len(plan.Sources) != 1 ||
		plan.Sources[0].Name != "app-dev" || plan.Sources[0].Address != "192.0.2.10" ||
		len(plan.Sources[0].Paths) != 1 || plan.Sources[0].Paths[0] != "/var/log/app" ||
		plan.Sources[0].Access == nil || !plan.Sources[0].Access.Read ||
		plan.Sources[0].Access.Write || plan.Destination != nil || plan.Context.Logs == nil ||
		plan.Context.Logs.Format != "generic" {
		t.Fatalf("plano de leitura deve ser mínimo e explícito: %+v", plan)
	}

	if plan.Sources[0].Auth.Method != "ssh-agent" || plan.Sources[0].Auth.User != "leitor" {
		t.Fatalf("autenticação técnica não preservada: %+v", plan.Sources[0].Auth)
	}
}

func assertBoundLogDestination(t *testing.T, plan LogPlan) {
	t.Helper()

	if plan.Destination == nil || plan.Destination.Address != "192.0.2.20" ||
		plan.Destination.Access == nil || plan.Destination.Access.Read ||
		!plan.Destination.Access.Write || plan.Destination.Protocol != "sftp" ||
		len(plan.Destination.PublishPaths) != 1 || plan.Destination.PublishPaths[0] != "/srv/backup" ||
		plan.Policy.MinFreeGiB != 12 || plan.Policy.MaxBatchBytes != 10485760 ||
		plan.Policy.Mode != "direct" {
		t.Fatalf("publicação não deve herdar acesso de leitura ou relaxar política: %+v", plan)
	}
}

func logBindingMergeInventory(t *testing.T, profile string) *v5.Inventory {
	t.Helper()

	index := testfixture.Write(t, "equipe", "app", "development",
		testfixture.Server{ID: "app-dev", Host: "192.0.2.10", Roots: []string{"/var/log/app"}})
	dir := filepath.Dir(index)

	extra := "  - id: logs-extras\n    context_ref: equipe/app/development\n" +
		"    actions: [get]\n    sources:\n      - kind: filesystem\n" +
		"        resource_ref: host/app-dev\n        connection_ref: conn-app-dev\n" +
		"        roots: [/var/log/extra]\n" + profile
	appendLogFixtureFile(t, dir, "logs.yaml", extra)

	inv, err := v5.Load(filepath.Dir(index))
	if err != nil {
		t.Fatalf("binding de teste v5 inválido: %v", err)
	}

	return inv
}

func assertMergedLogBindings(t *testing.T, plan LogPlan, err error, fails bool) {
	t.Helper()

	if fails {
		if err == nil || !strings.Contains(err.Error(), "perfis de logs distintos") {
			t.Fatalf("perfis diferentes não podem ser combinados: %v", err)
		}

		return
	}

	if err != nil || len(plan.Sources) != 1 || len(plan.Sources[0].Paths) != 2 ||
		plan.Sources[0].Paths[0] != "/var/log/app" ||
		plan.Sources[0].Paths[1] != "/var/log/extra" ||
		plan.Sources[0].Access.Write {
		t.Fatalf("múltiplos bindings não podem criar acesso implícito: %+v / %v", plan, err)
	}
}

func logConnectionMergeInventory(t *testing.T, port int, user string) *v5.Inventory {
	t.Helper()

	index := testfixture.Write(t, "equipe", "app", "development",
		testfixture.Server{ID: "app-dev", Host: "192.0.2.10", Roots: []string{"/var/log/app"}})

	dir := filepath.Dir(index)
	for name, extra := range map[string]string{
		"connections.yaml": fmt.Sprintf("  - id: conn-alternate\n    target_ref: host/app-dev\n    transport: sftp\n    endpoint: {host: 192.0.2.10, port: %d}\n    auth: {method: ssh-agent, user: %s}\n", port, user),
		"logs.yaml":        "  - id: logs-extras\n    context_ref: equipe/app/development\n    actions: [get]\n    sources:\n      - kind: filesystem\n        resource_ref: host/app-dev\n        connection_ref: conn-alternate\n        roots: [/var/log/app, /var/log/extra]\n    profile: {format: generic}\n",
	} {
		appendLogFixtureFile(t, dir, name, extra)
	}

	inv, err := v5.Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	return inv
}

func assertConflictingLogConnections(t *testing.T, catalog map[string]*v5.Inventory, selection v5.LogSelection, plan LogPlan, err error, user string, port int) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), "usa conexões diferentes") ||
		len(plan.Sources) != 0 || plan.Context.Name != "" {
		t.Fatalf("conexões conflitantes não podem produzir plano parcial: %+v / %v", plan, err)
	}

	selection.Resource = "conn-alternate"

	plan, err = PlanLogs(catalog, selection, "", "")
	if err != nil || len(plan.Sources) != 1 || plan.Sources[0].Auth.User != user || plan.Sources[0].Port != port {
		t.Fatalf("seleção explícita deve preservar a conexão escolhida: %+v / %v", plan, err)
	}
}

func assertCompatibleLogConnections(t *testing.T, inv *v5.Inventory, plan LogPlan, err error) {
	t.Helper()

	if err != nil || len(plan.Sources) != 1 || len(plan.Targets) != 2 ||
		!reflect.DeepEqual(plan.Sources[0].Paths, []string{"/var/log/app", "/var/log/extra"}) ||
		plan.Sources[0].Access == nil || !plan.Sources[0].Access.Read || plan.Sources[0].Access.Write {
		t.Fatalf("raízes ou acesso efetivo incorretos: %+v / %v", plan, err)
	}

	plan.Sources[0].Paths[0] = "/other"
	if inv.Logs[0].Sources[0].Roots[0] != "/var/log/app" {
		t.Fatal("plano não pode alterar as raízes do catálogo")
	}
}

func appendLogFixtureFile(t *testing.T, dir, name, extra string) {
	t.Helper()

	path := filepath.Join(dir, name)

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, append(raw, []byte(extra)...), 0600); err != nil {
		t.Fatal(err)
	}
}

func writeLogTransferFixture(t *testing.T, index, dir, transferSourceRoot, transferPublishRoot, mode string, sharedDestinationHost []bool) {
	t.Helper()

	appendLogFixtureFile(t, dir, "resources.yaml", "  - id: destino\n    kind: host\n    spec: {hostname: 192.0.2.20}\n")
	appendLogFixtureFile(t, dir, "connections.yaml",
		"  - id: conn-destino\n    transport: sftp\n    target_ref: host/destino\n    endpoint: {host: 192.0.2.20, port: 22}\n    auth: {method: ssh-agent, user: escritor}\n")

	if len(sharedDestinationHost) != 0 && sharedDestinationHost[0] {
		// Dois recursos podem representar o mesmo host físico. Apenas o
		// destino referenciado no transfer_binding recebe escrita.
		appendLogFixtureFile(t, dir, "resources.yaml", "  - id: outro-servico\n    kind: host\n    spec: {hostname: 192.0.2.20}\n")
		appendLogFixtureFile(t, dir, "connections.yaml", "  - id: conn-outro\n    transport: sftp\n    target_ref: host/outro-servico\n    endpoint: {host: 192.0.2.20, port: 22}\n    auth: {method: ssh-agent, user: outro}\n")
	}

	raw, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	manifest := strings.Replace(string(raw), "logs.yaml]", "logs.yaml, transfers.yaml]", 1)
	if err := os.WriteFile(index, []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}

	transfer := `transfer_bindings:
  - id: copia-logs
    scope: {kind: context, context_ref: equipe/app/development}
    actions: [copy]
    source:
      resource_ref: host/app-dev
      connection_ref: conn-app-dev
      read_roots: [` + transferSourceRoot + `]
    destination:
      resource_ref: host/destino
      connection_ref: conn-destino
      publish_roots: [` + transferPublishRoot + `]
    settings:
      mode: ` + mode + `
      min_free_gib: 12
      max_batch_bytes: 10485760
`
	if err := os.WriteFile(filepath.Join(dir, "transfers.yaml"), []byte(transfer), 0600); err != nil {
		t.Fatal(err)
	}
}
