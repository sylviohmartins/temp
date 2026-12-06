package collect

import (
	"path/filepath"
	"testing"

	"dex/internal/shared/inventory"
)

func TestCompactDestinationRejectsOutsideRoot(t *testing.T) {
	// Cenário: LOG-LAYOUT-001 — Recusa layout compacto com caminho fora da raiz
	// Dado um arquivo remoto que não pertence à raiz declarada
	// Quando o caminho compacto do destino for calculado
	// Então deve rejeitar a seleção externa

	req := DownloadRequest{
		RemoteFile: "/outros/arquivo.log", CompactLayout: true, RelativeRoot: "/logs",
		Server: "srv-01",
	}

	dir, name, err := localDownloadDestination("workspace", req)
	if err == nil || dir != "" || name != "" {
		t.Fatalf("layout compacto não deve aceitar origem externa: %q / %q / %v", dir, name, err)
	}
}

func TestRemoteFolderRejectsUnsafeIdentifiers(t *testing.T) {
	// Cenário: LOG-LAYOUT-002 — Recusa nomes de pasta derivados de identificação insegura
	// Dado um servidor com endereço ou identificador inseguro
	// Quando o nome da pasta remota for resolvido
	// Então deve rejeitar o identificador inválido

	for _, src := range []inventory.Source{
		{Address: ""},
		{Address: "192.0.2.10", Hostname: "\x1b[31m"},
		{Address: "192.0.2.10", Hostname: "node\\externo"},
		{Address: "192.0.2.10", Hostname: "node/subpasta"},
	} {
		folder, err := ServerFolder(src)
		if err == nil || folder != "" {
			t.Fatalf("pasta derivada de origem insegura deve ser recusada: %+v => %q / %v", src, folder, err)
		}
	}
}

func TestRelativeLogPathTrimsAuthorizedRoot(t *testing.T) {
	// Cenário: Remove raiz autorizada do caminho relativo do log
	full := "/opt/IBM/WebSphere/AppServer/profiles/AppSrv01/logs/Srv02No01CNH/SystemOut.log"
	root := "/opt/IBM/WebSphere/AppServer/profiles/AppSrv01/logs"

	rel, err := RelativeLogPath(full, []string{"/opt/IBM", root})
	if err != nil || rel != "Srv02No01CNH/SystemOut.log" {
		t.Fatalf("caminho relativo incorreto %q (%v)", rel, err)
	}

	if _, err := RelativeLogPath("/etc/passwd", []string{root}); err == nil {
		t.Fatal("fora da raiz aceito")
	}
}

func TestServerFolderIdentifiesHostAndIP(t *testing.T) {
	// Cenário: Identifica host e IP na pasta do servidor
	for _, tc := range []struct{ ip, host, want string }{
		{"10.200.240.29", "", "10.200.240.29"},
		{"10.200.240.29", "orizania-ws1", "10.200.240.29-orizania-ws1"},
	} {
		got, err := ServerFolder(inventory.Source{Address: tc.ip, Hostname: tc.host})
		if err != nil || got != tc.want {
			t.Fatalf("%q: %q (%v)", tc.ip, got, err)
		}
	}
}

func TestLocalDownloadDestinationPreservesLayout(t *testing.T) {
	req := DownloadRequest{
		RemoteFile: "/logs/cluster/SystemOut.log",
		Org:        "acme", Project: "app", Environment: "dev", Server: "srv-01",
		RelativeRoot: "/logs",
	}

	for _, tc := range []struct {
		name      string
		compacto  bool
		directory string
	}{
		// Cenário: Preserva a hierarquia completa de organização e projeto no destino
		{"full layout", false, filepath.Join("workspace", "acme", "app", "dev", "srv-01", "logs", "cluster")},
		// Cenário: Usa layout compacto no destino de coleta
		{"compact layout", true, filepath.Join("workspace", "srv-01", "cluster")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req.CompactLayout = tc.compacto

			dir, name, err := localDownloadDestination("workspace", req)
			if err != nil || dir != tc.directory || name != "SystemOut.log" {
				t.Fatalf("destino inesperado: %q / %q / %v", dir, name, err)
			}
		})
	}
}

func TestRemoteRelativePathRejectsRootAsFile(t *testing.T) {
	// Cenário: Recusa tratar a raiz remota como arquivo
	rel, err := RelativeLogPath("/logs", []string{"/logs"})
	if err == nil || rel != "" {
		t.Fatalf("raiz de diretório não é arquivo de log para coleta: %q / %v", rel, err)
	}
}
