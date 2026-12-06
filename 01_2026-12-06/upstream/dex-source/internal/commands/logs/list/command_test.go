package list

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

	"dex/internal/commands/logs/shared"
	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/commands/logs/shared/testdata/testfixture"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

func TestListQueriesTwoServersAndSumsBytes(t *testing.T) {
	// Cenário: LOG-LIST-001 — Consolida metadados de dois servidores
	// Dado um inventário com dois servidores de logs
	// Quando a listagem real for executada em JSON
	// Então deve consultar ambos em ordem e consolidar três arquivos e 220 bytes
	// E deve encerrar as sessões sem abrir o conteúdo dos logs

	prepareListInventory(t)
	options, clients, calls := listSourcesFixture(t)

	out, err := runRealisticList(t, options)
	if err != nil {
		t.Fatal(err)
	}

	var response Result
	if err := json.Unmarshal([]byte(out), &response); err != nil {
		t.Fatalf("resposta JSON inválida: %v / %s", err, out)
	}

	assertTwoServerListResult(t, response)

	if len(*calls) != 2 || (*calls)[0] != "dev-a" || (*calls)[1] != "dev-b" {
		t.Fatalf("todos os servidores devem ser consultados em ordem: %v", *calls)
	}

	for _, client := range clients {
		if client.opened != 0 || client.closed != 1 {
			t.Fatalf("listagem de metadados não pode abrir conteúdo e deve encerrar sessão: %+v", client)
		}
	}
}

func TestListReservesLimitForLastServer(t *testing.T) {
	// Cenário: LOG-LIST-015 — Distribui o limite sem excluir o último servidor
	// Dado dois servidores com arquivos e limite global de resultados
	// Quando a listagem distribuir o orçamento entre as fontes
	// Então deve consultar ambos os servidores, incluir o último e encerrar suas sessões

	prepareListInventory(t)
	options, clients, calls := listSourcesFixture(t)
	options.MaxResults = 2

	out, err := runRealisticList(t, options)
	if err != nil {
		t.Fatal(err)
	}

	var response Result
	if err := json.Unmarshal([]byte(out), &response); err != nil {
		t.Fatal(err)
	}

	if response.Servers != 2 || len(*calls) != 2 || response.Files != 2 ||
		len(response.Entries) != 2 {
		t.Fatalf("limite deve reservar ao menos um resultado para o último servidor: %+v / %v", response, *calls)
	}

	if clients["dev-b"].closed != 1 {
		t.Fatal("servidor final deve ser consultado e ter sessão encerrada")
	}

	found := false

	for _, entry := range response.Entries {
		if entry.Server == "dev-b" {
			found = true
		}
	}

	if !found {
		t.Fatalf("o primeiro servidor consumiu todo o orçamento: %+v", response.Entries)
	}
}

func TestListFailureClosesConnection(t *testing.T) {
	// Cenário: LOG-LIST-016 — Propaga falha de consulta sem anunciar sucesso
	// Dado um servidor que falha ao consultar uma pasta
	// Quando a listagem tentar obter seus registros
	// Então deve encerrar a conexão e não produzir JSON de sucesso

	prepareListInventory(t)
	options, clients, _ := listSourcesFixture(t)
	delete(clients["dev-a"].listings, "/var/log/a")

	out, err := runRealisticList(t, options)
	if err == nil || !strings.Contains(err.Error(), "pasta inexistente") ||
		clients["dev-a"].closed != 1 || strings.Contains(out, "\"status\": \"success\"") {
		t.Fatalf("falha de origem não pode gerar JSON de sucesso e deve encerrar sessão: %v / %s", err, out)
	}
}

func TestListRejectsLimitBelowServerCount(t *testing.T) {
	// Cenário: LOG-LIST-017 — Exige orçamento suficiente para os servidores
	// Dado um limite global inferior ao número de servidores selecionados
	// Quando a listagem validar o orçamento
	// Então deve rejeitar o limite antes de estabelecer conexões

	prepareListInventory(t)
	options, _, calls := listSourcesFixture(t)
	options.MaxResults = 1

	_, err := runRealisticList(t, options)
	if err == nil || !strings.Contains(err.Error(), "pelo menos a quantidade de servidores") ||
		len(*calls) != 0 {
		t.Fatalf("orçamento impossível deve ser rejeitado antes de conectar: %v / %v", err, *calls)
	}
}

func TestListCancellationSkipsConnections(t *testing.T) {
	// Cenário: LOG-LIST-002 — Respeita cancelamento antes das conexões
	// Dado um contexto já cancelado para a listagem
	// Quando o comando for executado
	// Então deve retornar o erro de cancelamento
	// E não deve tentar conectar a nenhum servidor

	prepareListInventory(t)
	options, _, calls := listSourcesFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("no-input", true, "")
	root.PersistentFlags().Bool("verbose", false, "")
	root.AddCommand(&cobra.Command{Use: "list", RunE: func(c *cobra.Command, _ []string) error { return options.run(c) }})
	root.SetArgs([]string{"list"})
	root.SetOut(new(bytes.Buffer))

	err := root.ExecuteContext(ctx)
	if !errors.Is(err, context.Canceled) || len(*calls) != 0 {
		t.Fatalf("contexto cancelado deve impedir conexões: %v / %v", err, *calls)
	}
}

func TestListPreservesCSVMarkdownAndTable(t *testing.T) {
	for _, format := range []string{
		// Cenário: Mantém cabeçalho e registros da listagem CSV
		"csv",
		// Cenário: Mantém metadados completos da listagem Markdown
		"md",
		// Cenário: Conclui listagem em tabela sem códigos ANSI
		"table",
	} {
		t.Run(format, func(t *testing.T) {
			prepareListInventory(t)
			options, _, _ := listSourcesFixture(t)
			options.Format = format

			out, err := runRealisticList(t, options)
			if err != nil {
				t.Fatal(err)
			}

			for _, want := range []string{"SystemOut.log", "SystemErr.log"} {
				if !strings.Contains(out, want) {
					t.Fatalf("formato %s não apresentou %q: %s", format, want, out)
				}
			}

			assertListOutputFormat(t, format, out)
		})
	}
}

func TestListPreservesProgressFailureAndClosesSessions(t *testing.T) {
	// Cenário: Propaga falha de progresso após consulta e encerra sessões remotas

	prepareListInventory(t)
	options, clients, calls := listSourcesFixture(t)
	options.Format = "table"
	cmd := &cobra.Command{Use: "list"}
	cmd.SetContext(context.Background())

	writer := &terminalfixture.RejectedOutput{Fragment: "Tamanhos dos arquivos conferidos"}
	cmd.SetOut(writer)

	err := options.run(cmd)
	if !errors.Is(err, io.ErrClosedPipe) || !writer.Failed || len(*calls) != 2 {
		t.Fatalf("falha não preservada: %v / %v", err, *calls)
	}

	for name, client := range clients {
		if client.closed != 1 {
			t.Fatalf("sessão %s não encerrada uma vez: %d", name, client.closed)
		}
	}
}

func prepareListInventory(t *testing.T) {
	t.Helper()
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("DEX_ORGS_DIR", "")
	t.Setenv("DEX_CLIENTS_DIR", "")
	manifest := testfixture.Write(t, "equipe", "app", "development",
		testfixture.Server{ID: "dev-a", Host: "192.0.2.10", Roots: []string{"/var/log/a"}},
		testfixture.Server{ID: "dev-b", Host: "192.0.2.11", Roots: []string{"/var/log/b"}},
	)
	t.Setenv("DEX_CONFIG", manifest)
}

func runRealisticList(t *testing.T, options *Options) (string, error) {
	t.Helper()

	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("no-input", false, "")
	root.PersistentFlags().Bool("verbose", false, "")
	root.AddCommand(&cobra.Command{Use: "list", RunE: func(c *cobra.Command, _ []string) error { return options.run(c) }})

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"list"})
	err := root.Execute()

	return out.String(), err
}

func listSourcesFixture(t *testing.T) (*Options, map[string]*fakeClient, *[]string) {
	t.Helper()

	timestamp := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	clients := map[string]*fakeClient{
		"dev-a": {listings: map[string][]remote.Entry{
			"/var/log/a": {
				{Name: "SystemOut.log", Path: "/var/log/a/SystemOut.log", Size: 120, Modified: timestamp},
				{Name: "SystemErr.log", Path: "/var/log/a/SystemErr.log", Size: 30, Modified: timestamp},
			},
		}},
		"dev-b": {listings: map[string][]remote.Entry{
			"/var/log/b": {
				{Name: "SystemOut.log", Path: "/var/log/b/SystemOut.log", Size: 70, Modified: timestamp},
			},
		}},
	}
	calls := new([]string)
	options := &Options{Format: "json", MaxResults: 4, Depth: 0,
		Selection: shared.Selection{Project: "app", Env: "development"}}
	options.connectRemote = func(_ context.Context, source inventory.Source, _ credentials.Vault, _ bool) (remote.Client, error) {
		*calls = append(*calls, source.Name)

		client := clients[source.Name]
		if client == nil {
			t.Fatalf("inventário aponta fonte não simulada: %s", source.Name)
		}

		return client, nil
	}

	return options, clients, calls
}

func assertTwoServerListResult(t *testing.T, response Result) {
	t.Helper()

	if response.Status != "success" || !response.RemoteChecked ||
		response.Servers != 2 || response.Files != 3 || response.Directories != 0 ||
		response.TotalBytes != 220 || response.Truncated || len(response.Entries) != 3 {
		t.Fatalf("resultado não corresponde à consulta dos dois servidores: %+v", response)
	}
}

func assertListOutputFormat(t *testing.T, format, out string) {
	t.Helper()

	switch format {
	case "csv":
		records, err := csv.NewReader(strings.NewReader(out)).ReadAll()
		if err != nil || len(records) != 4 || records[0][0] != "SERVIDOR" {
			t.Fatalf("CSV deve conter cabeçalho e três registros: %v / %+v", err, records)
		}
	case "md":
		if !strings.Contains(out, "| SERVIDOR |") || !strings.Contains(out, "/var/log/a/SystemOut.log") {
			t.Fatalf("Markdown deve preservar metadados completos: %s", out)
		}
	case "table":
		if !strings.Contains(out, "Listagem concluída") ||
			strings.Contains(out, "\x1b[") {
			t.Fatalf("tabela deve concluir a operação sem códigos ANSI: %s", out)
		}
	}
}
