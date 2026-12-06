package reporting

import "testing"

func TestClassifyPackage(t *testing.T) {
	// Cenário: Classifica pacotes pela estrutura real do módulo

	cases := []struct {
		name string
		pkg  string
		want Responsibility
	}{
		// Cenário: Reconhece a entrada principal do módulo
		{"root", "example.org/commands/dex", Responsibility{"cli", "root", "entrypoint"}},
		// Cenário: Reconhece os comandos transversais da CLI
		{"command root", "example.org/commands/dex/internal/commands", Responsibility{"cli", "root", "command"}},
		// Cenário: Reconhece a raiz de um novo namespace
		{"future namespace", "example.org/commands/dex/internal/commands/host", Responsibility{"host", "root", "command"}},
		// Cenário: Reconhece um novo comando sem cadastro prévio
		{"future command", "example.org/commands/dex/internal/commands/host/inspect", Responsibility{"host", "inspect", "command"}},
		// Cenário: Preserva a capacidade de um serviço aninhado
		{"nested capability", "example.org/commands/dex/internal/commands/logs/get/service/remote", Responsibility{"logs", "get", "service/remote"}},
		// Cenário: Classifica a coleta compartilhada de logs
		{"shared command", "example.org/commands/dex/internal/commands/logs/shared/collect", Responsibility{"logs", "shared", "collect"}},
		// Cenário: Classifica utilitário compartilhado do core
		{"core", "example.org/commands/dex/internal/core/files", Responsibility{"core", "files", "shared utility"}},
		// Cenário: Classifica provedor de conexão remota
		{"provider", "example.org/commands/dex/internal/providers/sshfs", Responsibility{"providers", "sshfs", "provider"}},
		// Cenário: Distingue implementação do inventário e esquema
		{"inventory", "example.org/commands/dex/internal/shared/inventory/v5", Responsibility{"inventory", "v5", "inventory"}},
		// Cenário: Classifica esquema do inventário
		{"schema", "example.org/commands/dex/schemas/v5", Responsibility{"inventory", "v5", "schema"}},
		// Cenário: Classifica o gerador de execução
		{"testreport", "example.org/commands/dex/internal/tools/testreport", Responsibility{"tooling", "testreport", "reporting"}},
		// Cenário: Classifica o gerador de cobertura
		{"coverreport", "example.org/commands/dex/internal/tools/coverreport", Responsibility{"tooling", "coverreport", "reporting"}},
		// Cenário: Classifica o gerador de mutação e seu ponto de entrada
		{"mutationreport", "example.org/commands/dex/internal/tools/mutationreport", Responsibility{"tooling", "mutationreport", "reporting"}},
		// Cenário: Classifica o ponto de entrada do relatório de mutação
		{"mutation entrypoint", "example.org/commands/dex/cmd/mutationreport", Responsibility{"tooling", "mutationreport", "entrypoint"}},
		// Cenário: Classifica o gerador de qualidade de código
		{"lintreport", "example.org/commands/dex/internal/tools/lintreport", Responsibility{"tooling", "lintreport", "reporting"}},
		// Cenário: Classifica o ponto de entrada do relatório de lint
		{"lint entrypoint", "example.org/commands/dex/cmd/lintreport", Responsibility{"tooling", "lintreport", "entrypoint"}},
		// Cenário: Classifica os recursos comuns de relatórios
		{"reporting", "example.org/commands/dex/internal/tools/reporting", Responsibility{"tooling", "reporting", "reporting"}},
		// Cenário: Classifica a validação da organização dos testes
		{"testorder", "example.org/commands/dex/internal/tools/testorder", Responsibility{"tooling", "testorder", "validation"}},
		// Cenário: Distingue a entrada do gerador de cobertura
		{"tool entrypoint", "example.org/commands/dex/cmd/coverreport", Responsibility{"tooling", "coverreport", "entrypoint"}},
		// Cenário: Mantém ferramentas desconhecidas sem classificação
		{"unknown tool", "example.org/commands/dex/internal/tools/unknown", Responsibility{"other", "unclassified", "unknown"}},
		// Cenário: Não classifica pacotes de outro módulo
		{"external", "example.org/commands/dex-extra/internal/commands/logs", Responsibility{"other", "unclassified", "logs"}},
		// Cenário: Não infere responsabilidade por diretórios semelhantes
		{"unrelated", "example.org/commands/dex/example/commands/logs", Responsibility{"other", "unclassified", "logs"}},
		// Cenário: Não classifica caminhos com travessia de diretórios
		{"traversal", "example.org/commands/dex/internal/commands/../core/files", Responsibility{"other", "unclassified", "files"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClassifyPackage("example.org/commands/dex", tc.pkg); got != tc.want {
				t.Fatalf("classification of %q: got %+v, want %+v", tc.pkg, got, tc.want)
			}
		})
	}
}

func TestClassifyPackageWithoutModule(t *testing.T) {
	// Cenário: Mantém pacote sem classificação quando a origem do módulo é desconhecida

	want := Responsibility{"other", "unclassified", "get"}
	if got := ClassifyPackage("", "dex/internal/commands/logs/get"); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCapabilityLabel(t *testing.T) {
	// Cenário: Traduz capacidades conhecidas e preserva identificadores técnicos
	// Subteste: "service/remote" — Preserva capacidade técnica sem tradução cadastrada

	cases := []struct {
		name string
		want string
	}{
		// Cenário: Traduz ponto de entrada
		{"entrypoint", "entrada"},
		// Cenário: Traduz comando
		{"command", "comando"},
		// Cenário: Traduz utilitário compartilhado
		{"shared utility", "utilitário compartilhado"},
		// Cenário: Traduz provedor
		{"provider", "provedor"},
		// Cenário: Traduz esquema
		{"schema", "esquema"},
		// Cenário: Traduz inventário
		{"inventory", "inventário"},
		// Cenário: Traduz validação
		{"validation", "validação"},
		// Cenário: Traduz relatórios
		{"reporting", "relatórios"},
		// Cenário: Traduz estado sem classificação
		{"unclassified", "não classificado"},
		{"service/remote", "service/remote"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CapabilityLabel(tc.name); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
