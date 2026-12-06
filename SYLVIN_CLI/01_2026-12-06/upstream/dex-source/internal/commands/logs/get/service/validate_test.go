package service

import (
	"strings"
	"testing"

	"dex/internal/shared/inventory"
)

func TestValidateRequestRejectsInvalidCombinations(t *testing.T) {
	// Cenário: LOG-GET-062 — Recusa combinações inválidas no pedido de coleta
	// Dado um pedido com parâmetros de execução incompatíveis
	// Quando a validação do serviço for solicitada
	// Então deve rejeitar a combinação

	valid := Request{Mode: "events", MaxFiles: 2, MaxFileBytes: 1024, MaxTotalBytes: 2048}

	cases := []struct {
		name string
		edit func(*Request)
	}{
		// Cenário: Recusa modo de coleta desconhecido
		{"invalid mode", func(r *Request) { r.Mode = "other" }},
		// Cenário: Recusa filtro de eventos no modo de arquivos completos
		{"arquivo com filtro de evento", func(r *Request) { r.Mode, r.Level = "files", "error" }},
		// Cenário: Recusa compactação não suportada
		{"invalid archive", func(r *Request) { r.Archive = "tar" }},
		// Cenário: Recusa expressão regular inválida
		{"invalid regex", func(r *Request) { r.Name = "[" }},
		// Cenário: Recusa quantidade de arquivos zerada
		{"invalid limit", func(r *Request) { r.MaxFiles = 0 }},
		// Cenário: Recusa prévia em pedido de coleta real
		{"preview during live collection", func(r *Request) { r.DryRun = true }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := valid
			tc.edit(&req)

			if _, _, err := validateRequest(req); err == nil {
				t.Fatal("solicitação inválida aceita")
			}
		})
	}
}

func TestValidateRejectsUnsupportedOptions(t *testing.T) {
	// Cenário: LOG-GET-063 — Recusa opções incompatíveis antes da coleta
	// Dado um conjunto de limites ou filtros não executáveis
	// Quando a validação do pedido for realizada
	// Então deve devolver diagnóstico específico para cada opção

	cases := []struct {
		name  string
		apply func(*Request)
		want  string
	}{
		// Cenário: Recusa transferência para destino ainda não habilitado
		{
			name:  "transfer to reserved destination",
			apply: func(r *Request) { r.To = "servidor-destino" },
			want:  "--to ainda não está habilitado",
		},
		// Cenário: Recusa profundidade negativa de busca
		{
			name:  "negative depth",
			apply: func(r *Request) { r.Depth = -1 },
			want:  "limites de coleta inválidos",
		},
		// Cenário: Recusa profundidade acima do limite
		{
			name:  "excessive depth",
			apply: func(r *Request) { r.Depth = 4 },
			want:  "limites de coleta inválidos",
		},
		// Cenário: Recusa quantidade de arquivos acima do limite
		{
			name:  "file count above limit",
			apply: func(r *Request) { r.MaxFiles = 2001 },
			want:  "limites de coleta inválidos",
		},
		// Cenário: Recusa limite individual de arquivo zerado
		{
			name:  "missing file size",
			apply: func(r *Request) { r.MaxFileBytes = 0 },
			want:  "limites de coleta inválidos",
		},
		// Cenário: Recusa orçamento total de coleta zerado
		{
			name:  "missing total budget",
			apply: func(r *Request) { r.MaxTotalBytes = 0 },
			want:  "limites de coleta inválidos",
		},
		// Cenário: Recusa categoria de origem não suportada
		{
			name:  "unknown source category",
			apply: func(r *Request) { r.Category = "outros" },
			want:  "--category deve ser",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validCollectionRequest()
			tc.apply(&req)

			_, _, err := validateRequest(req)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("parâmetro não executável deve ser recusado com orientação %q: %v", tc.want, err)
			}
		})
	}
}

func TestValidatePreservesDocumentedLimits(t *testing.T) {
	// Cenário: LOG-GET-064 — Aceita limites documentados preservando filtros
	// Dado um pedido válido com limites permitidos e filtro case-insensitive
	// Quando a configuração for normalizada
	// Então deve manter os limites e filtros recebidos

	req := validCollectionRequest()
	req.MaxFiles = 2000
	req.Depth = 3
	req.Mode = "files"
	req.Category = "all"
	req.Name = "SystemOut\\.log$"

	got, matcher, err := validateRequest(req)
	if err != nil || matcher == nil ||
		!matcher.MatchString("systemout.log") ||
		got.MaxFiles != 2000 || got.Depth != 3 || got.Archive != "raw" {
		t.Fatalf("limites documentados e filtro case-insensitive devem ser preservados: %+v / %v", got, err)
	}
}

func TestValidateRequiresReadAndWritableDestination(t *testing.T) {
	// Cenário: LOG-GET-065 — Exige leitura e destino disponível na coleta
	// Dado um pedido com leitura negada ou destino incompatível
	// Quando as pré-condições do serviço forem verificadas
	// Então deve rejeitar a operação não autorizada

	for _, tc := range []struct {
		name    string
		request Request
		servers []inventory.Source
		want    string
	}{
		// Cenário: Recusa coleta quando a leitura é revogada
		{
			name:    "read access revoked",
			request: validCollectionRequest(),
			servers: []inventory.Source{{
				Name: "app-prod", Access: &inventory.Access{Read: false},
			}},
			want: "não permite leitura",
		},
		// Cenário: Recusa destino remoto indisponível
		{
			name: "destination unavailable",
			request: func() Request {
				req := validCollectionRequest()
				req.To = "backup-prod"

				return req
			}(),
			want: "--to ainda não disponível",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := CheckPreconditions(tc.request, tc.servers); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("verificação de permissões não pode aceitar operação inválida: %v", err)
			}
		})
	}
}

func TestValidateRequestNormalizesFilters(t *testing.T) {
	// Cenário: Normaliza filtros ao validar a solicitação de coleta
	req := Request{Mode: "events", MaxFiles: 2, MaxFileBytes: 1024, MaxTotalBytes: 2048, Name: "systemout"}

	got, pattern, err := validateRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	if got.Archive != "raw" || pattern == nil || !pattern.MatchString("SystemOut.log") {
		t.Fatalf("normalização ou filtro inválido: %+v, %v", got, pattern)
	}
}

func validCollectionRequest() Request {
	return Request{
		Mode: "events", MaxFiles: 10, Depth: 1,
		MaxFileBytes: 8 << 20, MaxTotalBytes: 256 << 20,
	}
}
