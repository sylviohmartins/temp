package service

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/core/storage"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
	v5 "dex/internal/shared/inventory/v5"
)

// O teste usa apenas os bytes da origem e um destino em memória. A conexão
// real SFTP e as permissões de publicação são verificadas no pacote collect.
func TestDestinationSeparatesReadAndWriteSessions(t *testing.T) {
	// Cenário: LOG-GET-032 — Separa conexão de leitura da publicação autorizada
	// Dado uma origem de logs e um destino SFTP somente de escrita
	// Quando a coleta enviar eventos entre as conexões
	// Então deve respeitar raízes distintas e publicar apenas conteúdo filtrado

	cfg, origin := getFixture()
	cfg.Servers = []inventory.Source{{
		Name: "share", Address: "10.200.240.158", Organization: "acme",
		Protocol: "sftp", Access: &inventory.Access{Read: false, Write: true},
		Auth:         &inventory.AuthProfile{Method: "ssh-agent"},
		Paths:        []string{"/outros/logs"},
		PublishPaths: []string{"/dados/logs"},
	}}
	target := &targetFixture{files: map[string]*bytes.Buffer{}}
	sourceConnections, publishConnections := 0, 0
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(_ context.Context, source inventory.Source, _ credentials.Vault, _ bool) (remote.Client, error) {
			sourceConnections++

			if source.Name != "dev-a" || source.Access == nil || !source.Access.Read {
				t.Fatalf("leitura deve conectar exclusivamente à origem autorizada: %+v", source)
			}

			return origin, nil
		},
		WriteConnect: func(_ context.Context, destination inventory.Source, _ credentials.Vault, _ bool) (remote.Client, error) {
			publishConnections++

			assertWriteOnlyCollectionDestination(t, destination)

			return target, nil
		},
	}

	result, err := service.Collect(context.Background(),
		requestFixture("10.200.240.158:/dados/logs/coletas"), nil)
	if err != nil {
		t.Fatalf("a cópia para destino somente de escrita deveria funcionar: %v", err)
	}

	if sourceConnections != 1 || publishConnections != 1 || result.Completed != 1 ||
		result.Events != 1 || result.WrittenBytes == 0 {
		t.Fatalf("conexões devem ser independentes e gerar resultado: origem=%d, destino=%d, %+v",
			sourceConnections, publishConnections, result)
	}

	filename := path.Join("/dados/logs/coletas", "192.0.2.10", "app.log.events.log")
	if target.files[filename] == nil || !strings.Contains(target.files[filename].String(), "ERROR correto") {
		t.Fatalf("o evento filtrado deveria ser publicado sem intermediário local: %+v", target.files)
	}
}

func TestDestinationRejectsReadOnlyTarget(t *testing.T) {
	// Cenário: LOG-GET-033 — Recusa destino sem capacidade de escrita segura
	// Dado um destino remoto que não oferece publicação SFTP
	// Quando o coletor resolver as conexões
	// Então deve rejeitar o destino antes de acessar as origens

	cfg, origin := getFixture()
	cfg.Servers = []inventory.Source{{
		Name: "share", Address: "10.200.240.158", Organization: "acme",
		Protocol: "sftp", Access: &inventory.Access{Write: true},
		Auth:         &inventory.AuthProfile{Method: "ssh-agent"},
		PublishPaths: []string{"/dados/logs"},
	}}
	originConnected := false
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			originConnected = true
			return origin, nil
		},
		WriteConnect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return &remoteFixture{}, nil // Somente leitura, sem remote.WriteClient.
		},
	}

	_, err := service.Collect(context.Background(),
		requestFixture("10.200.240.158:/dados/logs/coletas"), nil)
	if err == nil || !strings.Contains(err.Error(), "não oferece escrita SFTP segura") {
		t.Fatalf("destino sem capacidade de escrita deve ser recusado: %v", err)
	}

	if originConnected {
		t.Fatal("falha na publicação deve impedir conexão posterior às origens")
	}
}

func TestDestinationRejectsUnauthorizedBeforeConnection(t *testing.T) {
	// Cenário: LOG-GET-034 — Recusa publicação sem permissão antes de conectar
	// Dado um destino sem autorização para gravar
	// Quando a coleta tentar conectar ao destino
	// Então deve falhar sem abrir sessão remota

	cfg, origin := getFixture()
	cfg.Servers = []inventory.Source{{
		Name: "share", Address: "10.200.240.158", Organization: "acme",
		Protocol: "sftp", Access: &inventory.Access{Read: true},
		Auth:         &inventory.AuthProfile{Method: "ssh-agent"},
		PublishPaths: []string{"/dados/logs"},
	}}
	called := false
	service := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			called = true
			return origin, nil
		},
		WriteConnect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			called = true
			return nil, errors.New("conexão não deveria ocorrer")
		},
	}

	_, err := service.Collect(context.Background(),
		requestFixture("10.200.240.158:/dados/logs/coletas"), nil)
	if err == nil || called {
		t.Fatalf("destino sem acesso de escrita não pode iniciar conexão: %v", err)
	}
}

func TestDestinationPreservesFreeSpaceReserve(t *testing.T) {
	// Cenário: LOG-GET-035 — Mantém a reserva mínima no destino local
	// Dado um volume cujo espaço livre se aproxima do limite de reserva
	// Quando o preflight conferir a capacidade
	// Então deve recusar qualquer situação que consuma a margem protegida

	for _, tc := range []struct {
		name    string
		free    int64
		allowed bool
	}{
		// Cenário: Recusa destino com espaço abaixo da reserva
		{"abaixo da reserva", 5*storage.GiB - 1, false},
		// Cenário: Recusa destino sem margem acima da reserva
		{"exatamente na reserva", 5 * storage.GiB, false},
		// Cenário: Aceita destino com margem acima da reserva
		{"acima da reserva", 5*storage.GiB + 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := t.TempDir()
			steps := []string{}
			checked := 0
			c := collection{
				ctx: context.Background(), output: Destination{Path: output},
				clients: map[string]remote.Client{},
				stage: func(start bool, label string) {
					if start {
						steps = append(steps, "início: "+label)
					} else {
						steps = append(steps, "fim: "+label)
					}
				},
			}

			err := c.verifyDestinationWithProbe(func(path string) (int64, string, error) {
				checked++

				if path != output {
					t.Fatalf("a verificação deve consultar o destino selecionado: %s", path)
				}

				return tc.free, output, nil
			})
			assertCollectionReserveResult(t, &c, err, tc.free, tc.allowed, checked, steps)
		})
	}
}

func TestDestinationDiskFailureSkipsConnection(t *testing.T) {
	// Cenário: LOG-GET-036 — Não conecta à origem quando o disco local falha
	// Dado um destino cuja sondagem de armazenamento retorna erro
	// Quando o coletor verificar espaço antes da transferência
	// Então deve preservar a falha sem autenticar no servidor

	cause := errors.New("volume não pôde fornecer capacidade livre")
	steps := 0
	c := collection{
		ctx: context.Background(), output: Destination{Path: t.TempDir()},
		clients: map[string]remote.Client{},
		stage:   func(bool, string) { steps++ },
	}

	err := c.verifyDestinationWithProbe(func(string) (int64, string, error) {
		return 0, "", cause
	})
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), "destino local") ||
		steps != 1 || len(c.clients) != 0 || c.remoteWriter != nil {
		t.Fatalf("falha do volume não pode autorizar transferência ou autenticar remotamente: %v / etapas=%d", err, steps)
	}
}

func TestDestinationConnectionFailureSkipsSource(t *testing.T) {
	// Cenário: LOG-GET-037 — Não abre origem após falha na conexão de publicação
	// Dado um destino remoto cujo conector retorna erro
	// Quando a coleta preparar as sessões
	// Então deve propagar a falha sem conectar à origem

	cfg, origin := getFixture()
	cfg.Servers = []inventory.Source{{
		Name: "share", Address: "192.0.2.158", Organization: "acme", Protocol: "sftp",
		Access: &inventory.Access{Write: true}, PublishPaths: []string{"/dados/logs"},
		Auth: &inventory.AuthProfile{Method: "ssh-agent", User: "usuario"},
	}}
	cause := errors.New("servidor SFTP destino não respondeu")
	sourceConnected := false
	svc := Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			sourceConnected = true
			return origin, nil
		},
		WriteConnect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return nil, cause
		},
	}
	request := requestFixture("192.0.2.158:/dados/logs/operacao")

	_, err := svc.Collect(context.Background(), request, nil)
	if !errors.Is(err, cause) || sourceConnected {
		t.Fatalf("falha no destino deve cancelar coleta antes de conectar às origens: %v", err)
	}
}

func TestDestinationRejectsRelativeAndTraversalPaths(t *testing.T) {
	// Cenário: LOG-GET-038 — Recusa caminho de publicação remoto inseguro
	// Dado um caminho remoto relativo ou contendo travessia
	// Quando o destino da coleta for analisado
	// Então deve rejeitar a entrada antes da publicação

	for _, tc := range []struct {
		value string
		want  string
	}{
		{"192.0.2.158:relativo", "caminho absoluto"},
		{"192.0.2.158:/dados/../etc", "caminho remoto inválido"},
		{"192.0.2.158:/dados/./logs", "caminho remoto inválido"},
		{"192.0.2.158:/dados/logs\nsegredo", "caracteres inválidos"},
	} {
		_, err := ParseDestination(tc.value)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("destino %q não pode ser aceito: %v", tc.value, err)
		}
	}
}

func TestDestinationPreviewSkipsTempDir(t *testing.T) {
	// Cenário: LOG-GET-039 — Não cria diretório temporário durante a prévia
	// Dado um comando de prévia sem destino explicitamente informado
	// Quando o planejamento offline for consultado
	// Então deve permanecer sem transferência nem criar pastas temporárias

	parent := t.TempDir()
	t.Setenv("TMPDIR", parent)

	service := Collector{ResolveScope: func(context.Context, Request) (CollectionScope, error) { return fixture(), nil }}
	req := requestFixture("")
	req.DryRun = true

	result, err := service.Preview(context.Background(), req, nil)
	if err != nil || !result.DryRun || result.Output != "" {
		t.Fatalf("prévia deve continuar offline: %+v, erro %v", result, err)
	}

	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 0 {
		t.Fatalf("prévia criou dados temporários: %+v, erro %v", entries, err)
	}
}

func TestDestinationUsesPrivateExclusiveTempDir(t *testing.T) {
	// Cenário: LOG-GET-040 — Cria destino temporário privado apenas na coleta real
	// Dado uma coleta real autorizada sem --output explícito
	// Quando os arquivos forem publicados
	// Então deve criar pasta temporária exclusiva com permissões 0700

	parent := t.TempDir()

	free, _, err := storage.Probe(parent)
	if err != nil {
		t.Fatal(err)
	}

	if free <= 6*storage.GiB {
		t.Skip("necessário manter reserva local de 5 GiB")
	}

	t.Setenv("TMPDIR", parent)

	cfg, source := getFixture()
	service := temporaryService(cfg, source)
	request := requestFixture("")

	first, err := service.Collect(context.Background(), request, nil)
	if err != nil {
		t.Fatal(err)
	}

	second, err := service.Collect(context.Background(), request, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, got := range []Result{first, second} {
		assertExclusiveTemporaryCollection(t, got, parent)
	}

	if first.Output == second.Output {
		t.Fatal("execuções distintas não podem reutilizar a mesma pasta temporária")
	}
}

func TestDestinationCancellationSkipsTempDir(t *testing.T) {
	// Cenário: LOG-GET-041 — Não cria pasta temporária quando a coleta é recusada
	// Dado uma coleta que não recebeu autorização para prosseguir
	// Quando o destino temporário for preparado
	// Então deve interromper sem criar arquivos

	parent := t.TempDir()

	free, _, err := storage.Probe(parent)
	if err != nil {
		t.Fatal(err)
	}

	if free <= 5*storage.GiB {
		t.Skip("destino temporário sem reserva de 5 GiB")
	}

	t.Setenv("TMPDIR", parent)

	cfg, source := getFixture()
	service := temporaryService(cfg, source)

	_, err = service.Collect(context.Background(), requestFixture(""), func(CollectionPlan) error {
		return errors.New("coleta recusada")
	})
	if err == nil || !strings.Contains(err.Error(), "coleta recusada") {
		t.Fatalf("cancelamento não foi respeitado: %v", err)
	}

	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Fatalf("cancelamento criou arquivos no temporário: %+v", entries)
	}
}

func TestDestinationRejectsRemovedTempDir(t *testing.T) {
	// Cenário: LOG-GET-042 — Recusa publicação quando destino temporário desaparece
	// Dado uma pasta temporária removida depois da aprovação
	// Quando a coleta tentar iniciar a publicação
	// Então deve informar erro sem recriar o caminho

	temporaryBase := filepath.Join(t.TempDir(), "workspace-temporario")
	if err := os.Mkdir(temporaryBase, 0700); err != nil {
		t.Fatal(err)
	}

	requireCollectionSpace(t, temporaryBase)
	t.Setenv("TMPDIR", temporaryBase)

	cfg, source := getFixture()
	service := collectorFromFixture(t, cfg, source)
	approved := false
	req := requestFixture("")

	result, err := service.Collect(context.Background(), req, func(plan CollectionPlan) error {
		approved = true

		if plan.Files == 0 {
			t.Fatalf("fixture de coleta precisa ter arquivo para publicar: %+v", plan)
		}

		return os.Remove(temporaryBase)
	})
	if err == nil || !strings.Contains(err.Error(), "destino temporário") || !approved ||
		result.Output != "" || result.Status == "success" {
		t.Fatalf("destino removido após aprovação não pode virar coleta concluída: %+v / %v", result, err)
	}

	if _, statErr := os.Stat(temporaryBase); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("falha de criação não pode recriar a pasta temporária: %v", statErr)
	}
}

func TestDestinationDiscoveryRejectsIncompleteSource(t *testing.T) {
	// Cenário: LOG-GET-043 — Recusa origem incompleta antes de abrir conexão
	// Dado uma origem de logs sem campos necessários
	// Quando a descoberta direta preparar o servidor
	// Então deve rejeitar a configuração sem conectar

	for _, tc := range []struct {
		name   string
		adjust func(*collection, *inventory.Source)
		want   string
	}{
		// Cenário: Recusa categoria WAS sem perfil antes da conexão
		{"categoria WAS sem perfil", func(c *collection, _ *inventory.Source) {
			c.req.Category = "jvm"
		}, "exige perfil WAS"},
		// Cenário: Recusa origem sem autenticação antes da conexão
		{"missing authentication", func(c *collection, source *inventory.Source) {
			source.Auth = nil
		}, "autenticação não configurada"},
		// Cenário: Recusa origem sem raízes de logs autorizadas
		{"nenhuma raiz autorizada", func(c *collection, source *inventory.Source) {
			source.Paths = nil
		}, "nenhuma raiz de logs autorizada"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			connected := false
			c := &collection{
				ctx: context.Background(), req: Request{Category: "all"},
				selectedContext: inventory.Context{Name: "alpha/app/development"},
				clients:         map[string]remote.Client{}, stage: func(bool, string) {},
				connector: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
					connected = true
					return nil, errors.New("não deveria acessar rede")
				},
			}
			source := inventory.Source{
				Name: "app-01", Address: "192.0.2.10", Protocol: "sftp",
				Paths: []string{"/logs"}, Kind: "linux",
				Auth: &inventory.AuthProfile{Method: "ssh-agent"},
			}
			tc.adjust(c, &source)

			err := c.discoverSource(source)
			if err == nil || !strings.Contains(err.Error(), tc.want) || connected {
				t.Fatalf("origem incompleta não deve autorizar consulta remota (%s): %v", tc.want, err)
			}
		})
	}
}

func TestDestinationPlanRejectsUnsafeTarget(t *testing.T) {
	// Cenário: LOG-GET-044 — Valida destino do plano antes de abrir origem
	// Dado um plano de coleta com destino que viola requisitos de segurança
	// Quando o executor tentar iniciar o plano
	// Então deve rejeitar o destino sem conectar

	for _, tc := range []struct {
		name   string
		change func(*inventory.Source)
		want   string
	}{
		// Cenário: Recusa destino sem permissão de escrita
		{"sem escrita", func(s *inventory.Source) { s.Access = &inventory.Access{Read: true} }, "não permite escrita"},
		// Cenário: Recusa destino sem autenticação
		{"without authentication", func(s *inventory.Source) { s.Auth = nil }, "sem autenticação"},
		// Cenário: Recusa destino sem transporte SSH ou SFTP
		{"transporte inadequado", func(s *inventory.Source) { s.Protocol = "ftp" }, "SSH ou SFTP"},
		// Cenário: Recusa destino fora das raízes de publicação autorizadas
		{"unauthorized publish root", func(s *inventory.Source) { s.PublishPaths = []string{"/outros"} }, "raízes autorizadas"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, _ := getFixture()
			cfg.Servers = []inventory.Source{{
				Name: "share", Organization: "acme", Address: "10.200.240.158",
				Protocol: "sftp", Auth: &inventory.AuthProfile{Method: "ssh-agent"},
				Access: &inventory.Access{Write: true}, PublishPaths: []string{"/dados/logs"},
			}}
			req := requestFixture("10.200.240.158:/dados/logs/coletas")

			plan, err := scopeForFixture(cfg)(context.Background(), req)
			if err != nil || plan.Destination == nil {
				t.Fatalf("fixture técnica inválida: %+v / %v", plan, err)
			}

			tc.change(plan.Destination)

			connected := false
			service := Collector{
				ResolveScope: func(context.Context, Request) (CollectionScope, error) { return plan, nil },
				Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
					connected = true
					return nil, errors.New("não deve conectar")
				},
				WriteConnect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
					connected = true
					return nil, errors.New("não deve conectar")
				},
			}

			_, err = service.Collect(context.Background(), req, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) || connected {
				t.Fatalf("o executor deve recusar destino não autorizado antes da conexão: %v", err)
			}
		})
	}
}

func TestDestinationParsesLocalAndRemote(t *testing.T) {
	// Cenário: Identifica corretamente destinos locais e remotos
	for _, tc := range []struct {
		value, host, dir string
		remote           bool
	}{
		{"./coletas", "", "./coletas", false},
		{"/tmp/coletas", "", "/tmp/coletas", false},
		{"10.200.240.158:/dados/logs", "10.200.240.158", "/dados/logs", true},
		{"10.200.240.158/dados/logs", "10.200.240.158", "/dados/logs", true},
		{"dev-share-158:/dados/logs", "dev-share-158", "/dados/logs", true},
	} {
		got, err := ParseDestination(tc.value)
		if err != nil || got.Remote != tc.remote || got.Host != tc.host || got.Path != tc.dir {
			t.Errorf("%q: %+v, erro %v", tc.value, got, err)
		}
	}

	for _, value := range []string{"", "10.200.240.158:/dados/../etc", "10.200.240.158:/dados/./logs"} {
		if _, err := ParseDestination(value); err == nil {
			t.Errorf("%q deveria ser recusado", value)
		}
	}
}

func TestDestinationHonorsElevatedReserve(t *testing.T) {
	// Cenário: Preserva reserva de armazenamento mais restritiva definida pela política
	for _, tc := range []struct {
		name    string
		free    int64
		allowed bool
	}{
		// Cenário: Recusa capacidade exatamente no limite de dez GiB
		{"at-limit", 10 * storage.GiB, false},
		// Cenário: Aceita capacidade acima do limite de dez GiB
		{"above-limit", 10*storage.GiB + 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := collection{ctx: context.Background(), output: Destination{Path: t.TempDir()},
				policy: v5.TransferPolicy{MinFreeGiB: 10}, stage: func(bool, string) {}}

			err := state.verifyDestinationWithProbe(func(string) (int64, string, error) { return tc.free, "", nil })
			if (err == nil) != tc.allowed || (!tc.allowed && !strings.Contains(err.Error(), "manter 10 GiB livres")) {
				t.Fatalf("reserva da política não aplicada: %v", err)
			}
		})
	}
}

func TestDestinationCancellationSkipsProbe(t *testing.T) {
	// Cenário: Interrompe verificação do destino cancelado antes de sondar armazenamento
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	state := collection{ctx: ctx, output: Destination{Path: t.TempDir()},
		stage: func(bool, string) { t.Fatal("não deve anunciar etapa após cancelamento") }}

	err := state.verifyDestinationWithProbe(func(string) (int64, string, error) {
		t.Fatal("não deve sondar armazenamento após cancelamento")
		return 0, "", nil
	})
	if !errors.Is(err, context.Canceled) || state.remoteWriter != nil {
		t.Fatalf("cancelamento não preservado: %v", err)
	}
}

func assertWriteOnlyCollectionDestination(t *testing.T, destination inventory.Source) {
	t.Helper()

	if destination.Name != "share" || destination.Access == nil ||
		!destination.Access.Write || destination.Access.Read ||
		len(destination.Paths) != 1 || destination.Paths[0] != "/dados/logs" ||
		len(destination.PublishPaths) != 1 || destination.PublishPaths[0] != "/dados/logs" {
		t.Fatalf("destino deve manter somente as raízes de publicação: %+v", destination)
	}
}

func assertCollectionReserveResult(t *testing.T, c *collection, err error, free int64, allowed bool, checked int, steps []string) {
	t.Helper()

	if checked != 1 || (err == nil) != allowed || len(c.clients) != 0 || c.remoteWriter != nil {
		t.Fatalf("reserva não pode autorizar publicação indevida: livre=%d erro=%v sondagens=%d", free, err, checked)
	}

	if !allowed && !strings.Contains(err.Error(), "manter 5 GiB livres") {
		t.Fatalf("destino sem reserva precisa informar limite: %v", err)
	}

	if allowed && (len(steps) != 2 || !strings.HasPrefix(steps[1], "fim:")) {
		t.Fatalf("destino aprovado precisa completar etapa: %+v", steps)
	}

	if !allowed && len(steps) != 1 {
		t.Fatalf("falha na reserva não pode informar etapa concluída: %+v", steps)
	}
}

func assertExclusiveTemporaryCollection(t *testing.T, got Result, parent string) {
	t.Helper()

	if !got.Temporary || got.Completed != 1 || got.Events != 1 || got.Output == "" {
		t.Fatalf("resultado temporário inesperado: %+v", got)
	}

	if filepath.Dir(got.Output) != parent || !strings.HasPrefix(filepath.Base(got.Output), "dex-logs-") {
		t.Fatalf("pasta temporária fora do local esperado: %s", got.Output)
	}

	info, err := os.Stat(got.Output)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatalf("pasta temporária deve ser privada (0700): %v / %v", info, err)
	}

	expected := filepath.Join(got.Output, "192.0.2.10", "app.log.events.log")
	if got.Files[0].Destination != expected {
		t.Fatalf("layout por servidor incorreto: %s", got.Files[0].Destination)
	}

	data, err := os.ReadFile(expected)
	if err != nil || !strings.Contains(string(data), "ERROR correto") {
		t.Fatalf("log temporário ausente ou incompleto: %v / %s", err, data)
	}
}

func temporaryService(cfg collectorFixture, client remote.Client) Collector {
	return Collector{
		ResolveScope: scopeForFixture(cfg),
		Connect: func(context.Context, inventory.Source, credentials.Vault, bool) (remote.Client, error) {
			return client, nil
		},
	}
}
