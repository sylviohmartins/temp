package v5

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLogTargetsPreserveBindingScope(t *testing.T) {
	// Cenário: INV-V5-023 — Obtém origens de logs somente a partir dos vínculos
	// Dado um host compartilhado com vínculos de logs de projetos diferentes
	// Quando as origens forem resolvidas para cada projeto
	// Então deve preservar somente o binding, a raiz e o recurso correspondentes

	websphere := loadLogFixture(t, "websphere-shared-host")
	catalog := map[string]*Inventory{"exemplo": websphere}

	for _, tc := range []struct{ project, binding, root string }{
		// Cenário: Resolve somente vínculo e raiz de logs do portal no host compartilhado
		{"portal", "portal-hml", "/srv/logs/portal"},
		// Cenário: Resolve somente vínculo e raiz de logs da integração no host compartilhado
		{"integracao", "integracao-hml", "/srv/logs/integracao"},
	} {
		t.Run(tc.project, func(t *testing.T) {
			got, err := ResolveLogTargets(catalog, LogSelection{Project: tc.project, Environment: "homologation-1", Action: "list"})
			if err != nil {
				t.Fatal(err)
			}

			if len(got) != 1 || got[0].BindingID != tc.binding || !slices.Equal(got[0].Roots, []string{tc.root}) ||
				got[0].Context != "exemplo/"+tc.project+"/homologation-1" ||
				got[0].Resource.Ref() != "host/was-hml-01" ||
				got[0].Connection.ID != "was-hml-sftp" ||
				got[0].Profile.Format != "was" {
				t.Fatalf("binding e raiz do projeto não foram preservados: %+v", got)
			}
		})
	}
}

func TestLogTargetsDisambiguateOrganization(t *testing.T) {
	// Cenário: INV-V5-031 — Resolve ambiguidades por contexto e recurso
	// Dado um catálogo com projetos homônimos em organizações diferentes
	// Quando a seleção de logs não definir escopo suficiente
	// Então deve rejeitar a escolha ambígua
	// E deve selecionar a origem correta quando contexto ou host e ambiente forem informados

	websphere := loadLogFixture(t, "websphere-shared-host")
	ftp := loadLogFixture(t, "ftp-nonproduction")
	catalog := map[string]*Inventory{"exemplo": websphere, "equipe": ftp}

	got, err := ResolveLogTargets(catalog, LogSelection{Project: "portal", Action: "list"})
	if got != nil || err == nil || !strings.Contains(err.Error(), "ambígua") {
		t.Fatalf("projeto multi-organização deve exigir escopo: %v", err)
	}

	got, err = ResolveLogTargets(catalog, LogSelection{
		Context: "equipe/portal/staging", Project: "portal", Resource: "portal-test", Action: "list",
	})
	if err != nil || len(got) != 1 || got[0].Connection.Transport != "ftp" ||
		got[0].Resource.Ref() != "host/portal-test" {
		t.Fatalf("contexto explícito deve isolar organização: %+v / %v", got, err)
	}

	got, err = ResolveLogTargets(catalog, LogSelection{
		Project: "portal", Environment: "homologation-1", Resource: "was-hml-01.example.org", Action: "get",
	})
	if err != nil || len(got) != 1 || got[0].Context != "exemplo/portal/homologation-1" {
		t.Fatalf("hostname+ambiente devem selecionar contexto correto: %+v / %v", got, err)
	}
}

func TestLogTargetsRejectUnsupportedPlatformWithoutRunningAdapters(t *testing.T) {
	// Cenário: INV-V5-032 — Recusa logs de plataforma sem adapter disponível
	// Dado um inventário com origem de logs de plataforma OpenShift
	// Quando a origem for solicitada sem adapter operacional disponível
	// Então deve informar indisponibilidade do adapter sem tratá-la como conexão SSH

	openshift := loadLogFixture(t, "platform-openshift")

	_, err := ResolveLogTargets(map[string]*Inventory{"exemplo": openshift},
		LogSelection{Project: "api", Environment: "production", Action: "list"})
	if err == nil || !strings.Contains(err.Error(), "adapter") || !strings.Contains(err.Error(), "indisponível") {
		t.Fatalf("plataforma sem adapter não pode ser tratada como SSH: %v", err)
	}
}

func TestLogTargetsEnforceBindingActions(t *testing.T) {
	// Cenário: INV-V5-024 — Respeita ações autorizadas nos vínculos de logs
	// Dado um vínculo de logs que autoriza listagem mas não coleta
	// Quando uma ação não concedida ou sem contexto válido for solicitada
	// Então deve recusar a seleção sem disponibilizar origens

	ftp := loadLogFixture(t, "ftp-nonproduction")
	catalog := map[string]*Inventory{"equipe": ftp}

	for _, tc := range []struct {
		name      string
		selection LogSelection
		want      string
	}{
		// Cenário: Recusa coleta quando o vínculo concede somente listagem
		{"ungranted-action", LogSelection{Project: "portal", Environment: "staging", Action: "get"}, "nenhuma origem"},
		// Cenário: Exige contexto ou projeto na seleção
		{"missing-scope", LogSelection{Action: "get"}, "selecione um contexto"},
		// Cenário: Recusa ação desconhecida antes de resolver origens
		{"unknown-action", LogSelection{Project: "portal", Action: "rm"}, "não reconhecida"},
		// Cenário: Recusa contexto pertencente a outra organização
		{"foreign-context", LogSelection{Context: "exemplo/portal/staging", Project: "portal", Action: "list"}, "nenhuma origem"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveLogTargets(catalog, tc.selection)
			if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("unauthorized selection must not return sources: %+v / %v", got, err)
			}
		})
	}
}

func TestLogTargetsDoNotAssumeEveryContextHasLogSources(t *testing.T) {
	// Cenário: INV-V5-033 — Não infere logs a partir de serviços de deploy
	// Dado um contexto de produção com serviço de deploy sem log binding
	// Quando suas origens de logs forem solicitadas
	// Então deve informar ausência de origem autorizada

	cloud := loadLogFixture(t, "gitlab-render-health")

	got, err := ResolveLogTargets(map[string]*Inventory{"exemplo": cloud}, LogSelection{
		Project: "portal", Environment: "production", Action: "list",
	})
	if got != nil || err == nil || !strings.Contains(err.Error(), "nenhuma origem") {
		t.Fatalf("deploy de Render não autoriza logs por inferência: %v", err)
	}
}

func TestLogTargetsExplicitOrganizationRestrictsSelection(t *testing.T) {
	// Cenário: INV-V5-025 — Restringe seleção de logs à organização explícita
	// Dado um catálogo com mais de uma organização
	// Quando uma delas for informada explicitamente na seleção
	// Então deve resolver apenas a origem daquela organização
	// E deve recusar organizações inexistentes ou seleções conflitantes

	websphere := loadLogFixture(t, "websphere-shared-host")
	ftp := loadLogFixture(t, "ftp-nonproduction")
	catalog := map[string]*Inventory{"exemplo": websphere, "equipe": ftp}

	got, err := ResolveLogTargets(catalog, LogSelection{
		Organization: "equipe", Project: "portal", Action: "list",
	})
	if err != nil || len(got) != 1 || got[0].Context != "equipe/portal/staging" {
		t.Fatalf("organização explicitamente escolhida deve limitar a resolução: %+v / %v", got, err)
	}

	for _, selected := range []LogSelection{
		{Organization: "inexistente", Project: "portal", Action: "list"},
		{Organization: "equipe", Context: "exemplo/portal/homologation-1", Action: "list"},
	} {
		if found, err := ResolveLogTargets(catalog, selected); err == nil || len(found) != 0 {
			t.Fatalf("organização conflitante não pode selecionar outra origem: %+v / %+v / %v", selected, found, err)
		}
	}
}

func TestLogTargetsRejectForeignBindingActions(t *testing.T) {
	// Cenário: Não infere permissão de logs por sufixo de ação em snapshot inconsistente

	inv := loadLogFixture(t, "ftp-nonproduction")
	inv.Logs[0].Actions = []string{"other.get"}
	catalog := map[string]*Inventory{"equipe": inv}

	targets, err := ResolveLogTargets(catalog, LogSelection{Project: "portal", Environment: "staging", Action: "get"})
	if err == nil || len(targets) != 0 || !strings.Contains(err.Error(), "nenhuma origem") {
		t.Fatalf("ação de outro domínio não pode autorizar leitura: %+v / %v", targets, err)
	}
}

func TestLogTargetsObservabilitySelection(t *testing.T) {
	// Cenário: Seleciona origem de observabilidade pelo recurso sem inferir adapter de arquivos
	dir := monitoringReleaseFixture(t)

	inv, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	catalog := map[string]*Inventory{"exemplo": inv}

	for _, tc := range []struct {
		name, resource, want string
	}{
		// Cenário: Identifica provider da origem de observabilidade selecionada
		{"monitor-target", "monitor-target/portal-monitor", "logs observability do provider \"dynatrace\""},
		// Cenário: Ignora origem de observabilidade quando outro recurso é selecionado
		{"different-resource", "service/portal-prod", "nenhuma origem"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveLogTargets(catalog, LogSelection{
				Context: "exemplo/portal/production", Resource: tc.resource, Action: "list",
			})
			if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("seleção de observabilidade inesperada: %+v / %v", got, err)
			}
		})
	}
}

func TestLogTargetsOrderAndResourceFilter(t *testing.T) {
	// Cenário: Ordena origens do mesmo contexto por vínculo e recurso e preserva raízes declaradas
	dir := fixtureCopy(t, "websphere-shared-host")
	replaceFixtureText(t, dir, "resources.yaml", "resources:\n", `resources:
  - id: secondary
    kind: host
    spec: {hostname: secondary.example.org, os: linux}
`)
	replaceFixtureText(t, dir, "connections.yaml", "connections:\n", `connections:
  - id: secondary-sftp
    target_ref: host/secondary
    transport: sftp
    endpoint: {host: secondary.example.org, port: 22}
    auth: {method: ssh-agent, user: reader}
`)
	write(t, filepath.Join(dir, "logs.yaml"), `log_bindings:
  - id: z-last
    context_ref: exemplo/portal/homologation-1
    actions: [list]
    sources:
      - kind: filesystem
        resource_ref: host/was-hml-01
        connection_ref: was-hml-sftp
        roots: [/srv/logs/last]
    profile: {format: generic}
  - id: a-first
    context_ref: exemplo/portal/homologation-1
    actions: [list]
    sources:
      - kind: filesystem
        resource_ref: host/was-hml-01
        connection_ref: was-hml-sftp
        roots: [/srv/logs/primary]
      - kind: filesystem
        resource_ref: host/secondary
        connection_ref: secondary-sftp
        roots: [/srv/logs/secondary]
    profile: {format: generic}
`)

	inv, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	catalog := map[string]*Inventory{"exemplo": inv}
	selection := LogSelection{Context: "exemplo/portal/homologation-1", Action: "list"}

	got, err := ResolveLogTargets(catalog, selection)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"a-first:host/secondary", "a-first:host/was-hml-01", "z-last:host/was-hml-01"}
	wantRoots := []string{"/srv/logs/secondary", "/srv/logs/primary", "/srv/logs/last"}

	if len(got) != len(want) {
		t.Fatalf("quantidade de origens inesperada: %d", len(got))
	}

	for n, target := range got {
		if target.BindingID+":"+target.Resource.Ref() != want[n] || target.Context != selection.Context ||
			target.Profile.Format != "generic" || !slices.Equal(target.Roots, []string{wantRoots[n]}) {
			t.Fatalf("origem %d inesperada: %+v", n, target)
		}
	}

	got[0].Roots[0] = "/other"
	selection.Resource = "secondary-sftp"

	filtered, err := ResolveLogTargets(catalog, selection)
	if err != nil || len(filtered) != 1 || filtered[0].Resource.Ref() != "host/secondary" ||
		len(filtered[0].Roots) != 1 || filtered[0].Roots[0] != "/srv/logs/secondary" {
		t.Fatalf("filtro ou isolamento das raízes inválido: %+v / %v", filtered, err)
	}
}

func TestLogTargetsRejectIncompleteSnapshot(t *testing.T) {
	// Cenário: Recusa plano quando um consumidor altera o snapshot validado

	for _, tc := range []struct {
		name, want string
		change     func(*Inventory)
	}{
		// Cenário: Recusa transporte incompatível após alteração da conexão
		{"invalid-transport", "não suporta leitura de arquivos", func(inv *Inventory) {
			inv.Connections[0].Transport = "https"
		}},
		// Cenário: Recusa origem sem perfil efetivo após alteração do catálogo
		{"missing-profile", "perfil efetivo ausente", func(inv *Inventory) {
			delete(inv.LogProfiles, "portal-hml")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := loadLogFixture(t, "websphere-shared-host")
			tc.change(inv)

			got, err := ResolveLogTargets(map[string]*Inventory{"exemplo": inv}, LogSelection{
				Context: "exemplo/portal/homologation-1", Action: "list",
			})
			if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("esperada rejeição sem plano parcial: %+v / %v", got, err)
			}
		})
	}
}

func loadLogFixture(t *testing.T, name string) *Inventory {
	t.Helper()

	inv, err := Load(filepath.Join(fixtures, "valid", name))
	if err != nil {
		t.Fatal(err)
	}

	return inv
}
