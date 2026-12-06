package v5

import (
	"reflect"
	"strings"
	"testing"
)

func TestIntersectRootsKeepsStrictestCommonScope(t *testing.T) {
	// Cenário: INV-V5-016 — Conserva apenas a interseção segura de raízes
	// Dado um conjunto de raízes de publicação com interseções e caminhos disjuntos
	// Quando as raízes efetivamente autorizadas forem calculadas
	// Então deve preservar o caminho comum mais restritivo
	// E deve rejeitar destinos fora da interseção independentemente da ordem

	got := intersectRoots([]string{"/srv/backup"}, []string{"/srv/backup/app"}, "/srv/backup/app/coleta")
	if !reflect.DeepEqual(got, []string{"/srv/backup/app"}) {
		t.Fatalf("interseção deve restringir o caminho e nunca ampliar permissões: %v", got)
	}

	got = intersectRoots([]string{"/srv/app"}, []string{"/srv/backup"}, "/srv/backup/coleta")
	if len(got) != 0 {
		t.Fatalf("raízes disjuntas não autorizam publicação: %v", got)
	}

	got = intersectRoots([]string{"/srv/backup/app"}, []string{"/srv/backup"}, "/srv/backup/app/coleta")
	if !reflect.DeepEqual(got, []string{"/srv/backup/app"}) {
		t.Fatalf("ordem dos bindings não pode ampliar permissões: %v", got)
	}

	got = intersectRoots([]string{"/srv/backup"}, []string{"/srv/backup/app"}, "/srv/backup/other")
	if len(got) != 0 {
		t.Fatalf("destino fora da interseção não pode ser publicado: %v", got)
	}
}

func TestStricterTransferPolicyCombinesRestrictions(t *testing.T) {
	// Cenário: INV-V5-017 — Compõe limites de transferência sem relaxar políticas
	// Dado um conjunto de políticas com reserva, limite de bytes e exigências adicionais
	// Quando a composição for calculada em diferentes ordens
	// Então deve manter os limites mais restritivos
	// E não deve remover confirmação ou auditoria obrigatória

	base := TransferPolicy{MinFreeGiB: 5, MaxBatchBytes: 1 << 30, Mode: "direct"}
	restriction := TransferPolicy{MinFreeGiB: 12, MaxBatchBytes: 10 << 20, Mode: "direct",
		RequireConfirmation: true, RequireAudit: true}

	got := stricterTransferPolicy(base, restriction)
	if got.MinFreeGiB != 12 || got.MaxBatchBytes != 10<<20 || got.Mode != "direct" ||
		!got.RequireConfirmation || !got.RequireAudit {
		t.Fatalf("política adicional não pode reduzir proteção: %+v", got)
	}

	repeat := stricterTransferPolicy(got, base)
	if repeat != got {
		t.Fatalf("ordem não pode relaxar limites: %+v", repeat)
	}
}

func TestTransferRootsCoveredRejectsTraversalAndIncompleteRoots(t *testing.T) {
	// Cenário: INV-V5-018 — Recusa travessia e cobertura incompleta de raízes
	// Dado um conjunto de raízes permitidas e destinos dentro e fora do escopo
	// Quando a cobertura de todos os destinos for verificada
	// Então deve aceitar apenas caminhos integralmente protegidos pelas raízes

	for _, tc := range []struct {
		allowed, target []string
		want            bool
	}{
		{[]string{"/var/log/app"}, []string{"/var/log/app/node"}, true},
		{[]string{"/var/log/app"}, []string{"/var/log/app2"}, false},
		{[]string{"/var/log/app"}, []string{"/var/log/app", "/etc"}, false},
		{[]string{"/var/log"}, []string{"/var/log/../etc"}, false},
		{nil, []string{"/var/log/app"}, false},
	} {
		if got := rootsCovered(tc.allowed, tc.target); got != tc.want {
			t.Fatalf("scoping de raízes incorreto allowed=%v targets=%v: %t", tc.allowed, tc.target, got)
		}
	}
}

func TestTransferResolverRefusesUndeclaredContextAndEmptySources(t *testing.T) {
	// Cenário: INV-V5-019 — Recusa transferência sem fontes ou contexto único
	// Dado um catálogo sem fontes, um contexto externo ou múltiplos contextos selecionados
	// Quando o destino de transferência for resolvido
	// Então deve rejeitar as seleções sem autorização efetiva

	if _, err := ResolveLogTransferDestination(nil, nil, "dest", "/srv/backup"); err == nil {
		t.Fatal("sem fontes de logs não há transferência")
	}

	inv := &Inventory{}
	inv.Manifest.Organization.ID = "equipe"

	_, err := ResolveLogTransferDestination(map[string]*Inventory{"equipe": inv},
		[]LogTarget{{Context: "outra/app/development"}}, "dest", "/srv/backup")
	if err == nil {
		t.Fatal("contexto de outra organização não pode usar catálogo equipe")
	}

	_, err = ResolveLogTransferDestination(map[string]*Inventory{"equipe": inv},
		[]LogTarget{{Context: "equipe/app/development"}, {Context: "equipe/app/production"}},
		"dest", "/srv/backup")
	if err == nil {
		t.Fatal("uma transferência não pode selecionar vários contextos")
	}
}

func TestLogTransferDestinationPreservesAuthorizedBinding(t *testing.T) {
	// Cenário: INV-V5-020 — Resolve somente destinos vinculados e preserva o catálogo
	// Dado um destino de publicação autorizado por transfer binding
	// Quando ele for selecionado por ID, referência, hostname ou IP
	// Então deve preservar conexão, recurso, raízes, vínculo e política esperados
	// E não deve modificar as raízes declaradas no inventário
	// Subteste: "host/backup" — Resolve destino autorizado pela referência tipada do host

	catalog, sources := transferCatalogForTest(t)
	for _, host := range []string{
		// Cenário: Resolve destino autorizado pelo identificador do host
		"backup",
		"host/backup",
		// Cenário: Resolve destino autorizado pelo hostname
		"backup.example.org",
		// Cenário: Resolve destino autorizado pelo endereço IP
		"192.0.2.20",
	} {
		t.Run(host, func(t *testing.T) {
			got, err := ResolveLogTransferDestination(catalog, sources, host, "/srv/backup/coletas")
			if err != nil || got.Connection.ID != "conn-backup" ||
				got.Resource.Ref() != "host/backup" ||
				!reflect.DeepEqual(got.PublishRoots, []string{"/srv/backup"}) ||
				!reflect.DeepEqual(got.BindingIDs, []string{"copy-portal"}) ||
				got.Policy.Mode != "direct" || got.Policy.MinFreeGiB != 12 {
				t.Fatalf("somente transfer_binding pode autorizar destino: %+v / %v", got, err)
			}

			got.PublishRoots[0] = "/outra-raiz"
			if catalog["exemplo"].Transfers[0].Destination.PublishRoots[0] != "/srv/backup" {
				t.Fatal("plano não pode alterar raízes originais do catálogo validado")
			}
		})
	}
}

func TestLogTransferDestinationRejectsUnsafeBindings(t *testing.T) {
	// Cenário: INV-V5-021 — Recusa publicação fora do vínculo autorizado
	// Dado um conjunto de destinos com host, caminho ou escopo não autorizados
	// Quando o destino da transferência for resolvido
	// Então deve retornar erro para cada variante inválida
	// E não deve devolver uma conexão de publicação habilitada

	for _, tc := range []struct {
		name   string
		change func(*Inventory)
		host   string
		path   string
		want   string
	}{
		// Cenário: Recusa publicação em host sem vínculo autorizado
		{"unauthorized-host", nil, "192.0.2.99", "/srv/backup/coletas", "transfer_binding"},
		// Cenário: Recusa publicação fora das raízes do vínculo
		{"unauthorized-root", nil, "192.0.2.20", "/etc/coletas", "raízes"},
		// Cenário: Recusa caminho de publicação não normalizado
		{"unnormalized-path", nil, "192.0.2.20", "/srv/backup/../etc", "normalizado"},
		// Cenário: Recusa vínculo de transferência de outro contexto
		{"foreign-context", func(inv *Inventory) {
			inv.Transfers[0].Scope.ContextRef = "exemplo/integracao/homologation-1"
		}, "192.0.2.20", "/srv/backup/coletas", "transfer_binding"},
		// Cenário: Recusa vínculo de transferência com escopo incompatível
		{"disallowed-scope", func(inv *Inventory) {
			inv.Transfers[0].Scope.Kind = "environment"
		}, "192.0.2.20", "/srv/backup/coletas", "transfer_binding"},
		// Cenário: Recusa vínculo com recurso de origem divergente
		{"source-mismatch", func(inv *Inventory) {
			inv.Transfers[0].Source.ResourceRef = "host/outro"
		}, "192.0.2.20", "/srv/backup/coletas", "transfer_binding"},
		// Cenário: Recusa vínculo com conexão de origem divergente
		{"source-connection-mismatch", func(inv *Inventory) {
			inv.Transfers[0].Source.ConnectionRef = "conn-outra"
		}, "192.0.2.20", "/srv/backup/coletas", "transfer_binding"},
		// Cenário: Recusa vínculo sem cobertura das raízes de leitura
		{"insufficient-read-roots", func(inv *Inventory) {
			inv.Transfers[0].Source.ReadRoots = []string{"/srv/outro"}
		}, "192.0.2.20", "/srv/backup/coletas", "transfer_binding"},
		// Cenário: Recusa destino de publicação sem SSH ou SFTP
		{"insecure-transport", func(inv *Inventory) {
			inv.Connections[len(inv.Connections)-1].Transport = "ftp"
		}, "192.0.2.20", "/srv/backup/coletas", "SSH/SFTP"},
		// Cenário: Recusa publicação sem política efetiva
		{"missing-policy", func(inv *Inventory) {
			delete(inv.TransferPolicies, "transfer-binding/copy-portal")
		}, "192.0.2.20", "/srv/backup/coletas", "política efetiva ausente"},
		// Cenário: Recusa publicação com política em modo diferente de direct
		{"non-direct-publication", func(inv *Inventory) {
			one := inv.TransferPolicies["transfer-binding/copy-portal"]
			one.Mode = "staged"
			inv.TransferPolicies["transfer-binding/copy-portal"] = one
		}, "192.0.2.20", "/srv/backup/coletas", "modo direct"},
		// Cenário: Recusa publicação com múltiplos vínculos concorrentes
		{"ambiguous-binding", func(inv *Inventory) {
			copy := inv.Transfers[0]
			copy.ID = "copy-portal-duplicate"
			inv.Transfers = append(inv.Transfers, copy)
			inv.TransferPolicies["transfer-binding/"+copy.ID] =
				inv.TransferPolicies["transfer-binding/copy-portal"]
		}, "192.0.2.20", "/srv/backup/coletas", "múltiplos vínculos"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog, sources := transferCatalogForTest(t)
			if tc.change != nil {
				tc.change(catalog["exemplo"])
			}

			got, err := ResolveLogTransferDestination(catalog, sources, tc.host, tc.path)
			if err == nil || !reflect.DeepEqual(got, LogTransferDestination{}) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("publicação inválida deve falhar sem destino: %+v / %v", got, err)
			}
		})
	}
}

func TestLogTransferDestinationIntersectsMultipleSources(t *testing.T) {
	// Cenário: INV-V5-022 — Consolida transferências de várias fontes sem ampliar permissões
	// Dado um contexto com duas fontes e políticas independentes de transferência
	// Quando o destino de publicação for resolvido
	// Então deve exigir raízes comuns e limites cumulativamente restritivos
	// E deve recusar destinos tecnicamente distintos mesmo com o mesmo IP
	// Subteste: "destino_compartilhado" — Restringe publicação às raízes comuns e políticas cumulativas
	// Subteste: "mesmo_IP_com_conexões_de_destino_distintas" — Recusa destinos com conexões distintas mesmo quando compartilham IP

	for _, differentDestination := range []bool{false, true} {
		name := "destino compartilhado"
		if differentDestination {
			name = "mesmo IP com conexões de destino distintas"
		}

		t.Run(name, func(t *testing.T) {
			catalog := multipleSourceTransferCatalog(t, differentDestination)

			sources, err := ResolveLogTargets(catalog, LogSelection{
				Project: "portal", Environment: "homologation-1", Action: "get",
			})
			if err != nil || len(sources) != 2 {
				t.Fatalf("dois log_bindings do contexto devem selecionar duas origens: %+v / %v", sources, err)
			}

			got, err := ResolveLogTransferDestination(catalog, sources, "192.0.2.20", "/srv/backup/app/coletas")
			assertIntersectedTransferDestination(t, got, err, differentDestination)
		})
	}
}

func TestMergeTransferDestinationsRejectsIncompatibleRoots(t *testing.T) {
	// Cenário: Não concede publicação parcial quando autorizações independentes são incompatíveis

	for _, tc := range []struct {
		name      string
		roots     []string
		directory string
	}{
		// Cenário: Recusa raízes disjuntas
		{"disjoint", []string{"/srv/archive"}, "/srv/backup/app"},
		// Cenário: Recusa destino fora da interseção de raízes sobrepostas
		{"outside-common", []string{"/srv/backup/app"}, "/srv/backup/other"},
		// Cenário: Recusa diretórios que compartilham apenas prefixo textual
		{"similar-prefix", []string{"/srv/backup2"}, "/srv/backup2/app"},
		// Cenário: Recusa ausência de raízes na autorização adicional
		{"missing-roots", nil, "/srv/backup/app"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := LogTransferDestination{
				Context:      "sample/app/development",
				Resource:     Resource{ID: "backup", Kind: "host"},
				Connection:   Connection{ID: "conn-backup", Transport: "sftp"},
				PublishRoots: []string{"/srv/backup"},
				Policy:       TransferPolicy{Mode: "direct", MinFreeGiB: 5, MaxBatchBytes: 1024},
				BindingIDs:   []string{"first"},
			}
			b := a
			b.PublishRoots = tc.roots
			b.BindingIDs = []string{"second"}
			b.Policy.MinFreeGiB = 10

			got, err := mergeTransferDestinations(a, b, tc.directory)
			if err == nil || !strings.Contains(err.Error(), "raízes de publicação dos vínculos são incompatíveis") ||
				!reflect.DeepEqual(got, LogTransferDestination{}) {
				t.Fatalf("incompatible authorization must fail closed: %+v / %v", got, err)
			}

			if !reflect.DeepEqual(a.PublishRoots, []string{"/srv/backup"}) ||
				!reflect.DeepEqual(a.BindingIDs, []string{"first"}) || a.Policy.MinFreeGiB != 5 ||
				!reflect.DeepEqual(b.PublishRoots, tc.roots) ||
				!reflect.DeepEqual(b.BindingIDs, []string{"second"}) || b.Policy.MinFreeGiB != 10 {
				t.Fatal("failed composition must not modify input authorizations")
			}
		})
	}
}

func TestMergeTransferDestinationsPreservesInputBindings(t *testing.T) {
	// Cenário: Consolida vínculos sem compartilhar armazenamento mutável dos identificadores

	a := LogTransferDestination{
		Resource:     Resource{ID: "backup", Kind: "host"},
		Connection:   Connection{ID: "conn-backup", Transport: "sftp"},
		PublishRoots: []string{"/srv/backup"},
		Policy:       TransferPolicy{Mode: "direct", MinFreeGiB: 5, MaxBatchBytes: 1024},
		BindingIDs:   make([]string, 1, 2),
	}
	a.BindingIDs[0] = "first"
	a.BindingIDs[:2][1] = "reserved"
	b := a
	b.PublishRoots = []string{"/srv/backup/app"}
	b.BindingIDs = []string{"second"}
	b.Policy.MinFreeGiB = 10
	b.Policy.MaxBatchBytes = 512
	b.Policy.RequireAudit = true

	got, err := mergeTransferDestinations(a, b, "/srv/backup/app/batch")
	if err != nil || !reflect.DeepEqual(got.PublishRoots, b.PublishRoots) ||
		!reflect.DeepEqual(got.BindingIDs, []string{"first", "second"}) ||
		got.Policy != b.Policy {
		t.Fatalf("unexpected combined authorization: %+v / %v", got, err)
	}

	got.BindingIDs[0] = "changed"

	got.PublishRoots[0] = "/other"
	if !reflect.DeepEqual(a.BindingIDs[:2], []string{"first", "reserved"}) ||
		!reflect.DeepEqual(b.BindingIDs, []string{"second"}) ||
		!reflect.DeepEqual(a.PublishRoots, []string{"/srv/backup"}) ||
		!reflect.DeepEqual(b.PublishRoots, []string{"/srv/backup/app"}) {
		t.Fatal("combined authorization must not change input slices")
	}
}

func TestLogTransferRequiresAuthorizationForEverySource(t *testing.T) {
	// Cenário: Resolve transferência de múltiplas origens a partir de vínculos YAML validados

	for _, tc := range []struct {
		name, secondBinding, directory, want string
	}{
		// Cenário: Recusa transferência quando somente uma das origens possui vínculo
		{"missing-binding", "", "/srv/output/app", "nenhum transfer_binding"},
		// Cenário: Recusa publicação fora da raiz de uma das origens
		{"outside-second-root", "/srv/output/app", "/srv/output/other", "raízes de publicação"},
		// Cenário: Preserva raiz comum e política mais restritiva de ambas as origens
		{"shared-root", "/srv/output/app", "/srv/output/app", ""},
		// Cenário: Mantém apenas a raiz comum que contém o destino entre raízes alternativas
		{"alternative-roots", "/srv/archive, /srv/output/app", "/srv/output/app/coletas", ""},
		// Cenário: Recusa diretório irmão que compartilha somente o prefixo da raiz autorizada
		{"similar-prefix", "/srv/output/app", "/srv/output/application", "raízes de publicação"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := transferValidationFixture(t)
			replaceFixtureText(t, dir, "presets.yaml", "min_free_gib: 10, mode: staged", "min_free_gib: 10, mode: direct")
			replaceFixtureText(t, dir, "logs.yaml", "log_bindings:\n", `log_bindings:
  - id: extra
    context_ref: exemplo/portal/homologation-1
    actions: [get]
    sources:
      - kind: filesystem
        resource_ref: host/was-hml-01
        connection_ref: was-hml-sftp
        roots: [/srv/logs/extra]
    profile: {format: generic}
`)

			if tc.secondBinding != "" {
				replaceFixtureText(t, dir, "transfers.yaml", "transfer_bindings:\n", `transfer_bindings:
  - id: copy-extra
    scope: {kind: organization}
    actions: [copy]
    settings: {mode: direct, min_free_gib: 20, max_batch_bytes: 1048576}
    source:
      resource_ref: host/was-hml-01
      connection_ref: was-hml-sftp
      read_roots: [/srv/logs/extra]
    destination:
      resource_ref: host/was-hml-01
      connection_ref: was-hml-sftp
      publish_roots: [`+tc.secondBinding+`]
`)
			}

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			catalog := map[string]*Inventory{"exemplo": inv}

			targets, err := ResolveLogTargets(catalog, LogSelection{Context: "exemplo/portal/homologation-1", Action: "get"})
			if err != nil || len(targets) != 2 {
				t.Fatalf("esperadas duas origens declaradas: %+v / %v", targets, err)
			}

			got, err := ResolveLogTransferDestination(catalog, targets, "was-hml-01", tc.directory)
			assertEverySourceTransferDestination(t, got, err, tc.want)
		})
	}
}

func TestOrganizationTransferRespectsContextPolicies(t *testing.T) {
	// Cenário: Aplica restrições do contexto operacional a vínculos de transferência organizacionais

	for _, tc := range []struct {
		name, kind, scope, rules, params, code string
	}{
		// Cenário: Recusa modo direto quando o contexto exige staging
		{"mandatory-staged", "transfer", "{kind: context, ref: exemplo/portal/homologation-1}", "mode: staged", "mode: direct", "transfer_mode"},
		// Cenário: Recusa cópia negada pela política do ambiente
		{"denied-copy", "access", "{kind: environment, ref: homologation-1}", "denied_operations: [copy]", "mode: direct", "operation_denied"},
		// Cenário: Recusa cópia negada pelo domínio de transferência
		{"qualified-deny", "access", "{kind: environment, ref: homologation-1}", "denied_operations: [transfer.copy]", "mode: direct", "operation_denied"},
		// Cenário: Não aplica negação de cópia de outro domínio
		{"foreign-deny", "access", "{kind: environment, ref: homologation-1}", "denied_operations: [other.copy]", "mode: direct", ""},
		// Cenário: Recusa publicação fora das raízes permitidas pelo projeto
		{"publish-root", "access", "{kind: project, ref: portal}", "publish_roots: [/srv/other]", "mode: direct", "path_denied"},
		// Cenário: Recusa vínculo cuja leitura é mais ampla que a política contextual
		{"read-root", "access", "{kind: project, ref: portal}", "read_roots: [/srv/logs/portal]", "mode: direct", "path_denied"},
		// Cenário: Recusa conflito entre modos obrigatórios de escopos distintos
		{"conflicting-modes", "transfer", "{kind: context, ref: exemplo/portal/homologation-1}", "mode: staged", "mode: direct", "transfer_mode"},
		// Cenário: Aplica modo direto exigido no contexto quando o vínculo não o configura
		{"context-direct", "transfer", "{kind: context, ref: exemplo/portal/homologation-1}", "mode: direct", "", ""},
		// Cenário: Recusa recurso fora dos alvos permitidos no contexto
		{"target-denied", "access", "{kind: context, ref: exemplo/portal/homologation-1}", "allowed_targets: [host/was-hml-01]", "mode: direct", "target_denied"},
		// Cenário: Recusa limite explícito superior ao teto contextual
		{"explicit-batch", "transfer", "{kind: project, ref: portal}", "max_batch_bytes: 1024", "mode: direct, max_batch_bytes: 2048", "batch_limit"},
		// Cenário: Acumula restrições do ambiente sem modificar a política organizacional
		{"cumulative", "transfer", "{kind: environment, ref: homologation-1}", "min_free_gib: 30, max_batch_bytes: 1024, require_audit: true, require_confirmation: true", "mode: direct", ""},
		// Cenário: Não aplica restrições de outro projeto
		{"other-project", "access", "{kind: project, ref: integracao}", "denied_operations: [copy]", "mode: direct", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := organizationTransferFixture(t, tc.name, tc.params, tc.kind, tc.scope, tc.rules)

			inv, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}

			before := inv.TransferPolicies["transfer-binding/copy-portal"]
			catalog := map[string]*Inventory{"exemplo": inv}

			targets, err := ResolveLogTargets(catalog, LogSelection{Context: "exemplo/portal/homologation-1", Action: "get"})
			if err != nil || len(targets) != 1 {
				t.Fatalf("expected authorized log source: %+v / %v", targets, err)
			}

			got, err := ResolveLogTransferDestination(catalog, targets, "backup", "/srv/output/coletas")
			assertContextualTransferDestination(t, got, err, before, tc.name, tc.code)

			if inv.TransferPolicies["transfer-binding/copy-portal"] != before {
				t.Fatal("contextual resolution must not modify the organizational policy")
			}
		})
	}
}

func TestLogTransferRejectsInvalidCatalog(t *testing.T) {
	// Cenário: Recusa catálogo inconsistente antes de disponibilizar destino remoto

	for _, tc := range []struct {
		name, code string
		change     func(*Inventory, []LogTarget)
	}{
		// Cenário: Recusa contexto não declarado dentro da organização
		{"unknown-context", "reference_missing", func(_ *Inventory, targets []LogTarget) {
			targets[0].Context = "exemplo/portal/unknown"
		}},
		// Cenário: Recusa identidade duplicada em catálogo de resolução
		{"duplicate-resource", "duplicate", func(inv *Inventory, _ []LogTarget) {
			inv.Resources = append(inv.Resources, inv.Resources[0])
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog, sources := transferCatalogForTest(t)
			tc.change(catalog["exemplo"], sources)
			got, err := ResolveLogTransferDestination(catalog, sources, "backup", "/srv/backup/coletas")
			assertFinding(t, err, "semantic", tc.code)

			if !reflect.DeepEqual(got, LogTransferDestination{}) {
				t.Fatalf("invalid catalog must not authorize publication: %+v", got)
			}
		})
	}
}

func TestLogTransferRejectsUnqualifiedContext(t *testing.T) {
	// Cenário: Recusa plano de origem sem identificação da organização
	catalog, sources := transferCatalogForTest(t)
	sources[0].Context = "portal"

	got, err := ResolveLogTransferDestination(catalog, sources, "backup", "/srv/backup/coletas")
	if err == nil || !strings.Contains(err.Error(), "organização") || !reflect.DeepEqual(got, LogTransferDestination{}) {
		t.Fatalf("contexto não qualificado deve falhar sem plano: %+v / %v", got, err)
	}
}

func multipleSourceTransferCatalog(t *testing.T, differentDestination bool) map[string]*Inventory {
	t.Helper()

	catalog, _ := transferCatalogForTest(t)
	inv := catalog["exemplo"]
	inv.Resources = append(inv.Resources, Resource{
		ID: "second-source", Kind: "host", Spec: ResourceSpec{Hostname: "second.example.org"},
	})
	inv.Connections = append(inv.Connections, Connection{
		ID: "conn-second", TargetRef: "host/second-source", Transport: "sftp",
		Endpoint: Endpoint{Host: "192.0.2.30", Port: 22},
		Auth:     Auth{Method: "ssh-agent", User: "leitor"},
	})
	extra := inv.Logs[0]
	extra.ID = "portal-secondary"
	extra.Sources = []LogSource{{
		Kind: "filesystem", ResourceRef: "host/second-source",
		ConnectionRef: "conn-second", Roots: []string{"/srv/logs/secondary"},
	}}
	inv.Logs = append(inv.Logs, extra)
	inv.LogProfiles[extra.ID] = inv.LogProfiles[inv.Logs[0].ID]
	transfer := inv.Transfers[0]
	transfer.ID = "copy-secondary"
	transfer.Source = TransferEndpoint{
		ResourceRef: "host/second-source", ConnectionRef: "conn-second",
		ReadRoots: []string{"/srv/logs/secondary"},
	}
	transfer.Destination.PublishRoots = []string{"/srv/backup/app"}

	if differentDestination {
		inv.Resources = append(inv.Resources, Resource{
			ID: "backup-alternative", Kind: "host",
			Spec: ResourceSpec{Hostname: "backup.example.org"},
		})
		inv.Connections = append(inv.Connections, Connection{
			ID: "conn-backup-alternative", TargetRef: "host/backup-alternative",
			Transport: "sftp", Endpoint: Endpoint{Host: "192.0.2.20", Port: 22},
			Auth: Auth{Method: "ssh-agent", User: "outro-escritor"},
		})
		transfer.Destination.ResourceRef = "host/backup-alternative"
		transfer.Destination.ConnectionRef = "conn-backup-alternative"
	}

	inv.Transfers = append(inv.Transfers, transfer)
	inv.TransferPolicies["transfer-binding/"+transfer.ID] = TransferPolicy{
		MinFreeGiB: 24, MaxBatchBytes: 4 << 20, Mode: "direct",
		RequireConfirmation: true, RequireAudit: true,
	}

	return catalog
}

func assertIntersectedTransferDestination(t *testing.T, got LogTransferDestination, err error, differentDestination bool) {
	t.Helper()

	if differentDestination {
		if !reflect.DeepEqual(got, LogTransferDestination{}) || err == nil || !strings.Contains(err.Error(), "não compartilham") {
			t.Fatalf("mesmo IP não autoriza destinos técnicos diferentes: %+v / %v", got, err)
		}

		return
	}

	if err != nil || !reflect.DeepEqual(got.PublishRoots, []string{"/srv/backup/app"}) ||
		!reflect.DeepEqual(got.BindingIDs, []string{"copy-portal", "copy-secondary"}) ||
		got.Policy.MinFreeGiB != 24 || got.Policy.MaxBatchBytes != 4<<20 ||
		!got.Policy.RequireConfirmation || !got.Policy.RequireAudit {
		t.Fatalf("múltiplas origens precisam de interseção e política cumulativa: %+v / %v", got, err)
	}
}

func assertEverySourceTransferDestination(t *testing.T, got LogTransferDestination, err error, want string) {
	t.Helper()

	if want != "" {
		if err == nil || !strings.Contains(err.Error(), want) || !reflect.DeepEqual(got, LogTransferDestination{}) {
			t.Fatalf("esperada rejeição sem plano parcial: %+v / %v", got, err)
		}

		return
	}

	if err != nil || got.Context != "exemplo/portal/homologation-1" ||
		got.Resource.Ref() != "host/was-hml-01" || got.Connection.ID != "was-hml-sftp" ||
		!reflect.DeepEqual(got.BindingIDs, []string{"copy-extra", "copy-portal"}) ||
		!reflect.DeepEqual(got.PublishRoots, []string{"/srv/output/app"}) ||
		got.Policy != (TransferPolicy{MinFreeGiB: 20, MaxBatchBytes: 1048576, Mode: "direct"}) {
		t.Fatalf("destino efetivo inesperado: %+v / %v", got, err)
	}
}

func organizationTransferFixture(t *testing.T, name, presetParams, kind, scope, rules string) string {
	t.Helper()

	dir := transferValidationFixture(t)
	replaceFixtureText(t, dir, "transfers.yaml", "scope: {kind: context, context_ref: exemplo/portal/homologation-1}", "scope: {kind: organization}")

	params := "min_free_gib: 10"
	if presetParams != "" {
		params += ", " + presetParams
	}

	replaceFixtureText(t, dir, "presets.yaml", "min_free_gib: 10, mode: staged", params)
	replaceFixtureText(t, dir, "resources.yaml", "resources:\n", "resources:\n  - id: backup\n    kind: host\n    spec: {hostname: backup.example.org, os: linux}\n")
	replaceFixtureText(t, dir, "connections.yaml", "connections:\n", "connections:\n  - id: conn-backup\n    target_ref: host/backup\n    transport: sftp\n    endpoint: {host: backup.example.org, port: 22}\n    auth: {method: ssh-agent, user: escritor}\n")
	replaceFixtureText(t, dir, "transfers.yaml", "destination:\n      resource_ref: host/was-hml-01\n      connection_ref: was-hml-sftp", "destination:\n      resource_ref: host/backup\n      connection_ref: conn-backup")

	policies := "policies:\n  - id: contextual\n    kind: " + kind + "\n    scope: " + scope + "\n    rules: {" + rules + "}\n"

	if name == "read-root" {
		replaceFixtureText(t, dir, "transfers.yaml", "read_roots: [/srv/logs/portal]", "read_roots: [/srv/logs]")
	}

	if name == "conflicting-modes" {
		replaceFixtureText(t, dir, "presets.yaml", "min_free_gib: 10, mode: direct", "min_free_gib: 10")

		policies += "  - id: binding-direct\n    kind: transfer\n    scope: {kind: binding, ref: transfer-binding/copy-portal}\n    rules: {mode: direct}\n"
	}

	includeFile(t, dir, "policies.yaml", policies)

	return dir
}

func assertContextualTransferDestination(t *testing.T, got LogTransferDestination, err error, before TransferPolicy, name, code string) {
	t.Helper()

	if code != "" {
		assertFinding(t, err, "policy", code)

		if !reflect.DeepEqual(got, LogTransferDestination{}) {
			t.Fatalf("denied transfer must not return partial destination: %+v", got)
		}
	} else {
		want := before
		if name == "context-direct" {
			want.Mode = "direct"
		}

		if name == "cumulative" {
			want.MinFreeGiB = 30
			want.MaxBatchBytes = 1024
			want.RequireAudit = true
			want.RequireConfirmation = true
		}

		if err != nil || got.Policy != want || !reflect.DeepEqual(got.PublishRoots, []string{"/srv/output"}) {
			t.Fatalf("unexpected contextual authorization: %+v / %v; want %+v", got, err, want)
		}
	}
}

func transferCatalogForTest(t *testing.T) (map[string]*Inventory, []LogTarget) {
	t.Helper()
	inv := loadLogFixture(t, "websphere-shared-host")
	inv.Resources = append(inv.Resources, Resource{
		ID: "backup", Kind: "host", Spec: ResourceSpec{Hostname: "backup.example.org"},
	})
	inv.Connections = append(inv.Connections, Connection{
		ID: "conn-backup", TargetRef: "host/backup", Transport: "sftp",
		Endpoint: Endpoint{Host: "192.0.2.20", Port: 22},
		Auth:     Auth{Method: "ssh-agent", User: "escritor"},
	})
	inv.Transfers = []TransferBinding{{
		ID:    "copy-portal",
		Scope: Scope{Kind: "context", ContextRef: "exemplo/portal/homologation-1"},
		Source: TransferEndpoint{
			ResourceRef: "host/was-hml-01", ConnectionRef: "was-hml-sftp",
			ReadRoots: []string{"/srv/logs/portal"},
		},
		Destination: TransferEndpoint{
			ResourceRef: "host/backup", ConnectionRef: "conn-backup",
			PublishRoots: []string{"/srv/backup"},
		},
	}}
	inv.TransferPolicies["transfer-binding/copy-portal"] = TransferPolicy{
		Mode: "direct", MinFreeGiB: 12, MaxBatchBytes: 10 << 20,
	}
	catalog := map[string]*Inventory{"exemplo": inv}

	sources, err := ResolveLogTargets(catalog, LogSelection{
		Project: "portal", Environment: "homologation-1", Action: "get",
	})
	if err != nil || len(sources) != 1 {
		t.Fatalf("a fixture validada deve fornecer uma única origem: %+v / %v", sources, err)
	}

	return catalog, sources
}
