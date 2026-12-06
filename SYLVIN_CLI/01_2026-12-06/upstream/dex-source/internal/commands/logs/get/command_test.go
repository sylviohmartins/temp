package get

import (
	"bytes"
	"strings"
	"testing"

	"dex/internal/commands/kit"
)

func TestNewExamples(t *testing.T) {
	// Cenário: Mantém os exemplos de coleta remota, compactação e prévia offline

	want := strings.Join([]string{
		"dex logs get --project app --server 192.0.2.10 --last 1h --output ./coletas",
		"dex logs get --project app --env development --last 7d --search ERROR --output ./coletas",
		"dex logs get --project app --env development --last 1d --mode files --output ./coletas",
		"dex logs get --project app --env development --last 1h --archive zip --output ./coletas",
		"dex logs get --project app --env development --last 1h --dry-run --no-input",
	}, "\n")
	if got := New().Example; got != want {
		t.Fatalf("exemplos da coleta divergentes:\n%s", got)
	}
}

func TestNewHelpContract(t *testing.T) {
	// Cenário: Agrupa as opções da coleta e apresenta os valores aceitos na ajuda
	// Dado o comando logs get
	// Quando sua ajuda for renderizada
	// Então cada filtro e opção de saída deve apresentar o rótulo no grupo correto

	t.Setenv("NO_COLOR", "1")
	t.Setenv("CI", "true")

	var output bytes.Buffer
	if err := kit.RenderHelpTo(&output, New()); err != nil {
		t.Fatal(err)
	}

	groups := getHelpFlagGroups(output.String())

	for _, group := range []struct {
		name   string
		labels []string
	}{
		{"FILTROS", []string{
			"--last <duration>", "--since <datetime>", "--until <datetime>",
			"--category <fonte>", "--name <regex>", "--search <text>",
			"--level <nível>", "--mode <modo>", "--depth <número>",
			"--max-files <número>", "--max-file-size <tamanho>", "--max-size <tamanho>",
		}},
		{"SAÍDA", []string{
			"--output <caminho>", "--to <valor>", "--format <valor>", "--archive <raw|zip>",
		}},
		{"OPÇÕES", []string{"--dry-run", "--allow-insecure"}},
	} {
		for _, label := range group.labels {
			found := getHelpContainsFlag(groups[group.name], label)

			if !found {
				t.Errorf("rótulo %q ausente do grupo %s:\n%s", label, group.name, output.String())
			}
		}
	}
}

func getHelpFlagGroups(help string) map[string][]string {
	groups := make(map[string][]string)
	section := ""

	for _, line := range strings.Split(help, "\n") {
		line = strings.TrimSpace(line)
		switch line {
		case "FILTROS", "SAÍDA", "OPÇÕES":
			section = line
		case "EXEMPLOS", "SELEÇÃO", "USO":
			section = ""
		default:
			if section != "" && strings.HasPrefix(line, "--") {
				groups[section] = append(groups[section], line)
			}
		}
	}

	return groups
}

func getHelpContainsFlag(lines []string, label string) bool {
	found := false

	for _, line := range lines {
		if strings.HasPrefix(line, label+" ") {
			found = true
			break
		}
	}

	return found
}
