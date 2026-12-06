package v5

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	schemas "dex/schemas/v5"
)

func TestLoadRejectsInvalidDocuments(t *testing.T) {
	// Cenário: Recusa manifestos e fragmentos inválidos sem disponibilizar inventário parcial

	for _, tc := range []struct {
		name, stage, code, location, cause string
		prepare                            func(*testing.T, string)
	}{
		// Cenário: Recusa manifesto com versão não suportada
		{"unsupported-version", "schema", "manifest", "index.yaml", "version", func(t *testing.T, dir string) {
			replaceFixtureText(t, dir, "index.yaml", "version: 5", "version: 4")
		}},
		// Cenário: Recusa manifesto que inclui a si mesmo
		{"self-include", "parse", "include_duplicate", "index.yaml", "fragmento duplicado", func(t *testing.T, dir string) {
			replaceFixtureText(t, dir, "index.yaml", "includes:\n", "includes:\n  - index.yaml\n")
		}},
		// Cenário: Recusa fragmento declarado mais de uma vez
		{"duplicate-include", "schema", "manifest", "index.yaml", "includes", func(t *testing.T, dir string) {
			replaceFixtureText(t, dir, "index.yaml", "includes:\n", "includes:\n  - projects.yaml\n")
		}},
		// Cenário: Recusa fragmento com coleção desconhecida
		{"unknown-collection", "schema", "document", "projects.yaml", "coleção", func(t *testing.T, dir string) {
			write(t, filepath.Join(dir, "projects.yaml"), "unknown: []\n")
		}},
		// Cenário: Recusa manifesto aninhado usado como fragmento
		{"nested-manifest", "parse", "document", "nested/index.yaml", "documento não suportado", func(t *testing.T, dir string) {
			nested := filepath.Join(dir, "nested")
			if err := os.Mkdir(nested, 0700); err != nil {
				t.Fatal(err)
			}

			write(t, filepath.Join(nested, "index.yaml"), "version: 5\norganization: {id: nested, label: Nested}\nincludes: []\n")
			replaceFixtureText(t, dir, "index.yaml", "includes:\n", "includes:\n  - nested/index.yaml\n")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "gitlab-render-health")
			tc.prepare(t, dir)
			assertLoadFailure(t, dir, tc.stage, tc.code, tc.location, tc.cause)
		})
	}
}

func TestLoadFileBoundaries(t *testing.T) {
	// Cenário: Restringe leitura aos arquivos regulares e ao limite de tamanho

	for _, tc := range []struct {
		name, cause string
		prepare     func(*testing.T, string)
	}{
		// Cenário: Recusa fragmento ausente preservando causa de I/O
		{"missing", "", func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, "projects.yaml")); err != nil {
				t.Fatal(err)
			}
		}},
		// Cenário: Recusa diretório usado no lugar de fragmento
		{"directory", "arquivo regular", replaceProjectFragmentWithDirectory},
		// Cenário: Recusa fragmento maior que um MiB
		{"oversize", "tamanho permitido", func(t *testing.T, dir string) {
			write(t, filepath.Join(dir, "projects.yaml"), strings.Repeat(" ", (1<<20)+1))
		}},
		// Cenário: Aceita fragmento válido com exatamente um MiB
		{"size-limit", "", func(t *testing.T, dir string) {
			p := filepath.Join(dir, "projects.yaml")

			raw, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}

			write(t, p, string(raw)+"#"+strings.Repeat("x", (1<<20)-len(raw)-1))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "gitlab-render-health")
			tc.prepare(t, dir)

			if tc.name == "size-limit" {
				assertLoadedPortalProject(t, dir, "fragmento no limite não preservou o projeto")

				return
			}

			err := requireLoadFailure(t, dir, "parse", "include", "projects.yaml", tc.cause)
			if tc.name == "missing" && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("causa de I/O não preservada: %v", err)
			}
		})
	}
}

func TestLoadRootRestrictions(t *testing.T) {
	// Cenário: Exige raiz de inventário real e rejeita links simbólicos

	t.Run("file-root", func(t *testing.T) {
		// Cenário: Recusa arquivo regular como raiz do inventário
		root := filepath.Join(t.TempDir(), "inventory")
		write(t, root, "version: 5\n")
		assertLoadFailure(t, root, "parse", "manifest", "index.yaml", "diretório de inventário inválido")
	})
	t.Run("symlink-root", func(t *testing.T) {
		// Cenário: Recusa link simbólico como raiz do inventário
		dir := fixtureCopy(t, "gitlab-render-health")

		root := filepath.Join(t.TempDir(), "inventory")
		if err := os.Symlink(dir, root); err != nil {
			t.Fatal(err)
		}

		assertLoadFailure(t, root, "parse", "manifest", "index.yaml", "diretório de inventário inválido")
	})
}

func TestLoadKeepsOpenedInventoryRoot(t *testing.T) {
	// Cenário: Preserva a identidade da raiz entre a leitura do manifesto e dos fragmentos
	dir := fixtureCopy(t, "gitlab-render-health")

	root, err := openInventoryRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()

	raw, err := safeRead(root, "index.yaml")
	if err != nil {
		t.Fatal(err)
	}

	_, normalized, err := schemas.Parse("index.yaml", raw)
	if err != nil {
		t.Fatal(err)
	}

	// Substitui o nome do diretório depois de abrir a raiz, sem alterar
	// o diretório original nem depender de temporização concorrente.
	moved := filepath.Join(t.TempDir(), "original")
	if err := os.Rename(dir, moved); err != nil {
		t.Skipf("plataforma não permite mover raiz aberta: %v", err)
	}

	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(dir, "index.yaml"), string(raw))
	write(t, filepath.Join(dir, "projects.yaml"), "projects: []\n")

	inv, err := loadDocuments(root, normalized)
	if err != nil || inv == nil || len(inv.Projects) != 1 || inv.Projects[0].ID != "portal" {
		t.Fatalf("a raiz aberta deve continuar fornecendo o inventário original: %v / %v", inv, err)
	}

	assertLoadFailure(t, dir, "parse", "include", "environments.yaml", "")
}

func TestLoadRejectsManifestFileBoundaries(t *testing.T) {
	// Cenário: Aplica as mesmas restrições de leitura ao manifesto e aos fragmentos

	for _, tc := range []struct {
		name, cause string
		prepare     func(*testing.T, string)
	}{
		// Cenário: Preserva causa de manifesto ausente
		{"missing", "", func(_ *testing.T, _ string) {}},
		// Cenário: Recusa manifesto maior que um MiB
		{"oversized", "tamanho permitido", func(t *testing.T, dir string) {
			write(t, filepath.Join(dir, "index.yaml"), strings.Repeat(" ", maxDocumentBytes+1))
		}},
		// Cenário: Recusa manifesto que aponta para outro arquivo da própria raiz
		{"internal-symlink", "include não pode ser symlink", func(t *testing.T, dir string) {
			write(t, filepath.Join(dir, "real.yaml"), "version: 5\norganization: {id: exemplo, label: Exemplo}\nincludes: []\n")

			if err := os.Symlink("real.yaml", filepath.Join(dir, "index.yaml")); err != nil {
				t.Skipf("symlink não suportado: %v", err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tc.prepare(t, dir)

			err := requireLoadFailure(t, dir, "parse", "manifest", "index.yaml", tc.cause)
			if tc.name == "missing" && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("causa de I/O não preservada: %v", err)
			}
		})
	}
}

func TestLoadNestedFragments(t *testing.T) {
	// Cenário: Permite subdiretórios reais e impede desvios na resolução de caminhos

	for _, tc := range []struct {
		name, include, cause string
		prepare              func(*testing.T, string)
	}{
		// Cenário: Carrega fragmento de subdiretório dentro da raiz
		{"nested", "fragments/projects.yaml", "", func(t *testing.T, dir string) {
			if err := os.Mkdir(filepath.Join(dir, "fragments"), 0700); err != nil {
				t.Fatal(err)
			}

			if err := os.Rename(filepath.Join(dir, "projects.yaml"), filepath.Join(dir, "fragments", "projects.yaml")); err != nil {
				t.Fatal(err)
			}
		}},
		// Cenário: Recusa arquivo usado como diretório intermediário
		{"file-parent", "fragments/projects.yaml", "diretório do include inválido", func(t *testing.T, dir string) {
			write(t, filepath.Join(dir, "fragments"), "not a directory")
		}},
		// Cenário: Recusa diretório intermediário que aponta para fora da raiz
		{"symlink-parent", "fragments/projects.yaml", "include não pode ser symlink", func(t *testing.T, dir string) {
			outside := t.TempDir()
			write(t, filepath.Join(outside, "projects.yaml"), "projects: []\n")

			if err := os.Symlink(outside, filepath.Join(dir, "fragments")); err != nil {
				t.Fatal(err)
			}
		}},
		// Cenário: Recusa caminho não normalizado mesmo quando aponta para arquivo interno
		{"noncanonical", "fragments/../projects.yaml", "include inseguro", func(t *testing.T, dir string) {
			if err := os.Mkdir(filepath.Join(dir, "fragments"), 0700); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "gitlab-render-health")
			tc.prepare(t, dir)
			replaceFixtureText(t, dir, "index.yaml", "  - projects.yaml\n", "  - "+tc.include+"\n")

			if tc.cause != "" {
				assertLoadFailure(t, dir, "parse", "include", tc.include, tc.cause)
				return
			}

			assertLoadedPortalProject(t, dir, "fragmento aninhado não preservou o projeto")
		})
	}
}

func TestLoadRejectsUnrepresentableIntegers(t *testing.T) {
	// Cenário: Recusa inteiros fora da capacidade do modelo durante validação estrutural

	const overflow = "9223372036854775808"

	for _, tc := range []struct {
		name, file string
		prepare    func(*testing.T, string)
	}{
		// Cenário: Recusa limite de transferência fora de int64 no projeto
		{"project", "projects.yaml", func(t *testing.T, dir string) {
			replaceFixtureText(t, dir, "projects.yaml", "    tags: [web]\n", "    tags: [web]\n    defaults: {transfer: {max_batch_bytes: "+overflow+"}}\n")
		}},
		// Cenário: Recusa timeout fora de int64 no ambiente
		{"environment", "environments.yaml", func(t *testing.T, dir string) {
			replaceFixtureText(t, dir, "environments.yaml", "    tier: production\n", "    tier: production\n    defaults: {health: {timeout_ms: "+overflow+"}}\n")
		}},
		// Cenário: Recusa timeout fora de int64 no contexto
		{"context", "contexts.yaml", func(t *testing.T, dir string) {
			replaceFixtureText(t, dir, "contexts.yaml", "    environment_ref: production\n", "    environment_ref: production\n    defaults: {health: {timeout_ms: "+overflow+"}}\n")
		}},
		// Cenário: Recusa timeout de health fora de int64
		{"health", "health.yaml", func(t *testing.T, dir string) {
			replaceFixtureText(t, dir, "health.yaml", "timeout_ms: 5000", "timeout_ms: "+overflow)
		}},
		// Cenário: Recusa versão de preset fora da capacidade do modelo
		{"preset", "presets.yaml", func(t *testing.T, dir string) {
			includeFile(t, dir, "presets.yaml", "presets:\n  - id: standard\n    kind: logs\n    version: "+overflow+"\n    params: {format: generic}\n")
		}},
		// Cenário: Recusa teto de política fora de int64
		{"policy", "policies.yaml", func(t *testing.T, dir string) {
			includeFile(t, dir, "policies.yaml", "policies:\n  - id: limit\n    kind: transfer\n    scope: {kind: organization}\n    rules: {max_batch_bytes: "+overflow+"}\n")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixtureCopy(t, "gitlab-render-health")
			tc.prepare(t, dir)
			assertLoadFailure(t, dir, "schema", "document", tc.file, "maximum")
		})
	}

	t.Run("manifest", func(t *testing.T) {
		// Cenário: Recusa limite de transferência fora de int64 no manifesto
		dir := fixtureCopy(t, "gitlab-render-health")
		replaceFixtureText(t, dir, "index.yaml", "includes:\n", "defaults: {transfer: {max_batch_bytes: "+overflow+"}}\nincludes:\n")
		assertLoadFailure(t, dir, "schema", "manifest", "index.yaml", "maximum")
	})
	t.Run("transfer", func(t *testing.T) {
		// Cenário: Recusa limite de lote fora de int64 no vínculo
		dir := transferValidationFixture(t)
		replaceFixtureText(t, dir, "transfers.yaml", "    actions: [copy]\n", "    actions: [copy]\n    settings: {max_batch_bytes: "+overflow+"}\n")
		assertLoadFailure(t, dir, "schema", "document", "transfers.yaml", "maximum")
	})
}

func TestLoadPreservesManifestIntegerLimits(t *testing.T) {
	// Cenário: Preserva os limites numéricos do manifesto na configuração efetiva
	const maximum = 9223372036854775807

	dir := fixtureCopy(t, "gitlab-render-health")
	replaceFixtureText(t, dir, "index.yaml", "includes:\n", "defaults: {transfer: {max_batch_bytes: 9223372036854775807}, health: {timeout_ms: 9223372036854775807}}\nincludes:\n")
	replaceFixtureText(t, dir, "health.yaml", "      timeout_ms: 5000\n", "")

	inv, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	transfer := inv.Manifest.Defaults.Transfer.MaxBatchBytes

	timeout := inv.Manifest.Defaults.Health.TimeoutMs
	if transfer == nil || *transfer != maximum || timeout == nil || *timeout != maximum {
		t.Fatalf("limites numéricos do manifesto não preservados: %+v", inv.Manifest.Defaults)
	}

	if got, ok := inv.TransferPolicies["exemplo/portal/production"]; !ok || got.MaxBatchBytes != maximum {
		t.Fatalf("limite efetivo de transferência inesperado: %+v", got)
	}

	if got, ok := inv.HealthPolicies["portal-public"]; !ok || got.TimeoutMs != maximum {
		t.Fatalf("timeout efetivo inesperado: %+v", got)
	}
}

func TestLoadDocumentsRejectsIncompatibleManifest(t *testing.T) {
	// Cenário: Não disponibiliza inventário quando o manifesto normalizado não pode ser convertido

	for _, tc := range []struct {
		name, data string
	}{
		// Cenário: Recusa manifesto com tipo incompatível com o modelo Go
		{"incompatible-type", `{"version":5,"organization":{"id":"sample","label":"Sample"},"includes":[],"defaults":{"transfer":{"max_batch_bytes":"invalid"}}}`},
		// Cenário: Recusa manifesto com JSON incompleto
		{"malformed-json", `{"version":5,`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, err := openInventoryRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}

			defer func() {
				if err := root.Close(); err != nil {
					t.Error(err)
				}
			}()

			inv, err := loadDocuments(root, []byte(tc.data))

			assertManifestConversionFailure(t, inv, err)
			assertManifestConversionCause(t, err, tc.name)
		})
	}
}

func TestCollectionRejectsPartialDecode(t *testing.T) {
	// Cenário: Preserva a coleção existente quando um novo fragmento não pode ser convertido
	inv := Inventory{Projects: []Project{{ID: "existing", Label: "Existing"}}}
	data := []byte(`{"projects":[{"id":"valid","label":"Valid"},{"id":123,"label":"Invalid"}]}`)

	err := inv.addDocument("projects.schema.json", data)

	var detail *json.UnmarshalTypeError
	if !errors.As(err, &detail) || detail.Value != "number" ||
		(detail.Field != "id" && !strings.HasSuffix(detail.Field, ".id")) {
		t.Fatalf("esperado erro de conversão do identificador: %v", err)
	}

	if len(inv.Projects) != 1 || inv.Projects[0].ID != "existing" || inv.Projects[0].Label != "Existing" {
		t.Fatalf("fragmento inválido alterou a coleção existente: %+v", inv.Projects)
	}
}

func TestCatalogRejectsInvalidOrganization(t *testing.T) {
	// Cenário: Não retorna catálogo parcial quando uma organização não pode ser carregada
	valid := fixtureCopy(t, "org-alfa")
	missing := filepath.Join(t.TempDir(), "missing")
	catalog, err := ValidateCatalog(valid, missing)

	var detail *ValidationError
	if catalog != nil || !errors.Is(err, os.ErrNotExist) || !errors.As(err, &detail) ||
		detail.Stage != "parse" || detail.Code != "manifest" || detail.Location != "index.yaml" {
		t.Fatalf("esperado erro original e nenhum catálogo parcial: %v", err)
	}
}

func TestLoadCombinesCollectionFragments(t *testing.T) {
	// Cenário: Preserva todas as declarações de uma coleção dividida em fragmentos
	dir := fixtureCopy(t, "gitlab-render-health")
	includeFile(t, dir, "additional-projects.yaml", "projects:\n  - id: billing\n    label: Billing\n")

	inv, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(inv.Projects) != 2 || inv.Projects[0].ID != "portal" || inv.Projects[1].ID != "billing" ||
		len(inv.Deployments) != 1 || inv.Deployments[0].ContextRef != "exemplo/portal/production" {
		t.Fatal("coleções ou referências não preservadas")
	}
}

func TestLoadMissingWorkingDirectory(t *testing.T) {
	// Cenário: Preserva erro de I/O ao resolver raiz relativa sem diretório de trabalho
	if runtime.GOOS != "linux" {
		t.Skip("remoção do diretório de trabalho depende da plataforma")
	}

	dir := filepath.Join(t.TempDir(), "working")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)

	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}

	err := requireLoadFailure(t, ".", "parse", "manifest", "index.yaml", "")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("causa do diretório ausente não preservada: %v", err)
	}
}

func replaceProjectFragmentWithDirectory(t *testing.T, dir string) {
	t.Helper()

	p := filepath.Join(dir, "projects.yaml")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
}

func assertLoadedPortalProject(t *testing.T, dir, message string) {
	t.Helper()

	inv, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(inv.Projects) != 1 || inv.Projects[0].ID != "portal" {
		t.Fatal(message)
	}
}

func assertManifestConversionFailure(t *testing.T, inv *Inventory, err error) {
	t.Helper()

	var finding *ValidationError
	if inv != nil || !errors.As(err, &finding) || finding.Stage != "parse" ||
		finding.Code != "manifest" || finding.Location != "index.yaml" ||
		finding.Err == nil || finding.Cause != finding.Err.Error() {
		t.Fatalf("manifest conversion must fail without partial inventory: %v / %v", inv, err)
	}
}

func assertManifestConversionCause(t *testing.T, err error, name string) {
	t.Helper()

	if name == "incompatible-type" {
		var cause *json.UnmarshalTypeError
		if !errors.As(err, &cause) || !strings.HasSuffix(cause.Field, "max_batch_bytes") {
			t.Fatalf("original conversion error lost: %v", err)
		}
	} else {
		var cause *json.SyntaxError
		if !errors.As(err, &cause) {
			t.Fatalf("original syntax error lost: %v", err)
		}
	}
}

func assertLoadFailure(t *testing.T, dir, stage, code, location, cause string) {
	t.Helper()

	requireLoadFailure(t, dir, stage, code, location, cause) //nolint:errcheck // A função já verifica a falha esperada; a causa só interessa aos cenários com asserções adicionais.
}

func requireLoadFailure(t *testing.T, dir, stage, code, location, cause string) error {
	t.Helper()

	inv, err := Load(dir)

	var detail *ValidationError
	if inv != nil || !errors.As(err, &detail) || detail.Stage != stage ||
		detail.Code != code || detail.Location != location || detail.Cause == "" ||
		!strings.Contains(detail.Cause, cause) {
		t.Fatalf("esperado %s/%s em %s (%s), sem inventário parcial: %v", stage, code, location, cause, err)
	}

	return err
}
