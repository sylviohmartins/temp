package get

import (
	"bytes"
	"context"
	terminalfixture "dex/internal/commands/kit/testdata/testfixture"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	getservice "dex/internal/commands/logs/get/service"
	"dex/internal/core/ui"
)

type failingJSONWriter struct{ cause error }

var _ io.Writer = failingJSONWriter{}

func TestGetEmptyResultsOmitZip(t *testing.T) {
	// Cenário: LOG-GET-024 — Não anuncia ZIP sem eventos selecionados
	// Dado uma coleta que não encontra eventos no filtro
	// Quando o resultado textual for exibido
	// Então deve informar ausência de publicação sem inventar arquivo ZIP

	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&capturedOutput)

	o := &Options{Format: "table"}

	result := getservice.Result{
		Status: "success", Mode: "events", Archive: "zip",
		Candidates: 2, Completed: 0, Skipped: 2, Output: "/tmp/dex-qa/sem-resultados",
		SourceBytes: 1 << 20,
	}
	if err := o.output(cmd, result, time.Now().Add(-time.Second), true); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	for _, want := range []string{
		"Coleta concluída · sem correspondências",
		"Arquivos      0 de 2 coletados · 2 sem correspondência",
		"Compactação   ZIP não gerado (sem conteúdo correspondente)",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("resultado vazio sem informação %q: %s", want, got)
		}
	}

	if strings.Contains(got, "ZIP · 0 B no pacote") || strings.Contains(got, "Duração total:") {
		t.Fatalf("resultado vazio inventou pacote ou repetiu a duração: %s", got)
	}
}

func TestGetJSONErrorPreservesPublishedZip(t *testing.T) {
	// Cenário: LOG-GET-025 — Preserva ZIP publicado e limpeza pendente em JSON de erro
	// Dado um ZIP já publicado cuja limpeza posterior falhou
	// Quando o resultado de falha for renderizado em JSON
	// Então deve preservar causa, pacote e limpeza pendente sem misturar saída textual

	var out bytes.Buffer

	cmd := &cobra.Command{Use: "get"}
	cmd.SetOut(&out)

	cause := errors.New("ZIP publicado, mas não foi possível remover /tmp/coletas/.dex-123.zip.part")
	result := publishedPackageWithCleanupFailure()

	err := (&Options{Format: "json"}).reportCollectionFailure(cmd, nil, result, time.Now(), false, cause)
	if !errors.Is(err, cause) {
		t.Fatalf("a CLI deve continuar terminando com erro mesmo após emitir JSON: %v", err)
	}

	var decoded getservice.Result
	if jsonErr := json.Unmarshal(out.Bytes(), &decoded); jsonErr != nil {
		t.Fatalf("stdout deve conter somente um JSON válido: %q / %v", out.String(), jsonErr)
	}

	if decoded.Status != "failed" || decoded.Error != cause.Error() ||
		decoded.ArchivePath != result.ArchivePath || decoded.ArchiveSHA256 != result.ArchiveSHA256 ||
		decoded.CleanupPath != result.CleanupPath || decoded.WrittenBytes != result.WrittenBytes ||
		decoded.Completed != 1 || len(decoded.Files) != 1 ||
		decoded.Files[0].Destination != result.ArchivePath {
		t.Fatalf("falha de limpeza não deve apagar dados de um ZIP já publicado: %+v", decoded)
	}

	if strings.Contains(out.String(), "Coleta concluída") || strings.Contains(out.String(), "ZIP publicado antes da falha") {
		t.Fatalf("JSON não pode ser misturado com linhas de terminal: %s", out.String())
	}
}

func TestGetErrorShowsPublishedPackageWithoutSuccess(t *testing.T) {
	// Cenário: LOG-GET-026 — Apresenta pacote preservado sem declarar sucesso
	// Dado uma falha depois da publicação de um pacote íntegro
	// Quando o terminal renderizar o diagnóstico
	// Então deve identificar pacote e limpeza pendente sem anunciar coleta concluída

	t.Setenv("NO_COLOR", "1")

	var out bytes.Buffer

	cmd := &cobra.Command{Use: "get"}
	cmd.SetOut(&out)
	progress := ui.NewProgress(&out)
	progress.Heading("Coletando logs", "app / development")
	progress.Start("Finalizando e verificando integridade do ZIP")

	cause := errors.New("falha ao remover temporário /tmp/coletas/.dex-123.zip.part")
	result := publishedPackageWithCleanupFailure()
	err := (&Options{Format: "table"}).reportCollectionFailure(cmd, progress, result, time.Now(), false, cause)

	var reported *ui.ReportedError
	if !errors.As(err, &reported) || !errors.Is(err, cause) {
		t.Fatalf("terminal deve registrar falha sem ocultar causa: %v", err)
	}

	rendered := out.String()
	for _, want := range []string{
		"Coleta não concluída", "falha ao remover temporário",
		"ZIP publicado antes da falha", "Pacote        " + result.ArchivePath,
		"Compactação   2.0 KiB no pacote", "SHA-256       " + result.ArchiveSHA256,
		"Temporário    " + result.CleanupPath, "remoção não confirmada",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("terminal deve identificar pacote e limpeza pendente (%q): %s", want, rendered)
		}
	}

	if strings.Contains(rendered, "Coleta concluída") || strings.Contains(rendered, "nenhum arquivo publicado") {
		t.Fatalf("falha posterior à publicação não pode ser confundida com sucesso ou ausência de pacote: %s", rendered)
	}
}

func TestGetEarlyFailureOmitsArtifacts(t *testing.T) {
	// Cenário: LOG-GET-027 — Omitir artefatos inexistentes em falha anterior à publicação
	// Dado uma coleta interrompida antes de criar pacote ou temporário
	// Quando o resultado de erro for exibido em texto e JSON
	// Então deve preservar causa e não informar arquivos que não existem

	for _, format := range []string{
		// Cenário: Omite artefatos inexistentes no relatório textual de falha
		"table",
		// Cenário: Omite campos opcionais de artefatos inexistentes no JSON de falha
		"json",
	} {
		t.Run(format, func(t *testing.T) {
			t.Setenv("NO_COLOR", "1")

			var out bytes.Buffer

			cmd := &cobra.Command{Use: "get"}
			cmd.SetOut(&out)

			cause := context.Canceled
			result := getservice.Result{Status: "running", Archive: "zip", Output: "/tmp/coletas"}

			err := (&Options{Format: format}).reportCollectionFailure(cmd, nil, result, time.Now(), false, cause)
			if !errors.Is(err, cause) {
				t.Fatalf("cancelamento deve continuar identificável: %v", err)
			}

			if strings.Contains(out.String(), "Pacote        ") ||
				strings.Contains(out.String(), "Temporário    ") ||
				strings.Contains(out.String(), "ZIP publicado antes da falha") {
				t.Fatalf("erro anterior à publicação não deve inventar artefatos: %s", out.String())
			}

			if format == "json" {
				assertGetEarlyFailureJSON(t, &out, cause)
			}
		})
	}
}

func TestGetJSONWriteFailurePreservesCollectionError(t *testing.T) {
	// Cenário: LOG-GET-028 — Preserva erro da coleta junto à falha de escrita JSON
	// Dado uma coleta que falha e uma saída JSON indisponível
	// Quando o comando tentar registrar o diagnóstico estruturado
	// Então deve preservar as duas causas sem ocultar o erro original

	collectErr := errors.New("transferência não concluída")
	writeErr := errors.New("stdout indisponível")
	cmd := &cobra.Command{Use: "get"}
	cmd.SetOut(failingJSONWriter{cause: writeErr})

	err := (&Options{Format: "json"}).reportCollectionFailure(cmd, nil,
		publishedPackageWithCleanupFailure(), time.Now(), false, collectErr)
	if !errors.Is(err, collectErr) || !errors.Is(err, writeErr) {
		t.Fatalf("falha de stdout não pode ocultar falha original: %v", err)
	}
}

func TestGetCSVPreservesPathsBytesChecksum(t *testing.T) {
	// Cenário: LOG-GET-029 — Preserva metadados de transferência no CSV
	// Dado um resultado de coleta com servidor, caminho, bytes e checksum
	// Quando a saída CSV for produzida
	// Então deve ser legível e preservar os campos necessários para automações

	result := getservice.Result{Status: "success", Archive: "raw",
		Files: []getservice.FileResult{
			{Server: "servidor-a", Source: "/logs/JVM/SystemOut.log", Destination: "/tmp/coletas/JVM/SystemOut.log", OriginalBytes: 123456, WrittenBytes: 789, Events: 3, SHA256: "sha-ficticio-123"},
			{Server: "servidor-b", Source: "/logs/JVM/SystemErr.log", Destination: "/tmp/coletas/JVM/SystemErr.log", OriginalBytes: 420, WrittenBytes: 420, Events: 0, SHA256: "sha-ficticio-456"},
		},
	}

	var out bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&out)

	if err := (&Options{Format: "csv"}).output(cmd, result, time.Now(), false); err != nil {
		t.Fatal(err)
	}

	records, err := csv.NewReader(strings.NewReader(out.String())).ReadAll()
	if err != nil {
		t.Fatalf("saída CSV deve ser legível por parser padrão: %v", err)
	}

	if len(records) != 3 || records[0][0] != "SERVIDOR" || records[0][5] != "GRAVADO (B)" ||
		records[1][0] != "servidor-a" || records[1][1] != "/logs/JVM/SystemOut.log" ||
		records[1][4] != "123456" || records[1][5] != "789" ||
		records[1][6] != "3" || records[1][7] != "sha-ficticio-123" ||
		records[2][0] != "servidor-b" {
		t.Fatalf("CSV deve preservar informações para automações: %+v", records)
	}
}

func TestGetPreviewShowsSourcesWithoutTransfers(t *testing.T) {
	// Cenário: LOG-GET-030 — Não atribui transferências à prévia estruturada
	// Dado um plano offline com servidores e filtros configurados
	// Quando a prévia for renderizada em formatos estruturados
	// Então deve mostrar escopo sem declarar bytes ou transferências concluídas

	result := getservice.Result{Status: "planned", DryRun: true, Archive: "raw",
		Servers: []getservice.Server{
			{ID: "host-a", Address: "192.0.2.10", Protocol: "sftp"},
			{ID: "host-b", Address: "192.0.2.11", Protocol: "sftp"},
		},
	}

	for _, format := range []string{
		// Cenário: Exibe origens na prévia CSV sem declarar transferências
		"csv",
		// Cenário: Exibe origens na prévia Markdown sem declarar transferências
		"md",
	} {
		t.Run(format, func(t *testing.T) {
			var out bytes.Buffer

			cmd := &cobra.Command{}
			cmd.SetOut(&out)

			if err := (&Options{Format: format, DryRun: true}).output(cmd, result, time.Now(), false); err != nil {
				t.Fatal(err)
			}

			text := out.String()
			for _, expected := range []string{"host-a", "host-b", "prévia offline", "192.0.2.10", "192.0.2.11"} {
				if !strings.Contains(text, expected) {
					t.Fatalf("prévia %s incompleta: %s", format, text)
				}
			}

			if strings.Contains(text, "SHA-256") && strings.Contains(text, "sha-ficticio") {
				t.Fatal("a prévia não deve afirmar que bytes foram copiados")
			}
		})
	}
}

func TestGetJSONPreservesTypedResult(t *testing.T) {
	// Cenário: LOG-GET-031 — Mantém contrato tipado e bytes no JSON
	// Dado um resultado de coleta com arquivos e status conhecidos
	// Quando a resposta JSON for serializada
	// Então deve preservar caminhos, volumes e estado em dados estruturados

	var out bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&out)

	result := getservice.Result{Status: "success", Context: "equipe/app/development",
		Completed: 1, WrittenBytes: 2048, Archive: "zip", ArchivePath: "/tmp/arquivo.zip",
		ArchiveSHA256: "sha256-123", Files: []getservice.FileResult{{OriginalBytes: 4096, WrittenBytes: 2048}},
	}
	if err := (&Options{Format: "json"}).output(cmd, result, time.Now(), false); err != nil {
		t.Fatal(err)
	}

	var decoded getservice.Result
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}

	if decoded.Status != "success" || decoded.Context != result.Context || decoded.Completed != 1 ||
		decoded.WrittenBytes != 2048 || decoded.ArchivePath != result.ArchivePath ||
		len(decoded.Files) != 1 || decoded.Files[0].OriginalBytes != 4096 {
		t.Fatalf("o JSON não pode perder bytes, caminhos ou status: %+v", decoded)
	}
}

func TestGetSummaryShowsSeparateVolumes(t *testing.T) {
	// Cenário: Apresenta volumes separados no resumo da coleta
	t.Setenv("NO_COLOR", "1")

	var out bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&out)

	options := &Options{Format: "table"}

	result := getservice.Result{
		Status: "success", Mode: "events", Archive: "zip",
		Candidates: 2, Completed: 2, Events: 137,
		SourceBytes: 1 << 20, SelectedBytes: 60 << 10, WrittenBytes: 4 << 10,
		Output:      "/tmp/dex-qa/coleta",
		ArchivePath: "/tmp/dex-qa/coleta/exemplo.zip", ArchiveSHA256: "abcdef",
		Warnings: []string{"2 eventos sem data identificável foram mantidos"},
	}
	if err := options.output(cmd, result, time.Now().Add(-2*time.Second), false); err != nil {
		t.Fatal(err)
	}

	got := out.String()
	for _, want := range []string{
		"  ✓ Coleta concluída", "Arquivos      2 de 2 coletados",
		"Eventos       137 selecionados", "Compactação   ZIP · 4.0 KiB no pacote",
		"Selecionado   60.0 KiB antes da compactação",
		"Origem        1.0 MiB antes dos filtros",
		"Destino       /tmp/dex-qa/coleta",
		"SHA-256       abcdef",
		"2 eventos sem data identificável foram mantidos",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("resumo incompleto (%q):\n%s", want, got)
		}
	}

	if strings.Contains(got, "60.0 KiB selecionados") {
		t.Fatalf("o resumo não deve misturar o selecionado com o pacote: %s", got)
	}
}

func TestGetPreviewAvoidsDuplicateCompletionWarning(t *testing.T) {
	// Cenário: Evita avisos de conclusão duplicados na prévia
	t.Setenv("NO_COLOR", "1")

	var capturedOutput bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&capturedOutput)

	o := &Options{Format: "table", DryRun: true}

	result := getservice.Result{
		Status: "planned", DryRun: true, Servers: []getservice.Server{{Address: "192.0.2.29"}},
		Warnings: []string{
			"Nenhuma conexão ou transferência foi executada.",
			"Sem --output, uma coleta real usará pasta temporária privada, criada somente após a confirmação.",
		},
	}
	if err := o.output(cmd, result, time.Now(), false); err != nil {
		t.Fatal(err)
	}

	got := capturedOutput.String()
	if !strings.Contains(got, "Plano pronto · 1 servidor · sem conexão remota ou transferência") ||
		!strings.Contains(got, "Sem --output") {
		t.Fatalf("prévia não informa o plano e o destino: %s", got)
	}

	if strings.Contains(got, "Nenhuma conexão ou transferência foi executada.") {
		t.Fatalf("aviso duplicado: %s", got)
	}
}

func TestGetZipSummarySeparatesCompressedBytes(t *testing.T) {
	// Cenário: Diferencia volume compactado do original no resumo ZIP
	result := getservice.Result{
		Status: "success", Mode: "events", Archive: "zip", ArchivePath: "/tmp/coletas/dex-logs.zip",
		ArchiveSHA256: "hash-do-pacote", Candidates: 2, Completed: 1, Skipped: 1, SourceBytes: 10000,
		SelectedBytes: 5000, WrittenBytes: 1000, Events: 2, Output: "/tmp/coletas",
	}

	rendered := renderCollection(t, Options{Format: "table"}, result)
	for _, expected := range []string{
		"Coleta concluída", "1 de 2 coletados", "1 sem correspondência", "2 selecionados",
		"Compactação   ZIP", "Selecionado", "Origem", "Pacote", "hash-do-pacote",
	} {
		if !strings.Contains(rendered, expected) {
			t.Fatalf("resumo ZIP precisa diferenciar volume origem, selecionado e pacote: falta %q: %s", expected, rendered)
		}
	}
}

func TestGetEmptyZipSummaryOmitsPackage(t *testing.T) {
	// Cenário: Não anuncia pacote ZIP em resumo de coleta vazia
	result := getservice.Result{
		Status: "success", Mode: "events", Archive: "zip", Candidates: 1, Skipped: 1,
		Output: "/tmp/coletas", Warnings: []string{"Nenhuma correspondência no período"},
	}

	rendered := renderCollection(t, Options{Format: "table"}, result)
	for _, expected := range []string{"sem correspondências", "ZIP não gerado", "Nenhuma correspondência no período"} {
		if !strings.Contains(rendered, expected) {
			t.Fatalf("consulta vazia deve explicar ausência de pacote: %q: %s", expected, rendered)
		}
	}

	if strings.Contains(rendered, "Pacote        /") {
		t.Fatalf("ZIP vazio não pode gerar destino fictício: %s", rendered)
	}
}

func TestGetRawSummaryShowsFileAndSize(t *testing.T) {
	// Cenário: Exibe nome e tamanho do arquivo original no resumo
	result := getservice.Result{
		Status: "success", Mode: "files", Archive: "raw", Candidates: 1, Completed: 1,
		WrittenBytes: 2048, SourceBytes: 2048, Output: "/tmp/coletas",
		Files: []getservice.FileResult{{
			Source: "/logs/servico.log", Destination: "/tmp/coletas/servico.log", WrittenBytes: 2048,
			SHA256: "sha256-do-arquivo",
		}},
	}

	rendered := renderCollection(t, Options{Format: "table"}, result)
	if !strings.Contains(rendered, "Volume") ||
		!strings.Contains(rendered, "/tmp/coletas/servico.log") ||
		!strings.Contains(rendered, "sha256-do-arquivo") ||
		strings.Contains(rendered, "Compactação") ||
		strings.Contains(rendered, "Eventos") {
		t.Fatalf("cópia integral não pode ser apresentada como ZIP ou filtragem de eventos: %s", rendered)
	}
}

func TestGetNoOutputSummaryOmitsDestination(t *testing.T) {
	// Cenário: Omite destino quando nenhuma saída foi produzida
	rendered := renderCollection(t, Options{Format: "table"}, getservice.Result{
		Mode: "files", Archive: "raw", Candidates: 0, Completed: 0,
	})
	if !strings.Contains(rendered, "nenhum arquivo publicado") {
		t.Fatalf("operação sem arquivos e sem destino não pode inventar pacote: %s", rendered)
	}
}

func TestGetWarningsAvoidDuplicateLabels(t *testing.T) {
	// Cenário: Evita repetir rótulos na apresentação dos avisos
	result := getservice.Result{
		Status: "success", Mode: "events", Archive: "raw",
		Warnings: []string{"  ", "Nenhuma conexão ou transferência foi executada.",
			"Servidor inacessível", "Servidor inacessível", "  Outro aviso  ", "Outro aviso"},
	}

	rendered := renderCollection(t, Options{Format: "table"}, result)
	if strings.Count(rendered, "Servidor inacessível") != 1 ||
		strings.Count(rendered, "Outro aviso") != 1 ||
		!strings.Contains(rendered, "Nenhuma conexão ou transferência") {
		t.Fatalf("avisos em execução real devem ser deduplicados, não suprimidos: %s", rendered)
	}
}

func TestGetPreviewDeduplicatesWarnings(t *testing.T) {
	// Cenário: Consolida avisos repetidos na prévia
	result := getservice.Result{
		DryRun: true, Status: "planned", Servers: []getservice.Server{
			{ID: "app-a", Address: "192.0.2.10"}, {ID: "app-b", Address: "192.0.2.20"},
		},
		Warnings: []string{"Nenhuma conexão ou transferência foi executada.",
			"Autenticação pendente", "Autenticação pendente"},
	}

	rendered := renderCollection(t, Options{Format: "table", DryRun: true}, result)
	if !strings.Contains(rendered, "2 servidores") ||
		strings.Count(rendered, "Autenticação pendente") != 1 ||
		strings.Count(rendered, "sem conexão remota ou transferência") != 1 ||
		strings.Contains(rendered, "Nenhuma conexão ou transferência foi executada.") {
		t.Fatalf("prévia deve exibir estado offline sem duplicar avisos: %s", rendered)
	}
}

func TestGetCSVLabelsZipAndRawDifferently(t *testing.T) {
	// Cenário: Diferencia arquivos compactados e originais na saída CSV
	result := getservice.Result{
		Archive: "zip", Files: []getservice.FileResult{{
			Server: "app-a", Source: "/logs/app.log", ArchiveEntry: "192.0.2.10/app.log",
			WrittenBytes: 1024, OriginalBytes: 4096, SHA256: "hash-da-entrada",
		}},
	}

	csv := renderCollection(t, Options{Format: "csv"}, result)
	if !strings.Contains(csv, "CONTEÚDO (B)") || !strings.Contains(csv, "192.0.2.10/app.log") ||
		!strings.Contains(csv, "hash-da-entrada") {
		t.Fatalf("CSV com pacote deve apresentar bytes anteriores à compressão: %s", csv)
	}

	result.Archive = "raw"

	raw := renderCollection(t, Options{Format: "csv"}, result)
	if !strings.Contains(raw, "GRAVADO (B)") || strings.Contains(raw, "CONTEÚDO (B)") {
		t.Fatalf("CSV raw deve indicar bytes gravados: %s", raw)
	}
}

func TestGetMarkdownDistinguishesZipBytes(t *testing.T) {
	// Cenário: Distingue bytes compactados e originais na saída Markdown
	var out bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&out)

	result := getservice.Result{Status: "success", Archive: "zip",
		Files: []getservice.FileResult{{
			Server: "servidor-a", Source: "/logs/SystemOut.log",
			Destination: "/tmp/coletas/pacote.zip", ArchiveEntry: "192.0.2.10/SystemOut.log.events.log",
			OriginalBytes: 654321, WrittenBytes: 1250, Events: 12, SHA256: "abcdef123",
		}},
	}
	if err := (&Options{Format: "md"}).output(cmd, result, time.Now(), false); err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"CONTEÚDO (B)", "ENTRADA ZIP", "192.0.2.10/SystemOut.log.events.log",
		"/tmp/coletas/pacote.zip", "654321", "1250", "12", "abcdef123",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("Markdown incompleto (%s): %s", want, out.String())
		}
	}

	if strings.Contains(out.String(), "GRAVADO (B)") {
		t.Fatal("ZIP não deve identificar bytes descompactados como volume gravado")
	}
}

func TestGetRawSummaryShowsChecksumWithoutDuplicateWarnings(t *testing.T) {
	// Cenário: Exibe checksum de arquivos originais sem repetir avisos
	t.Setenv("NO_COLOR", "1")

	var out bytes.Buffer

	cmd := &cobra.Command{}
	cmd.SetOut(&out)

	result := getservice.Result{Status: "success", Mode: "files", Archive: "raw",
		Candidates: 1, Completed: 1, WrittenBytes: 100, SourceBytes: 100,
		Output: "/tmp/coletas", Files: []getservice.FileResult{{Destination: "/tmp/coletas/arquivo.log", SHA256: "digest-123"}},
		Warnings: []string{"", " ", "aviso de amostragem", "aviso de amostragem", "atenção ao volume"},
	}
	if err := (&Options{Format: "table"}).output(cmd, result, time.Now(), false); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), "Arquivo       /tmp/coletas/arquivo.log") ||
		!strings.Contains(out.String(), "SHA-256       digest-123") ||
		strings.Count(out.String(), "aviso de amostragem") != 1 ||
		strings.Count(out.String(), "atenção ao volume") != 1 {
		t.Fatalf("saída raw deve mostrar arquivo e checksum sem duplicar avisos: %s", out.String())
	}
}

func TestGetTextWriteFailure(t *testing.T) {
	// Cenário: Propaga falha ao apresentar resultado textual
	// Dado um destino de saída indisponível
	// Quando a coleta ou sua prévia apresentar o resultado
	// Então deve preservar o erro de escrita

	cause := errors.New("stdout indisponível")
	cmd := &cobra.Command{Use: "get"}
	cmd.SetOut(failingJSONWriter{cause: cause})

	for _, dryRun := range []bool{false, true} {
		err := (&Options{Format: "table", DryRun: dryRun}).output(cmd, getservice.Result{}, time.Now(), false)
		if !errors.Is(err, cause) {
			t.Fatalf("falha de escrita não propagada: %v", err)
		}
	}
}

func TestGetTextWriteFailurePreservesCollectionError(t *testing.T) {
	// Cenário: Preserva erro da coleta junto à falha de escrita textual
	// Dado um pacote publicado antes de uma falha de limpeza
	// Quando a saída do diagnóstico estiver indisponível
	// Então deve preservar ambas as causas

	cause := errors.New("falha de limpeza")
	writeErr := errors.New("stdout indisponível")
	cmd := &cobra.Command{Use: "get"}
	cmd.SetOut(failingJSONWriter{cause: writeErr})

	err := (&Options{Format: "table"}).reportCollectionFailure(cmd, nil, publishedPackageWithCleanupFailure(), time.Now(), false, cause)
	if !errors.Is(err, cause) || !errors.Is(err, writeErr) {
		t.Fatalf("falha operacional e falha de escrita devem ser preservadas: %v", err)
	}
}

func TestGetPreservesFailuresInWarningsAndTemporaryHint(t *testing.T) {
	// Cenário: Propaga falha dos avisos e preserva a causa da coleta interrompida

	cmd := &cobra.Command{Use: "get"}
	options := &Options{Format: "table"}
	writer := &terminalfixture.RejectedOutput{Fragment: "aviso de coleta"}
	cmd.SetOut(writer)

	err := options.output(cmd, getservice.Result{Warnings: []string{"aviso de coleta"}}, time.Now(), false)
	if !errors.Is(err, io.ErrClosedPipe) || !writer.Failed {
		t.Fatalf("aviso indisponível não propagado: %v", err)
	}

	cause := errors.New("coleta interrompida")
	writer = &terminalfixture.RejectedOutput{Fragment: "Dados de coleta temporária"}
	cmd.SetOut(writer)

	err = options.reportCollectionFailure(cmd, nil, getservice.Result{Temporary: true, Output: t.TempDir()}, time.Now(), false, cause)
	if !errors.Is(err, cause) || !errors.Is(err, io.ErrClosedPipe) || !writer.Failed {
		t.Fatalf("causas da falha não preservadas: %v", err)
	}
}

func assertGetEarlyFailureJSON(t *testing.T, out *bytes.Buffer, cause error) {
	t.Helper()

	var decoded getservice.Result
	if jsonErr := json.Unmarshal(out.Bytes(), &decoded); jsonErr != nil ||
		decoded.Status != "failed" || decoded.Error != cause.Error() ||
		decoded.ArchivePath != "" || decoded.CleanupPath != "" {
		t.Fatalf("JSON de falha anterior à publicação deve preservar estado: %+v / %v", decoded, jsonErr)
	}

	if strings.Contains(out.String(), "cleanup_path") || strings.Contains(out.String(), "archive_path") {
		t.Fatalf("campos opcionais de publicação inexistente devem ser omitidos: %s", out.String())
	}
}

func renderCollection(t *testing.T, options Options, result getservice.Result) string {
	t.Helper()
	t.Setenv("NO_COLOR", "1")

	var buffer bytes.Buffer

	cmd := &cobra.Command{Use: "get"}
	cmd.SetOut(&buffer)

	if err := options.output(cmd, result, time.Now(), false); err != nil {
		t.Fatal(err)
	}

	return buffer.String()
}

func publishedPackageWithCleanupFailure() getservice.Result {
	return getservice.Result{
		Status: "running", Mode: "files", Archive: "zip",
		Output: "/tmp/coletas", Candidates: 1, Completed: 1,
		ArchivePath:   "/tmp/coletas/dex-logs.zip",
		ArchiveSHA256: "sha256-do-zip",
		CleanupPath:   "/tmp/coletas/.dex-123.zip.part",
		WrittenBytes:  2048, SelectedBytes: 4096, SourceBytes: 4096,
		Files: []getservice.FileResult{{
			Server: "servidor-a", Source: "/logs/app.log",
			ArchiveEntry:  "192.0.2.10/app.log",
			Destination:   "/tmp/coletas/dex-logs.zip",
			OriginalBytes: 4096, WrittenBytes: 4096,
		}},
	}
}

func (w failingJSONWriter) Write([]byte) (int, error) { return 0, w.cause }
