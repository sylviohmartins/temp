package mutationreport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleProfile = `{
  "go_module":"dex",
  "test_efficacy":50,
  "mutations_coverage":66.66666666666666,
  "mutants_total":3,
  "mutants_killed":1,
  "mutants_lived":1,
  "mutants_not_viable":1,
  "mutants_not_covered":1,
  "elapsed_time":1.25,
  "mutator_statistics":{"conditionals_negation":6},
  "files":[{"file_name":"./internal/commands/logs/get/run.go","mutations":[
    {"type":"CONDITIONALS_NEGATION","status":"KILLED","line":10,"column":2},
    {"type":"CONDITIONALS_NEGATION","status":"LIVED","line":9,"column":2},
    {"type":"CONDITIONALS_NEGATION","status":"NOT COVERED","line":8,"column":3},
    {"type":"CONDITIONALS_NEGATION","status":"TIMED OUT","line":7,"column":4},
    {"type":"CONDITIONALS_NEGATION","status":"NOT VIABLE","line":6,"column":2},
    {"type":"CONDITIONALS_NEGATION","status":"SKIPPED","line":5,"column":1}
  ]}]
}`

func TestReadProfile(t *testing.T) {
	// Cenário: Preserva os resultados originais e normaliza o caminho relativo
	path := filepath.Join(t.TempDir(), "gremlins.json")
	if err := os.WriteFile(path, []byte(sampleProfile), 0600); err != nil {
		t.Fatal(err)
	}

	profile, err := readProfile(path)
	if err != nil {
		t.Fatal(err)
	}

	if profile.Module != "dex" || profile.ElapsedTime != 1.25 ||
		profile.MutantsTotal != 3 || *profile.TestEfficacy != 50 ||
		len(profile.Files) != 1 || profile.Files[0].Path != "internal/commands/logs/get/run.go" ||
		len(profile.Files[0].Mutations) != 6 || profile.MutatorStatistics["conditionals_negation"] != 6 {
		t.Fatalf("perfil divergente: %+v", profile)
	}

	if _, err := readProfile(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("arquivo ausente deve falhar")
	}
}

func TestParseProfileRejectsInvalidInput(t *testing.T) {
	// Cenário: Recusa resultados inválidos sem consultar o código-fonte
	for _, tc := range []struct {
		name, input, want string
	}{
		// Cenário: Recusa JSON malformado
		{"malformed", "{", "ler JSON"},
		// Cenário: Recusa dados adicionais após o JSON
		{"trailing", sampleProfile + " {}", "dados adicionais"},
		// Cenário: Recusa módulo ausente
		{"missing module", strings.Replace(sampleProfile, `"dex"`, `""`, 1), "módulo"},
		// Cenário: Recusa lista de arquivos ausente
		{"missing files", `{"go_module":"dex"}`, "lista de arquivos"},
		// Cenário: Recusa percentual ausente
		{"missing rate", strings.Replace(sampleProfile, `"test_efficacy":50,`, "", 1), "percentual"},
		// Cenário: Recusa percentual negativo
		{"negative rate", strings.Replace(sampleProfile, `"test_efficacy":50`, `"test_efficacy":-1`, 1), "percentual"},
		// Cenário: Recusa percentual acima de cem
		{"excessive rate", strings.Replace(sampleProfile, `"test_efficacy":50`, `"test_efficacy":101`, 1), "percentual"},
		// Cenário: Recusa duração negativa
		{"negative duration", strings.Replace(sampleProfile, `"elapsed_time":1.25`, `"elapsed_time":-1`, 1), "contador negativo"},
		// Cenário: Recusa contador negativo
		{"negative count", strings.Replace(sampleProfile, `"mutants_total":3`, `"mutants_total":-1`, 1), "contador negativo"},
		// Cenário: Recusa estatística negativa
		{"negative statistic", strings.Replace(sampleProfile, `"conditionals_negation":6`, `"conditionals_negation":-1`, 1), "estatística"},
		// Cenário: Recusa caminho fora da raiz
		{"traversal", strings.Replace(sampleProfile, "./internal/commands/logs/get/run.go", "../run.go", 1), "caminho"},
		// Cenário: Recusa caminho absoluto
		{"absolute", strings.Replace(sampleProfile, "./internal/commands/logs/get/run.go", "/tmp/run.go", 1), "caminho"},
		// Cenário: Recusa arquivo que não é fonte Go
		{"not go", strings.Replace(sampleProfile, "run.go", "run.txt", 1), "caminho"},
		// Cenário: Recusa status desconhecido
		{"unknown status", strings.Replace(sampleProfile, "KILLED", "RUNNABLE", 1), "status"},
		// Cenário: Recusa operador vazio
		{"empty operator", strings.Replace(sampleProfile, "CONDITIONALS_NEGATION", "", 1), "operador"},
		// Cenário: Recusa linha inválida
		{"invalid line", strings.Replace(sampleProfile, `"line":10`, `"line":0`, 1), "posição"},
		// Cenário: Recusa coluna inválida
		{"invalid column", strings.Replace(sampleProfile, `"column":2`, `"column":0`, 1), "posição"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseProfile(strings.NewReader(tc.input))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("esperava erro contendo %q, obtido %v", tc.want, err)
			}
		})
	}
}

func TestParseProfileAcceptsNewOperator(t *testing.T) {
	// Cenário: Preserva operadores desconhecidos e ignora campos adicionais
	input := strings.Replace(sampleProfile, "CONDITIONALS_NEGATION", "FUTURE_OPERATOR", 1)
	input = strings.Replace(input, `"go_module":"dex",`, `"go_module":"dex","future":true,`, 1)

	profile, err := parseProfile(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}

	if profile.Files[0].Mutations[0].Operator != "FUTURE_OPERATOR" {
		t.Fatal("operador original não preservado")
	}
}

func TestParseProfileRejectsMissingMutations(t *testing.T) {
	// Cenário: Diferencia lista de mutantes ausente de lista explicitamente vazia
	input := `{"go_module":"dex","test_efficacy":0,"mutations_coverage":0,"files":[{"file_name":"main.go"}]}`
	if _, err := parseProfile(strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), "lista de mutantes") {
		t.Fatalf("esperava erro de lista ausente: %v", err)
	}
}
