package reporting

import (
	"bytes"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThemeFuncsEmbedTrustedAssets(t *testing.T) {
	// Cenário: Compartilha tema e controle visual em HTML offline sem desativar o escaping de dados

	tmpl, err := template.New("theme").Funcs(ThemeFuncs()).Parse("<style>{{themeCSS}}</style><script>{{themeScript}}</script>{{themeButton}}<p>{{.}}</p>")
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := tmpl.Execute(&out, "<script>example</script>"); err != nil {
		t.Fatal(err)
	}

	html := out.String()
	for _, expected := range []string{"--accent:#087454", "prefers-color-scheme:dark", "dex-report-theme", "dex-testreport-theme", "id=\"theme-toggle\"", "&lt;script&gt;example&lt;/script&gt;"} {
		if !strings.Contains(html, expected) {
			t.Errorf("missing theme content: %s", expected)
		}
	}

	if strings.Contains(html, "ZgotmplZ") || strings.Contains(html, "<p><script>") {
		t.Fatal("invalid or unsafe theme rendering")
	}
}

func TestNavigationLinksOnlyAvailableReports(t *testing.T) {
	// Cenário: Mantém a ordem dos relatórios e não cria links para artefatos ausentes.
	root := t.TempDir()
	for _, name := range []string{"tests.html", "coverage.html", "mutation.html"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("<!doctype html>"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	for _, active := range []string{"tests", "coverage", "mutation"} {
		html, err := Navigation(filepath.Join(root, active+".html"), active)
		if err != nil {
			t.Fatal(err)
		}

		assertAvailableReportNavigation(t, active, string(html))
	}

	if err := os.Truncate(filepath.Join(root, "coverage.html"), 0); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(filepath.Join(root, "mutation.html")); err != nil {
		t.Fatal(err)
	}

	html, err := Navigation(filepath.Join(root, "tests.html"), "tests")
	if err != nil || strings.Contains(string(html), "href=") {
		t.Fatalf("link indisponível: %s / %v", html, err)
	}
}

func TestNavigationUsesRelativePathsForPartialMutation(t *testing.T) {
	// Cenário: A navegação parcial aponta para os relatórios da pasta principal.
	root := t.TempDir()
	for _, name := range []string{"tests.html", "coverage.html"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("report"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	full, err := Navigation(filepath.Join(root, "mutation", "mutation.html"), "mutation")
	if err != nil || !strings.Contains(string(full), `href="../tests.html"`) || !strings.Contains(string(full), `href="../coverage.html"`) {
		t.Fatalf("navegação do relatório completo arquivado: %s / %v", full, err)
	}

	for _, scope := range []string{"path", "changed"} {
		output := filepath.Join(root, "mutation", scope, "mutation.html")

		html, err := Navigation(output, "mutation")
		if err != nil || !strings.Contains(string(html), `href="../../tests.html"`) || !strings.Contains(string(html), `href="../../coverage.html"`) || !strings.Contains(string(html), `aria-current="page">Testes de mutação`) {
			t.Fatalf("navegação parcial divergente: %s / %v", html, err)
		}
	}
}

func TestNavigationRejectsInvalidEmbeddedTemplate(t *testing.T) {
	// Cenário: Propaga falhas do template de navegação em vez de publicar HTML parcial.
	original := reportNav

	t.Cleanup(func() { reportNav = original })

	reportNav = "{{"

	if html, err := Navigation(filepath.Join(t.TempDir(), "tests.html"), "tests"); err == nil || html != "" {
		t.Fatalf("template inválido: %s / %v", html, err)
	}

	reportNav = "{{.UnknownField}}"

	if html, err := Navigation(filepath.Join(t.TempDir(), "tests.html"), "tests"); err == nil || html != "" {
		t.Fatalf("execução inválida: %s / %v", html, err)
	}
}

func assertAvailableReportNavigation(t *testing.T, active, s string) {
	t.Helper()

	if strings.Count(s, `aria-current="page"`) != 1 || strings.Contains(s, `href="`+active+`.html"`) || strings.Count(s, "href=") != 2 {
		t.Fatalf("navegação divergente para %s: %s", active, s)
	}

	if strings.Index(s, "Execução dos testes") >= strings.Index(s, "Cobertura de código") || strings.Index(s, "Cobertura de código") >= strings.Index(s, "Testes de mutação") {
		t.Fatalf("ordem divergente: %s", s)
	}
}
