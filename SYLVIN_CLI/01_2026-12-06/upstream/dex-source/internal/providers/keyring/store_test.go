package keyring

import (
	"context"
	"errors"
	"strings"
	"testing"

	oskeyring "github.com/zalando/go-keyring"
)

type fakeBackend struct {
	values map[string]string
	err    error
}

type canceledNotFoundBackend struct {
	*fakeBackend
	cancel context.CancelFunc
}

type interruptedBackend struct {
	call func()
}

func TestKeyringStoresReadsAndDeletesCredential(t *testing.T) {
	// Cenário: PROV-KEYRING-005 — Armazena, consulta e remove apenas a credencial selecionada
	// Dado um cofre disponível e uma referência válida
	// Quando o segredo for gravado, consultado e excluído
	// Então deve recuperar o valor original e comunicar ausência após remoção

	fake := &fakeBackend{}
	store := Store{backend: fake}
	ctx := context.Background()
	ref := "detran/development/dev-29"
	testPassword := "senha-de-teste-ficticia"

	if err := store.Set(ctx, ref, testPassword); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(ctx, ref)
	if err != nil || got != testPassword {
		t.Fatalf("consulta inesperada: erro=%v", err)
	}

	if err := store.Delete(ctx, ref); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Get(ctx, ref); !errors.Is(err, ErrNotFound) {
		t.Fatalf("credencial removida deve estar ausente: %v", err)
	}
}

func TestKeyringErrorsDoNotRevealPasswords(t *testing.T) {
	// Cenário: PROV-KEYRING-001 — Oculta segredos em erros de armazenamento e leitura
	// Dado um backend de credenciais que retorna erro contendo um segredo
	// Quando a gravação e a leitura falharem
	// Então devem retornar um erro reconhecível de indisponibilidade
	// E nenhuma mensagem deve revelar o segredo

	testPassword := "valor-sensivel-apenas-para-teste"
	fake := &fakeBackend{err: errors.New("falha interna envolvendo " + testPassword)}
	store := Store{backend: fake}

	err := store.Set(context.Background(), "detran/development/dev-29", testPassword)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("falha de infraestrutura deve ser identificável: %v", err)
	}

	if strings.Contains(err.Error(), testPassword) {
		t.Fatalf("mensagem do erro não pode conter a senha")
	}

	_, err = store.Get(context.Background(), "detran/development/dev-29")
	if !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), testPassword) {
		t.Fatalf("falha de leitura não deve expor o segredo: %v", err)
	}
}

func TestKeyringChecksCancellationBeforeOperation(t *testing.T) {
	// Cenário: PROV-KEYRING-002 — Preserva cancelamento antes de gravar ou buscar credenciais
	// Dado um contexto cancelado e um cofre simulado
	// Quando a gravação ou consulta de credenciais for solicitada
	// Então ambas devem retornar context.Canceled

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	store := Store{backend: &fakeBackend{}}
	if err := store.Set(ctx, "detran/development/dev-29", "senha"); !errors.Is(err, context.Canceled) {
		t.Fatalf("esperado cancelamento, obtido: %v", err)
	}

	if _, err := store.Get(ctx, "detran/development/dev-29"); !errors.Is(err, context.Canceled) {
		t.Fatalf("esperado cancelamento, obtido: %v", err)
	}
}

// O mock oficial substitui o provedor do SO em memória: não acessa D-Bus,
// senhas de usuários ou o cofre real. Nenhum teste deste pacote usa t.Parallel.
func TestNativeKeyringStoresReadsAndDeletes(t *testing.T) {
	// Cenário: PROV-KEYRING-006 — Isola ciclo de vida da credencial no Secret Service
	// Dado um backend nativo emulado com referência própria
	// Quando o cofre salvar, consultar e excluir o segredo
	// Então deve recuperar a referência correta e indicar ausência após exclusão

	oskeyring.MockInit()

	store := Store{}
	ctx := context.Background()

	const (
		ref    = "qa/development/sftp-local"
		secret = "senha-ficticia-em-memoria"
	)

	if err := store.Set(ctx, ref, secret); err != nil {
		t.Fatal(err)
	}

	found, err := store.Get(ctx, ref)
	if err != nil || found != secret {
		t.Fatalf("cofre emulado deve retornar valor da referência exata: %q / %v", found, err)
	}

	if err := store.Delete(ctx, ref); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Get(ctx, ref); !errors.Is(err, ErrNotFound) {
		t.Fatalf("referência removida não deve continuar acessível: %v", err)
	}
}

func TestNativeKeyringIsolatesServerCredentials(t *testing.T) {
	// Cenário: PROV-KEYRING-003 — Mantém credenciais independentes por referência
	// Dadas duas referências de servidores com segredos distintos
	// Quando uma das credenciais for removida do cofre emulado
	// Então a credencial do outro servidor deve permanecer disponível

	oskeyring.MockInit()

	store := Store{}

	ctx := context.Background()
	if err := store.Set(ctx, "qa/production/app-a", "token-A"); err != nil {
		t.Fatal(err)
	}

	if err := store.Set(ctx, "qa/production/app-b", "token-B"); err != nil {
		t.Fatal(err)
	}

	if err := store.Delete(ctx, "qa/production/app-a"); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(ctx, "qa/production/app-b")
	if err != nil || got != "token-B" {
		t.Fatalf("excluir uma credencial não pode afetar outras: %q / %v", got, err)
	}
}

func TestNativeKeyringHidesSecretsOnUnavailableService(t *testing.T) {
	// Cenário: PROV-KEYRING-007 — Não vaza senha ao traduzir indisponibilidade do cofre
	// Dado um backend nativo indisponível e um segredo de teste
	// Quando operações de gravação e consulta forem solicitadas
	// Então deve retornar ErrUnavailable sem incluir o segredo

	const secret = "senha-que-nao-pode-vazar"
	oskeyring.MockInitWithError(errors.New("falha de back-end: " + secret))

	store := Store{}
	ctx := context.Background()

	const ref = "qa/production/app-a"
	if err := store.Set(ctx, ref, secret); !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), secret) {
		t.Fatalf("erro de armazenamento deve omitir segredo: %v", err)
	}

	if _, err := store.Get(ctx, ref); !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), secret) {
		t.Fatalf("erro de consulta deve omitir segredo: %v", err)
	}

	if err := store.Delete(ctx, ref); !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), secret) {
		t.Fatalf("erro de exclusão deve omitir segredo: %v", err)
	}

	// Reposição em memória, para que outros testes nunca usem o mock com falha.
	oskeyring.MockInit()
}

func TestKeyringRejectsInvalidExternalSecret(t *testing.T) {
	// Cenário: PROV-KEYRING-008 — Recusa segredo inválido obtido fora da CLI
	// Dado um backend que retorna conteúdo com quebras de linha
	// Quando o cofre consultar a referência
	// Então deve rejeitar o valor e omitir o segredo do erro
	// Subteste: "senhaCRINJETADA" — Recusa segredo externo com retorno de carro sem expor conteúdo
	// Subteste: "senhaCRLFINJETADA" — Recusa segredo externo com retorno de carro e quebra de linha
	// Subteste: "senhaLFINJETADA" — Recusa segredo externo com quebra de linha sem expor conteúdo

	const ref = "equipe/production/externo"

	for _, secret := range []string{
		"senha\nINJETADA",
		"senha\rINJETADA",
		"senha\r\nINJETADA",
	} {
		t.Run(strings.ReplaceAll(strings.ReplaceAll(secret, "\r", "CR"), "\n", "LF"), func(t *testing.T) {
			backend := &fakeBackend{values: map[string]string{service + ":" + ref: secret}}

			stored, err := (Store{backend: backend}).Get(context.Background(), ref)
			if stored != "" || !errors.Is(err, ErrInvalidSecret) {
				t.Fatalf("credencial com quebra de linha deve ser recusada sem exposição: valor=%q, erro=%v", stored, err)
			}

			if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "INJETADA") {
				t.Fatal("erro não pode revelar conteúdo da credencial")
			}
		})
	}
}

func TestNativeKeyringRejectsMultilineSecret(t *testing.T) {
	// Cenário: PROV-KEYRING-009 — Rejeita senha inválida também no backend nativo
	// Dado um Secret Service emulado que armazena senha com quebra de linha
	// Quando o cofre recuperar o valor
	// Então deve retornar ErrInvalidSecret sem expor conteúdo

	oskeyring.MockInit()

	const (
		ref    = "equipe/staging/senha-externa"
		secret = "linha1\nlinha2"
	)
	if err := oskeyring.Set(service, ref, secret); err != nil {
		t.Fatal(err)
	}

	got, err := (Store{}).Get(context.Background(), ref)
	if got != "" || !errors.Is(err, ErrInvalidSecret) {
		t.Fatalf("a validação também deve valer para o Secret Service emulado: %q / %v", got, err)
	}
}

func TestKeyringPrioritizesCancellationOverNotFound(t *testing.T) {
	// Cenário: PROV-KEYRING-010 — Prioriza cancelamento em vez de ausência no cofre
	// Dado um contexto cancelado enquanto o backend informa chave ausente
	// Quando o cofre consultar a referência
	// Então deve devolver context.Canceled, não ErrNotFound

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	store := Store{backend: canceledNotFoundBackend{fakeBackend: &fakeBackend{}, cancel: cancel}}

	value, err := store.Get(ctx, "equipe/production/ausente")
	if value != "" || !errors.Is(err, context.Canceled) || errors.Is(err, ErrNotFound) {
		t.Fatalf("consulta cancelada deve informar cancelamento, não ausência: %q / %v", value, err)
	}
}

func TestKeyringPropagatesCancellationAfterBackend(t *testing.T) {
	// Cenário: PROV-KEYRING-011 — Não confirma operação cancelada após acesso ao cofre
	// Dado um contexto que é cancelado depois do retorno do backend
	// Quando a operação do cofre concluir
	// Então deve propagar o cancelamento sem anunciar sucesso

	const ref = "qa/production/app-01"

	for _, operation := range []string{
		// Cenário: Preserva cancelamento após gravação no cofre
		"set",
		// Cenário: Preserva cancelamento após consulta ao cofre
		"get",
		// Cenário: Preserva cancelamento após exclusão no cofre
		"delete",
	} {
		t.Run(operation, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			store := Store{backend: interruptedBackend{call: cancel}}

			var err error

			switch operation {
			case "set":
				err = store.Set(ctx, ref, "senha-local")
			case "get":
				_, err = store.Get(ctx, ref)
			case "delete":
				err = store.Delete(ctx, ref)
			}

			if !errors.Is(err, context.Canceled) {
				t.Fatalf("cancelamento após acesso ao cofre deve impedir sucesso reportado: %v", err)
			}
		})
	}
}

func TestKeyringRejectsEmptyRetrievedSecret(t *testing.T) {
	// Cenário: PROV-KEYRING-012 — Não interpreta segredo vazio como credencial válida
	// Dado um backend que encontra referência com valor vazio
	// Quando o cofre consultar a chave
	// Então deve retornar ErrNotFound sem senha utilizável

	fake := &fakeBackend{values: map[string]string{service + ":qa/production/vazio": ""}}

	_, err := (Store{backend: fake}).Get(context.Background(), "qa/production/vazio")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("segredo vazio não pode ser retornado como credencial válida: %v", err)
	}
}

func TestKeyringValidatesReferencesBeforeBackend(t *testing.T) {
	// Cenário: PROV-KEYRING-014 — Valida referências antes de acessar o backend
	// Dada uma referência de credencial inválida
	// Quando Set, Get ou Delete forem solicitados
	// Então devem recusar a operação sem modificar o cofre

	backend := &fakeBackend{}

	store := Store{backend: backend}
	for _, ref := range []string{"", "a", "/system/secret", "qa//password", "qa/../user"} {
		if err := store.Set(context.Background(), ref, "senha"); err == nil {
			t.Errorf("Set aceitou referência inválida %q", ref)
		}

		if _, err := store.Get(context.Background(), ref); err == nil {
			t.Errorf("Get aceitou referência inválida %q", ref)
		}

		if err := store.Delete(context.Background(), ref); err == nil {
			t.Errorf("Delete aceitou referência inválida %q", ref)
		}
	}

	if len(backend.values) != 0 {
		t.Fatalf("uma referência inválida não pode provocar gravações: %+v", backend.values)
	}
}

func TestKeyringPreservesIndependentReferences(t *testing.T) {
	// Cenário: PROV-KEYRING-015 — Mantém segregação ao rotacionar ou excluir credenciais
	// Dado um cofre com referências independentes
	// Quando uma delas for substituída ou excluída
	// Então deve preservar os segredos das demais referências

	backend := &fakeBackend{}
	store := Store{backend: backend}
	ctx := context.Background()

	const (
		development = "empresa/development/dev-29"
		production  = "empresa/production/prod-29"
	)

	if err := store.Set(ctx, development, "senha-dev-inicial"); err != nil {
		t.Fatal(err)
	}

	if err := store.Set(ctx, production, "senha-prod"); err != nil {
		t.Fatal(err)
	}

	if err := store.Set(ctx, development, "senha-dev-rotacionada"); err != nil {
		t.Fatal(err)
	}

	if got, err := store.Get(ctx, development); err != nil || got != "senha-dev-rotacionada" {
		t.Fatalf("rotação deve atualizar somente a referência selecionada: %q / %v", got, err)
	}

	if got, err := store.Get(ctx, production); err != nil || got != "senha-prod" {
		t.Fatalf("rotação não pode afetar outras contas: %q / %v", got, err)
	}

	if err := store.Delete(ctx, development); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Get(ctx, development); !errors.Is(err, ErrNotFound) {
		t.Fatalf("referência excluída deve estar ausente: %v", err)
	}

	if got, err := store.Get(ctx, production); err != nil || got != "senha-prod" {
		t.Fatalf("remoção não deve afetar a credencial de produção: %q / %v", got, err)
	}
}

func TestKeyringDistinguishesNotFoundFromUnavailable(t *testing.T) {
	// Cenário: PROV-KEYRING-004 — Distingue credencial ausente de indisponibilidade do backend
	// Dado um cofre sem a referência consultada e um backend que pode falhar
	// Quando forem solicitadas consulta e exclusão
	// Então a ausência deve ser identificada como ErrNotFound
	// E a falha do backend deve ser ErrUnavailable sem revelar o segredo

	store := Store{backend: &fakeBackend{}}

	ref := "empresa/staging/servico"
	if _, err := store.Get(context.Background(), ref); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ausência deve ter erro próprio, não erro de infraestrutura: %v", err)
	}

	if err := store.Delete(context.Background(), ref); !errors.Is(err, ErrNotFound) {
		t.Fatalf("exclusão de referência ausente não deve relatar sucesso: %v", err)
	}

	failure := errors.New("backend indisponível, segredo-do-teste")

	failed := Store{backend: &fakeBackend{err: failure}}
	if err := failed.Delete(context.Background(), ref); !errors.Is(err, ErrUnavailable) ||
		strings.Contains(err.Error(), "segredo-do-teste") {
		t.Fatalf("erro do cofre deve preservar privacidade: %v", err)
	}
}

func TestKeyringDeleteHonorsCancellation(t *testing.T) {
	// Cenário: PROV-KEYRING-016 — Não apaga credencial após cancelamento
	// Dado um segredo existente e um contexto cancelado
	// Quando sua exclusão for solicitada
	// Então deve preservar context.Canceled e manter o segredo

	backend := &fakeBackend{}
	store := Store{backend: backend}

	ref := "empresa/production/prod-29"
	if err := store.Set(context.Background(), ref, "segredo"); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := store.Delete(ctx, ref); !errors.Is(err, context.Canceled) {
		t.Fatalf("exclusão cancelada não deve prosseguir: %v", err)
	}

	if got, err := store.Get(context.Background(), ref); err != nil || got != "segredo" {
		t.Fatalf("contexto cancelado não pode apagar credenciais: %q / %v", got, err)
	}
}

func TestKeyringRejectsEmptyPassword(t *testing.T) {
	// Cenário: PROV-KEYRING-017 — Recusa gravar senha vazia ou com caracteres proibidos
	// Dado um backend capaz de aceitar valores inválidos
	// Quando o cofre tentar armazenar senha vazia ou com quebra de linha
	// Então deve rejeitar o valor antes da gravação

	store := Store{backend: &fakeBackend{}}

	ref := "empresa/staging/servico"
	if err := store.Set(context.Background(), ref, ""); err == nil {
		t.Fatal("senha vazia não deve ser gravada")
	}

	if err := store.Set(context.Background(), ref, "linha1\nlinha2"); err == nil {
		t.Fatal("senha com nova linha não deve ser gravada")
	}

	if err := store.Set(context.Background(), ref, "senha\rretorno"); err == nil {
		t.Fatal("senha com carriage return não deve ser gravada")
	}

	if _, err := store.Get(context.Background(), ref); !errors.Is(err, ErrNotFound) {
		t.Fatalf("validação falha deve preservar ausência da referência: %v", err)
	}
}

func TestCredentialReferenceValidation(t *testing.T) {
	// Cenário: Valida o formato das referências de credenciais
	for _, ref := range []string{"detran/hml/ftpuser", "company/prod/api-01", "a/b"} {
		if !ValidRef(ref) {
			t.Errorf("referência válida rejeitada: %q", ref)
		}
	}

	for _, ref := range []string{"", "a", "../secret", "org//password", "org/password\nX", "org/..", "/abs", "org/with space"} {
		if ValidRef(ref) {
			t.Errorf("referência inválida aceita: %q", ref)
		}
	}
}

func TestNativeKeyringReturnsNotFound(t *testing.T) {
	// Cenário: Informa ausência de credencial no cofre nativo
	oskeyring.MockInit()

	store := Store{}

	_, err := store.Get(context.Background(), "qa/production/inexistente")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("não encontrado da biblioteca nativa deve virar erro do domínio: %v", err)
	}
}

func TestKeyringRejectsInvalidReferencesWithoutBackend(t *testing.T) {
	// Subteste: "../fora" — Recusa referência com travessia de diretório
	// Subteste: "/absoluto" — Recusa referência com caminho absoluto
	// Subteste: "empresa//usuario" — Recusa referência com segmento vazio
	// Subteste: "empresa/conta_secreta" — Recusa referência com quebra de linha sem alterar cofre
	backend := &fakeBackend{}
	store := Store{backend: backend}

	for _, ref := range []string{"../fora", "/absoluto", "empresa//usuario", "empresa/conta\nsecreta"} {
		t.Run(ref, func(t *testing.T) {
			if err := store.Set(context.Background(), ref, "segredo"); err == nil {
				t.Fatal("referência inválida não pode ser gravada")
			}

			if _, err := store.Get(context.Background(), ref); err == nil {
				t.Fatal("referência inválida não pode ser consultada")
			}

			if err := store.Delete(context.Background(), ref); err == nil {
				t.Fatal("referência inválida não pode ser removida")
			}
		})
	}

	if len(backend.values) != 0 {
		t.Fatalf("nenhuma operação deveria alterar o cofre simulado: %+v", backend.values)
	}
}

func (f *fakeBackend) Set(service, user, password string) error {
	if f.err != nil {
		return f.err
	}

	if f.values == nil {
		f.values = make(map[string]string)
	}

	f.values[service+":"+user] = password

	return nil
}

func (f *fakeBackend) Get(service, user string) (string, error) {
	if f.err != nil {
		return "", f.err
	}

	value, ok := f.values[service+":"+user]
	if !ok {
		return "", oskeyring.ErrNotFound
	}

	return value, nil
}

func (f *fakeBackend) Delete(service, user string) error {
	if f.err != nil {
		return f.err
	}

	key := service + ":" + user
	if _, ok := f.values[key]; !ok {
		return oskeyring.ErrNotFound
	}

	delete(f.values, key)

	return nil
}

func (b canceledNotFoundBackend) Get(_, _ string) (string, error) {
	b.cancel()
	return "", oskeyring.ErrNotFound
}

func (b interruptedBackend) Set(_, _, _ string) error        { b.call(); return nil }
func (b interruptedBackend) Get(_, _ string) (string, error) { b.call(); return "valor-retornado", nil }
func (b interruptedBackend) Delete(_, _ string) error        { b.call(); return nil }
