package collect

import (
	"strings"
	"testing"

	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

func TestWASSelectsProjectLogsOnly(t *testing.T) {
	// Cenário: LOG-WAS-001 — Isola logs WebSphere por projeto e origem
	// Dado um conjunto de arquivos WebSphere associados a projetos diferentes
	// Quando o perfil WAS classificar as fontes
	// Então deve selecionar somente os logs pertencentes ao projeto autorizado

	const rootPath = "/opt/perfil/logs"

	gefor, err := NewWASMatcher(inventory.LogProfile{Format: "was", AppPrefixes: []string{"gefor"}, JVMRegex: "^Srv[[:alnum:]]+CNH$"})
	if err != nil {
		t.Fatal(err)
	}

	eaigefor, err := NewWASMatcher(inventory.LogProfile{Format: "was", AppPrefixes: []string{"eaigefor"}, JVMRegex: "^Srv[[:alnum:]]+CNH-EAI$"})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, project, filename string
		directory, allowed      bool
	}{
		// Cenário: Seleciona log da aplicação GEFOR
		{"GEFOR in app", "gefor", rootPath + "/app/geforteste-Srv01No01CNH.log", false, true},
		// Cenário: Seleciona log de acesso do GEFOR
		{"access gefor", "gefor", rootPath + "/app/access-gefor-Srv01No01CNH.log", false, true},
		// Cenário: Seleciona log de acesso do GEFOR sem instância no nome
		{"GEFOR access log without instance", "gefor", rootPath + "/app/access-gefor.log", false, true},
		// Cenário: Reconhece projeto após separador no nome do log
		{"project after separator", "gefor", rootPath + "/app/audit_gefor.log", false, true},
		// Cenário: Recusa nome de outro projeto que contém GEFOR
		{"substring for another project", "gefor", rootPath + "/app/eaigefor.log", false, false},
		// Cenário: Recusa log de aplicação não autorizada
		{"mismatched application name", "gefor", rootPath + "/app/JobsApplication-Srv02No01SRV.log", false, false},
		// Cenário: Seleciona diagnóstico FFDC da JVM do GEFOR
		{"real November FFDC", "gefor", rootPath + "/ffdc/Srv02No01CNH_605b756b_26.11.13_06.34.40.148142638090579462840.txt", false, true},
		// Cenário: Recusa diagnóstico FFDC de JVM de outro projeto
		{"real FFDC for another project", "eaigefor", rootPath + "/ffdc/Srv02No01CNH_605b756b_26.11.13_06.34.40.148142638090579462840.txt", false, false},
		// Cenário: Seleciona log rotacionado do GEFOR
		{"rotated log", "gefor", rootPath + "/app/geforCON-Srv01No01CNH.log.10", false, true},
		// Cenário: Recusa log do EAIGEFOR no perfil GEFOR
		{"EAIGEFOR under GEFOR", "gefor", rootPath + "/app/eaigefor-Srv01No01CNH-EAI.log", false, false},
		// Cenário: Seleciona log rotacionado do EAIGEFOR
		{"EAIGEFOR in app", "eaigefor", rootPath + "/app/eaigefor-Srv01No01CNH-EAI.log.2", false, true},
		// Cenário: Recusa log de acesso de outro projeto
		{"access log for another project", "eaigefor", rootPath + "/app/access-gefor-Srv01No01CNH.log", false, false},
		// Cenário: Permite diretório da JVM CNH autorizada
		{"CNH directory", "gefor", rootPath + "/Srv01No01CNH", true, true},
		// Cenário: Recusa diretório CNH-EAI no perfil GEFOR
		{"unrelated CNH-EAI directory", "gefor", rootPath + "/Srv01No01CNH-EAI", true, false},
		// Cenário: Permite diretório CNH-EAI no perfil EAIGEFOR
		{"CNH-EAI directory", "eaigefor", rootPath + "/Srv01No01CNH-EAI", true, true},
		// Cenário: Seleciona SystemOut da JVM CNH
		{"CNH SystemOut", "gefor", rootPath + "/Srv02No01CNH/SystemOut.log", false, true},
		// Cenário: Seleciona SystemErr da JVM CNH-EAI
		{"EAI SystemErr", "eaigefor", rootPath + "/Srv01No01CNH-EAI/SystemErr.log", false, true},
		// Cenário: Exclui arquivo auxiliar de proprietário
		{"excluded owner file", "gefor", rootPath + "/Srv01No01CNH/SystemOut.log.owner", false, false},
		// Cenário: Exclui arquivo de identificação do processo
		{"excluded pid file", "gefor", rootPath + "/Srv01No01CNH/Srv01No01CNH.pid", false, false},
		// Cenário: Exclui arquivo auxiliar btrace do agente de nó
		{"excluded btrace file", "gefor", rootPath + "/nodeagent/btrace.1", false, false},
		// Cenário: Seleciona log rotacionado do agente de nó compartilhado
		{"shared nodeagent", "eaigefor", rootPath + "/nodeagent/SystemOut_26.11.19_07.18.08.log", false, true},
		// Cenário: Seleciona diagnóstico FFDC textual do EAIGEFOR
		{"EAI FFDC text", "eaigefor", rootPath + "/ffdc/Srv01No01CNH-EAI_85d0_26.11.17_12.50.49.txt", false, true},
		// Cenário: Recusa diagnóstico FFDC textual de outro projeto
		{"FFDC text for another project", "gefor", rootPath + "/ffdc/Srv01No01CNH-EAI_85d0_26.11.17_12.50.49.txt", false, false},
		// Cenário: Seleciona resumo de incidentes FFDC do GEFOR
		{"FFDC incident summary", "gefor", rootPath + "/ffdc/Srv01No01CNH_exception.log", false, true},
		// Cenário: Seleciona fragmento textual de incidente FFDC do EAIGEFOR
		{"FFDC text fragment", "eaigefor", rootPath + "/ffdc/Srv01No01CNH-EAI_exception.log.17944.txt", false, true},
		// Cenário: Exclui arquivo de propriedades na raiz
		{"auxiliary file in root", "gefor", rootPath + "/gefor.properties", false, false},
		// Cenário: Exclui diretório de backup não autorizado
		{"unrelated directory", "gefor", rootPath + "/backup", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matcher := gefor
			if tt.project == "eaigefor" {
				matcher = eaigefor
			}

			got := matcher.Relevant(rootPath, remote.Entry{
				Name: tt.filename, Path: tt.filename, Directory: tt.directory,
			})
			if got != tt.allowed {
				t.Fatalf("seleção inesperada para %s (%s): %v, esperado %v", tt.filename, tt.project, got, tt.allowed)
			}
		})
	}
}

func TestWASClassifiesRealInventoryByProject(t *testing.T) {
	// Cenário: LOG-WAS-002 — Classifica logs de inventário WebSphere por aplicação
	// Dado um inventário realista de logs compartilhados por GEFOR e EAIGEFOR
	// Quando os arquivos forem classificados por projeto
	// Então deve manter sete arquivos GEFOR e um EAIGEFOR e isolar FFDC pelo proprietário

	const root = "/opt/IBM/WebSphere/AppServer/profiles/AppSrv01/logs"

	gefor, err := NewWASMatcher(inventory.LogProfile{
		Format: "was", AppPrefixes: []string{"gefor"},
		JVMRegex: "^Srv[[:alnum:]]+CNH$",
	})
	if err != nil {
		t.Fatal(err)
	}

	eaigefor, err := NewWASMatcher(inventory.LogProfile{
		Format: "was", AppPrefixes: []string{"eaigefor"},
		JVMRegex: "^Srv[[:alnum:]]+CNH-EAI$",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Relação observada no diretório app/ do servidor de desenvolvimento.
	appFiles := []string{
		"JobsApplication-Srv02No01SRV.log", "JobsApplication-Srv02No02SRV.log",
		"access-gefor-Srv02No01CNH.log", "access-gefor.log",
		"detranProva-Srv02No01SRV.log", "detranProva-Srv02No02SRV.log",
		"detranProvaAdm-Srv02No01SRV.log", "detranProvaAdm-Srv02No02SRV.log",
		"detranProvasService-Srv02No01SRV.log", "detranProvasService-Srv02No02SRV.log",
		"eaigefor-Srv02No01CNH-EAI.log", "gefor-Srv02No01CNH.log",
		"gefor.log", "geforCON-Srv02No01CNH.log", "geforCON.log",
		"geforteste-Srv02No01CNH.log", "gestaoProvaEletronica-Srv02No01SRV.log",
		"gestaoProvaEletronica-Srv02No02SRV.log", "jobsEjbServices-Srv02No01SRV.log",
		"jobsEjbServices-Srv02No02SRV.log", "jobsWebServices-Srv02No01SRV.log",
		"jobsWebServices-Srv02No02SRV.log",
	}

	var fromGefor, fromEai int

	for _, filename := range appFiles {
		entry := remote.Entry{Path: root + "/app/" + filename}
		if gefor.Relevant(root, entry) {
			fromGefor++
		}

		if eaigefor.Relevant(root, entry) {
			fromEai++
		}
	}

	if fromGefor != 7 || fromEai != 1 {
		t.Fatalf("esperados 7 logs GEFOR e 1 EAIGEFOR; obtidos %d e %d", fromGefor, fromEai)
	}

	ffdcFiles := []string{
		"Srv02No01CNH_605b756b_26.11.13_06.34.40.148142638090579462840.txt",
		"Srv02No01CNH_605b756b_26.11.13_06.34.40.1567043126958178518681.txt",
		"Srv02No01CNH_d65ba6fd_26.11.13_06.34.34.1654605779278131564894.txt",
		"Srv02No01CNH_exception.log",
	}
	for _, filename := range ffdcFiles {
		entry := remote.Entry{Path: root + "/ffdc/" + filename}
		if !gefor.Relevant(root, entry) || eaigefor.Relevant(root, entry) {
			t.Fatalf("incidente FFDC deve pertencer somente ao GEFOR: %s", filename)
		}
	}
}

func TestWASRejectsInvalidApplicationProfile(t *testing.T) {
	// Cenário: LOG-WAS-003 — Recusa perfil WAS sem identidade de aplicação
	// Dado um perfil WebSphere cujo identificador da aplicação é inválido
	// Quando o classificador tentar construir o filtro
	// Então deve recusar o perfil sem devolver matcher utilizável

	for _, tc := range []struct {
		name    string
		profile inventory.LogProfile
		want    string
	}{
		// Cenário: Recusa perfil com formato de log diferente de WAS
		{
			name:    "non-WAS log format",
			profile: inventory.LogProfile{Format: "generic", AppPrefixes: []string{"app"}, JVMRegex: "^Srv"},
			want:    "perfil de logs WAS incompleto",
		},
		// Cenário: Recusa perfil sem aplicações autorizadas
		{
			name:    "missing authorized applications",
			profile: inventory.LogProfile{Format: "was", JVMRegex: "^Srv"},
			want:    "perfil de logs WAS incompleto",
		},
		// Cenário: Recusa prefixo de aplicação composto por espaços
		{
			name:    "whitespace-only app prefix",
			profile: inventory.LogProfile{Format: "was", AppPrefixes: []string{"  "}, JVMRegex: "^Srv"},
			want:    "prefixo de arquivo de log vazio",
		},
		// Cenário: Recusa expressão regular de JVM inválida
		{
			name:    "invalid JVM regex",
			profile: inventory.LogProfile{Format: "was", AppPrefixes: []string{"app"}, JVMRegex: "["},
			want:    "logs.jvm_regex inválido",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			matcher, err := NewWASMatcher(tc.profile)
			if err == nil || matcher != nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("filtro WAS não deve selecionar logs com perfil incompleto: %+v / %v", matcher, err)
			}
		})
	}
}

func TestWASRespectsProjectRoot(t *testing.T) {
	// Cenário: LOG-WAS-004 — Não classifica logs WebSphere fora da raiz do projeto
	// Dado um conjunto de caminhos de log dentro e fora da raiz configurada
	// Quando o classificador avaliar os arquivos
	// Então deve classificar somente caminhos válidos conforme a raiz

	const root = "/opt/IBM/WebSphere/profiles/app/logs"

	matcher, err := NewWASMatcher(inventory.LogProfile{
		Format: "was", AppPrefixes: []string{"app"}, JVMRegex: "^Srv[0-9]+$",
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		path     string
		category string
	}{
		// Cenário: Não classifica a própria raiz como arquivo de log
		{"root is not a file", root, ""},
		// Cenário: Recusa arquivo de outra raiz com prefixo semelhante
		{"similar root for another app", root + "-archive/app/app.log", ""},
		// Cenário: Não classifica arquivo em diretório desconhecido
		{"unknown directory", root + "/tmp/app.log", ""},
		// Cenário: Classifica diagnóstico FFDC sem distinguir maiúsculas
		{"FFDC", root + "/FFDC/Srv01_123.txt", "ffdc"},
		// Cenário: Classifica log do agente de nó
		{"nodeagent", root + "/nodeagent/SystemOut.log", "nodeagent"},
		// Cenário: Classifica log de JVM autorizada
		{"recognized JVM", root + "/Srv01/SystemErr.log", "jvm"},
		// Cenário: Não classifica log de JVM não autorizada
		{"JVM for another app", root + "/OtherServer/SystemOut.log", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if category := matcher.Category(root, tc.path); category != tc.category {
				t.Fatalf("categoria inesperada para %q: %q (esperada %q)", tc.path, category, tc.category)
			}
		})
	}
}

func TestWASRejectsLinksAndAuxiliaryFiles(t *testing.T) {
	// Cenário: LOG-WAS-005 — Recusa links e arquivos auxiliares no perfil WAS
	// Dado um conjunto de entradas WebSphere com links e arquivos não permitidos
	// Quando o perfil selecionar arquivos de log
	// Então deve rejeitar origens inseguras mesmo dentro do diretório autorizado

	const root = "/opt/IBM/WebSphere/profiles/app/logs"

	matcher, err := NewWASMatcher(inventory.LogProfile{
		Format: "was", AppPrefixes: []string{"app"}, JVMRegex: "^Srv[0-9]+$",
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		entry    remote.Entry
		expected bool
	}{
		// Cenário: Recusa link simbólico para log de aplicação
		{
			name: "application log symlink",
			entry: remote.Entry{
				Path: root + "/app/app.log", Link: true,
			},
		},
		// Cenário: Exclui arquivo temporário de aplicação
		{
			name:  "temporary application log",
			entry: remote.Entry{Path: root + "/app/app.log.tmp"},
		},
		// Cenário: Exclui arquivo de backup da JVM
		{
			name:  "JVM backup log",
			entry: remote.Entry{Path: root + "/Srv01/SystemOut.log.bak"},
		},
		// Cenário: Recusa diagnóstico FFDC de JVM não autorizada
		{
			name:  "FFDC for another JVM",
			entry: remote.Entry{Path: root + "/ffdc/OtherServer_123.txt"},
		},
		// Cenário: Exclui diagnóstico FFDC com extensão não reconhecida
		{
			name:  "unknown FFDC format",
			entry: remote.Entry{Path: root + "/ffdc/Srv01_123.tmp"},
		},
		// Cenário: Aceita log rotacionado e compactado
		{
			name:     "valid compressed log",
			entry:    remote.Entry{Path: root + "/app/app.log.3.gz"},
			expected: true,
		},
		// Cenário: Aceita diretório de JVM autorizado sem travessia
		{
			name:     "valid directory without traversal",
			entry:    remote.Entry{Path: root + "/Srv01", Directory: true},
			expected: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := matcher.Relevant(root, tc.entry); got != tc.expected {
				t.Fatalf("classificação de origem segura incorreta para %q: %t", tc.entry.Path, got)
			}
		})
	}
}

func TestSupportsCategoryMatchesPlatformRules(t *testing.T) {
	was := &inventory.LogProfile{Format: "was"}

	other := &inventory.LogProfile{Format: "other"}
	for _, tc := range []struct {
		name           string
		profile        *inventory.LogProfile
		kind, category string
		want           bool
	}{
		// Cenário: Aceita fonte genérica sem categoria especificada
		{"generic source without category", nil, "linux", "", true},
		// Cenário: Aceita todas as categorias em fonte genérica
		{"all category on generic source", nil, "linux", "all", true},
		// Cenário: Recusa categoria WAS sem perfil de logs
		{"categoria WAS sem perfil", nil, "ibm-was", "app", false},
		// Cenário: Recusa categoria WAS em plataforma Linux genérica
		{"categoria WAS em outra plataforma", was, "linux", "app", false},
		// Cenário: Recusa categoria WAS com perfil incompatível
		{"categoria WAS em perfil incorreto", other, "ibm-was", "app", false},
		// Cenário: Aceita categoria FFDC em plataforma IBM WAS
		{"categoria WAS autorizada", was, "ibm-was", "ffdc", true},
		// Cenário: Aceita categoria JVM na identificação alternativa WAS
		{"WAS category on alternate source", was, "was", "jvm", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := SupportsCategory(tc.profile, tc.kind, tc.category); got != tc.want {
				t.Fatalf("categoria %q na plataforma %q: got=%v, want=%v", tc.category, tc.kind, got, tc.want)
			}
		})
	}
}

func TestMatchesWASFiltersFilesAndDirectories(t *testing.T) {
	root := "/logs"

	matcher, err := NewWASMatcher(inventory.LogProfile{
		Format: "was", AppPrefixes: []string{"gefor"}, JVMRegex: "^Srv[0-9]+$",
	})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, category string
		file           remote.Entry
		want           bool
	}{
		// Cenário: Permite percorrer diretório de logs da aplicação
		{"pasta APP para travessia", "app", remote.Entry{Path: root + "/app", Directory: true}, true},
		// Cenário: Permite percorrer diretório FFDC autorizado
		{"ffdc-directory", "ffdc", remote.Entry{Path: root + "/ffdc", Directory: true}, true},
		// Cenário: Permite percorrer diretório de agente de nó
		{"nodeagent-directory", "nodeagent", remote.Entry{Path: root + "/nodeagent", Directory: true}, true},
		// Cenário: Exclui diretório de JVM ao filtrar aplicação
		{"JVM folder is not app", "app", remote.Entry{Path: root + "/Srv01", Directory: true}, false},
		// Cenário: Seleciona log da aplicação autorizada
		{"arquivo APP", "app", remote.Entry{Path: root + "/app/gefor.log"}, true},
		// Cenário: Exclui log de aplicação de outro projeto
		{"name for another project", "app", remote.Entry{Path: root + "/app/eaigefor.log"}, false},
		// Cenário: Seleciona SystemOut ao filtrar JVM
		{"arquivo JVM", "jvm", remote.Entry{Path: root + "/Srv01/SystemOut.log"}, true},
		// Cenário: Exclui SystemOut ao filtrar FFDC
		{"JVM is not FFDC", "ffdc", remote.Entry{Path: root + "/Srv01/SystemOut.log"}, false},
		// Cenário: Seleciona diagnóstico FFDC da JVM autorizada
		{"FFDC", "ffdc", remote.Entry{Path: root + "/ffdc/Srv01_123.txt"}, true},
		// Cenário: Seleciona SystemErr do agente de nó
		{"nodeagent", "nodeagent", remote.Entry{Path: root + "/nodeagent/SystemErr.log"}, true},
		// Cenário: Aceita log autorizado sem restringir categoria
		{"todas as categorias", "all", remote.Entry{Path: root + "/app/gefor.log"}, true},
		// Cenário: Aceita log autorizado quando a categoria é omitida
		{"categoria ausente", "", remote.Entry{Path: root + "/app/gefor.log"}, true},
		// Cenário: Exclui diretório desconhecido mesmo sem filtro de categoria
		{"irregular directory", "all", remote.Entry{Path: root + "/tmp", Directory: true}, false},
		// Cenário: Não seleciona arquivo autorizado quando a categoria solicitada é desconhecida
		{"unknown category", "unknown", remote.Entry{Path: root + "/app/gefor.log"}, false},
		// Cenário: Exclui arquivo de pasta desconhecida mesmo quando possui extensão de log
		{"unknown log directory", "all", remote.Entry{Path: root + "/tmp/gefor.log"}, false},
		// Cenário: Recusa diretório representado por link simbólico
		{"symlink", "all", remote.Entry{Path: root + "/app", Directory: true, Link: true}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := matcher.Matches(root, tc.file, tc.category); got != tc.want {
				t.Fatalf("classificação WAS divergiu para %s: %v (esperado %v)", tc.file.Path, got, tc.want)
			}
		})
	}
}

func TestWASProfileAppliesOnlyWhenConfigured(t *testing.T) {
	// Cenário: Aplica perfil WAS somente quando configurado
	profile := &inventory.LogProfile{Format: "was"}
	if !IsWASProfile(profile, "ibm-was") || !IsWASProfile(profile, "was") {
		t.Fatal("perfil WAS deve ser reconhecido nos servidores WAS")
	}

	if IsWASProfile(profile, "openshift") || IsWASProfile(nil, "ibm-was") {
		t.Fatal("perfil WAS não pode afetar servidores ou projetos não configurados")
	}

	if _, err := NewWASMatcher(inventory.LogProfile{Format: "was", JVMRegex: "["}); err == nil {
		t.Fatal("regex inválida deve ser rejeitada")
	}
}
