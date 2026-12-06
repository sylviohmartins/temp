// Package testfixture creates valid, fully declarative v5 inventories for
// command-level tests. It is never imported by the shipping CLI.
package testfixture

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type Server struct {
	ID         string
	Host       string
	Port       int
	Transport  string
	Roots      []string
	Format     string
	AuthMethod string
	AuthRef    string
	KeyFile    string
	User       string
	Prefix     string
}

func Write(t *testing.T, org, project, environment string, servers ...Server) string {
	t.Helper()
	return WriteAt(t, t.TempDir(), org, project, environment, servers...)
}

// WriteAt makes one organization directory, with references validated by the
// same JSON Schemas and semantic loader as production. It does not derive v5
// by parsing a v1-v4 document.
func WriteAt(t *testing.T, directory, org, project, environment string, servers ...Server) string {
	t.Helper()
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	quote := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	array := func(items []string) string { b, _ := json.Marshal(items); return string(b) }
	tier := "nonproduction"
	if environment == "production" {
		tier = "production"
	}
	files := map[string]string{
		"index.yaml":        fmt.Sprintf("version: 5\norganization: {id: %s, label: %s}\nincludes: [projects.yaml, environments.yaml, contexts.yaml, resources.yaml, connections.yaml, logs.yaml]\n", quote(org), quote(org)),
		"projects.yaml":     fmt.Sprintf("projects:\n  - id: %s\n    label: %s\n", quote(project), quote(project)),
		"environments.yaml": fmt.Sprintf("environments:\n  - id: %s\n    label: %s\n    tier: %s\n", quote(environment), quote(environment), tier),
		"contexts.yaml":     fmt.Sprintf("contexts:\n  - project_ref: %s\n    environment_ref: %s\n", quote(project), quote(environment)),
		"resources.yaml":    "resources:\n",
		"connections.yaml":  "connections:\n",
		"logs.yaml": fmt.Sprintf("log_bindings:\n  - id: %s\n    context_ref: %s\n    actions: [list, get, search]\n    sources:\n",
			quote("logs-"+project+"-"+environment), quote(org+"/"+project+"/"+environment)),
	}
	for _, server := range servers {
		if server.ID == "" || server.Host == "" || len(server.Roots) == 0 {
			t.Fatal("fixture v5 exige id, host e raízes")
		}
		if server.Transport == "" {
			server.Transport = "sftp"
		}
		if server.Port == 0 {
			server.Port = 22
		}
		if server.Transport == "ftp" && server.Port == 22 {
			server.Port = 21
		}
		if server.Format == "" {
			server.Format = "generic"
		}
		if server.AuthMethod == "" {
			server.AuthMethod = "ssh-agent"
		}
		if server.User == "" {
			server.User = "leitor"
		}
		files["resources.yaml"] += fmt.Sprintf("  - id: %s\n    kind: host\n    spec:\n      hostname: %s\n", quote(server.ID), quote(server.Host))
		auth := fmt.Sprintf("{method: %s, user: %s", quote(server.AuthMethod), quote(server.User))
		if server.AuthRef != "" {
			auth += ", ref: " + quote(server.AuthRef)
		}
		if server.KeyFile != "" {
			auth += ", key_file: " + quote(server.KeyFile)
		}
		auth += "}"
		extra := ""
		if server.Transport == "ftp" {
			extra = "    allow_insecure: true\n"
		}
		files["connections.yaml"] += fmt.Sprintf("  - id: %s\n    target_ref: %s\n    transport: %s\n    endpoint: {host: %s, port: %d}\n    auth: %s\n%s",
			quote("conn-"+server.ID), quote("host/"+server.ID), quote(server.Transport), quote(server.Host), server.Port, auth, extra)
		files["logs.yaml"] += fmt.Sprintf("      - kind: filesystem\n        resource_ref: %s\n        connection_ref: %s\n        roots: %s\n",
			quote("host/"+server.ID), quote("conn-"+server.ID), array(server.Roots))
	}
	format := "generic"
	prefix := project
	for _, server := range servers {
		if server.Format == "was" {
			format = "was"
			if server.Prefix != "" {
				prefix = server.Prefix
			}
		}
	}
	if format == "was" {
		files["logs.yaml"] += fmt.Sprintf("    profile: {format: was, app_prefixes: [%s], jvm_regex: %s}\n", quote(prefix), quote("^Srv[[:alnum:]]+$"))
	} else {
		files["logs.yaml"] += "    profile: {format: generic}\n"
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(directory, "index.yaml")
}
