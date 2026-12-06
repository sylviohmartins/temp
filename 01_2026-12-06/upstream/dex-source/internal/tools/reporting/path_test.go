package reporting

import "testing"

func TestPortableSourcePath(t *testing.T) {
	// Cenário: Aplica regras de caminhos de fonte portáveis independentemente do sistema operacional

	for _, tc := range []struct {
		name, path string
		want       bool
	}{
		// Cenário: Aceita fonte Go em subdiretório regular
		{"regular", "internal/app/run.go", true},
		// Cenário: Aceita nome Unicode sem caracteres reservados
		{"unicode", "área/ação.go", true},
		// Cenário: Aceita prefixo semelhante a dispositivo sem identidade reservada
		{"similar-device", "COM10/LPT0/concept.go", true},
		// Cenário: Recusa raiz em vez de arquivo ou subdiretório
		{"root", ".", false},
		// Cenário: Recusa caminho absoluto
		{"absolute", "/internal/run.go", false},
		// Cenário: Recusa travessia de diretório
		{"traversal", "internal/../run.go", false},
		// Cenário: Recusa componente vazio
		{"empty-component", "internal//run.go", false},
		// Cenário: Recusa caminho sem componentes
		{"empty", "", false},
		// Cenário: Recusa separador de caminho Windows
		{"backslash", "internal\\run.go", false},
		// Cenário: Recusa unidade ou fluxo alternativo Windows
		{"colon", "internal/run:extra.go", false},
		// Cenário: Recusa caracteres reservados em nomes de arquivos
		{"wildcard", "internal/run?.go", false},
		// Cenário: Recusa componente terminado em ponto
		{"trailing-dot", "internal./run.go", false},
		// Cenário: Recusa componente terminado em espaço
		{"trailing-space", "internal /run.go", false},
		// Cenário: Recusa caractere de controle em nome de fonte
		{"control", "internal/run\x1b.go", false},
		// Cenário: Recusa dispositivo reservado mesmo com extensão Go
		{"nul", "NUL.go", false},
		// Cenário: Recusa dispositivo reservado sem distinguir maiúsculas
		{"aux", "aux/run.go", false},
		// Cenário: Recusa porta serial reservada
		{"serial", "COM1.go", false},
		// Cenário: Recusa porta de impressão reservada com dígito sobrescrito
		{"printer", "lpt²/run.go", false},
		// Cenário: Recusa dispositivo com espaço antes da extensão
		{"device-space", "CON .go", false},
		// Cenário: Recusa dispositivo de entrada do console
		{"console", "CONIN$/run.go", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := PortableSourcePath(tc.path); got != tc.want {
				t.Fatalf("portable path %q: got %t, want %t", tc.path, got, tc.want)
			}
		})
	}
}
