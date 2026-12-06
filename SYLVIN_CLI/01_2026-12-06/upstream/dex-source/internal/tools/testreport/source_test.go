package testreport

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"dex/internal/tools/reporting"
)

type pilotBDDSource struct {
	name, pkg, title string
}

type locatedBDDSource struct {
	name, pkg, title, source string
}

type coreBDDSource struct {
	testName, title, source string
}

type inventoryBDDSource struct {
	name, title, file string
}

type plainBDDSource struct {
	name, title, source string
}

func TestFindsBDDInFunctionAndStaticSubtest(t *testing.T) {
	// Cenário: TOOL-REPORT-005 — Identifica comentários BDD pela AST
	// Dado um teste com cenário na função e em um subteste estático
	// Quando o código fonte for analisado
	// Então cada cenário deve ser associado à execução correspondente

	root := createModule(t)

	dir := filepath.Join(root, "internal", "commands", "logs", "get")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}

	code := `package get

import "testing"

func TestTransferCanceled(t *testing.T) {
    // Cenário: LOG-TRANSFER-002 — Cancela a transferência
    // Dado um contexto cancelado
    // Quando a coleta iniciar
    // Então deve retornar cancelamento
    t.Run("rejects missing source", func(t *testing.T) {
        // Cenário: LOG-TRANSFER-003 — Rejeita origem ausente
        // Dado uma origem inexistente
        // Quando a coleta iniciar
        // Então deve recusar o acesso
    })
}
`
	if err := os.WriteFile(filepath.Join(dir, "transfer_test.go"), []byte(code), 0600); err != nil {
		t.Fatal(err)
	}

	found, warnings := loadScenarios(root, "sample", "sample/internal/commands/logs/get")
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}

	first := found["TestTransferCanceled"]
	second := found["TestTransferCanceled/rejects_missing_source"]

	if first.ID != "LOG-TRANSFER-002" || first.Title != "Cancela a transferência" ||
		len(first.Steps) != 3 || first.Source != "internal/commands/logs/get/transfer_test.go" {
		t.Fatalf("function BDD not associated: %+v", first)
	}

	if second.ID != "LOG-TRANSFER-003" || second.Title != "Rejeita origem ausente" || len(second.Steps) != 3 {
		t.Fatalf("subtest BDD not associated: %+v", second)
	}
}

func TestReadsPlainScenarioTitlesWithoutBDDIdentifiers(t *testing.T) {
	// Cenário: TOOL-REPORT-026 — Usa títulos editoriais sem criar identificadores BDD
	// Dado testes técnicos com cenários sem ID e testes BDD completos
	// Quando o gerador analisar os comentários iniciais
	// Então deve preservar títulos, IDs reais e o fallback de testes não documentados

	root := createModule(t)

	dir := filepath.Join(root, "internal", "core", "files")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}

	source := `package files
import "testing"
func TestTechnical(t *testing.T) {
    // Cenário: Preserva o nome informado no formulário
    t.Helper()
}
func TestWithoutTitle(t *testing.T) { t.Helper() }
func TestEmptyTitle(t *testing.T) {
    // Cenário:
    t.Helper()
}
func TestBDD(t *testing.T) {
    // Cenário: CORE-FILES-099 — Impede acesso indevido
    // Dado um caminho não autorizado
    // Quando a operação for solicitada
    // Então deve recusar acesso
    t.Helper()
}
func TestSubtest(t *testing.T) {
    t.Run("with option", func(t *testing.T) {
        // Cenário: Preserva a opção no subteste
        t.Helper()
    })
}
`
	if err := os.WriteFile(filepath.Join(dir, "titles_test.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}

	found, notices := loadScenarios(root, "sample", "sample/internal/core/files")
	if len(notices) != 0 {
		t.Fatalf("unexpected source warnings: %v", notices)
	}

	assertPlainScenarioMetadata(t, found)

	input := writeEvents(t,
		testEvent{Package: "sample/internal/core/files", Test: "TestTechnical", Action: "pass"},
		testEvent{Package: "sample/internal/core/files", Test: "TestWithoutTitle", Action: "pass"},
		testEvent{Package: "sample/internal/core/files", Test: "TestEmptyTitle", Action: "pass"},
		testEvent{Package: "sample/internal/core/files", Test: "TestBDD", Action: "pass"},
		testEvent{Package: "sample/internal/core/files", Test: "TestSubtest/with_option", Action: "pass"},
	)

	run, err := readTestRun(input, "unit")
	if err != nil {
		t.Fatal(err)
	}

	report := buildReport(root, []*testRun{run})
	if report.Summary.Total != 5 || len(report.Warnings) != 0 {
		t.Fatalf("unexpected report summary: %+v", report)
	}

	assertPlainScenarioResults(t, dynamicReportCases(report), found)
}

func TestReadsEditorialTitlesFromRealParameterizedTests(t *testing.T) {
	// Cenário: TOOL-REPORT-028 — Localiza títulos por variação sem alterar os nomes Go
	// Dado títulos nas tabelas reais de credenciais, filtros de logs e leitura GZIP
	// Quando o gerador associar os resultados executados a cada linha
	// Então deve exibir o título correspondente e conservar os IDs BDD do teste-pai

	root, module := realBDDModule(t)

	cases := []struct {
		pkg      string
		name     string
		title    string
		parentID string
	}{
		{"internal/commands/credentials/remove", "TestRemovePromptOnlyAffectsSelectedCredential/explicit_confirmation", "Exclui somente a credencial escolhida após confirmação", "CRED-PROMPT-001"},
		{"internal/commands/credentials/set", "TestSetRejectsUnconfirmedSecret/unconfirmed_password", "Recusa senha diferente da confirmação", "CRED-SET-002"},
		{"internal/commands/logs/list", "TestListRejectsInvalidFiltersBeforeConnect/invalid_regex", "Recusa expressão regular inválida", "LOG-LIST-018"},
		{"internal/core/archive", "TestOpenMaybeGZIPPreservesStreamOwnership/uppercase_extension", "Reconhece a extensão GZIP em letras maiúsculas", ""},
		{"internal/commands/logs/get", "TestGetValidatesPeriodAndDestination/conflicting_relative_and_absolute_periods", "Recusa períodos absoluto e relativo simultâneos", "LOG-GET-007"},
		{"internal/commands/logs/get", "TestGetConfirmationRequiresExplicitApproval/form_error", "Propaga erro do formulário sem iniciar coleta", "LOG-GET-012"},
		{"internal/commands/logs/get/service", "TestValidateRejectsUnsupportedOptions/negative_depth", "Recusa profundidade negativa de busca", "LOG-GET-063"},
		{"internal/commands/logs/get/service", "TestValidateRequiresReadAndWritableDestination/read_access_revoked", "Recusa coleta quando a leitura é revogada", "LOG-GET-065"},
		{"internal/commands/logs/list", "TestListPrepareCancellationStopsNextStage/validando_parâmetros", "Interrompe antes de validar os parâmetros da listagem", "LOG-LIST-041"},
		{"internal/commands/logs/list", "TestListPrepareFailuresSkipRemoteQueries/invalid_regex", "Interrompe preparação diante de filtro inválido", "LOG-LIST-048"},
		{"internal/commands/logs/list/service", "TestListBudgetReservesPendingServers/rejects_insufficient_budget_for_pending_server", "Recusa orçamento insuficiente para servidores pendentes", "LOG-LIST-077"},
		{"internal/commands/logs/list/service", "TestListDiscoverSamplesPeriodOnlyOnSupportedProtocols/FTP_retains_uninspected_candidates", "Preserva candidatos FTP sem inspeção temporal", "LOG-LIST-078"},
		{"internal/commands/logs/shared", "TestLogPlanRejectsUnboundTransfer/missing_binding", "Recusa destino sem vínculo de transferência", "LOG-PLAN-002"},
		{"internal/commands/logs/shared", "TestLogPlanRejectsIncompleteConnections/authentication_without_user", "Recusa conexão sem usuário de autenticação", "LOG-PLAN-008"},
		{"internal/commands/logs/shared", "TestSelectionRejectsUnboundParameters/sem_projeto", "Recusa seleção sem projeto", "LOG-SELECTION-012"},
		{"internal/commands/logs/shared/contract", "TestReadAccessProtectsLogSources/write_only", "Recusa origem com permissão apenas de escrita", "LOG-CONTRACT-001"},
		{"internal/commands/logs/shared/collect", "TestConnectorRejectsInvalidConfigBeforeDial/unsupported_protocol", "Recusa protocolo remoto não suportado", "LOG-CONNECT-006"},
		{"internal/commands/logs/shared/collect", "TestDiscoveryRejectsInvalidLimitsBeforeNetwork/profundidade_negativa", "Recusa profundidade negativa na descoberta", "LOG-DISCOVER-002"},
		{"internal/commands/logs/shared/collect", "TestEventDownloadValidatesDestinationBeforeRead/workspace_ausente", "Recusa destino de eventos sem diretório de trabalho", "LOG-EVENT-DOWNLOAD-008"},
		{"internal/commands/logs/shared/collect", "TestEventDownloadValidatesDestinationBeforeRead/missing_organization", "Recusa destino de eventos sem organização", "LOG-EVENT-DOWNLOAD-008"},
		{"internal/commands/logs/shared/collect", "TestEventDownloadCleansUpRotatedSource/arquivo_desapareceu", "Detecta desaparecimento do log durante a coleta", "LOG-EVENT-DOWNLOAD-020"},
		{"internal/commands/logs/shared/collect", "TestDownloadInspectionValidatesRanges/offset_negativo", "Recusa deslocamento negativo na leitura", "LOG-DOWNLOAD-009"},
		{"internal/commands/logs/shared/collect", "TestDownloadRejectsRotatedSource/origem_virou_link", "Recusa download quando a origem se torna link simbólico", "LOG-DOWNLOAD-021"},
		{"internal/commands/logs/shared/collect", "TestLocalDownloadDestinationPreservesLayout/full_layout", "Preserva a hierarquia completa de organização e projeto no destino", ""},
		{"internal/commands/logs/shared/collect", "TestRemoteInspectionFiltersByPeriod/intersection", "Inclui arquivo cujo intervalo intersecta o período", "LOG-PERIOD-001"},
		{"internal/commands/logs/shared/collect", "TestTimeFilterRetainsUncertainFiles/FFDC_incident_before_period", "Descarta incidente FFDC anterior ao período", "LOG-PERIOD-012"},
		{"internal/commands/logs/shared/collect", "TestAmbiguousNumericDateRequiresConfidence/invalid_month", "Não considera ambígua uma data com mês inválido", ""},
		{"internal/commands/logs/shared/collect", "TestWASDateParserRecognizesTimezones/two-digit_BRT_year", "Reconhece data WAS com ano curto e fuso BRT", ""},
		{"internal/commands/logs/shared/collect", "TestApplicationDateParserPreservesTimezone/comma_fractional_seconds", "Interpreta frações de segundo com vírgula na data local", ""},
		{"internal/commands/logs/shared/collect", "TestISODateParserHandlesOffsetFormats/comma_fractional_seconds", "Interpreta frações de segundo com vírgula na data ISO", ""},
		{"internal/commands/logs/shared/collect", "TestRemoteCopyRejectsUnauthorizedPaths/missing_budget", "Recusa cópia remota sem orçamento de transferência", "LOG-TRANSFER-006"},
		{"internal/commands/logs/shared/collect", "TestDiskBudgetRejectsInvalidParameters/negative_free_space", "Recusa espaço livre negativo", ""},
		{"internal/commands/logs/shared/collect", "TestDownloadRejectsPublicationWithoutCleanup/files", "Recusa publicação de arquivo completo sem rotina de limpeza", "LOG-DOWNLOAD-001"},
		{"internal/commands/logs/shared/collect", "TestDownloadPreservesPublishedFileAfterCleanupFailure/events", "Preserva eventos publicados após falha de limpeza", "LOG-DOWNLOAD-002"},
		{"internal/commands/logs/shared/collect", "TestEventDownloadDetectsDiskFailureDuringWrite/sondagem_interrompida", "Interrompe eventos quando a sondagem de espaço falha", "LOG-DOWNLOAD-003"},
		{"internal/commands/logs/shared/collect", "TestFullDownloadRejectsDepletedReserve/reserva_consumida", "Interrompe arquivo completo quando a reserva de disco é consumida", "LOG-DOWNLOAD-004"},
		{"internal/commands/logs/shared/collect", "TestDownloadCleansUpDiskAndPublishFailures/sync", "Recusa publicação quando falha a sincronização do arquivo", "LOG-DOWNLOAD-006"},
		{"internal/commands/logs/shared/collect", "TestEventDownloadRejectsFilesystemFailures/close", "Recusa publicar eventos quando falha o fechamento", "LOG-DOWNLOAD-007"},
		{"internal/commands/logs/shared/collect", "TestProtocolInspectionPropagatesSourceError/ssh", "Propaga falha de inspeção na origem SSH", "LOG-PERIOD-019"},
		{"internal/commands/logs/shared/collect", "TestProtocolInspectionPreservesCandidates/ftp", "Mantém candidato FTP sem abrir conteúdo remoto", ""},
		{"internal/commands/logs/shared/collect", "TestLocalZipRejectsUnsafeDestination/chmod", "Recusa ZIP quando falha o ajuste de permissões", "LOG-ZIP-ARCHIVE-018"},
		{"internal/commands/logs/shared/collect", "TestLocalZipRejectsWriteAndCloseFailures/publicação_recusada", "Recusa ZIP quando o destino rejeita a publicação", "LOG-ZIP-ARCHIVE-019"},
	}

	var events []testEvent

	for _, tc := range cases {
		found, notices := loadScenarios(root, module, module+"/"+tc.pkg)
		if len(notices) != 0 {
			t.Fatalf("unexpected source warnings for %s: %v", tc.pkg, notices)
		}

		got := found[tc.name]
		if got.Title != tc.title || got.ID != "" || got.Source == "" {
			t.Errorf("wrong table metadata for %s: %+v", tc.name, got)
		}

		events = append(events, testEvent{Package: module + "/" + tc.pkg, Test: tc.name, Action: "pass"})
	}

	run, err := readTestRun(writeEvents(t, events...), "unit")
	if err != nil {
		t.Fatal(err)
	}

	report := buildReport(root, []*testRun{run})
	if report.Summary.Total != len(cases) || len(report.Warnings) != 0 {
		t.Fatalf("unexpected consolidated test count: %+v", report)
	}

	foundCases := dynamicReportCases(report)

	for _, tc := range cases {
		actual := foundCases[tc.name]
		if actual.Name != tc.title || actual.Function != tc.name || actual.Identifier != tc.parentID {
			t.Errorf("display title or inherited BDD ID changed for %s: %+v", tc.name, actual)
		}
	}
}

func TestDetectsDuplicateScenarioIdentifiers(t *testing.T) {
	// Cenário: TOOL-REPORT-020 — Identifica IDs BDD duplicados no relatório
	// Dado um pacote com duas funções de teste usando o mesmo ID BDD
	// Quando os eventos forem associados aos fontes
	// Então deve gerar um aviso de identificador duplicado sem descartar os testes

	root := createModule(t)

	dir := filepath.Join(root, "internal", "core", "files")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}

	code := `package files

import "testing"

func TestFirst(t *testing.T) {
    // Cenário: CORE-FILES-001 — Primeiro
    // Dado uma origem
    // Quando consultar
    // Então deve retornar
}
func TestSecond(t *testing.T) {
    // Cenário: CORE-FILES-001 — Segundo
    // Dado outra origem
    // Quando consultar
    // Então deve retornar
}
`
	if err := os.WriteFile(filepath.Join(dir, "files_test.go"), []byte(code), 0600); err != nil {
		t.Fatal(err)
	}

	path := writeEvents(t,
		testEvent{Package: "sample/internal/core/files", Test: "TestFirst", Action: "pass"},
		testEvent{Package: "sample/internal/core/files", Test: "TestSecond", Action: "pass"},
	)

	run, err := readTestRun(path, "unit")
	if err != nil {
		t.Fatal(err)
	}

	report := buildReport(root, []*testRun{run})
	if report.Summary.Total != 2 || len(report.Warnings) != 1 ||
		!strings.Contains(report.Warnings[0], "Duplicate scenario ID CORE-FILES-001") {
		t.Fatalf("duplicate was not flagged: %+v", report)
	}
}

func TestReportsBrokenSourceWithoutDiscardingEvents(t *testing.T) {
	// Cenário: TOOL-REPORT-012 — Registra erro de análise do fonte
	// Dado um teste Go cuja sintaxe não pode ser analisada
	// Quando os metadados BDD forem carregados
	// Então o erro deve ser informado sem invalidar a execução disponível

	root := createModule(t)

	dir := filepath.Join(root, "internal", "core", "files")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "invalid_test.go"), []byte("package files\nfunc TestMissing(\n"), 0600); err != nil {
		t.Fatal(err)
	}

	found, warnings := loadScenarios(root, "sample", "sample/internal/core/files")
	if len(found) != 0 || len(warnings) != 1 || !strings.Contains(warnings[0], "cannot parse BDD comments") {
		t.Fatalf("invalid source must be diagnosed: %+v / %+v", found, warnings)
	}
}

func TestIgnoresPackagesOutsideCurrentModule(t *testing.T) {
	// Cenário: TOOL-REPORT-021 — Ignora pacotes fora do módulo do projeto
	// Dado um pacote de testes não pertencente ao módulo corrente
	// Quando os metadados BDD forem consultados
	// Então não deve encontrar cenários nem produzir alertas espúrios

	root := createModule(t)

	found, warnings := loadScenarios(root, "sample", "thirdparty/unrelated")
	if len(found) != 0 || len(warnings) != 0 {
		t.Fatalf("unrelated module should not be inspected: %+v / %+v", found, warnings)
	}
}

func TestPilotBDDIdentifiersAppearInHTML(t *testing.T) {
	// Cenário: TOOL-REPORT-014 — Associa cenários BDD reais ao relatório HTML
	// Dado o piloto de cenários documentados em logs/get e coleta compartilhada
	// Quando os comentários forem analisados e os resultados vinculados
	// Então os identificadores devem ser únicos e aparecer no HTML
	// E os nomes das funções legadas devem continuar disponíveis

	root, module := realBDDModule(t)

	byID := make(map[string]pilotBDDSource)

	for _, pkg := range []string{
		module + "/internal/commands/logs/get/service",
		module + "/internal/commands/logs/shared/collect",
	} {
		scenarios, notices := loadScenarios(root, module, pkg)
		if len(notices) != 0 {
			t.Fatalf("unable to read BDD source %s: %v", pkg, notices)
		}

		collectPilotBDDScenarios(t, scenarios, byID, pkg)
	}

	if len(byID) < 20 {
		t.Fatalf("pilot lost documented scenarios: got %d; want at least 20", len(byID))
	}

	var events []testEvent

	for _, id := range []string{"LOG-TRANSFER-001", "LOG-GET-004", "LOG-ZIP-005", "LOG-EVENTS-002"} {
		item, exists := byID[id]
		if !exists {
			t.Fatalf("missing pilot scenario ID %s", id)
		}

		events = append(events, testEvent{Package: item.pkg, Test: item.name, Action: "pass"})
	}

	html := renderBDDHTML(t, root, events)

	for _, id := range []string{"LOG-TRANSFER-001", "LOG-GET-004", "LOG-ZIP-005", "LOG-EVENTS-002"} {
		item := byID[id]
		if !strings.Contains(html, id) ||
			!strings.Contains(html, item.name) ||
			!strings.Contains(html, item.title) {
			t.Fatalf("report lost the scenario, function, or title for %s", id)
		}
	}
}

func TestListAndSearchBDDIdentifiersAppearInHTML(t *testing.T) {
	// Cenário: TOOL-REPORT-015 — Rastreia cenários BDD de listagem e pesquisa
	// Dado o catálogo de comentários BDD das responsabilidades list e search
	// Quando os cenários forem extraídos dos testes e renderizados no HTML
	// Então deve preservar os identificadores, nomes Go, títulos e fontes reais
	// E não deve permitir IDs repetidos entre as responsabilidades de logs

	root, module := realBDDModule(t)

	seen := make(map[string]locatedBDDSource)

	var events []testEvent

	listCount, searchCount := 0, 0

	for _, relative := range []string{
		"internal/commands/logs/get/service",
		"internal/commands/logs/shared/collect",
		"internal/commands/logs/list",
		"internal/commands/logs/list/service",
		"internal/commands/logs/search",
		"internal/commands/logs/search/service",
	} {
		pkg := module + "/" + relative

		scenarios, notices := loadScenarios(root, module, pkg)
		if len(notices) != 0 {
			t.Fatalf("cannot inspect BDD source %s: %v", pkg, notices)
		}

		collectListAndSearchBDDScenarios(t, scenarios, seen, pkg, &listCount, &searchCount, &events)
	}

	if listCount != 102 || searchCount != 25 || len(seen) < 147 {
		t.Fatalf("BDD inventory mismatch: list=%d, search=%d, combined=%d", listCount, searchCount, len(seen))
	}

	html := renderBDDHTML(t, root, events)

	for id, item := range seen {
		if !strings.HasPrefix(id, "LOG-LIST-") && !strings.HasPrefix(id, "LOG-SEARCH-") {
			continue
		}

		if !containsBDDHTMLMetadata(html, id, item.name, item.title, item.source) {
			t.Errorf("HTML lost BDD metadata for %s: %+v", id, item)
		}
	}
}

func TestProviderAndSharedBDDIdentifiersAppearInHTML(t *testing.T) {
	// Cenário: TOOL-REPORT-016 — Rastreia contratos dos providers e serviços compartilhados
	// Dado o catálogo de cenários BDD de rede, credenciais e planejamento
	// Quando os cenários forem associados aos resultados Go e ao relatório HTML
	// Então os novos IDs devem ser únicos e preservar título, função e arquivo de origem
	// E nenhum identificador de logs já documentado deve ser duplicado

	root, module := realBDDModule(t)

	seen := make(map[string]locatedBDDSource)
	expected := map[string]int{
		"PROV-SFTP-":       78, // PROV-SFTP-004 → 015; PROV-SFTP-050 → 016; PROV-SFTP-021 → 075.
		"PROV-FTP-":        36, // PROV-FTP-001 → 006; PROV-FTP-011 → 005; PROV-FTP-027 → 023.
		"PROV-FTPS-":       3,
		"PROV-REMOTE-":     10,
		"PROV-KEYRING-":    16, // PROV-KEYRING-013 → 004.
		"LOG-PLAN-":        10,
		"LOG-CREDENTIALS-": 3,
		"LOG-CONTRACT-":    3,
	}
	counts := make(map[string]int)

	var events []testEvent

	for _, relative := range []string{
		"internal/commands/logs/get/service",
		"internal/commands/logs/shared/collect",
		"internal/commands/logs/list",
		"internal/commands/logs/list/service",
		"internal/commands/logs/search",
		"internal/commands/logs/search/service",
		"internal/commands/logs/shared",
		"internal/commands/logs/shared/credentials",
		"internal/commands/logs/shared/contract",
		"internal/providers/sshfs",
		"internal/providers/ftpfs",
		"internal/providers/remote",
		"internal/providers/keyring",
	} {
		pkg := module + "/" + relative

		scenarios, warnings := loadScenarios(root, module, pkg)
		if len(warnings) > 0 {
			t.Fatalf("source inspection failed for %s: %v", pkg, warnings)
		}

		collectProviderAndSharedBDDScenarios(t, scenarios, seen, pkg, expected, counts, &events)
	}

	for prefix, want := range expected {
		if got := counts[prefix]; got != want {
			t.Errorf("unexpected BDD inventory for %s: got %d, want %d", prefix, got, want)
		}
	}

	if len(events) != 159 {
		t.Fatalf("expected 159 provider and shared scenarios, got %d", len(events))
	}

	for _, id := range []string{"PROV-SFTP-015", "PROV-SFTP-016", "PROV-SFTP-017", "PROV-SFTP-067", "PROV-SFTP-075", "PROV-SFTP-078", "PROV-FTP-005", "PROV-FTP-006", "PROV-FTP-023", "PROV-KEYRING-004"} {
		if _, ok := seen[id]; !ok {
			t.Errorf("consolidated scenario is missing: %s", id)
		}
	}

	if len(seen) < 209 {
		t.Fatalf("previously documented BDD scenarios are missing: got %d", len(seen))
	}

	html := renderBDDHTML(t, root, events)

	assertProviderAndSharedBDDHTML(t, html, seen, expected)
}

func TestCoreBDDIdentifiersAppearInHTML(t *testing.T) {
	// Cenário: TOOL-REPORT-017 — Rastreia cenários BDD dos utilitários Core
	// Dado o catálogo de testes técnicos documentados nos pacotes internal/core
	// Quando os cenários forem associados aos eventos Go e renderizados em HTML
	// Então os identificadores devem permanecer únicos por responsabilidade
	// E o relatório deve preservar os nomes Go, títulos BDD e caminhos de origem

	root, module := realBDDModule(t)

	expected := map[string]int{
		"CORE-ARCHIVE-":   9,
		"CORE-FILES-":     19,
		"CORE-STREAM-":    14,
		"CORE-STORAGE-":   9,
		"CORE-PATHS-":     7,
		"CORE-OPERATION-": 5,
		"CORE-AUDIT-":     14,
		"CORE-CONFIG-":    34,
		"CORE-OUTPUT-":    9,
		"CORE-UI-":        20,
	}
	counts := make(map[string]int)

	found := make(map[string]coreBDDSource)

	var events []testEvent

	for _, category := range []string{
		"archive", "files", "stream", "storage", "paths",
		"operation", "audit", "config", "output", "ui",
	} {
		pkg := module + "/internal/core/" + category

		scenarios, warnings := loadScenarios(root, module, pkg)
		if len(warnings) != 0 {
			t.Fatalf("cannot inspect core scenarios in %s: %v", pkg, warnings)
		}

		collectCoreBDDScenarios(t, scenarios, found, pkg, expected, counts, &events)
	}

	for prefix, want := range expected {
		if counts[prefix] != want {
			t.Errorf("scenario inventory changed for %s: got %d, want %d", prefix, counts[prefix], want)
		}
	}

	if len(found) != 140 {
		t.Fatalf("expected 140 core BDD scenarios, got %d", len(found))
	}

	html := renderBDDHTML(t, root, events)
	for id, data := range found {
		if !containsBDDHTMLMetadata(html, id, data.testName, data.title, data.source) {
			t.Errorf("core scenario not traceable in HTML: %s (%s)", id, data.testName)
		}
	}
}

func TestInventoryBDDIdentifiersAppearInHTML(t *testing.T) {
	// Cenário: TOOL-REPORT-018 — Rastreia os contratos de schema e inventário v5
	// Dado um conjunto de cenários BDD nos testes de schema e inventário v5
	// Quando os identificadores forem vinculados aos eventos e renderizados em HTML
	// Então os IDs devem ser únicos e completos por responsabilidade
	// E cada cenário deve preservar função Go, título e arquivo de origem

	root, module := realBDDModule(t)

	expected := map[string]int{"SCHEMA-V5-": 5, "INV-V5-": 38}

	found := make(map[string]inventoryBDDSource)
	counts := make(map[string]int)

	var events []testEvent

	for _, relative := range []string{"schemas/v5", "internal/shared/inventory/v5"} {
		pkg := module + "/" + relative

		scenarios, notices := loadScenarios(root, module, pkg)
		if len(notices) != 0 {
			t.Fatalf("source metadata unavailable for %s: %v", pkg, notices)
		}

		collectStrictInventoryBDDScenarios(t, scenarios, found, pkg, expected, counts, &events, "incomplete BDD metadata: %s (%+v)", "unexpected BDD identifier in v5 tests: %s")
	}

	for prefix, want := range expected {
		if counts[prefix] != want {
			t.Errorf("BDD inventory for %s: got %d, want %d", prefix, counts[prefix], want)
		}
	}

	if len(found) != 43 {
		t.Fatalf("expected 43 v5 scenarios, got %d", len(found))
	}

	html := renderBDDHTML(t, root, events)
	for id, item := range found {
		if !containsBDDHTMLMetadata(html, id, item.name, item.title, item.file) {
			t.Errorf("v5 scenario not traceable: %s (%s)", id, item.name)
		}
	}
}

func TestCLIAndPTYBDDIdentifiersAppearInHTML(t *testing.T) {
	// Cenário: TOOL-REPORT-019 — Rastreia contratos BDD de CLI e integração PTY
	// Dado testes com IDs BDD da raiz, de config, env, credentials, Host e integração PTY
	// Quando os resultados forem associados ao código fonte e renderizados em HTML
	// Então cada identificador deve permanecer único e completo por responsabilidade
	// E o relatório deve preservar função, título e arquivo de origem

	root, module := realBDDModule(t)

	expected := map[string]int{
		"CONFIG-INIT-":     4,
		"CONFIG-PROMPT-":   1,
		"CONFIG-PATH-":     4,
		"CONFIG-VALIDATE-": 3,
		"ENV-LIST-":        3,
		"ENV-SHOW-":        3,
		"ENV-USE-":         8,
		"CRED-SET-":        6,
		"CRED-REMOVE-":     6,
		"CRED-STATUS-":     5,
		"CRED-PROMPT-":     5,
		"PTY-FLOW-":        12,
		"PTY-SFTP-":        3,
		"CLI-LIFECYCLE-":   13,
		"CLI-MENU-":        11,
		"CLI-ROOT-":        76,
		"HOST-CLI-":        1,
		"HOST-SELECT-":     4,
		"HOST-READING-":    4,
		"HOST-METRICS-":    6,
		"HOST-INSPECT-":    5,
		"HOST-OUTPUT-":     3,
		"HOST-COMMAND-":    4,
	}

	found := make(map[string]inventoryBDDSource)
	counts := make(map[string]int)

	var events []testEvent

	for _, relative := range []string{
		"internal/commands",
		"internal/commands/config/init",
		"internal/commands/config/path",
		"internal/commands/config/validate",
		"internal/commands/env/list",
		"internal/commands/env/show",
		"internal/commands/env/use",
		"internal/commands/credentials/set",
		"internal/commands/credentials/remove",
		"internal/commands/credentials/status",
		"internal/commands/host/shared",
		"internal/commands/host/inspect",
		"internal/commands/host/inspect/service",
		"tests/integration",
	} {
		pkg := module + "/" + relative

		scenarios, notices := loadScenarios(root, module, pkg)
		if len(notices) != 0 {
			t.Fatalf("cannot inspect BDD source %s: %v", pkg, notices)
		}

		collectStrictInventoryBDDScenarios(t, scenarios, found, pkg, expected, counts, &events, "incomplete scenario metadata %s: %+v", "unexpected scenario identifier %s")
	}

	for prefix, want := range expected {
		if got := counts[prefix]; got != want {
			t.Errorf("BDD inventory changed for %s: got %d, want %d", prefix, got, want)
		}
	}

	if len(found) != 190 {
		t.Fatalf("expected 190 CLI and PTY scenarios, got %d", len(found))
	}

	html := renderBDDHTML(t, root, events)
	for id, item := range found {
		if !containsBDDHTMLMetadata(html, id, item.name, item.title, item.file) {
			t.Errorf("CLI scenario not traceable in HTML: %s (%s)", id, item.name)
		}
	}
}

func TestAuxiliaryBDDIdentifiersAppearInHTML(t *testing.T) {
	// Cenário: TOOL-REPORT-022 — Rastreia contratos dos utilitários de CLI
	// Dado cenários dos geradores de documentação, menus e ponto de entrada
	// Quando os resultados forem associados aos testes e renderizados em HTML
	// Então deve conservar identificadores únicos por responsabilidade
	// E deve preservar o título, o nome Go e o arquivo de origem

	root, module := realBDDModule(t)

	expected := map[string]int{
		"DOC-GEN-":        4,
		"DOC-REF-":        11,
		"KIT-HELP-":       1,
		"KIT-MENU-":       11,
		"KIT-RUNTIME-":    1,
		"CLI-ENTRY-":      2,
		"TOOL-REPORT-020": 1,
		"TOOL-REPORT-021": 1,
	}

	found := make(map[string]plainBDDSource)
	counts := make(map[string]int)

	var events []testEvent

	for _, pkg := range []string{
		module,
		module + "/internal/commands/docs/generate",
		module + "/internal/commands/kit",
		module + "/internal/tools/testreport",
	} {
		scenarios, warnings := loadScenarios(root, module, pkg)
		if len(warnings) != 0 {
			t.Fatalf("BDD source inspection failed for %s: %v", pkg, warnings)
		}

		collectSelectedBDDScenarios(t, scenarios, found, pkg, expected, counts, &events, "duplicate BDD ID %s: %s and %s", "incomplete BDD scenario %s: %+v")
	}

	for prefix, want := range expected {
		if got := counts[prefix]; got != want {
			t.Errorf("BDD inventory %s: got %d, want %d", prefix, got, want)
		}
	}

	if len(found) != 32 {
		t.Fatalf("expected 32 auxiliary BDD scenarios, got %d", len(found))
	}

	html := renderBDDHTML(t, root, events)
	for id, ref := range found {
		if !containsBDDHTMLMetadata(html, id, ref.name, ref.title, ref.source) {
			t.Errorf("scenario %s not traceable in HTML: %+v", id, ref)
		}
	}
}

func TestCollectAndSelectionBDDIdentifiersAppearInHTML(t *testing.T) {
	// Cenário: TOOL-REPORT-023 — Rastreia contratos de coleta e seleção compartilhada
	// Dado o catálogo de testes de conexão, descoberta, transferência, ZIP e seleção de logs
	// Quando os cenários forem vinculados aos resultados Go e renderizados em HTML
	// Então cada ID deve ser único e respeitar a contagem por responsabilidade
	// E cada cenário deve preservar nome Go, título e arquivo de origem

	root, module := realBDDModule(t)

	expected := map[string]int{
		"LOG-CONNECT-":        20,
		"LOG-DISCOVER-":       11,
		"LOG-EVENT-DOWNLOAD-": 17, // 006 → 008; 016 e 017 → 009.
		"LOG-DOWNLOAD-":       26, // 011 → 009; 012 → 010.
		"LOG-LAYOUT-":         2,
		"LOG-ROOTS-":          1,
		"LOG-SPACE-":          5,  // LOG-SPACE-002 → 006.
		"LOG-PERIOD-":         18, // LOG-PERIOD-007 → 014.
		"LOG-REMOTE-COPY-":    11, // 010 → LOG-STREAM-013.
		"LOG-STREAM-":         25,
		"LOG-WAS-":            5,
		"LOG-ZIP-ARCHIVE-":    38, // 007 → LOG-ZIP-005; 011 → 039; 025 → 002; 031 → 034; 041 → 010; 042 → 022.
		"LOG-PLAN-":           10,
		"LOG-PROMPT-":         1,
		"LOG-SELECTION-":      14,
		"LOG-LOADER-":         2,
	}

	found := make(map[string]plainBDDSource)
	counts := make(map[string]int)

	var events []testEvent

	for _, relative := range []string{
		"internal/commands/logs/shared/collect",
		"internal/commands/logs/shared",
	} {
		pkg := module + "/" + relative

		scenarios, notices := loadScenarios(root, module, pkg)
		if len(notices) != 0 {
			t.Fatalf("cannot inspect BDD source in %s: %v", pkg, notices)
		}

		collectSelectedBDDScenarios(t, scenarios, found, pkg, expected, counts, &events, "duplicate BDD identifier %s: %s and %s", "incomplete scenario metadata %s: %+v")
	}

	for prefix, want := range expected {
		if counts[prefix] != want {
			t.Errorf("scenario count changed for %s: got %d, want %d", prefix, counts[prefix], want)
		}
	}

	if len(found) != 206 {
		t.Fatalf("expected 206 collect and selection BDD scenarios, got %d", len(found))
	}

	// LOG-EVENTS-003 foi consolidado em LOG-STREAM-008.
	for _, id := range []string{"LOG-SPACE-006", "LOG-PERIOD-014", "LOG-STREAM-008", "LOG-DOWNLOAD-009", "LOG-DOWNLOAD-010", "LOG-EVENT-DOWNLOAD-008", "LOG-EVENT-DOWNLOAD-009", "LOG-STREAM-013", "LOG-ZIP-ARCHIVE-039", "LOG-ZIP-ARCHIVE-002", "LOG-ZIP-ARCHIVE-034", "LOG-ZIP-ARCHIVE-010", "LOG-ZIP-ARCHIVE-022"} {
		if _, ok := found[id]; !ok {
			t.Errorf("consolidated scenario is missing: %s", id)
		}
	}

	html := renderBDDHTML(t, root, events)
	for id, item := range found {
		if !containsBDDHTMLMetadata(html, id, item.name, item.title, item.source) {
			t.Errorf("scenario %s not traceable in HTML: %+v", id, item)
		}
	}
}

func TestGetBDDIdentifiersAppearInHTML(t *testing.T) {
	// Cenário: TOOL-REPORT-024 — Rastreia contratos de coleta e publicação em logs get
	// Dado o catálogo de cenários BDD de comando e serviço de logs get
	// Quando os identificadores forem associados aos eventos e renderizados em HTML
	// Então devem permanecer únicos e completos em cada responsabilidade
	// E o relatório deve preservar função, título e arquivo de origem

	root, module := realBDDModule(t)

	expected := map[string]int{
		"LOG-GET-":      110,
		"LOG-TRANSFER-": 3,
		"LOG-ZIP-":      2,
	}

	found := make(map[string]plainBDDSource)
	counts := make(map[string]int)

	var events []testEvent

	for _, relative := range []string{
		"internal/commands/logs/get",
		"internal/commands/logs/get/service",
	} {
		pkg := module + "/" + relative

		scenarios, warnings := loadScenarios(root, module, pkg)
		if len(warnings) != 0 {
			t.Fatalf("cannot inspect BDD source in %s: %v", pkg, warnings)
		}

		collectGetBDDScenarios(t, scenarios, found, pkg, expected, counts, &events)
	}

	for prefix, want := range expected {
		if got := counts[prefix]; got != want {
			t.Errorf("BDD inventory %s changed: got %d, want %d", prefix, got, want)
		}
	}

	if len(found) != 115 {
		t.Fatalf("expected 115 logs get scenarios, got %d", len(found))
	}

	html := renderBDDHTML(t, root, events)
	for id, data := range found {
		if !containsBDDHTMLMetadata(html, id, data.name, data.title, data.source) {
			t.Errorf("logs get scenario not traceable in HTML: %s (%+v)", id, data)
		}
	}
}

func TestReadsEditorialTitlesAcrossNamespaces(t *testing.T) {
	// Cenário: Exibe títulos editoriais reais sem gerar identificadores BDD

	root, module := realBDDModule(t)

	cases := []struct {
		relative string
		function string
		title    string
	}{
		// Cenário: Reconhece título editorial de localização da auditoria
		{
			relative: "internal/commands/config/path",
			function: "TestPathSharesAuditStateDir",
			title:    "Apresenta o arquivo de auditoria dentro do diretório de estado",
		},
		// Cenário: Reconhece título editorial do catálogo vazio
		{
			relative: "internal/commands/config/validate",
			function: "TestSummaryHandlesEmptyV5Catalog",
			title:    "Retorna resumo vazio com versão 5 e contadores zerados",
		},
		// Cenário: Reconhece título editorial do alinhamento da ajuda
		{
			relative: "internal/commands",
			function: "TestRootHelpAlignsCommandsAndOptions",
			title:    "Alinha comandos e opções na ajuda principal",
		},
		// Cenário: Reconhece título editorial da orientação de configuração inicial
		{
			relative: "internal/commands/env/list",
			function: "TestListExplainsEmptyCatalog",
			title:    "Orienta a configuração inicial quando não há contextos cadastrados",
		},
		// Cenário: Reconhece título editorial da seleção acessível de contexto
		{
			relative: "internal/commands/env/use",
			function: "TestUseAccessibleFormSelectsContext",
			title:    "Seleciona o contexto de homologação no formulário acessível",
		},
		// Cenário: Reconhece título editorial do cancelamento da seleção
		{
			relative: "internal/commands/env/use",
			function: "TestContextPickerPropagatesCancellation",
			title:    "Propaga o cancelamento da seleção de contexto",
		},
		// Cenário: Reconhece título editorial da escolha de contexto no catálogo
		{
			relative: "internal/commands/env/use",
			function: "TestUseSelectsCatalogContext",
			title:    "Preserva o contexto selecionado no catálogo",
		},
		// Cenário: Reconhece título editorial das opções do catálogo
		{
			relative: "internal/commands/env/use",
			function: "TestContextPickerListsCatalogContexts",
			title:    "Oferece os contextos cadastrados e preserva a escolha",
		},
		// Cenário: Reconhece título editorial da ajuda de credenciais
		{
			relative: "internal/commands/credentials",
			function: "TestCredentialsHelpDoesNotOpenVault",
			title:    "Exibe comandos de credenciais sem acessar o cofre",
		},
	}

	var events []testEvent

	for _, tc := range cases {
		t.Run(tc.function, func(t *testing.T) {
			pkg := module + "/" + tc.relative

			found, warnings := loadScenarios(root, module, pkg)
			if len(warnings) != 0 {
				t.Fatalf("unexpected source warnings: %v", warnings)
			}

			title, exists := found[tc.function]
			if !exists || title.Title != tc.title || title.ID != "" || len(title.Steps) != 0 ||
				title.Source == "" {
				t.Fatalf("editorial title not associated with test: %+v", title)
			}
		})
		events = append(events, testEvent{
			Package: module + "/" + tc.relative,
			Test:    tc.function,
			Action:  "pass",
		})
	}

	html := renderBDDHTML(t, root, events)

	for _, tc := range cases {
		if !strings.Contains(html, tc.title) || !strings.Contains(html, tc.function) {
			t.Errorf("generated HTML lost the editorial title for %s", tc.function)
		}
	}
}

func TestSourceRejectsPathsOutsideModule(t *testing.T) {
	// Cenário: Recusa fontes externas indicadas por caminhos inválidos ou links
	base := t.TempDir()
	root := filepath.Join(base, "project")

	outside := filepath.Join(base, "outside")
	for _, dir := range []string{root, outside} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}

	const code = "package sample\nfunc TestExternal() {\n// Cenário: Não deve ser importado\n}\n"
	if err := os.WriteFile(filepath.Join(outside, "external_test.go"), []byte(code), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Skipf("links simbólicos indisponíveis: %v", err)
	}

	if err := os.Symlink(filepath.Join(outside, "external_test.go"), filepath.Join(root, "linked_test.go")); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, pkg, want string
	}{
		// Cenário: Recusa travessia para diretório externo
		{"traversal", "sample/../outside", "unsafe module source path"},
		// Cenário: Recusa caminho não canônico
		{"noncanonical", "sample/./linked", "unsafe module source path"},
		// Cenário: Recusa separador de caminho incompatível
		{"backslash", "sample/..\\outside", "unsafe module source path"},
		// Cenário: Recusa diretório apontado para fora da raiz
		{"linked-directory", "sample/linked", "source unavailable"},
		// Cenário: Recusa arquivo Go apontado para fora da raiz
		{"linked-file", "sample", "not a regular Go file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found, notices := loadScenarios(root, "sample", tc.pkg)
			if len(found) != 0 || len(notices) != 1 || !strings.Contains(notices[0], tc.want) {
				t.Fatalf("fonte externa não pode fornecer metadados: %+v / %v", found, notices)
			}
		})
	}
}

func TestSourceDiagnosesUnavailableRoot(t *testing.T) {
	// Cenário: Diagnostica raiz de fontes inexistente sem inventar metadados
	root := filepath.Join(t.TempDir(), "missing")

	found, notices := loadScenarios(root, "sample", "sample")
	if len(found) != 0 || len(notices) != 1 || !strings.Contains(notices[0], "source unavailable") {
		t.Fatalf("raiz indisponível deve produzir diagnóstico: %+v / %v", found, notices)
	}
}

func TestStaticSubtestIgnoresForeignRun(t *testing.T) {
	// Cenário: Não atribui comentários de outro objeto à execução de subteste
	root := createModule(t)

	source := `package sample
import "testing"
type runner struct{}
func (runner) Run(string, func(*testing.T)) {}
func TestExample(t *testing.T) {
    other := runner{}
    other.Run("foreign", func(t *testing.T) {
        // Cenário: Título de operação alheia
    })
    t.Run("real", func(t *testing.T) {
        // Cenário: Título do subteste real
        t.Run("nested", func(t *testing.T) {
            // Cenário: Título do subteste aninhado
        })
    })
}
`
	if err := os.WriteFile(filepath.Join(root, "example_test.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}

	found, notices := loadScenarios(root, "sample", "sample")
	if len(notices) != 0 || len(found) != 2 ||
		found["TestExample/real"].Title != "Título do subteste real" ||
		found["TestExample/real/nested"].Title != "Título do subteste aninhado" {
		t.Fatalf("associação estática incorreta: %+v / %v", found, notices)
	}
}

func TestStaticSubtestDecodesLiteralNames(t *testing.T) {
	// Cenário: Associa títulos a nomes estáticos com escapes e literais brutos

	root := createModule(t)

	code := "package sample\nimport \"testing\"\nfunc TestExample(t *testing.T) {\n" +
		"t.Run(\"with\\x20space\", func(t *testing.T) {\n// Cenário: Nome com espaço escapado\n})\n" +
		"t.Run(`with space raw`, func(t *testing.T) {\n// Cenário: Nome em literal bruto\n})\n}\n"
	if err := os.WriteFile(filepath.Join(root, "literal_test.go"), []byte(code), 0600); err != nil {
		t.Fatal(err)
	}

	found, notices := loadScenarios(root, "sample", "sample")
	if len(notices) != 0 || len(found) != 2 ||
		found["TestExample/with_space"].Title != "Nome com espaço escapado" ||
		found["TestExample/with_space_raw"].Title != "Nome em literal bruto" {
		t.Fatalf("nomes estáticos não associados aos títulos corretos: %+v / %v", found, notices)
	}
}

func TestStaticSubtestIgnoresInvalidLiteral(t *testing.T) {
	// Cenário: Ignora nome estático inválido na AST sem perder os títulos dos demais subtestes
	// Exercita a proteção interna: o parser normalmente rejeita o literal antes desta etapa.

	const (
		filename = "sample_test.go"
		code     = `package sample
import "testing"
func TestExample(t *testing.T) {
	t.Run("invalid", func(t *testing.T) {
		// Cenário: Título que não deve ser associado
	})
	t.Run("valid", func(t *testing.T) {
		// Cenário: Preserva título do subteste válido
	})
}
`
	)

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, filename, code, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}

	fn := file.Decls[1].(*ast.FuncDecl)
	call := fn.Body.List[0].(*ast.ExprStmt).X.(*ast.CallExpr)
	call.Args[0].(*ast.BasicLit).Value = `"\q"`

	found := make(map[string]scenario)
	loadStaticSubtests(fn.Body, fn.Name.Name, file.Comments, fset, filename, found)

	got := found["TestExample/valid"]
	if len(found) != 1 || got.Title != "Preserva título do subteste válido" || got.Source != filename {
		t.Fatalf("invalid literal must not hide or fabricate subtest metadata: %+v", found)
	}
}

func TestSourceSkipsOversizedTestFile(t *testing.T) {
	// Cenário: Preserva metadados legíveis quando outro arquivo excede o limite de leitura

	root := createModule(t)

	code := "package sample\nfunc TestExample() {\n// Cenário: Preserva metadados legíveis\n}\n"
	if err := os.WriteFile(filepath.Join(root, "example_test.go"), []byte(code), 0600); err != nil {
		t.Fatal(err)
	}

	large, err := os.Create(filepath.Join(root, "large_test.go"))
	if err != nil {
		t.Fatal(err)
	}

	truncateErr := large.Truncate(reporting.MaxSourceBytes + 1)

	closeErr := large.Close()
	if truncateErr != nil || closeErr != nil {
		t.Fatalf("prepare oversized source: %v / %v", truncateErr, closeErr)
	}

	found, notices := loadScenarios(root, "sample", "sample")
	if len(found) != 1 || found["TestExample"].Title != "Preserva metadados legíveis" ||
		len(notices) != 1 || !strings.Contains(notices[0], "large_test.go") ||
		!strings.Contains(notices[0], "size limit") {
		t.Fatalf("oversized source must not hide other metadata: %+v / %v", found, notices)
	}
}

func TestSourceRejectsNonPortableNames(t *testing.T) {
	// Cenário: Rejeita caminhos de pacotes incompatíveis e preserva metadados de fontes portáveis

	root := createModule(t)

	got, notices := loadScenarios(root, "sample", "sample/NUL")
	if len(got) != 0 || len(notices) != 1 || !strings.Contains(notices[0], "unsafe module source path") {
		t.Fatalf("reserved package must be rejected before reading: %+v / %v", got, notices)
	}

	if runtime.GOOS == "windows" {
		// O sistema não permite criar o arquivo inválido usado a seguir.
		return
	}

	valid := "package sample\nfunc TestGood() {\n// Cenário: Preserva fonte portável\n}\n"
	invalid := "package sample\nfunc TestBad() {\n// Cenário: Não deve ser carregado\n}\n"

	if err := os.WriteFile(filepath.Join(root, "good_test.go"), []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "bad?_test.go"), []byte(invalid), 0600); err != nil {
		t.Fatal(err)
	}

	got, notices = loadScenarios(root, "sample", "sample")
	if len(got) != 1 || got["TestGood"].Title != "Preserva fonte portável" ||
		len(notices) != 1 || !strings.Contains(notices[0], "bad?_test.go: unsafe module source path") {
		t.Fatalf("nonportable source must not hide valid metadata: %+v / %v", got, notices)
	}
}

func TestSourcePreservesReadableMetadata(t *testing.T) {
	// Cenário: Preserva títulos de arquivos legíveis quando outro fonte não pode ser lido
	root := createModule(t)

	code := "package sample\nfunc TestExample() {\n// Cenário: Preserva metadados legíveis\n}\n"
	if err := os.WriteFile(filepath.Join(root, "example_test.go"), []byte(code), 0600); err != nil {
		t.Fatal(err)
	}

	blocked := filepath.Join(root, "blocked_test.go")
	if err := os.WriteFile(blocked, []byte(code), 0000); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(blocked, 0600); err != nil {
			t.Error(err)
		}
	})

	if _, err := os.ReadFile(blocked); err == nil {
		t.Skip("ambiente permite leitura mesmo sem permissão de arquivo")
	} else if !os.IsPermission(err) {
		t.Fatal(err)
	}

	found, notices := loadScenarios(root, "sample", "sample")
	if len(found) != 1 || found["TestExample"].Source != "example_test.go" ||
		found["TestExample"].Title != "Preserva metadados legíveis" ||
		len(notices) != 1 || !strings.Contains(notices[0], "blocked_test.go") ||
		!strings.Contains(notices[0], "source unavailable") {
		t.Fatalf("fonte indisponível não deve ocultar os demais metadados: %+v / %v", found, notices)
	}
}

func realBDDModule(t *testing.T) (string, string) {
	t.Helper()

	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}

	module, err := readModule(root)
	if err != nil {
		t.Fatal(err)
	}

	return root, module
}

func renderBDDHTML(t *testing.T, root string, events []testEvent) string {
	t.Helper()

	output := filepath.Join(t.TempDir(), "tests.html")
	if err := Generate(root, writeEvents(t, events...), "", output); err != nil {
		t.Fatal(err)
	}

	body, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}

	return string(body)
}

func containsBDDHTMLMetadata(html, id, name, title, source string) bool {
	return strings.Contains(html, id) && strings.Contains(html, name) &&
		strings.Contains(html, title) && strings.Contains(html, source)
}

func countBDDPrefixes(id string, expected, counts map[string]int) bool {
	matched := false

	for prefix := range expected {
		if strings.HasPrefix(id, prefix) {
			counts[prefix]++
			matched = true
		}
	}

	return matched
}

func firstBDDPrefix(id string, expected map[string]int) string {
	for prefix := range expected {
		if strings.HasPrefix(id, prefix) {
			return prefix
		}
	}

	return ""
}

func collectPilotBDDScenarios(t *testing.T, scenarios map[string]scenario, byID map[string]pilotBDDSource, pkg string) {
	t.Helper()

	for name, data := range scenarios {
		if data.ID == "" {
			continue
		}

		if previous, exists := byID[data.ID]; exists {
			t.Fatalf("duplicated BDD identifier %s in %s and %s", data.ID, previous.name, name)
		}

		byID[data.ID] = pilotBDDSource{name: name, pkg: pkg, title: data.Title}
	}
}

func collectListAndSearchBDDScenarios(t *testing.T, scenarios map[string]scenario, seen map[string]locatedBDDSource, pkg string, listCount, searchCount *int, events *[]testEvent) {
	t.Helper()

	for name, data := range scenarios {
		if data.ID == "" {
			continue
		}

		if previous, exists := seen[data.ID]; exists {
			t.Fatalf("duplicate BDD identifier %s: %s and %s", data.ID, previous.name, name)
		}

		if data.Title == "" || data.Source == "" || len(data.Steps) < 2 {
			t.Fatalf("incomplete BDD metadata for %s: %+v", data.ID, data)
		}

		seen[data.ID] = locatedBDDSource{name: name, pkg: pkg, title: data.Title, source: data.Source}
		if strings.HasPrefix(data.ID, "LOG-LIST-") {
			(*listCount)++

			*events = append(*events, testEvent{Package: pkg, Test: name, Action: "pass"})
		}

		if strings.HasPrefix(data.ID, "LOG-SEARCH-") {
			(*searchCount)++

			*events = append(*events, testEvent{Package: pkg, Test: name, Action: "pass"})
		}
	}
}

func collectProviderAndSharedBDDScenarios(t *testing.T, scenarios map[string]scenario, seen map[string]locatedBDDSource, pkg string, expected, counts map[string]int, events *[]testEvent) {
	t.Helper()

	for name, data := range scenarios {
		if data.ID == "" {
			continue
		}

		if previous, exists := seen[data.ID]; exists {
			t.Fatalf("duplicate scenario ID %s: %s and %s", data.ID, previous.name, name)
		}

		if len(data.Steps) < 2 || data.Title == "" || data.Source == "" {
			t.Fatalf("incomplete BDD description for %s: %+v", data.ID, data)
		}

		seen[data.ID] = locatedBDDSource{name: name, pkg: pkg, title: data.Title, source: data.Source}
		for prefix := range expected {
			if strings.HasPrefix(data.ID, prefix) {
				counts[prefix]++

				*events = append(*events, testEvent{Package: pkg, Test: name, Action: "pass"})
			}
		}
	}
}

func collectCoreBDDScenarios(t *testing.T, scenarios map[string]scenario, found map[string]coreBDDSource, pkg string, expected, counts map[string]int, events *[]testEvent) {
	t.Helper()

	for testName, data := range scenarios {
		if data.ID == "" {
			continue
		}

		if previous, duplicate := found[data.ID]; duplicate {
			t.Fatalf("duplicate core scenario ID %s: %s and %s", data.ID, previous.testName, testName)
		}

		if data.Title == "" || data.Source == "" || len(data.Steps) < 2 {
			t.Fatalf("incomplete BDD metadata in %s: %+v", testName, data)
		}

		found[data.ID] = coreBDDSource{testName: testName, title: data.Title, source: data.Source}
		matchedPrefix := countBDDPrefixes(data.ID, expected, counts)

		if !matchedPrefix {
			t.Fatalf("unexpected core scenario identifier %s", data.ID)
		}

		*events = append(*events, testEvent{Package: pkg, Test: testName, Action: "pass"})
	}
}

func collectStrictInventoryBDDScenarios(t *testing.T, scenarios map[string]scenario, found map[string]inventoryBDDSource, pkg string, expected, counts map[string]int, events *[]testEvent, incompleteMessage, unexpectedMessage string) {
	t.Helper()

	for name, data := range scenarios {
		if data.ID == "" {
			continue
		}

		if previous, duplicate := found[data.ID]; duplicate {
			t.Fatalf("duplicate BDD identifier %s: %s and %s", data.ID, previous.name, name)
		}

		if data.Title == "" || data.Source == "" || len(data.Steps) < 2 {
			t.Fatalf(incompleteMessage, data.ID, data)
		}

		matched := countBDDPrefixes(data.ID, expected, counts)

		if !matched {
			t.Fatalf(unexpectedMessage, data.ID)
		}

		found[data.ID] = inventoryBDDSource{name: name, title: data.Title, file: data.Source}
		*events = append(*events, testEvent{Package: pkg, Test: name, Action: "pass"})
	}
}

func collectSelectedBDDScenarios(t *testing.T, scenarios map[string]scenario, found map[string]plainBDDSource, pkg string, expected, counts map[string]int, events *[]testEvent, duplicateMessage, incompleteMessage string) {
	t.Helper()

	for name, data := range scenarios {
		group := firstBDDPrefix(data.ID, expected)

		if group == "" {
			continue
		}

		if prior, duplicate := found[data.ID]; duplicate {
			t.Fatalf(duplicateMessage, data.ID, prior.name, name)
		}

		if data.Title == "" || data.Source == "" || len(data.Steps) < 2 {
			t.Fatalf(incompleteMessage, data.ID, data)
		}

		counts[group]++
		found[data.ID] = plainBDDSource{name, data.Title, data.Source}
		*events = append(*events, testEvent{Package: pkg, Test: name, Action: "pass"})
	}
}

func assertProviderAndSharedBDDHTML(t *testing.T, html string, seen map[string]locatedBDDSource, expected map[string]int) {
	t.Helper()

	for id, item := range seen {
		found := firstBDDPrefix(id, expected) != ""

		if !found {
			continue
		}

		if !containsBDDHTMLMetadata(html, id, item.name, item.title, item.source) {
			t.Errorf("HTML lost scenario metadata for %s: %+v", id, item)
		}
	}
}

func collectGetBDDScenarios(t *testing.T, scenarios map[string]scenario, found map[string]plainBDDSource, pkg string, expected, counts map[string]int, events *[]testEvent) {
	t.Helper()

	for name, data := range scenarios {
		if data.ID == "" {
			continue
		}

		if previous, duplicate := found[data.ID]; duplicate {
			t.Fatalf("duplicate BDD identifier %s: %s and %s", data.ID, previous.name, name)
		}

		if data.Title == "" || data.Source == "" || len(data.Steps) < 2 {
			t.Fatalf("incomplete scenario metadata %s: %+v", data.ID, data)
		}

		group := firstBDDPrefix(data.ID, expected)

		if group == "" {
			t.Fatalf("unexpected BDD identifier in logs get: %s", data.ID)
		}

		counts[group]++
		found[data.ID] = plainBDDSource{name, data.Title, data.Source}
		*events = append(*events, testEvent{Package: pkg, Test: name, Action: "pass"})
	}
}

func assertPlainScenarioMetadata(t *testing.T, found map[string]scenario) {
	t.Helper()

	plain := found["TestTechnical"]
	if plain.ID != "" || plain.Title != "Preserva o nome informado no formulário" ||
		len(plain.Steps) != 0 || plain.Source != "internal/core/files/titles_test.go" {
		t.Fatalf("technical title became BDD or lost its source: %+v", plain)
	}

	bdd := found["TestBDD"]
	if bdd.ID != "CORE-FILES-099" || bdd.Title != "Impede acesso indevido" || len(bdd.Steps) != 3 {
		t.Fatalf("BDD identity changed: %+v", bdd)
	}

	sub := found["TestSubtest/with_option"]
	if sub.ID != "" || sub.Title != "Preserva a opção no subteste" || len(sub.Steps) != 0 {
		t.Fatalf("static subtest title was not preserved: %+v", sub)
	}

	if _, exists := found["TestWithoutTitle"]; exists {
		t.Fatal("missing comments must fall back to the Go test name")
	}

	if _, exists := found["TestEmptyTitle"]; exists {
		t.Fatal("an empty editorial title must not suppress the fallback")
	}
}

func assertPlainScenarioResults(t *testing.T, got map[string]reportCase, found map[string]scenario) {
	t.Helper()

	plain, bdd, sub := found["TestTechnical"], found["TestBDD"], found["TestSubtest/with_option"]

	if got["TestTechnical"].Name != plain.Title || got["TestTechnical"].Identifier != "" {
		t.Fatalf("plain title missing: %+v", got["TestTechnical"])
	}

	if got["TestWithoutTitle"].Name != "Without Title" || got["TestEmptyTitle"].Name != "Empty Title" {
		t.Fatalf("technical fallback was lost: %+v", got)
	}

	if got["TestBDD"].Identifier != bdd.ID || len(got["TestBDD"].Steps) != 3 {
		t.Fatalf("BDD result changed: %+v", got["TestBDD"])
	}

	if got["TestSubtest/with_option"].Name != sub.Title {
		t.Fatalf("static subtest title missing: %+v", got["TestSubtest/with_option"])
	}
}
