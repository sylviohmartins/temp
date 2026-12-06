package list

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"dex/internal/commands/logs/shared"
	"dex/internal/core/ui"
	"dex/internal/shared/inventory"
)

// O contexto controlado cancela somente ao entrar na espera da etapa
// escolhida. As etapas anteriores usam o mesmo temporizador de produção.
type cancelAtStage struct {
	context.Context
	calls, stage    int
	aberto, fechado chan struct{}
}

func TestListPrepareCancellationStopsNextStage(t *testing.T) {
	// Cenário: LOG-LIST-041 — Interrompe preparação na etapa cancelada
	// Dado um contexto cancelado durante etapa da listagem
	// Quando a preparação tentar prosseguir
	// Então deve preservar o cancelamento sem avançar para a etapa seguinte

	for _, tc := range []struct {
		name  string
		stage int
	}{
		// Cenário: Interrompe antes de validar os parâmetros da listagem
		{"validando parâmetros", 1},
		// Cenário: Interrompe durante a seleção de projeto e ambiente
		{"selecionando projeto e ambiente", 2},
		// Cenário: Interrompe durante a verificação da permissão de leitura
		{"conferindo permissões de leitura", 3},
		// Cenário: Interrompe durante a validação dos caminhos autorizados
		{"verificando caminhos autorizados", 4},
		// Cenário: Interrompe antes de autenticar a listagem real
		{"verificando autenticação para execução real", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prepareListInventory(t)
			animated := testAnimatedProgress(t)
			closed := make(chan struct{})
			close(closed)
			ctx := &cancelAtStage{
				Context: context.Background(), stage: tc.stage,
				aberto: make(chan struct{}), fechado: closed,
			}
			root := &cobra.Command{Use: "dex"}
			root.PersistentFlags().Bool("no-input", true, "")
			root.PersistentFlags().Bool("json", false, "")
			root.PersistentFlags().Bool("verbose", false, "")

			cmd := &cobra.Command{Use: "list"}
			root.AddCommand(cmd)
			cmd.SetContext(ctx)
			stages := &listStages{cmd: cmd, progress: animated, terminal: true, demo: true}
			opts := &Options{
				Format: "table", DryRun: tc.stage != 5, Depth: 0, MaxResults: 100,
				Selection: shared.Selection{Project: "app", Env: "development"},
			}

			_, _, err := opts.prepare(cmd, stages, "")
			if !errors.Is(err, context.Canceled) || ctx.calls != tc.stage {
				t.Fatalf("cancelamento na etapa %d não pode avançar à próxima: chamadas=%d / %v",
					tc.stage, ctx.calls, err)
			}
		})
	}
}

func TestListPrepareResolvesServerWithoutEnvironment(t *testing.T) {
	// Cenário: LOG-LIST-042 — Resolve ambiente usando servidor selecionado
	// Dado uma seleção explícita de servidor sem ambiente informado
	// Quando a preparação resolver o contexto
	// Então deve identificar o servidor e mostrar o endereço antes da consulta

	prepareListInventory(t)

	opts := &Options{
		Format: "table", DryRun: true, MaxResults: 100, Depth: 0,
		Selection: shared.Selection{Project: "app", Server: "192.0.2.10"},
	}

	output, err := prepareListStages(t, opts)
	if err != nil {
		t.Fatalf("servidor cadastrado deve identificar o ambiente automaticamente: %v / %s", err, output)
	}

	if !strings.Contains(output, "192.0.2.10") ||
		!strings.Contains(output, "Parâmetros validados") {
		t.Fatalf("cabeçalho deve indicar o servidor escolhido antes de resolver o ambiente: %s", output)
	}
}

func TestListSelectionValidatesBeforeInventory(t *testing.T) {
	// Cenário: LOG-LIST-043 — Valida filtros antes de solicitar seleção interativa
	// Dado um filtro regex inválido
	// Quando a preparação tentar selecionar a origem
	// Então deve rejeitar os parâmetros sem abrir formulário de inventário

	asked := false
	o := &Options{Format: "table", Depth: 0, MaxResults: 100, Name: "["}
	o.resolveSelection = func(*cobra.Command) (inventory.Context, []inventory.Source, error) {
		asked = true
		selected, sources := interactiveSelectionSources()

		return selected, sources, nil
	}

	_, err := prepareInteractiveSelection(t, o)
	if err == nil || asked || !strings.Contains(err.Error(), "expressão regular inválida") {
		t.Fatalf("validação local deve bloquear seleção antes de solicitar entrada: %v / perguntou=%t", err, asked)
	}
}

func TestListSelectionPropagatesInventoryFailure(t *testing.T) {
	// Cenário: LOG-LIST-044 — Propaga falha do inventário antes da conexão
	// Dado um formulário executado e um catálogo que retorna erro
	// Quando a origem de logs for resolvida
	// Então deve preservar a falha sem declarar permissões verificadas

	cause := errors.New("organização sem manifesto de fontes")
	asked := 0
	o := &Options{Format: "table", Depth: 0, MaxResults: 100}
	o.resolveSelection = func(*cobra.Command) (inventory.Context, []inventory.Source, error) {
		asked++
		return inventory.Context{}, nil, cause
	}

	output, err := prepareInteractiveSelection(t, o)
	if !errors.Is(err, cause) || asked != 1 ||
		strings.Contains(output, "Permissões de leitura verificadas") {
		t.Fatalf("seleção inválida não pode avançar para conexão: %v / solicitações=%d / %s", err, asked, output)
	}
}

func TestListSelectionShowsAuthorizedContext(t *testing.T) {
	// Cenário: LOG-LIST-045 — Apresenta contexto autorizado após seleção interativa
	// Dado um servidor escolhido pelo formulário e permissões válidas
	// Quando a seleção interativa for concluída
	// Então deve mostrar a identidade da origem e seguir as validações

	selected, sources := interactiveSelectionSources()
	o := &Options{Format: "table", Depth: 0, MaxResults: 100, DryRun: true}
	o.resolveSelection = func(*cobra.Command) (inventory.Context, []inventory.Source, error) {
		return selected, sources, nil
	}

	output, err := prepareInteractiveSelection(t, o)
	if err != nil || !strings.Contains(output, "192.0.2.10") ||
		!strings.Contains(output, "Listando logs") {
		t.Fatalf("seleção confirmada deve apresentar destino e realizar validações: %v / %s", err, output)
	}
}

func TestListSelectionRejectsRevokedReadPermission(t *testing.T) {
	// Cenário: LOG-LIST-046 — Bloqueia consulta após revogação de leitura
	// Dado uma origem selecionada cuja permissão de leitura foi revogada
	// Quando a preparação revalidar a autorização
	// Então deve impedir o acesso à origem

	selected, sources := interactiveSelectionSources()
	sources[0].Access.Read = false
	o := &Options{Format: "table", Depth: 0, MaxResults: 100}
	o.resolveSelection = func(*cobra.Command) (inventory.Context, []inventory.Source, error) {
		return selected, sources, nil
	}

	_, err := prepareInteractiveSelection(t, o)
	if err == nil || !strings.Contains(err.Error(), "não permite leitura") {
		t.Fatalf("seleção interativa não pode ignorar revogação do inventário: %v", err)
	}
}

func TestListPreviewAllowsMissingRemoteCredentials(t *testing.T) {
	// Cenário: LOG-LIST-047 — Distingue credencial obrigatória na consulta real e na prévia
	// Dado um inventário com fonte sem credencial remota
	// Quando prévia e listagem real forem preparadas
	// Então deve permitir prévia offline e bloquear a operação real
	// Subteste: "execution" — Bloqueia listagem real sem credenciais remotas
	// Subteste: "preview" — Permite prévia offline sem credenciais remotas

	selected, sources := interactiveSelectionSources()
	sources[0].Auth = nil

	for _, dryRun := range []bool{true, false} {
		t.Run(map[bool]string{true: "preview", false: "execution"}[dryRun], func(t *testing.T) {
			o := &Options{Format: "table", Depth: 0, MaxResults: 100, DryRun: dryRun}
			o.resolveSelection = func(*cobra.Command) (inventory.Context, []inventory.Source, error) {
				return selected, sources, nil
			}

			_, err := prepareInteractiveSelection(t, o)
			if dryRun && err != nil {
				t.Fatalf("prévia não pode exigir credenciais de rede: %v", err)
			}

			if !dryRun && (err == nil || !strings.Contains(err.Error(), "configure a autenticação")) {
				t.Fatalf("listagem remota sem credencial deve ser bloqueada: %v", err)
			}
		})
	}
}

func TestListPrepareFailuresSkipRemoteQueries(t *testing.T) {
	// Cenário: LOG-LIST-048 — Interrompe preparação inválida antes de consultar servidores
	// Dado um inventário ou parâmetros com pré-condições inválidas
	// Quando o comando preparar a listagem
	// Então deve retornar erro sem anunciar conexão ou resultado concluído

	cases := []struct {
		name            string
		changeInventory func(string) string
		file            string
		configure       func(*Options)
		want            string
	}{
		// Cenário: Interrompe preparação diante de filtro inválido
		{
			name:      "invalid regex",
			configure: func(o *Options) { o.Name = "[" },
			want:      "expressão regular inválida",
		},
		// Cenário: Recusa ambiente sem fontes de logs
		{
			name:      "unknown environment",
			configure: func(o *Options) { o.Selection.Env = "production" },
			want:      "nenhuma origem de logs",
		},
		// Cenário: Recusa listagem quando a permissão é revogada
		{
			name: "read access revoked",
			changeInventory: func(s string) string {
				return strings.Replace(s, "actions: [list, get, search]", "actions: [get, search]", 1)
			},
			file: "logs.yaml",
			want: "nenhuma origem de logs",
		},
		// Cenário: Recusa caminho fora das raízes autorizadas
		{
			name:      "path outside allowed roots",
			configure: func(o *Options) { o.Path = "/segredo/fora-do-projeto" },
			want:      "não está autorizado",
		},
		// Cenário: Recusa categoria FFDC sem perfil WAS
		{
			name:      "category without WAS profile",
			configure: func(o *Options) { o.Category = "ffdc" },
			want:      "perfil WAS",
		},
		// Cenário: Recusa configuração de autenticação inválida
		{
			name: "missing authentication",
			changeInventory: func(s string) string {
				return strings.Replace(s, "auth: {", "invalid_auth: {", 1)
			},
			file: "connections.yaml",
			want: "schema",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prepareListInventory(t)

			if tc.changeInventory != nil {
				changeListPreparationInventory(t, tc.file, tc.changeInventory)
			}

			opts := &Options{
				Format: "table", MaxResults: 100, Depth: 0,
				Selection: shared.Selection{Project: "app", Env: "development"},
			}
			if tc.configure != nil {
				tc.configure(opts)
			}

			output, err := prepareListStages(t, opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("preparação deve rejeitar %q: erro %v, saída %q", tc.name, err, output)
			}

			if strings.Contains(output, "Conectado ao servidor") ||
				strings.Contains(output, "Listagem concluída") {
				t.Fatalf("falha local não pode declarar conexão ou sucesso: %q", output)
			}
		})
	}
}

func TestListPreparePreviewDoesNotRequireAuth(t *testing.T) {
	// Cenário: LOG-LIST-049 — Não exige chave SSH para visualizar prévia
	// Dado uma origem com autenticação remota indisponível
	// Quando a prévia offline for executada
	// Então deve mostrar o plano sem alegar conexão remota

	prepareListInventory(t)

	opts := &Options{
		Format: "table", DryRun: true, MaxResults: 100, Depth: 0,
		Selection: shared.Selection{Project: "app", Env: "development"},
	}

	output, err := prepareListStages(t, opts)
	if err != nil {
		t.Fatalf("prévia offline deve funcionar sem chave SSH: %v / %q", err, output)
	}

	if strings.Contains(output, "Conectado ao servidor") ||
		strings.Contains(output, "Logs remotos listados") {
		t.Fatalf("prévia não pode declarar operações remotas: %q", output)
	}
}

func TestListHeaderUsesServerIDWithoutIP(t *testing.T) {
	// Cenário: Usa identificador do servidor quando o IP está ausente
	selected := inventory.Context{Project: "app", Environment: "development"}
	servers := []inventory.Source{{Name: "nodo-app-01"}}

	got := listContext(selected, servers, " · prévia")
	if !strings.Contains(got, "app / development · nodo-app-01") ||
		!strings.HasSuffix(got, " · prévia") {
		t.Fatalf("sem IP cadastrado, contexto deve identificar a fonte real: %q", got)
	}
}

func TestListHeaderAvoidsArbitraryIPForMultipleServers(t *testing.T) {
	// Cenário: Não escolhe IP arbitrário quando há vários servidores
	selected := inventory.Context{Project: "app", Environment: "production"}
	servers := []inventory.Source{
		{Name: "prod-a", Address: "192.0.2.10"},
		{Name: "prod-b", Address: "192.0.2.11"},
	}

	got := listContext(selected, servers, "")
	if got != "app / production" {
		t.Fatalf("múltiplos servidores não podem ser representados por um único IP: %q", got)
	}
}

func (c *cancelAtStage) Done() <-chan struct{} {
	c.calls++
	if c.calls >= c.stage {
		return c.fechado
	}

	return c.aberto
}

func (c *cancelAtStage) Err() error {
	if c.calls >= c.stage {
		return context.Canceled
	}

	return nil
}

// A seleção interativa usa o mesmo fluxo de produção, com verificação de
// terminal e resolução do inventário injetadas para não modificar os
// descritores globais do processo ou depender de um TTY real.

func interactiveSelectionSources() (inventory.Context, []inventory.Source) {
	selected := inventory.Context{
		Name: "equipe/app/development", Project: "app", Environment: "development",
	}
	servers := []inventory.Source{{
		Name: "app-01", Address: "192.0.2.10", Protocol: "sftp",
		Paths:  []string{"/var/log/app"},
		Access: &inventory.Access{Read: true},
		Auth:   &inventory.AuthProfile{Method: "ssh-agent"},
	}}

	return selected, servers
}

func prepareInteractiveSelection(t *testing.T, o *Options) (string, error) {
	t.Helper()

	var output bytes.Buffer

	root := &cobra.Command{Use: "dex"}
	root.PersistentFlags().Bool("no-input", false, "")
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("verbose", false, "")

	cmd := &cobra.Command{Use: "list"}
	root.AddCommand(cmd)
	root.SetOut(&output)
	cmd.SetContext(context.Background())

	progress := ui.NewProgress(&output)
	defer progress.Stop()

	stages := &listStages{cmd: cmd, progress: progress, terminal: true}
	o.interactiveSelection = func() bool { return true }
	_, _, err := o.prepare(cmd, stages, "")

	return output.String(), err
}

// prepareListStages usa o inventário local e o progresso de terminal,
// mas nunca estabelece conexão com servidores nem acessa o cofre do usuário.
func prepareListStages(t *testing.T, opts *Options) (string, error) {
	t.Helper()

	var output bytes.Buffer

	root := &cobra.Command{Use: "dex", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.PersistentFlags().Bool("no-input", true, "")
	root.PersistentFlags().Bool("verbose", false, "")

	cmd := &cobra.Command{Use: "list"}
	cmd.SetContext(context.Background())
	root.AddCommand(cmd)
	root.SetOut(&output)
	root.SetErr(&output)

	progress := ui.NewProgress(&output)
	defer progress.Stop()

	stages := &listStages{cmd: cmd, progress: progress, terminal: true}
	_, _, err := opts.prepare(cmd, stages, "")

	return output.String(), err
}

func changeListPreparationInventory(t *testing.T, file string, change func(string) string) {
	t.Helper()

	filename := filepath.Join(filepath.Dir(os.Getenv("DEX_CONFIG")), file)

	raw, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}

	changed := change(string(raw))
	if changed == string(raw) {
		t.Fatal("o teste não alterou a configuração esperada")
	}

	if err := os.WriteFile(filename, []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
}
