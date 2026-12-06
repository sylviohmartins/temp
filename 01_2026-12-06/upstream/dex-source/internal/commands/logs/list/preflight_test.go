package list

import (
	"strings"
	"testing"

	"dex/internal/shared/inventory"
)

func TestListPreviewSkipsRemoteCredentials(t *testing.T) {
	// Cenário: LOG-LIST-039 — Permite prévia sem autenticação de rede
	// Dado um inventário com fonte remota sem credencial disponível
	// Quando a prévia offline validar o pedido
	// Então deve permitir o planejamento sem exigir autenticação

	o := &Options{DryRun: true}
	if err := o.checkAuthentication([]inventory.Source{{Name: "app-01", Auth: nil}}); err != nil {
		t.Fatalf("prévia não pode exigir credenciais de rede: %v", err)
	}
}

func TestListRejectsForeignPlatformCategories(t *testing.T) {
	// Cenário: LOG-LIST-040 — Não aplica categorias WAS a outros providers
	// Dado uma seleção de categoria WebSphere para plataforma diferente
	// Quando os filtros forem preparados
	// Então deve rejeitar categoria incompatível e preservar filtro neutro onde permitido

	o := &Options{Category: "ffdc"}

	selected, source := wasFixture()
	if err := o.checkCategory(selected, []inventory.Source{source}); err != nil {
		t.Fatalf("categoria WAS deveria ser aceita: %v", err)
	}

	source.Kind = "openshift"
	if err := o.checkCategory(selected, []inventory.Source{source}); err == nil {
		t.Fatal("não deve aplicar categorias WAS ao OpenShift")
	}

	o.Category = "all"
	if err := o.checkCategory(selected, []inventory.Source{source}); err != nil {
		t.Fatal("filtro padrão deve preservar outras plataformas")
	}
}

func TestListRejectsUnsupportedPlatformAccess(t *testing.T) {
	// Cenário: Não trata autorização de leitura como suporte à listagem OpenShift
	o := &Options{}
	source := inventory.Source{Name: "cluster-01", Protocol: "openshift", Access: &inventory.Access{Read: true}}

	err := o.checkAccess([]inventory.Source{source})
	if err == nil || !strings.Contains(err.Error(), "cluster-01") || !strings.Contains(err.Error(), "OpenShift ainda não disponível") {
		t.Fatalf("plataforma sem adapter deve ser rejeitada: %v", err)
	}
}

func wasFixture() (inventory.Context, inventory.Source) {
	return inventory.Context{
		Name: "detran/gefor/development", Organization: "detran",
		Project: "gefor", Environment: "development",
		Logs: &inventory.LogProfile{
			Format:      "was",
			AppPrefixes: []string{"gefor"},
			JVMRegex:    "^Srv[[:alnum:]]+CNH$",
		},
	}, inventory.Source{
		Name: "dev-29", Kind: "ibm-was", Address: "192.0.2.29",
		Paths: []string{"/opt/perfil/logs"},
	}
}
