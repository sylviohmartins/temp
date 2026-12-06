package collect

import "testing"

func TestMostSpecificRootDistinguishesPrefixes(t *testing.T) {
	// Cenário: LOG-ROOTS-001 — Seleciona raiz mais específica sem confundir prefixos
	// Dadas raízes remotas sobrepostas e caminhos com prefixos semelhantes
	// Quando a origem de logs for associada à raiz
	// Então deve usar a raiz autorizada mais específica e rejeitar componentes relativos

	roots := []string{"/logs", "/logs/app/", "/logs/../admin", "/logs/app-extra"}
	for _, tc := range []struct{ path, root string }{
		{"/logs/app/SystemOut.log", "/logs/app"},
		{"/logs/app", "/logs/app"},
		{"/logs/app-extra/file.log", "/logs/app-extra"},
		{"/logs/app-extra/file.log.tmp", "/logs/app-extra"},
		{"/logs/other/SystemOut.log", "/logs"},
		{"/logs-archive/app/SystemOut.log", ""},
		{"/etc/passwd", ""},
	} {
		if got := MostSpecificRoot(tc.path, roots); got != tc.root {
			t.Errorf("raiz para %q = %q, esperada %q", tc.path, got, tc.root)
		}
	}

	if root := MostSpecificRoot("/logs/app/SystemOut.log", []string{"/logs/./app"}); root != "" {
		t.Fatalf("raiz com componente relativo não pode ser autorizada: %q", root)
	}
}
