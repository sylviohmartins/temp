package get

import (
	"strings"
	"testing"
)

func TestGetValidatesPeriodAndDestination(t *testing.T) {
	// Cenário: LOG-GET-007 — Recusa opções de período ou destino incompatíveis
	// Dado uma combinação inválida de período ou destino
	// Quando os parâmetros da coleta forem validados
	// Então deve retornar o diagnóstico correspondente

	tests := []struct {
		name    string
		change  func(*Options)
		message string
	}{
		// Cenário: Recusa períodos absoluto e relativo simultâneos
		{"conflicting relative and absolute periods", func(o *Options) { o.Since = "2026-11-19T00:00:00-03:00" }, "--last"},
		// Cenário: Recusa destinos local e remoto simultâneos
		{"simultaneous destinations", func(o *Options) { o.To = "server-dst" }, "mutuamente exclusivos"},
		// Cenário: Recusa expressão regular inválida no filtro
		{"invalid regex", func(o *Options) { o.Name = "[" }, "--name"},
		// Cenário: Recusa modo de coleta desconhecido
		{"invalid mode", func(o *Options) { o.Mode = "full" }, "--mode"},
		// Cenário: Recusa formato de compactação não suportado
		{"invalid archive", func(o *Options) { o.Archive = "tar" }, "--archive"},
		// Cenário: Impede busca de eventos no modo de arquivos completos
		{"search cannot filter whole file", func(o *Options) { o.Mode = "files"; o.Search = "ERROR" }, "--mode events"},
		// Cenário: Recusa limite inválido de quantidade de arquivos
		{"invalid file count limit", func(o *Options) { o.MaxFiles = 0 }, "--max-files"},
		// Cenário: Recusa tamanho máximo inválido por arquivo
		{"invalid file size limit", func(o *Options) { o.MaxFileSize = "0mb" }, "--max-file-size"},
		// Cenário: Recusa limite total inválido de coleta
		{"invalid cumulative limit", func(o *Options) { o.MaxSize = "infinito" }, "--max-size"},
		// Cenário: Recusa nível de log desconhecido
		{"unknown log level", func(o *Options) { o.Level = "critical" }, "--level"},
		// Cenário: Recusa categoria de logs desconhecida
		{"categoria desconhecida", func(o *Options) { o.Category = "database" }, "--category"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			o := validOptions()
			test.change(&o)

			err := o.validate()
			if err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatalf("esperava %q, recebido %v", test.message, err)
			}
		})
	}
}

func TestGetRejectsExcessLimitsBeforeInventory(t *testing.T) {
	// Cenário: LOG-GET-008 — Valida limites máximos antes do inventário
	// Dado um limite de coleta maior que o permitido
	// Quando a validação das opções for solicitada
	// Então deve rejeitar o limite sem resolver o inventário

	for _, tc := range []struct {
		name   string
		change func(*Options)
		want   string
	}{
		// Cenário: Recusa tamanho individual acima do limite permitido
		{"limite de arquivo acima de dez GiB", func(o *Options) { o.MaxFileSize = "11gb" }, "--max-file-size"},
		// Cenário: Recusa tamanho total acima do limite permitido
		{"limite de lote acima de cem GiB", func(o *Options) { o.MaxSize = "101gb" }, "--max-size"},
		// Cenário: Recusa profundidade negativa de busca
		{"profundidade negativa", func(o *Options) { o.Depth = -1 }, "--depth"},
		// Cenário: Recusa profundidade acima de três níveis
		{"depth above three", func(o *Options) { o.Depth = 4 }, "--depth"},
		// Cenário: Recusa quantidade de arquivos acima do limite
		{"mais de dois mil arquivos", func(o *Options) { o.MaxFiles = 2001 }, "--max-files"},
		// Cenário: Recusa destino remoto com caminho relativo
		{"destino remoto sem caminho absoluto", func(o *Options) {
			o.Output = "192.0.2.10:relative"
		}, "--output"},
		// Cenário: Recusa formato de saída não suportado
		{"invalid output format", func(o *Options) { o.Format = "html" }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			options := validOptions()
			tc.change(&options)

			err := options.validate()
			if err == nil || (tc.want != "" && !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("opção inválida deve ser recusada localmente: %v", err)
			}
		})
	}
}

func TestGetAllowsTemporaryOutput(t *testing.T) {
	// Cenário: Permite destino temporário na coleta autorizada
	o := validOptions()

	o.Output = ""
	if err := o.validate(); err != nil {
		t.Fatalf("destino temporário padrão foi rejeitado: %v", err)
	}
}

func TestGetPreviewNeedsNoOutput(t *testing.T) {
	// Cenário: Executa prévia sem exigir destino de saída
	o := validOptions()
	o.DryRun = true

	o.Output = ""
	if err := o.validate(); err != nil {
		t.Fatal(err)
	}
}

func TestGetFilesAcceptsNameAndCategoryFilters(t *testing.T) {
	// Cenário: Aplica filtros de nome e categoria à coleta de arquivos
	o := validOptions()
	o.Mode = "files"
	o.Name = "SystemOut.*\\.log$"
	o.Category = "jvm"

	o.Search = ""
	if err := o.validate(); err != nil {
		t.Fatal(err)
	}
}

func validOptions() Options {
	return Options{
		Format: "table", Mode: "events", Archive: "raw", Last: "1h", Output: "./coletas",
		Depth: 1, MaxFiles: 200, MaxFileSize: "512mb", MaxSize: "1gb",
	}
}
