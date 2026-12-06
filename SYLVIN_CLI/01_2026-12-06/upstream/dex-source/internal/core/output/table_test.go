package output

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type unwritableOutput struct {
	calls int
	cause error
}

type failingOutput struct {
	chamada int
	failAt  int
	cause   error
}

func TestCSVQuotesEscapesAndProtectsFormulaCells(t *testing.T) {
	// Cenário: CORE-OUTPUT-001 — Protege células CSV contra fórmulas e separadores
	// Dadas linhas CSV com uma fórmula e texto contendo separador
	// Quando os registros forem escritos com ponto e vírgula
	// Então deve neutralizar a fórmula como texto
	// E deve delimitar corretamente o valor que contém o separador

	var b bytes.Buffer

	cols := []Column{{Key: "name", Title: "Nome"}, {Key: "note", Title: "Observação"}}

	rows := []Row{{"name": "servidor-01", "note": "=HYPERLINK(\"x\")"}, {"name": "servidor-02", "note": "a;b"}}
	if err := Write(&b, "csv", cols, rows, ';'); err != nil {
		t.Fatal(err)
	}

	got := b.String()
	if !strings.Contains(got, "'=HYPERLINK") || !strings.Contains(got, "\"a;b\"") {
		t.Fatalf("unsafe or invalid CSV: %s", got)
	}
}

func TestCSVPropagatesHeaderWriteFailure(t *testing.T) {
	// Cenário: CORE-OUTPUT-003 — Propaga erro ao gravar cabeçalho CSV
	// Dado um destino que falha durante escrita do cabeçalho
	// Quando o relatório CSV for emitido
	// Então deve preservar a causa e não declarar publicação concluída

	cause := errors.New("destino da exportação desconectado")
	out := &unwritableOutput{cause: cause}

	err := Write(out, "csv", []Column{
		{Key: "conteudo", Title: strings.Repeat("T", 8192)},
	}, nil, ';')
	if !errors.Is(err, cause) || out.calls == 0 {
		t.Fatalf("falha na gravação de cabeçalho não pode ser mascarada: %v", err)
	}
}

func TestCSVPropagatesRowWriteFailure(t *testing.T) {
	// Cenário: CORE-OUTPUT-004 — Propaga erro durante linha de dados CSV
	// Dado um escritor que falha ao emitir registros do CSV
	// Quando o relatório tentar publicar uma linha
	// Então deve preservar o erro sem informar conclusão

	cause := errors.New("arquivo de exportação sem espaço")
	out := &unwritableOutput{cause: cause}

	err := Write(out, "csv", []Column{
		{Key: "conteudo", Title: "Conteúdo"},
	}, []Row{{"conteudo": strings.Repeat("L", 8192)}}, ';')
	if !errors.Is(err, cause) || out.calls == 0 {
		t.Fatalf("falha durante escrita da linha deve impedir publicação do relatório: %v", err)
	}
}

func TestReportRejectsInvalidFormatBeforeWrite(t *testing.T) {
	// Cenário: CORE-OUTPUT-005 — Valida formato e colunas antes da saída
	// Dado um relatório com formato ou colunas incompatíveis
	// Quando as opções forem validadas
	// Então deve recusar a entrada sem escrever conteúdo

	cause := errors.New("gravação proibida")

	for _, tc := range []struct {
		name, format string
		columns      []Column
		sep          rune
	}{
		// Cenário: Recusa saída sem colunas antes de escrever
		{"sem colunas", "csv", nil, ','},
		// Cenário: Recusa quebra de linha como separador CSV
		{"separador de linha", "csv", []Column{{Key: "nome", Title: "Nome"}}, '\n'},
		// Cenário: Recusa retorno de carro como separador CSV
		{"separador de retorno", "csv", []Column{{Key: "nome", Title: "Nome"}}, '\r'},
		// Cenário: Recusa aspas como separador CSV
		{"separador de aspas", "csv", []Column{{Key: "nome", Title: "Nome"}}, '"'},
		// Cenário: Recusa formato XML não suportado antes de escrever
		{"unsupported format", "xml", []Column{{Key: "nome", Title: "Nome"}}, ','},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writer := &failingOutput{failAt: 1, cause: cause}

			err := Write(writer, tc.format, tc.columns, []Row{{"nome": "servidor"}}, tc.sep)
			if err == nil || writer.chamada != 0 {
				t.Fatalf("entrada inválida deve falhar antes de escrever: %v / %d", err, writer.chamada)
			}
		})
	}
}

func TestReportPropagatesOutputFailures(t *testing.T) {
	// Cenário: CORE-OUTPUT-006 — Não oculta falha do destino de relatório
	// Dado um destino de saída que retorna erro de escrita
	// Quando o relatório for publicado
	// Então deve propagar a causa sem apresentar sucesso parcial

	cause := errors.New("stdout encerrado pelo consumidor")
	columns := []Column{{Key: "nome", Title: "Nome"}}
	rows := []Row{{"nome": "servidor-01"}}

	for _, tc := range []struct {
		name, format string
		failAt       int
	}{
		// Cenário: Propaga erro de escrita do JSON
		{"json", "json", 1},
		// Cenário: Propaga erro de escrita do CSV
		{"csv", "csv", 1},
		// Cenário: Propaga erro ao escrever cabeçalho Markdown
		{"markdown cabecalho", "md", 1},
		// Cenário: Propaga erro ao escrever linha Markdown
		{"markdown linha", "markdown", 2},
		// Cenário: Propaga erro ao escrever cabeçalho da tabela
		{"tabela cabecalho", "table", 1},
		// Cenário: Propaga erro ao escrever linha da tabela
		{"tabela linha", "text", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writer := &failingOutput{failAt: tc.failAt, cause: cause}

			err := Write(writer, tc.format, columns, rows, ';')
			if !errors.Is(err, cause) {
				t.Fatalf("falha de saída deve ser propagada, sem sucesso parcial: %v", err)
			}
		})
	}
}

func TestCSVProtectsFormulaCellsWithDefaultSeparator(t *testing.T) {
	// Cenário: CORE-OUTPUT-007 — Impede execução de fórmulas ao abrir CSV
	// Dado uma célula cujo valor começa por expressão de planilha
	// Quando o CSV for serializado
	// Então deve escapar o valor para não ser interpretado como fórmula

	var out strings.Builder

	err := Write(&out, "csv", []Column{{Key: "campo", Title: "Campo"}},
		[]Row{{"campo": "  +SUM(A1:A2)"}}, 0)
	if err != nil {
		t.Fatal(err)
	}

	// A proteção preserva os espaços originais e acrescenta apóstrofo.
	if !strings.Contains(out.String(), "'  +SUM") {
		t.Fatalf("expressão de planilha não pode ser avaliada como fórmula: %q", out.String())
	}
}

func TestCSVReportProtectsFormulasAndPreservesRows(t *testing.T) {
	// Cenário: CORE-OUTPUT-008 — Preserva linhas do CSV sanitizando células de fórmula
	// Dado um relatório com células de fórmula e registros comuns
	// Quando o CSV for construído
	// Então deve conservar os dados e neutralizar as expressões executáveis

	for _, value := range []string{
		// Cenário: Neutraliza fórmula CSV iniciada por sinal de igualdade
		"=SOMA(1;2)",
		// Cenário: Neutraliza fórmula CSV iniciada por sinal de adição
		"+1+1",
		// Cenário: Neutraliza fórmula CSV iniciada por sinal de subtração
		"-3+4",
		// Cenário: Neutraliza fórmula CSV iniciada por arroba
		"@SUM(A1:A2)",
	} {
		t.Run(value, func(t *testing.T) {
			var output bytes.Buffer

			columns := []Column{{Key: "name", Title: "SERVIDOR"}, {Key: "value", Title: "VALOR"}}

			rows := []Row{{"name": "host-a", "value": value}}
			if err := Write(&output, "csv", columns, rows, ','); err != nil {
				t.Fatal(err)
			}

			records, err := csv.NewReader(&output).ReadAll()
			if err != nil || len(records) != 2 || records[1][1] != "'"+value {
				t.Fatalf("o CSV não pode permitir fórmula executável ao abrir em planilhas: %v / %+v", err, records)
			}
		})
	}
}

func TestMarkdownReportEscapesPathsAndControls(t *testing.T) {
	// Cenário: CORE-OUTPUT-009 — Sanitiza controles e caracteres especiais no Markdown
	// Dado um relatório com barras, pipes e controles de terminal
	// Quando a tabela Markdown for emitida
	// Então deve escapar delimitadores e remover controles sem perder dados úteis

	var output bytes.Buffer

	columns := []Column{{Key: "path", Title: "CAMINHO"}, {Key: "message", Title: "DESCRIÇÃO"}}

	rows := []Row{{"path": "/logs/a|b\\c.log", "message": "erro\nna linha\x1b[31m"}}
	if err := Write(&output, "md", columns, rows, ','); err != nil {
		t.Fatal(err)
	}

	value := output.String()
	if !strings.Contains(value, "a\\|b") || !strings.Contains(value, "\\\\c.log") ||
		strings.Contains(value, "\x1b") || strings.Contains(value, "erro\nna linha") {
		t.Fatalf("Markdown deve escapar tabelas e remover controles de terminal: %s", value)
	}
}

func TestJSONReportIncludesOnlyContractFields(t *testing.T) {
	// Cenário: CORE-OUTPUT-002 — Restringe saída JSON às colunas autorizadas
	// Dadas colunas declaradas e uma linha com atributo sensível extra
	// Quando o resultado JSON for gerado
	// Então deve incluir somente as colunas declaradas
	// E não deve publicar o conteúdo sensível adicional

	var output bytes.Buffer

	columns := []Column{{Key: "path", Title: "CAMINHO"}, {Key: "bytes", Title: "BYTES"}}

	rows := []Row{{"path": "/logs/SystemOut.log", "bytes": "123456789", "password": "valor-proibido"}}
	if err := Write(&output, "json", columns, rows, ','); err != nil {
		t.Fatal(err)
	}

	var results []map[string]string
	if err := json.Unmarshal(output.Bytes(), &results); err != nil {
		t.Fatal(err)
	}

	if len(results) != 1 || len(results[0]) != 2 ||
		results[0]["path"] != "/logs/SystemOut.log" || results[0]["bytes"] != "123456789" ||
		strings.Contains(output.String(), "valor-proibido") {
		t.Fatalf("a saída JSON deve conter apenas colunas autorizadas: %+v", results)
	}
}
func TestMarkdownEscapesPipes(t *testing.T) {
	// Cenário: Escapa barras verticais ao gerar tabelas Markdown
	var b bytes.Buffer
	if err := Write(&b, "md", []Column{{Key: "name", Title: "Nome"}}, []Row{{"name": "a|b"}}, ','); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(b.String(), "a\\|b") {
		t.Fatalf("markdown not escaped: %s", b.String())
	}
}
func TestJSONIncludesNamedColumnsOnly(t *testing.T) {
	// Cenário: Exibe no JSON apenas as colunas declaradas
	var b bytes.Buffer
	if err := Write(&b, "json", []Column{{Key: "name", Title: "Nome"}}, []Row{{"name": "s01", "secret": "NEVER"}}, ','); err != nil {
		t.Fatal(err)
	}

	if strings.Contains(b.String(), "NEVER") || !strings.Contains(b.String(), "\"name\"") {
		t.Fatalf("unexpected JSON output: %s", b.String())
	}
}

func TestTableReportAlignsColumnsWithoutControls(t *testing.T) {
	// Cenário: Alinha colunas da tabela sem códigos de controle do terminal
	var output bytes.Buffer

	cols := []Column{{Key: "server", Title: "SERVIDOR"}, {Key: "value", Title: "MENSAGEM"}}

	rows := []Row{{"server": "host-a", "value": "ERROR\x1b[31m id=31764866876\norigem"}}
	if err := Write(&output, "table", cols, rows, ','); err != nil {
		t.Fatal(err)
	}

	value := output.String()
	if strings.Contains(value, "\x1b") || strings.Contains(value, "ERROR\n") ||
		!strings.Contains(value, "31764866876") || !strings.Contains(value, "SERVIDOR") {
		t.Fatalf("a tabela deve preservar o dado útil sem controles de terminal: %q", value)
	}
}

func TestReportRejectsInvalidColumnsAndSeparator(t *testing.T) {
	for _, scenario := range []struct {
		name, format string
		columns      []Column
		separator    rune
		want         string
	}{
		// Cenário: Identifica ausência de colunas na saída
		{"sem colunas", "csv", nil, ',', "nenhuma coluna de saída informada"},
		// Cenário: Identifica separador CSV de quebra de linha inválido
		{"separador de nova linha", "csv", []Column{{Key: "a", Title: "A"}}, '\n', "separador CSV inválido"},
		// Cenário: Identifica aspas como separador CSV inválido
		{"separador de aspas", "csv", []Column{{Key: "a", Title: "A"}}, '"', "separador CSV inválido"},
		// Cenário: Identifica formato de saída não suportado
		{"unsupported format", "xml", []Column{{Key: "a", Title: "A"}}, ',', "formato de saída"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var output bytes.Buffer

			err := Write(&output, scenario.format, scenario.columns, nil, scenario.separator)
			if err == nil || !strings.Contains(err.Error(), scenario.want) {
				t.Fatalf("contrato de saída inválido deve falhar: %v", err)
			}
		})
	}
}

func (o *unwritableOutput) Write([]byte) (int, error) {
	o.calls++
	return 0, o.cause
}

func (w *failingOutput) Write(p []byte) (int, error) {
	w.chamada++
	if w.chamada >= w.failAt {
		return 0, w.cause
	}

	return len(p), nil
}
