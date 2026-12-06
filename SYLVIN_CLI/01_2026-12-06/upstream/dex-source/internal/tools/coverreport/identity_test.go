package coverreport

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestCoverageIdentityTracksProjectInputs(t *testing.T) {
	// Cenário: Identifica alterações relevantes sem consultar Git ou incluir dados locais

	for _, tc := range []struct {
		name, path, content string
		changed             bool
	}{
		// Cenário: Detecta mudança de implementação com o mesmo tamanho
		{"source", "main.go", "package main\nfunc main() { println(2) }\n", true},
		// Cenário: Detecta novo arquivo de produção ainda não rastreado pelo Git
		{"new-source", "internal/new.go", "package sample\n", true},
		// Cenário: Detecta mudança em teste de integração
		{"integration-test", "tests/integration/flow_test.go", "package integration\n", true},
		// Cenário: Detecta alteração do contrato estrutural
		{"schema", "schemas/v5/org.schema.json", "{\"type\":\"object\"}\n", true},
		// Cenário: Detecta alteração em fixture sintética
		{"fixture", "testdata/inventory/index.yaml", "version: 5\n", true},
		// Cenário: Detecta alteração em asset incorporado
		{"embedded-asset", "internal/tools/coverreport/report.html", "<html>modified</html>\n", true},
		// Cenário: Detecta mudança de dependências declaradas
		{"module", "go.sum", "changed\n", true},
		// Cenário: Detecta mudança em script do pipeline
		{"script", "scripts/coverage-verify.sh", "#!/bin/sh\nexit 0\n", true},
		// Cenário: Ignora inventário local não versionado
		{"local-inventory", "config/orgs/local/index.yaml", "private\n", false},
		// Cenário: Ignora credenciais do ambiente
		{"credentials", "internal/.env", "SECRET=fictitious\n", false},
		// Cenário: Ignora dependências mesmo em diretório de fontes
		{"dependency-cache", "internal/node_modules/dependency/index.js", "ignored\n", false},
		// Cenário: Ignora relatórios gerados durante os testes
		{"report", "reports/test/unit/coverage.out", "mode: set\n", false},
		// Cenário: Ignora mudanças exclusivamente documentais
		{"documentation", "docs/guide/intro.md", "# Updated\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := coverageIdentityFixture(t)
			before := coverageIdentity(t, root)
			writeSourceFixture(t, root, tc.path, tc.content)

			after := coverageIdentity(t, root)
			if (before != after) != tc.changed {
				t.Fatalf("unexpected identity change for %s: %s / %s", tc.path, before, after)
			}

			if got := coverageIdentity(t, root); got != after {
				t.Fatalf("identity must be deterministic: %s / %s", got, after)
			}
		})
	}
}

func TestCoverageIdentityWithBusyBoxFind(t *testing.T) {
	// Cenário: Detecta alterações de fontes mesmo com o find do Alpine

	if runtime.GOOS != "linux" {
		t.Skip("regressão destinada ao ambiente Linux da CI")
	}

	busybox, err := exec.LookPath("busybox")
	if err != nil {
		t.Skip("BusyBox indisponível")
	}

	bin := t.TempDir()
	if err := os.Symlink(busybox, filepath.Join(bin, "find")); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	root := coverageIdentityFixture(t)
	before := coverageIdentity(t, root)
	writeSourceFixture(t, root, "internal/new.go", "package sample\n")

	created := coverageIdentity(t, root)
	if created == before {
		t.Fatal("novo arquivo Go não alterou a identidade com BusyBox find")
	}

	if err := os.Rename(filepath.Join(root, "internal/new.go"), filepath.Join(root, "internal/renamed.go")); err != nil {
		t.Fatal(err)
	}

	renamed := coverageIdentity(t, root)
	if renamed == created || renamed == before {
		t.Fatal("renomeação não alterou a identidade com BusyBox find")
	}
}

func TestCoverageIdentityTracksRemovedAndRenamedFiles(t *testing.T) {
	// Cenário: Considera tanto a localização quanto o conteúdo das fontes

	root := coverageIdentityFixture(t)
	writeSourceFixture(t, root, "internal/old.go", "package sample\n")

	before := coverageIdentity(t, root)
	if err := os.Rename(filepath.Join(root, "internal/old.go"), filepath.Join(root, "internal/new.go")); err != nil {
		t.Fatal(err)
	}

	renamed := coverageIdentity(t, root)
	if renamed == before {
		t.Fatal("renamed source must change identity")
	}

	if err := os.Remove(filepath.Join(root, "internal/new.go")); err != nil {
		t.Fatal(err)
	}

	if removed := coverageIdentity(t, root); removed == renamed || removed == before {
		t.Fatal("removed source must change identity")
	}
}

func TestIntegrationRejectsStaleUnitIdentity(t *testing.T) {
	// Cenário: Impede integração incompatível antes de invocar Go e invalida o consolidado anterior

	if runtime.GOOS != "linux" {
		t.Skip("pipeline PTY exclusivo do Linux")
	}

	for _, tc := range []struct {
		name, want     string
		marker, change bool
	}{
		// Cenário: Exige identidade publicada após sucesso da suíte unitária
		{"missing", "Identidade dos resultados unitários ausente", false, false},
		// Cenário: Recusa identidade de revisão anterior mesmo com coordenadas preservadas
		{"stale", "Fontes incompatíveis com os resultados unitários", true, true},
		// Cenário: Permite iniciar integração quando a identidade permanece válida
		{"matching", "Testes de integração falharam", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := coverageIdentityFixture(t)
			writeSourceFixture(t, root, "reports/test/unit/coverage.out", "mode: set\n")
			writeSourceFixture(t, root, "reports/test/unit/results.json", "{}\n")
			writeSourceFixture(t, root, "reports/test/coverage.out", "stale")
			writeSourceFixture(t, root, "reports/test/coverage.xml", "stale")
			writeSourceFixture(t, root, "reports/test/tests.html", "stale")

			if tc.marker {
				writeSourceFixture(t, root, "reports/test/unit/source.sha256", coverageIdentity(t, root)+"\n")
			}

			if tc.change {
				writeSourceFixture(t, root, "main.go", "package main\nfunc main() { println(2) }\n")
			}

			installFailingGo(t, root)

			cmd := exec.Command("sh", "scripts/test-integration.sh")
			cmd.Dir = root

			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), tc.want) {
				t.Fatalf("unexpected integration result: %v / %s", err, out)
			}

			assertStaleIntegrationArtifacts(t, root, tc.name == "matching")
		})
	}
}

func TestUnitFailureInvalidatesIdentity(t *testing.T) {
	// Cenário: Não mantém identidade de execução anterior após falha da nova suíte unitária

	root := coverageIdentityFixture(t)
	writeSourceFixture(t, root, "reports/test/unit/source.sha256", coverageIdentity(t, root)+"\n")
	installFailingGo(t, root)

	cmd := exec.Command("sh", "scripts/test-unit.sh")
	cmd.Dir = root

	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "Falhas identificadas nos testes Go") {
		t.Fatalf("unexpected unit execution: %v / %s", err, out)
	}

	if _, err := os.Stat(filepath.Join(root, "reports/test/unit/source.sha256")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed unit run must not retain identity: %v", err)
	}
}

func coverageIdentityFixture(t *testing.T) string {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("scripts de cobertura exigem ambiente POSIX")
	}

	for _, tool := range []string{"sh", "bash"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("shell indisponível: %s", tool)
		}
	}

	if _, err := exec.LookPath("sha256sum"); err != nil {
		if _, err := exec.LookPath("shasum"); err != nil {
			t.Skip("utilitário SHA-256 indisponível")
		}
	}

	root := t.TempDir()
	for _, dir := range []string{"cmd", "internal", "schemas", "tests", "testdata", "scripts"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{"coverage-identity.sh", "test-unit.sh", "test-integration.sh"} {
		raw, err := os.ReadFile(filepath.Join("../../../scripts", name))
		if err != nil {
			t.Fatal(err)
		}

		writeSourceFixture(t, root, "scripts/"+name, string(raw))
	}

	writeSourceFixture(t, root, "main.go", "package main\nfunc main() { println(1) }\n")
	writeSourceFixture(t, root, "go.mod", "module dex\n")
	writeSourceFixture(t, root, "go.sum", "")
	writeSourceFixture(t, root, "VERSION", "0.0.1\n")
	writeSourceFixture(t, root, ".mise.toml", "[tools]\n")

	return root
}

func coverageIdentity(t *testing.T, root string) string {
	t.Helper()

	cmd := exec.Command("bash", "scripts/coverage-identity.sh")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()

	digest := strings.TrimSpace(string(out))
	if err != nil || !regexp.MustCompile("^[0-9a-f]{64}$").MatchString(digest) {
		t.Fatalf("invalid source identity: %v / %s", err, out)
	}

	return digest
}

func installFailingGo(t *testing.T, root string) {
	t.Helper()
	writeSourceFixture(t, root, "bin/go", "#!/bin/sh\nprintf called > go-called\nexit 17\n")

	if err := os.Chmod(filepath.Join(root, "bin/go"), 0700); err != nil {
		t.Fatal(err)
	}

	// A verificação do script não depende da instalação do renderer externo.
	writeSourceFixture(t, root, "bin/gotestsum", "#!/bin/sh\nexec go \"$@\"\n")

	if err := os.Chmod(filepath.Join(root, "bin/gotestsum"), 0700); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func assertStaleIntegrationArtifacts(t *testing.T, root string, expectGo bool) {
	t.Helper()

	_, called := os.Stat(filepath.Join(root, "go-called"))
	if (called == nil) != expectGo {
		t.Fatalf("unexpected Go invocation: %v", called)
	}

	for _, path := range []string{"coverage.out", "coverage.xml", "tests.html"} {
		if _, err := os.Stat(filepath.Join(root, "reports/test", path)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("stale consolidated artifact survived: %s / %v", path, err)
		}
	}
}
