package service

import (
	"regexp"
	"testing"
	"time"

	"dex/internal/commands/logs/shared/contract"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

func TestListFilterPrefersMostSpecificRoot(t *testing.T) {
	// Cenário: LOG-LIST-082 — Classifica logs pela raiz autorizada mais específica
	// Dado raízes sobrepostas e caminhos de aplicação semelhantes
	// Quando os matchers identificarem a origem
	// Então deve usar a raiz mais específica sem aceitar logs de outro projeto

	selected, source := testWASProfile()
	source.Paths = []string{"/opt/perfil", "/opt/perfil/logs/"}

	include, descend, err := BuildMatchers(selected, source, Filter{Category: "app"})
	if err != nil {
		t.Fatal(err)
	}

	folder := remote.Entry{Path: "/opt/perfil/logs/app", Directory: true}

	entry := remote.Entry{Path: "/opt/perfil/logs/app/gefor.log"}
	if !descend(folder) || !include(entry) || include(remote.Entry{Path: "/opt/perfil/logs/app/eaigefor.log"}) {
		t.Fatal("raiz mais específica deve classificar a mesma aplicação da coleta, sem aceitar outros projetos")
	}

	if include(remote.Entry{Path: "/opt/perfil/logs-archive/app/gefor.log"}) {
		t.Fatal("raiz semelhante não pode ser tratada como a raiz de logs")
	}
}

func TestListFilterRejectsWASForOtherPlatforms(t *testing.T) {
	// Cenário: LOG-LIST-083 — Não aplica classificação WAS sem perfil correspondente
	// Dado uma categoria específica WebSphere e outra plataforma
	// Quando o filtro de categorias for construído
	// Então não deve aplicar a classificação WAS à plataforma incompatível

	selected, source := testWASProfile()
	source.Kind = "linux"

	include, descend, err := BuildMatchers(selected, source, Filter{Category: "app"})
	if err != nil {
		t.Fatal(err)
	}

	if include(remote.Entry{Path: "/logs/app/app.log"}) || descend(remote.Entry{Path: "/logs/app", Directory: true}) {
		t.Fatal("categoria WAS não pode ser aplicada a outras plataformas")
	}
}

func TestListFilterWASMatchesProjectAndCategory(t *testing.T) {
	// Cenário: LOG-LIST-084 — Filtra logs WebSphere por projeto e categoria
	// Dado uma árvore de logs WebSphere compartilhada entre aplicações
	// Quando filtros de aplicação e JVM forem aplicados
	// Então deve preservar somente logs autorizados da categoria e do projeto

	selected, source := testWASProfile()

	accept, descend, err := BuildMatchers(selected, source, Filter{Category: "app"})
	if err != nil {
		t.Fatal(err)
	}

	root := "/opt/perfil/logs"
	if !descend(remote.Entry{Directory: true, Name: "app", Path: root + "/app"}) {
		t.Fatal("deve entrar na pasta app")
	}

	if descend(remote.Entry{Directory: true, Name: "Srv01No01CNH-EAI", Path: root + "/Srv01No01CNH-EAI"}) {
		t.Fatal("não deve entrar na JVM do outro projeto")
	}

	if !accept(remote.Entry{Name: "geforteste-Srv01No01CNH.log.10", Path: root + "/app/geforteste-Srv01No01CNH.log.10"}) {
		t.Fatal("logs rotacionados do projeto devem ser aceitos")
	}

	if !accept(remote.Entry{Name: "access-gefor.log", Path: root + "/app/access-gefor.log"}) {
		t.Fatal("logger sem instância deve ser aceito")
	}

	if accept(remote.Entry{Name: "app", Path: root + "/app", Directory: true}) {
		t.Fatal("categoria específica não deve contar diretórios")
	}

	if accept(remote.Entry{Name: "eaigefor-Srv01No01CNH-EAI.log", Path: root + "/app/eaigefor-Srv01No01CNH-EAI.log"}) {
		t.Fatal("não incluir logs de outro projeto")
	}

	if accept(remote.Entry{Name: "SystemErr.log", Path: root + "/nodeagent/SystemErr.log"}) {
		t.Fatal("categoria app não deve incluir nodeagent")
	}
}

func TestListFilterPeriodDoesNotRejectByMtime(t *testing.T) {
	// Cenário: LOG-LIST-013 — Preserva candidatos mesmo com data de modificação antiga
	// Dado um perfil de logs e um filtro de período
	// Quando as regras classificarem diretórios e arquivos candidatos
	// Então devem permitir percorrer diretórios sem contá-los como arquivos
	// E não devem descartar arquivos somente por data de modificação antiga ou ausente

	selected, source := testWASProfile()
	filter := Filter{Period: &contract.Period{
		From:  time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC),
		Until: time.Date(2026, 11, 20, 23, 59, 59, 0, time.UTC),
	}}

	accept, descend, err := BuildMatchers(selected, source, filter)
	if err != nil {
		t.Fatal(err)
	}

	root := "/opt/perfil/logs"

	directory := remote.Entry{Name: "nodeagent", Path: root + "/nodeagent", Directory: true}
	if accept(directory) || !descend(directory) {
		t.Fatal("diretório deve ser percorrido sem contar como arquivo do período")
	}

	at := time.Date(2026, 11, 19, 14, 0, 0, 0, time.UTC)

	item := remote.Entry{Name: "SystemOut.log", Path: root + "/nodeagent/SystemOut.log", Modified: at}
	if !accept(item) {
		t.Fatal("arquivo pertinente foi descartado")
	}

	item.Modified = at.Add(-72 * time.Hour)
	if !accept(item) {
		t.Fatal("mtime antigo não deve descartar arquivo antes da inspeção de eventos")
	}

	item.Modified = time.Time{}
	if !accept(item) {
		t.Fatal("mtime desconhecido não deve descartar arquivo")
	}
}

func TestListFilterNameDoesNotReadContents(t *testing.T) {
	// Cenário: LOG-LIST-014 — Seleciona arquivos por nome sem incluir diretórios
	// Dado um perfil de logs e um padrão para o nome SystemErr.log
	// Quando o filtro de nomes for aplicado aos metadados
	// Então deve aceitar somente o arquivo correspondente
	// E não deve incluir arquivos diferentes ou diretórios

	selected, source := testWASProfile()

	accept, _, err := BuildMatchers(selected, source, Filter{
		NamePattern: regexp.MustCompile(`(?i)SystemErr\.log$`),
	})
	if err != nil {
		t.Fatal(err)
	}

	root := "/opt/perfil/logs"
	if !accept(remote.Entry{Name: "SystemErr.log", Path: root + "/nodeagent/SystemErr.log"}) {
		t.Fatal("arquivo correspondente ao nome deveria ser selecionado")
	}

	if accept(remote.Entry{Name: "SystemOut.log", Path: root + "/nodeagent/SystemOut.log"}) {
		t.Fatal("arquivo que não corresponde ao nome não pode ser aceito")
	}

	if accept(remote.Entry{Name: "nodeagent", Path: root + "/nodeagent", Directory: true}) {
		t.Fatal("filtro de nome não deve exibir diretórios")
	}
}

func TestListFilterWithoutWASPreservesEntries(t *testing.T) {
	// Cenário: LOG-LIST-085 — Mantém filtro neutro para origens sem perfil WAS
	// Dado uma fonte não WebSphere sem perfil especializado
	// Quando o filtro de arquivos e diretórios for construído
	// Então deve preservar a seleção neutra permitida

	selected, source := testWASProfile()
	source.Kind = "linux"

	accept, descend, err := BuildMatchers(selected, source, Filter{Category: "all"})
	if err != nil {
		t.Fatal(err)
	}

	if !accept(remote.Entry{Path: "/logs/app.log"}) ||
		!accept(remote.Entry{Path: "/logs/pasta", Directory: true}) ||
		!descend(remote.Entry{Path: "/logs/pasta", Directory: true}) ||
		descend(remote.Entry{Path: "/logs/link", Directory: true, Link: true}) {
		t.Fatal("outras plataformas devem preservar o filtro neutro")
	}
}

func TestListFilterRejectsInvalidWASProfile(t *testing.T) {
	// Cenário: LOG-LIST-086 — Recusa perfil WAS malformado sem matcher válido
	// Dado um perfil WebSphere com configuração inválida
	// Quando o filtro de categoria for compilado
	// Então deve retornar erro sem construir matcher de aceitação

	selected, source := testWASProfile()
	selected.Logs.JVMRegex = "["

	include, descend, err := BuildMatchers(selected, source, Filter{Category: "all"})
	if err == nil || include != nil || descend != nil {
		t.Fatalf("perfil inválido não pode gerar filtros: %v", err)
	}
}

func testWASProfile() (inventory.Context, inventory.Source) {
	return inventory.Context{
		Name: "detran/gefor/development", Organization: "detran",
		Project: "gefor", Environment: "development",
		Logs: &inventory.LogProfile{
			Format: "was", AppPrefixes: []string{"gefor"}, JVMRegex: "^Srv[[:alnum:]]+CNH$",
		},
	}, inventory.Source{
		Name: "dev-29", Kind: "ibm-was", Address: "192.0.2.29",
		Paths: []string{"/opt/perfil/logs"},
	}
}
