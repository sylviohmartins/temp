package reporting

import (
	"bytes"
	_ "embed"
	"html/template"
	"os"
	"path/filepath"
)

//go:embed assets/theme.css
var themeCSS string

//go:embed assets/theme.js
var themeJS string

//go:embed assets/theme-button.html
var themeButton string

//go:embed assets/report-nav.html
var reportNav string

// ThemeFuncs exposes only trusted, embedded presentation assets. Source code
// and report data must continue through the normal html/template escaping.
func ThemeFuncs() template.FuncMap {
	return template.FuncMap{
		"themeCSS":    func() template.CSS { return template.CSS(themeCSS) },
		"themeScript": func() template.JS { return template.JS(themeJS) },
		"themeButton": func() template.HTML { return template.HTML(themeButton) },
	}
}

// Navigation renderiza somente relatórios disponíveis, com links relativos
// à posição do HTML principal ou do artefato de escopo.
func Navigation(output, active string) (template.HTML, error) {
	dir := filepath.Dir(output)

	base, prefix := dir, ""
	if active == "mutation" {
		if filepath.Base(dir) == "mutation" {
			base, prefix = filepath.Dir(dir), "../"
		} else if (filepath.Base(dir) == "changed" || filepath.Base(dir) == "path") && filepath.Base(filepath.Dir(dir)) == "mutation" {
			base, prefix = filepath.Dir(filepath.Dir(dir)), "../../"
		}
	}

	type item struct {
		Label  string
		Href   string
		Active bool
	}

	var items []item

	for _, entry := range []struct{ key, label string }{
		{"tests", "Execução dos testes"},
		{"coverage", "Cobertura de código"},
		{"mutation", "Testes de mutação"},
	} {
		if entry.key == active {
			items = append(items, item{Label: entry.label, Active: true})
			continue
		}

		name := filepath.Join(base, entry.key+".html")

		info, err := os.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			continue
		}

		items = append(items, item{Label: entry.label, Href: prefix + entry.key + ".html"})
	}

	tmpl, err := template.New("navigation").Parse(reportNav)
	if err != nil {
		return "", err
	}

	var buffer bytes.Buffer
	if err := tmpl.Execute(&buffer, items); err != nil {
		return "", err
	}

	return template.HTML(buffer.String()), nil
}
