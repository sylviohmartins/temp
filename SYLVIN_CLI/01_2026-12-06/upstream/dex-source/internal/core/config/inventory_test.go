package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	v5 "dex/internal/shared/inventory/v5"
)

const fixturesV5 = "../../../testdata/inventory/v5/valid"

func TestV5InventoryPreservesTopologyWithoutExtraAccess(t *testing.T) {
	// Cenário: CORE-CONFIG-027 — Preserva topologia v5 sem conceder acesso implícito
	// Dado um catálogo realista de projetos, ambientes e hosts
	// Quando o inventário Detran for carregado offline
	// Então deve conservar a topologia e não autorizar transferências não declaradas

	v5Env(t)
	t.Setenv("DEX_CONFIG", filepath.Join(detranInventoryRoot(t), "index.yaml"))

	catalog, err := Load()
	if err != nil {
		t.Fatalf("inventário Detran deve validar offline com o schema semântico v5: %v", err)
	}

	inv, ok := catalog["detran"]
	if !ok || len(catalog) != 1 || inv.Manifest.Version != 5 ||
		len(inv.Projects) != 3 || len(inv.Environments) != 5 ||
		len(inv.Contexts) != 11 || len(inv.Resources) != 20 ||
		len(inv.Connections) != 20 || len(inv.Logs) != 2 {
		t.Fatalf("conversão Detran deve preservar 3 projetos, 5 ambientes, 11 contextos e 20 hosts: %+v", inv)
	}

	if len(inv.Transfers) != 0 || inv.Manifest.Defaults.Transfer.Mode == nil ||
		*inv.Manifest.Defaults.Transfer.Mode != "staged" {
		t.Fatal("sem autorização específica, transferências remotas permanecem bloqueadas em modo staged")
	}

	legacyRoot := filepath.Join("../../../config/orgs/detran", "servers")
	if _, err := os.Lstat(legacyRoot); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fragmentos v4 não podem coexistir com catálogo semântico v5: %v", err)
	}

	assertDetranConnections(t, inv)
	assertDetranHosts(t, inv)
	assertDetranContexts(t, inv)
	assertDetranLogAccess(t, catalog)
	assertDetranDeniedLogAccess(t, catalog)
}

// TestDetranV5RejeitaAlteracoesInseguras valida as fronteiras com cópias isoladas
// do inventário real. Nenhum caso abre conexões ou altera os YAMLs operacionais.
func TestV5InventoryRejectsUnsafeChanges(t *testing.T) {
	// Cenário: CORE-CONFIG-028 — Rejeita alterações de segurança no inventário Detran
	// Dado um catálogo v5 com parâmetros de proteção alterados
	// Quando o inventário for validado
	// Então deve recusar as configurações inseguras

	for _, tc := range []struct {
		name, file, old, replacement, extraLog, stage, code string
	}{
		// Cenário: Recusa credencial vinculada a outra organização
		{
			name: "credential from another organization", file: "connections.yaml",
			old:         "ref: detran/development/dev-29",
			replacement: "ref: outra/development/dev-29",
			stage:       "semantic", code: "secret_scope",
		},
		// Cenário: Recusa conexão vinculada ao host incorreto
		{
			name: "connection bound to another host", file: "connections.yaml",
			old: "target_ref: host/dev-29", replacement: "target_ref: host/dev-30",
			stage: "semantic", code: "connection_target",
		},
		// Cenário: Recusa endereço de conexão divergente do recurso
		{
			name: "endpoint mismatches resource", file: "connections.yaml",
			old: "host: 10.200.240.29", replacement: "host: 10.200.240.30",
			stage: "semantic", code: "connection_target",
		},
		// Cenário: Recusa autorização de leitura sobre toda a raiz
		{
			name: "read across entire root", file: "logs.yaml",
			old:         "roots: [/opt/IBM/WebSphere/AppServer/profiles/AppSrv01/logs]",
			replacement: "roots: [/]", stage: "schema", code: "document",
		},
		// Cenário: Recusa origem de produção com transporte FTP inseguro
		{
			name: "FTP in production", file: "connections.yaml",
			old:         "  - id: conn-prd-118\n    target_ref: host/prd-118\n    transport: ftps",
			replacement: "  - id: conn-prd-118\n    target_ref: host/prd-118\n    transport: ftp",
			extraLog: `  - id: gefor-production-insecure
    context_ref: detran/gefor/production
    actions: [get]
    sources:
      - kind: filesystem
        resource_ref: host/prd-118
        connection_ref: conn-prd-118
        roots: [/srv/logs/gefor]
    profile:
      format: was
      app_prefixes: [gefor]
      jvm_regex: '^Srv[[:alnum:]]+CNH$'
`,
			stage: "policy", code: "ftp_production",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := copyDetranV5ForSecurityTest(t)
			changeDetranSecurityFixture(t, root, tc.name, tc.file, tc.old, tc.replacement, tc.extraLog)

			_, err := v5.Load(root)

			var validation *v5.ValidationError
			if !errors.As(err, &validation) ||
				validation.Stage != tc.stage || validation.Code != tc.code {
				t.Fatalf("mutação insegura deveria falhar em %s/%s: %v", tc.stage, tc.code, err)
			}
		})
	}
}

// TestDetranV5ModoDirectNaoConcedeTransferencia isola a diferença entre
// parâmetros de transferência e concessão efetiva por transfer_binding.
func TestV5DirectModeDoesNotGrantTransfer(t *testing.T) {
	// Cenário: CORE-CONFIG-029 — Não transforma modo direct em autorização de transferência
	// Dado um inventário com transferência em modo staged
	// Quando o modo padrão for alterado para direct
	// Então deve preservar acessos declarados sem criar transfer_binding

	root := copyDetranV5ForSecurityTest(t)
	index := filepath.Join(root, "index.yaml")

	raw, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	before := string(raw)
	if strings.Count(before, "mode: staged") != 1 {
		t.Fatal("o cenário deve começar com o modo staged declarado")
	}

	if err := os.WriteFile(index,
		[]byte(strings.Replace(before, "mode: staged", "mode: direct", 1)), 0600); err != nil {
		t.Fatal(err)
	}

	inv, err := v5.Load(root)
	if err != nil {
		t.Fatalf("trocar o default não deve criar permissão nem invalidar schema: %v", err)
	}

	catalog := map[string]*v5.Inventory{"detran": inv}

	targets, err := v5.ResolveLogTargets(catalog, v5.LogSelection{
		Project: "gefor", Environment: "development", Action: "get",
	})
	if err != nil || len(targets) != 1 {
		t.Fatalf("a seleção original de leitura deve permanecer íntegra: %+v / %v", targets, err)
	}

	if len(inv.Transfers) != 0 {
		t.Fatal("mudar um default nunca cria transfer_binding")
	}

	if dest, err := v5.ResolveLogTransferDestination(catalog,
		targets, "10.200.240.158", "/dados/logs/coletas"); err == nil ||
		!strings.Contains(err.Error(), "transfer_binding") || dest.Connection.ID != "" {
		t.Fatalf("default direct nunca autoriza escrita remota: %+v / %v", dest, err)
	}
}

func TestLoadExplicitSingleOrganization(t *testing.T) {
	// Cenário: CORE-CONFIG-030 — Carrega organização v5 explícita sem inferir recursos legados
	// Dado um manifesto de organização v5 indicado diretamente
	// Quando a configuração for carregada
	// Então deve preservar somente os projetos e recursos declarados

	v5Env(t)
	t.Setenv("DEX_CONFIG", filepath.Join(fixturesV5, "repo-only", "index.yaml"))

	result, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	one := result["exemplo"]
	if len(result) != 1 || one == nil || len(one.Projects) != 1 ||
		len(one.Contexts) != 0 || len(one.Resources) != 1 {
		t.Fatalf("inventário v5 não suporta projeto somente SCM: %+v", result)
	}
}

func TestLoadExplicitManifestOverridesInvalidCatalog(t *testing.T) {
	// Cenário: CORE-CONFIG-031 — Prioriza manifesto explícito sobre catálogo inválido
	// Dado um caminho DEX_CONFIG válido e catálogo padrão incompatível
	// Quando a configuração for carregada
	// Então deve utilizar o manifesto explícito

	v5Env(t)
	t.Setenv("DEX_CONFIG", filepath.Join(fixturesV5, "platform-openshift", "index.yaml"))
	t.Setenv("DEX_ORGS_DIR", t.TempDir())

	got, err := Load()
	if err != nil || len(got["exemplo"].Logs) != 1 {
		t.Fatalf("DEX_CONFIG deve prevalecer sobre catálogo: %v, %+v", err, got)
	}
}

func TestLoadOrgCatalogIsolatesAndSortsOrganizations(t *testing.T) {
	// Cenário: CORE-CONFIG-003 — Isola organizações e ordena catálogo carregado
	// Dados catálogos v5 de duas organizações em diretórios separados
	// Quando o catálogo de organizações for carregado
	// Então deve preservar os contextos de cada organização
	// E deve retornar os nomes em ordem determinística

	v5Env(t)
	roots := organizationFixtures(t)
	t.Setenv("DEX_ORGS_DIR", roots)

	catalog, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	if len(catalog) != 2 || catalog["alfa"] == nil || catalog["beta"] == nil || len(catalog["alfa"].Contexts) != 1 ||
		len(catalog["beta"].Contexts) != 1 {
		t.Fatalf("organizações não isoladas: %v", catalog)
	}

	names := Organizations(catalog)
	if len(names) != 2 || names[0] != "alfa" || names[1] != "beta" {
		t.Fatalf("ordem de organizações não determinística: %v", names)
	}
}

func TestLoadRejectsOutdatedFilesAndDisallowedDiscovery(t *testing.T) {
	// Cenário: CORE-CONFIG-032 — Recusa arquivos de catálogo legado sem fallback
	// Dado um conjunto de caminhos v4 não suportados
	// Quando a configuração tentar descobrir o catálogo
	// Então deve rejeitar a origem antiga em vez de aceitá-la

	v5Env(t)
	t.Run("old-version", func(t *testing.T) {
		// Cenário: Recusa catálogo com versão anterior à v5
		temp := t.TempDir()

		filename := filepath.Join(temp, "index.yaml")
		if err := os.WriteFile(filename, []byte("version: 4\norganization: {id: old, label: Old}\nincludes: []\n"), 0600); err != nil {
			t.Fatal(err)
		}

		t.Setenv("DEX_CONFIG", filename)

		if _, err := Load(); err == nil {
			t.Fatal("v4 não pode ser aceito")
		}
	})
	t.Run("legacy-filename", func(t *testing.T) {
		// Cenário: Recusa manifesto com nome legado
		t.Setenv("DEX_CONFIG", filepath.Join(t.TempDir(), "org.yaml"))

		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "index.yaml") {
			t.Fatalf("manifests antigos devem ser recusados: %v", err)
		}
	})
	t.Run("client-catalog", func(t *testing.T) {
		// Cenário: Recusa descoberta por catálogo legado de clientes
		t.Setenv("DEX_CONFIG", "")
		t.Setenv("DEX_CLIENTS_DIR", filepath.Join(t.TempDir(), "clients"))

		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "DEX_CLIENTS_DIR") {
			t.Fatalf("catálogo antigo não pode ser aceito: %v", err)
		}
	})
}

func TestLoadInvalidOrganizationDirOrSymlink(t *testing.T) {
	// Cenário: CORE-CONFIG-033 — Recusa catálogo vazio, identidade divergente e raiz simbólica
	// Dado um catálogo vazio, uma organização com ID divergente ou uma raiz simbólica
	// Quando o catálogo for carregado
	// Então deve rejeitar a seleção sem retornar organizações parciais

	root := t.TempDir()
	if got, err := LoadOrgCatalog(root); got != nil || err == nil || !strings.Contains(err.Error(), "nenhuma organização v5") {
		t.Fatalf("empty catalog must not return organizations: %+v / %v", got, err)
	}

	if _, err := InitOrganization(root, "alfa", "Alfa"); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(root, link); err != nil {
		t.Logf("symlink unavailable: %v", err)
	} else if got, err := LoadOrgCatalog(link); got != nil || err == nil || !strings.Contains(err.Error(), "deve ser diretório real") {
		t.Fatalf("symbolic catalog root must be rejected: %+v / %v", got, err)
	}

	if err := os.Mkdir(filepath.Join(root, "beta"), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "beta", "index.yaml"),
		[]byte("version: 5\norganization: {id: alfa, label: Alfa duplicada}\nincludes: []\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if got, err := LoadOrgCatalog(root); got != nil || err == nil ||
		!strings.Contains(err.Error(), `organização "beta": nome do diretório diverge de organization.id "alfa"`) {
		t.Fatalf("mismatched manifest identity must reject the entire catalog: %+v / %v", got, err)
	}
}

func TestLoadMissingCatalogReturnsErrorWithoutWrites(t *testing.T) {
	// Cenário: CORE-CONFIG-034 — Não cria catálogo durante consulta ausente
	// Dado uma localização de catálogo sem arquivo existente
	// Quando a leitura do inventário for solicitada
	// Então deve devolver os.ErrNotExist sem modificar o diretório do usuário

	v5Env(t)
	base := filepath.Join(t.TempDir(), "missing")
	t.Setenv("DEX_ORGS_DIR", base)

	if _, err := Load(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("catálogo ausente não pode ser criado nem tratado como vazio: %v", err)
	}

	if _, err := os.Stat(base); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("validação alterou diretório de usuário: %v", err)
	}
}

func TestLoadRequiresConfigLocation(t *testing.T) {
	// Cenário: Recusa descoberta de catálogo sem localização configurada
	v5Env(t)
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	if got, err := Load(); got != nil || err == nil {
		t.Fatalf("localização ausente deve falhar: %+v / %v", got, err)
	}
}

func TestLoadCatalogIgnoresUnrelatedEntries(t *testing.T) {
	// Cenário: Ignora arquivos e diretórios ocultos sem inferir organizações
	v5Env(t)

	root := t.TempDir()
	for _, name := range []string{".cache", ".git"} {
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("catalog"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := InitOrganization(root, "alfa", "Alfa"); err != nil {
		t.Fatal(err)
	}

	got, err := LoadOrgCatalog(root)
	if err != nil || len(got) != 1 || got["alfa"] == nil {
		t.Fatalf("catálogo deve incluir apenas organização declarada: %+v / %v", got, err)
	}
}

func TestLoadCatalogRejectsInvalidEntries(t *testing.T) {
	// Cenário: Rejeita organização inválida sem devolver catálogo parcial
	for _, tc := range []struct {
		name    string
		prepare func(*testing.T, string)
		want    string
	}{
		// Cenário: Recusa link simbólico para organização externa
		{"symlink", func(t *testing.T, root string) {
			outside := t.TempDir()
			if _, err := InitOrganization(outside, "beta", "Beta"); err != nil {
				t.Fatal(err)
			}

			if err := os.Symlink(filepath.Join(outside, "beta"), filepath.Join(root, "beta")); err != nil {
				t.Fatal(err)
			}
		}, "link simbólico"},
		// Cenário: Recusa organização com manifesto ausente
		{"missing-manifest", func(t *testing.T, root string) {
			if err := os.Mkdir(filepath.Join(root, "beta"), 0700); err != nil {
				t.Fatal(err)
			}
		}, "organização beta"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if _, err := InitOrganization(root, "alfa", "Alfa"); err != nil {
				t.Fatal(err)
			}

			tc.prepare(t, root)

			got, err := LoadOrgCatalog(root)
			if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("catálogo parcial ou erro inesperado: %+v / %v", got, err)
			}
		})
	}
}

func TestRegisterOrganizationPreservesOriginal(t *testing.T) {
	// Cenário: Recusa identidade duplicada sem substituir o inventário registrado

	root := t.TempDir()
	if _, err := InitOrganization(root, "alfa", "Alfa"); err != nil {
		t.Fatal(err)
	}

	original, err := v5.Load(filepath.Join(root, "alfa"))
	if err != nil {
		t.Fatal(err)
	}

	catalog := make(map[string]*v5.Inventory)
	if err := registerOrganization(catalog, "alfa", original); err != nil {
		t.Fatal(err)
	}

	duplicate := *original
	duplicate.Manifest.Organization.Label = "Alfa duplicada"

	err = registerOrganization(catalog, "alfa", &duplicate)
	if err == nil || !strings.Contains(err.Error(), "organização duplicada: alfa") ||
		len(catalog) != 1 || catalog["alfa"] != original ||
		catalog["alfa"].Manifest.Organization.Label != "Alfa" {
		t.Fatalf("duplicate must preserve the registered organization: %v / %v", catalog, err)
	}
}

func TestLoadRelativePathsWithoutWorkingDirectory(t *testing.T) {
	// Cenário: Preserva erro ao resolver configuração relativa sem diretório de trabalho
	if runtime.GOOS != "linux" {
		t.Skip("remoção do diretório de trabalho depende da plataforma")
	}

	v5Env(t)

	dir := filepath.Join(t.TempDir(), "working")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)

	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DEX_CONFIG", "index.yaml")

	if got, err := Load(); got != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("manifesto relativo deve preservar causa: %+v / %v", got, err)
	}

	if got, err := LoadOrgCatalog("."); got != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("catálogo relativo deve preservar causa: %+v / %v", got, err)
	}
}

func TestLoadCatalogPreservesFilesystemErrors(t *testing.T) {
	// Cenário: Propaga falhas de acesso ao catálogo sem retornar organizações parciais

	t.Run("invalid-parent", func(t *testing.T) {
		// Cenário: Recusa caminho cujo diretório pai é um arquivo regular
		parent := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(parent, []byte("preserve"), 0600); err != nil {
			t.Fatal(err)
		}

		catalog, err := LoadOrgCatalog(filepath.Join(parent, "orgs"))

		var detail *os.PathError
		if catalog != nil || !errors.As(err, &detail) || detail.Op != "lstat" {
			t.Fatalf("esperado erro de consulta ao caminho sem catálogo parcial: %+v / %v", catalog, err)
		}

		raw, readErr := os.ReadFile(parent)
		if readErr != nil || string(raw) != "preserve" {
			t.Fatalf("arquivo preexistente alterado: %q / %v", raw, readErr)
		}
	})

	t.Run("unreadable-directory", func(t *testing.T) {
		// Cenário: Propaga falta de permissão para enumerar organizações
		assertUnreadableCatalog(t)
	})
}

func assertDetranConnections(t *testing.T, inv *v5.Inventory) {
	t.Helper()

	connections := map[string]v5.Connection{}
	transports := map[string]int{}

	for _, connection := range inv.Connections {
		connections[connection.ID] = connection

		transports[connection.Transport]++
		assertDetranConnection(t, connection)
	}

	if transports["ssh"] != 4 || transports["sftp"] != 1 ||
		transports["ftp"] != 3 || transports["ftps"] != 12 {
		t.Fatalf("conversão não pode alterar os transportes declarados: %+v", transports)
	}

	for _, unverified := range []string{"dev-30", "dev-159", "dev-8"} {
		connection, available := connections["conn-"+unverified]
		if !available || connection.Auth.Method != "ssh-agent" ||
			connection.Auth.User != "usuario-a-confirmar" || connection.Auth.Ref != "" {
			t.Fatalf("origem %s deve ter somente username provisório explícito, sem segredo: %+v", unverified, connection)
		}
	}

	if share := connections["conn-dev-share-158"]; share.Transport != "sftp" ||
		share.Auth.Ref != "detran/share/sftp" {
		t.Fatalf("compartilhamento mantém referência técnica, sem autorização de escrita: %+v", share)
	}
}

func assertDetranConnection(t *testing.T, connection v5.Connection) {
	t.Helper()

	if connection.TargetRef != "host/"+strings.TrimPrefix(connection.ID, "conn-") ||
		connection.Auth.User == "" || (connection.Auth.Method == "password" && !strings.HasPrefix(connection.Auth.Ref, "detran/")) || (connection.Auth.Method == "ssh-agent" && connection.Auth.Ref != "") {
		t.Fatalf("conexão deve conservar destino e referência de credencial da organização: %+v", connection)
	}

	if connection.Transport == "ftp" {
		if !connection.AllowInsecure || !strings.HasPrefix(connection.ID, "conn-hml-") {
			t.Fatalf("FTP sem TLS deve permanecer explícito e exclusivo da homologação: %+v", connection)
		}
	} else if connection.AllowInsecure {
		t.Fatalf("conexão segura não pode permitir downgrade: %+v", connection)
	}
}

func assertDetranHosts(t *testing.T, inv *v5.Inventory) {
	t.Helper()

	hosts := map[string]string{}

	for _, resource := range inv.Resources {
		if resource.Kind != "host" || resource.Spec.Hostname == "" {
			t.Fatalf("servidor sem identidade física válida: %+v", resource)
		}

		if earlier, duplicate := hosts[resource.Spec.Hostname]; duplicate {
			t.Fatalf("mesmo host físico duplicado nos recursos: %s e %s", earlier, resource.ID)
		}

		hosts[resource.Spec.Hostname] = resource.ID
	}

	expected := map[string]string{
		"dev-29":           "10.200.240.29",
		"dev-30":           "10.200.240.30",
		"dev-159":          "10.200.240.159",
		"dev-8":            "10.200.240.8",
		"dev-share-158":    "10.200.240.158",
		"hml-21":           "10.200.77.21",
		"hml-22":           "10.200.77.22",
		"hml-194":          "10.200.77.194",
		"prv-45":           "10.200.76.45",
		"prd-118":          "10.200.76.118",
		"prd-119":          "10.200.76.119",
		"prd-120":          "10.200.76.120",
		"prd-121":          "10.200.76.121",
		"prd-122":          "10.200.76.122",
		"prd-123":          "10.200.76.123",
		"prd-124":          "10.200.76.124",
		"prd-125":          "10.200.76.125",
		"prd-126":          "10.200.76.126",
		"prd-127":          "10.200.76.127",
		"prd-practical-18": "10.200.76.18",
	}
	for name, address := range expected {
		if got := hosts[address]; got != name {
			t.Errorf("host %q deve conservar seu endereço antigo e identidade única, encontrado: %q", name, got)
		}
	}
}

func assertDetranContexts(t *testing.T, inv *v5.Inventory) {
	t.Helper()

	contexts := map[string]bool{}

	for _, context := range inv.Contexts {
		key := "detran/" + context.ProjectRef + "/" + context.EnvironmentRef
		if contexts[key] {
			t.Errorf("contexto duplicado: %s", key)
		}

		contexts[key] = true
	}

	for _, name := range []string{
		"detran/gefor/development", "detran/eaigefor/development",
		"detran/gefor/homologation-1", "detran/eaigefor/homologation-1",
		"detran/gefor/homologation-2", "detran/eaigefor/homologation-2",
		"detran/gefor/production", "detran/eaigefor/production",
		"detran/gefor/preview", "detran/eaigefor/preview",
		"detran/eaigefor-practical/production",
	} {
		if !contexts[name] {
			t.Errorf("contexto operacional perdido: %s", name)
		}
	}
}

func assertDetranLogAccess(t *testing.T, catalog map[string]*v5.Inventory) {
	t.Helper()

	for _, project := range []struct{ id, prefix, regex string }{
		{"gefor", "gefor", "^Srv[[:alnum:]]+CNH$"},
		{"eaigefor", "eaigefor", "^Srv[[:alnum:]]+CNH-EAI$"},
	} {
		sources, err := v5.ResolveLogTargets(catalog, v5.LogSelection{
			Project: project.id, Environment: "development", Action: "get",
		})
		assertDetranLogSource(t, sources, err, project.id, project.regex, project.prefix)

		if _, err := v5.ResolveLogTransferDestination(catalog, sources, "10.200.240.158", "/dados/logs/coletas"); err == nil ||
			!strings.Contains(err.Error(), "transfer_binding") {
			t.Fatalf("host de compartilhamento sem transfer_binding jamais concede escrita: %v", err)
		}
	}
}

func assertDetranLogSource(t *testing.T, sources []v5.LogTarget, err error, projectID, regex, prefix string) {
	t.Helper()

	if err != nil || len(sources) != 1 || sources[0].Resource.ID != "dev-29" ||
		sources[0].Connection.Auth.Ref != "detran/development/dev-29" ||
		len(sources[0].Roots) != 1 ||
		sources[0].Roots[0] != "/opt/IBM/WebSphere/AppServer/profiles/AppSrv01/logs" ||
		sources[0].Profile.Format != "was" ||
		sources[0].Profile.JVMRegex != regex ||
		len(sources[0].Profile.AppPrefixes) != 1 ||
		sources[0].Profile.AppPrefixes[0] != prefix {
		t.Fatalf("binding de %s deve conservar raiz, matcher e segredo referenciado: %+v / %v", projectID, sources, err)
	}
}

func assertDetranDeniedLogAccess(t *testing.T, catalog map[string]*v5.Inventory) {
	t.Helper()

	for _, selection := range []v5.LogSelection{
		{Project: "gefor", Environment: "homologation-1", Action: "get"},
		{Project: "gefor", Environment: "homologation-2", Action: "list"},
		{Project: "eaigefor", Environment: "production", Action: "get"},
		{Project: "eaigefor-practical", Environment: "production", Action: "get"},
		{Project: "gefor", Environment: "preview", Action: "get"},
		{Project: "gefor", Environment: "development", Resource: "dev-30", Action: "get"},
	} {
		if targets, err := v5.ResolveLogTargets(catalog, selection); err == nil || len(targets) > 0 {
			t.Fatalf("sem usuário/raiz comprovados, não conceder leitura a %+v: %+v / %v", selection, targets, err)
		}
	}
}

func changeDetranSecurityFixture(t *testing.T, root, name, file, old, replacement, extraLog string) {
	t.Helper()

	filename := filepath.Join(root, file)

	raw, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}

	before := string(raw)
	if count := strings.Count(before, old); count != 1 && name != "read across entire root" {
		t.Fatalf("fixture de segurança alterada: campo alvo ocorre %d vez(es)", count)
	}

	if !strings.Contains(before, old) {
		t.Fatalf("campo alvo não localizado na cópia de %s", file)
	}

	updated := strings.Replace(before, old, replacement, 1)
	if extraLog != "" {
		updated = configureInsecureProductionFixture(t, root, updated, extraLog)
	}

	if err := os.WriteFile(filename, []byte(updated), 0600); err != nil {
		t.Fatal(err)
	}
}

func configureInsecureProductionFixture(t *testing.T, root, updated, extraLog string) string {
	t.Helper()

	// Um transporte FTP só é proibido em produção quando usado por
	// uma origem. A mutação cria esse binding na cópia isolada.
	// A conversão para FTP deve ocorrer exclusivamente na conexão
	// de produção escolhida; a primeira conexão FTPS é de piloto.
	const prodID = "  - id: conn-prd-118\n"

	start := strings.Index(updated, prodID)
	if start < 0 {
		t.Fatal("conexão de produção ausente na fixture")
	}

	end := strings.Index(updated[start+len(prodID):], "\n  - id: ")
	if end < 0 {
		t.Fatal("próxima conexão não encontrada após conn-prd-118")
	}

	end += start + len(prodID)

	part := updated[start:end]
	if strings.Count(part, "    tls: {verify: true}") != 1 {
		t.Fatal("FTPS esperado na conexão de produção selecionada")
	}

	part = strings.Replace(part, "    tls: {verify: true}",
		"    allow_insecure: true", 1)
	updated = updated[:start] + part + updated[end:]
	extraFile := filepath.Join(root, "logs.yaml")

	existing, err := os.ReadFile(extraFile)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(extraFile, append(existing, []byte(extraLog)...), 0600); err != nil {
		t.Fatal(err)
	}

	return updated
}

func assertUnreadableCatalog(t *testing.T) {
	t.Helper()

	if os.Geteuid() == 0 {
		t.Skip("root pode ignorar a proteção de leitura Unix")
	}

	root := t.TempDir()
	if _, err := InitOrganization(root, "alfa", "Alfa"); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(root, 0100); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(root, 0700); err != nil {
			t.Error(err)
		}
	})

	catalog, err := LoadOrgCatalog(root)
	if catalog != nil || !errors.Is(err, os.ErrPermission) {
		t.Fatalf("esperada falha de enumeração sem catálogo parcial: %+v / %v", catalog, err)
	}
}

func organizationFixtures(t *testing.T) string {
	t.Helper()

	roots := t.TempDir()
	for _, id := range []string{"beta", "alfa"} {
		dst := filepath.Join(roots, id)
		if err := os.Mkdir(dst, 0700); err != nil {
			t.Fatal(err)
		}

		from := filepath.Join(fixturesV5, "org-"+id)

		entries, err := os.ReadDir(from)
		if err != nil {
			t.Fatal(err)
		}

		for _, entry := range entries {
			raw, err := os.ReadFile(filepath.Join(from, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(filepath.Join(dst, entry.Name()), raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}

	return roots
}

func v5Env(t *testing.T) {
	t.Helper()
	t.Setenv("DEX_CONFIG", "")
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

// detranInventoryRoot is optional because config/orgs contains local inventory
// and is intentionally ignored by Git. CI validates versioned v5 fixtures.
// Do not weaken the offline assertions when a real local inventory exists.
func detranInventoryRoot(t *testing.T) string {
	t.Helper()

	root := filepath.Join("../../../config/orgs/detran")

	info, err := os.Stat(filepath.Join(root, "index.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("inventário local Detran ausente no checkout; as fixtures v5 versionadas continuam obrigatórias")
	}

	if err != nil {
		t.Fatal(err)
	}

	if !info.Mode().IsRegular() {
		t.Fatal("manifesto Detran precisa ser arquivo regular")
	}

	return root
}

func copyDetranV5ForSecurityTest(t *testing.T) string {
	t.Helper()
	source := detranInventoryRoot(t)
	root := t.TempDir()

	files, err := os.ReadDir(source)
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range files {
		if file.IsDir() || filepath.Ext(file.Name()) != ".yaml" {
			continue
		}

		raw, err := os.ReadFile(filepath.Join(source, file.Name()))
		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(root, file.Name()), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}

	return root
}
