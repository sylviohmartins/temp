package remote

import (
	"strings"
	"testing"
)

func TestCheckAllowedPathEnforcesRootBoundaries(t *testing.T) {
	// Cenário: PROV-REMOTE-001 — Impõe limites das raízes remotas autorizadas
	// Dada uma raiz remota autorizada
	// Quando caminhos internos, externos, relativos ou com travessia forem validados
	// Então deve aceitar a raiz e seus descendentes válidos
	// E deve recusar caminhos fora do escopo e formas inseguras

	roots := []string{"/opt/IBM/WebSphere/AppServer/profiles/AppSrv01/logs"}

	valid := []string{roots[0], roots[0] + "/Cluster_ABC/SystemOut.log"}
	for _, p := range valid {
		if err := CheckAllowedPath(roots, p); err != nil {
			t.Fatalf("%q rejected: %v", p, err)
		}
	}

	blocked := []string{"/etc/passwd", "/opt/IBM/WebSphere/AppServer/profiles/AppSrv01/logs2/x", "/opt/IBM/WebSphere/AppServer/profiles/AppSrv01/logs/../secrets", "relative/path", "/foo/./bar", ""}
	for _, p := range blocked {
		if err := CheckAllowedPath(roots, p); err == nil {
			t.Errorf("unsafe path accepted: %q", p)
		}
	}
}
func TestRootAllowsExplicitFTPChroot(t *testing.T) {
	// Cenário: PROV-REMOTE-007 — Reconhece raiz FTP explicitamente autorizada
	// Dada uma raiz FTP chroot declarada na configuração
	// Quando o caminho remoto for validado
	// Então deve aceitar o caminho permitido

	if err := CheckAllowedPath([]string{"/"}, "/Cluster_ABC/SystemOut.log"); err != nil {
		t.Fatal(err)
	}
}
func TestEntryNamesRejectDotDotAndPathSeparators(t *testing.T) {
	// Cenário: PROV-REMOTE-002 — Rejeita nomes de entradas remotas inseguros
	// Dados nomes vazios, travessias e separadores de caminho
	// Quando os nomes de entradas forem validados
	// Então deve rejeitar os formatos inseguros
	// E deve aceitar um nome simples de log válido

	for _, s := range []string{"..", "a/b", "b\\c", "bad\nname", ""} {
		if ValidEntryName(s) {
			t.Errorf("accepted %q", s)
		}
	}

	if !ValidEntryName("SystemOut.log") {
		t.Fatal("valid name rejected")
	}
}

// Uma raiz aprovada não pode conceder acesso a outro diretório depois da
// normalização. O inventário também valida raízes, mas este contrato protege
// consumidores que chamem CheckAllowedPath diretamente.
func TestRemotePathRejectsRelativeRootSegments(t *testing.T) {
	// Cenário: PROV-REMOTE-008 — Recusa raízes com componentes relativos
	// Dada uma raiz remota contendo componentes relativos inseguros
	// Quando o caminho de origem for autorizado
	// Então não deve aceitar travessia por essa raiz

	for _, tc := range []struct {
		name      string
		root      string
		candidato string
	}{
		// Cenário: Recusa travessia da raiz para diretório irmão
		{"traversal to sibling directory", "/equipe/logs/../privado", "/equipe/privado/segredo.log"},
		// Cenário: Recusa componentes de diretório atual na raiz
		{"current directory segment", "/equipe/./logs", "/equipe/logs/SystemOut.log"},
		// Cenário: Recusa raiz que atravessa para diretório do sistema
		{"root traversal", "/../etc", "/etc/passwd"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := CheckAllowedPath([]string{tc.root}, tc.candidato); err == nil {
				t.Fatalf("raiz não normalizada não pode autorizar %q", tc.candidato)
			}
		})
	}
}

func TestRemotePathSkipsUnsafeRootWhenValidRootExists(t *testing.T) {
	// Cenário: PROV-REMOTE-009 — Ignora raiz inválida sem bloquear outra raiz segura
	// Dadas duas raízes remotas, uma insegura e outra autorizada
	// Quando os caminhos forem verificados
	// Então deve aceitar somente os caminhos da raiz válida

	roots := []string{"/equipe/logs/../privado", "/equipe/logs"}
	if err := CheckAllowedPath(roots, "/equipe/logs/SystemOut.log"); err != nil {
		t.Fatalf("raiz segura deve continuar autorizada: %v", err)
	}

	if err := CheckAllowedPath(roots, "/equipe/privado/segredo.log"); err == nil {
		t.Fatal("raiz inválida não pode autorizar caminho fora da raiz válida")
	}
}

func TestRemoteNameRejectsTerminalControlCharacters(t *testing.T) {
	// Cenário: PROV-REMOTE-010 — Recusa nomes remotos com controles de terminal ou spoofing
	// Dado um nome remoto com sequências de controle ou de direção visual
	// Quando a entrada remota for validada
	// Então deve rejeitar o nome malicioso e aceitar um nome seguro no limite permitido

	for _, name := range []string{
		strings.Repeat("x", 256),
		"\x7f",
		"arquivo\rsubstituido.log",
		"arquivo\u202elog",
		"\u2066arquivo.log",
	} {
		if ValidEntryName(name) {
			t.Fatalf("nome remoto não pode conter controle, travessia ou spoofing: %q", name)
		}
	}

	if !ValidEntryName(strings.Repeat("a", 255)) {
		t.Fatal("nome legítimo no limite de 255 bytes deve ser aceito")
	}
}

func TestRemotePathsIgnoreUnsafeRoots(t *testing.T) {
	// Cenário: Ignora raízes remotas que não são seguras
	roots := []string{"logs", "/segredo/\x1b[31m", "/projeto/logs"}
	if err := CheckAllowedPath(roots, "/projeto/logs/SystemOut.log"); err != nil {
		t.Fatalf("raiz autorizada deve prevalecer sobre entradas de configuração inválidas: %v", err)
	}

	for _, candidate := range []string{
		"/segredo/\x1b[31m/arquivo",
		"/projeto/logs2/arquivo",
		"/projeto/logs/../../etc/passwd",
		"/projeto/logs/\x00invalido",
	} {
		if err := CheckAllowedPath(roots, candidate); err == nil {
			t.Fatalf("caminho deve ser rejeitado antes de conexão remota: %q", candidate)
		}
	}
}

func TestMostSpecificRootSelectsOnlyValidRoots(t *testing.T) {
	// Cenário: Seleciona a raiz autorizada mais específica independentemente da ordem

	for _, tc := range []struct {
		name         string
		roots        []string
		target, want string
	}{
		// Cenário: Prefere raiz específica declarada depois da raiz ampla
		{"broad-first", []string{"/srv", "/srv/logs"}, "/srv/logs/file", "/srv/logs"},
		// Cenário: Prefere raiz específica declarada antes da raiz ampla
		{"specific-first", []string{"/srv/logs", "/srv"}, "/srv/logs/file", "/srv/logs"},
		// Cenário: Ignora raiz específica com travessia mesmo após normalização
		{"invalid-specific", []string{"/srv", "/srv/tmp/../logs"}, "/srv/logs/file", "/srv"},
		// Cenário: Não confunde diretórios com prefixos semelhantes
		{"similar-prefix", []string{"/srv", "/srv/log"}, "/srv/logs/file", "/srv"},
		// Cenário: Reconhece raiz explícita do servidor
		{"root", []string{"/"}, "/srv/logs/file", "/"},
		// Cenário: Normaliza separadores sem ampliar a autorização
		{"normalized", []string{"/srv//logs/"}, "/srv/logs//file", "/srv/logs"},
		// Cenário: Recusa caminho sem raiz válida
		{"no-root", []string{"/srv/tmp/../logs"}, "/srv/logs/file", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := MostSpecificRoot(tc.roots, tc.target)
			if got != tc.want || (err != nil) != (tc.want == "") {
				t.Fatalf("unexpected authorized root: %q / %v; want %q", got, err, tc.want)
			}
		})
	}
}
