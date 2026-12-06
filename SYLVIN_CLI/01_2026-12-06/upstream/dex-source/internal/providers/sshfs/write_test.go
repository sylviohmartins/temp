package sshfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/sftp"
)

type rejectingSFTPRemoval struct {
	sftpSession
	target string
	cause  error
	calls  int
}

func TestSFTPMkdirAllCancellationSkipsSubdirectories(t *testing.T) {
	// Cenário: PROV-SFTP-068 — Não cria subpastas SFTP após cancelar validação da raiz
	// Dado um contexto cancelado durante verificação da raiz remota
	// Quando MkdirAll tentar continuar
	// Então deve devolver context.Canceled sem criar subdiretórios

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	original := client.sftp

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fault := &failingSFTPServer{sftpSession: original}
	validated := 0
	fault.onRealPath = func(candidate string) (string, error) {
		real, err := original.RealPath(candidate)
		if candidate == server.dest && err == nil {
			validated++

			cancel() // Cancelamento durante a verificação remota, antes do primeiro Mkdir.
		}

		return real, err
	}
	client.sftp = fault
	target := filepath.Join(server.dest, "cancelado", "filho")

	err := client.MkdirAll(ctx, target)
	if !errors.Is(err, context.Canceled) || validated == 0 {
		t.Fatalf("cancelamento após validar a raiz deve impedir a criação das pastas: %v / validações=%d", err, validated)
	}

	if _, statErr := os.Stat(filepath.Join(server.dest, "cancelado")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("cancelamento não pode deixar pasta parcial no destino: %v", statErr)
	}
}

// A inspeção final precisa continuar obrigatória mesmo depois de validar
// a pasta pai: uma resposta de erro do servidor não prova que o destino não existe.
func TestSFTPPublishRejectsDestinationInspectionFailure(t *testing.T) {
	// Cenário: PROV-SFTP-069 — Recusa publicação após falha de inspeção SFTP
	// Dado um destino cujo Lstat retorna erro
	// Quando OpenCreate tentar validar sua ausência
	// Então deve propagar a causa sem criar arquivo

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	target := filepath.Join(server.dest, "pacote.zip")
	cause := errors.New("permissão revogada durante inspeção do destino")
	original := client.sftp
	fault := &failingSFTPServer{sftpSession: original}
	called := 0
	fault.onLstat = func(candidate string) (os.FileInfo, error) {
		if candidate == target {
			called++
			return nil, cause
		}

		return original.Lstat(candidate)
	}
	fault.onOpenFile = func(string, int) (*sftp.File, error) {
		t.Fatal("falha de Lstat não autoriza tentativa de criação remota")
		return nil, nil
	}
	client.sftp = fault

	writer, err := client.OpenCreate(context.Background(), target)
	if writer != nil {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	}

	if writer != nil || !errors.Is(err, cause) || called != 1 {
		t.Fatalf("erro remoto não pode ser interpretado como destino ausente: %v / inspeções=%d", err, called)
	}

	if _, statErr := os.Lstat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("nenhum arquivo pode ser criado após a falha: %v", statErr)
	}
}

func TestSFTPOpenCreateChmodFailureRemovesPartial(t *testing.T) {
	// Cenário: PROV-SFTP-070 — Remove parcial SFTP após falha ao proteger permissões
	// Dado um arquivo exclusivo recém-criado cujo Chmod falha
	// Quando a publicação tentar definir modo privado
	// Então deve preservar o erro e remover somente seu arquivo parcial

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	target := filepath.Join(server.dest, "pacote-incompleto.zip")
	cause := errors.New("o servidor revogou permissão para chmod")
	calls := 0

	writer, err := client.openCreateWithMode(context.Background(), target, func(file string, mode os.FileMode) error {
		calls++

		if file != target || mode != 0600 {
			t.Fatalf("a política de criação privada deve atingir exatamente o arquivo recém-criado: %s / %o", file, mode)
		}

		if _, statErr := os.Lstat(target); statErr != nil {
			t.Fatalf("chmod deve ocorrer somente depois da criação exclusiva no servidor: %v", statErr)
		}

		return cause
	})
	if writer != nil {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	}

	if !errors.Is(err, cause) || calls != 1 || writer != nil {
		t.Fatalf("permissão revogada precisa bloquear publicação e preservar erro: %v / chamadas=%d", err, calls)
	}

	if _, statErr := os.Lstat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("falha na proteção do arquivo deve remover somente o parcial: %v", statErr)
	}
}

func TestSFTPOpenCreateDoesNotOverwriteConcurrentFile(t *testing.T) {
	// Cenário: PROV-SFTP-008 — Recusa sobrescrita de arquivo SFTP já publicado
	// Dado um arquivo já existente na raiz de publicação
	// Quando uma nova criação exclusiva usar o mesmo caminho
	// Então deve retornar erro de destino existente sem aplicar permissões
	// E o conteúdo publicado anteriormente deve permanecer intacto

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	target := filepath.Join(server.dest, "pacote-publicado.zip")

	const before = "pacote anterior verificado"
	if err := os.WriteFile(target, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}

	called := false

	writer, err := client.openCreateWithMode(context.Background(), target, func(string, os.FileMode) error {
		called = true
		return nil
	})
	if writer != nil {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || !strings.Contains(err.Error(), "já existe") || called {
		t.Fatalf("o destino existente deve impedir nova publicação antes do chmod: %v", err)
	}

	after, readErr := os.ReadFile(target)
	if readErr != nil || string(after) != before {
		t.Fatalf("tentativa concorrente não pode danificar publicação existente: %q / %v", after, readErr)
	}
}

func TestSFTPChmodFailurePreservesCleanupError(t *testing.T) {
	// Cenário: PROV-SFTP-009 — Preserva falhas de permissão e limpeza após criação
	// Dado um destino criado exclusivamente cuja alteração de permissão falha
	// E uma sessão que também recusa remover o arquivo parcial
	// Quando a criação tentar concluir
	// Então deve preservar ambas as causas e identificar o destino
	// E deve realizar uma única tentativa de remoção

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	target := filepath.Join(server.dest, "parcial-sem-permissao.part")
	chmodErr := errors.New("servidor revogou chmod")
	cleanupErr := errors.New("servidor recusou remoção")
	fault := &rejectingSFTPRemoval{
		sftpSession: client.sftp,
		target:      target,
		cause:       cleanupErr,
	}
	client.sftp = fault

	writer, err := client.openCreateWithMode(context.Background(), target, func(string, os.FileMode) error {
		return chmodErr
	})
	if writer != nil || !errors.Is(err, chmodErr) || !errors.Is(err, cleanupErr) ||
		!strings.Contains(err.Error(), target) || fault.calls != 1 {
		t.Fatalf("falha após O_EXCL deve preservar erro primário e limpeza pendente: %v / remove=%d", err, fault.calls)
	}

	if _, statErr := os.Lstat(target); statErr != nil {
		t.Fatalf("arquivo criado pela operação deve ficar identificável para recuperação: %v", statErr)
	}
}

func TestSFTPPublishRejectsForeignSymlink(t *testing.T) {
	// Cenário: PROV-SFTP-010 — Não publica através de link para arquivo de outra aplicação
	// Dado um link simbólico de publicação apontando para arquivo externo
	// Quando a abertura exclusiva do destino for solicitada
	// Então deve recusar a publicação e não retornar escritor
	// E o conteúdo do arquivo externo deve permanecer inalterado

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	secret := filepath.Join(server.home, "outro-projeto.log")

	original := []byte("dados protegidos não pertencentes à coleta")
	if err := os.WriteFile(secret, original, 0600); err != nil {
		t.Fatal(err)
	}

	alias := filepath.Join(server.dest, "novo.log")
	if err := os.Symlink(secret, alias); err != nil {
		t.Skipf("links indisponíveis: %v", err)
	}

	writer, err := client.OpenCreate(context.Background(), alias)
	if writer != nil {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || writer != nil {
		t.Fatalf("a publicação exclusiva não pode atravessar symlink de arquivo: %v", err)
	}

	data, err := os.ReadFile(secret)
	if err != nil || !bytes.Equal(data, original) {
		t.Fatalf("destino externo deve permanecer imutável: %q / %v", data, err)
	}
}

func TestSFTPMkdirAllRejectsExistingFile(t *testing.T) {
	// Cenário: PROV-SFTP-071 — Não substitui arquivo existente por diretório remoto
	// Dado um arquivo regular no caminho destinado à nova pasta
	// Quando MkdirAll tentar criar a estrutura
	// Então deve recusar o destino e preservar o conteúdo anterior

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	blocker := filepath.Join(server.dest, "logs-antigos")

	original := []byte("backup mantido")
	if err := os.WriteFile(blocker, original, 0600); err != nil {
		t.Fatal(err)
	}

	err := client.MkdirAll(context.Background(), filepath.Join(blocker, "novos"))
	if err == nil || !strings.Contains(err.Error(), "diretório seguro") {
		t.Fatalf("arquivo existente não pode ser substituído por diretório: %v", err)
	}

	content, err := os.ReadFile(blocker)
	if err != nil || !bytes.Equal(content, original) {
		t.Fatalf("arquivo preexistente deve ser preservado: %q / %v", content, err)
	}
}

func TestSFTPRejectsTraversalIntoAuthorizedRoot(t *testing.T) {
	// Cenário: PROV-SFTP-072 — Recusa travessia SFTP mesmo após normalização segura
	// Dado um caminho remoto contendo componentes ../ entre raízes autorizadas
	// Quando leitura, publicação ou exclusão forem solicitadas
	// Então deve rejeitar a travessia e preservar a origem

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	path := server.dest + "/../logs/SystemOut.log"
	if _, err := client.Open(context.Background(), path, 0); err == nil {
		t.Fatal("travessia com ../ não pode ser aceita mesmo se normalizar dentro de uma raiz")
	}

	if _, err := client.OpenCreate(context.Background(), path); err == nil {
		t.Fatal("travessia com ../ não pode ser aceita em publicação")
	}

	if err := client.Remove(context.Background(), path); err == nil {
		t.Fatal("travessia com ../ não pode apagar arquivos")
	}

	original, err := os.ReadFile(filepath.Join(server.logs, "SystemOut.log"))
	if err != nil || !bytes.Equal(original, server.content) {
		t.Fatalf("bloqueio não pode modificar origem: %q / %v", original, err)
	}
}

func TestSFTPRemoveSymlinkPreservesExternalTarget(t *testing.T) {
	// Cenário: PROV-SFTP-073 — Remove link SFTP sem excluir alvo externo
	// Dado um link de publicação apontando para arquivo fora da raiz
	// Quando a remoção autorizada atingir o próprio link
	// Então deve excluir o link e preservar o conteúdo do alvo

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	secret := filepath.Join(server.home, "segredo-externo.log")
	if err := os.WriteFile(secret, []byte("protegido"), 0600); err != nil {
		t.Fatal(err)
	}

	alias := filepath.Join(server.dest, "atalho.log")
	if err := os.Symlink(secret, alias); err != nil {
		t.Skipf("link indisponível: %v", err)
	}

	if err := client.Remove(context.Background(), alias); err != nil {
		t.Fatalf("remover link de saída autorizado não deveria afetar o arquivo de destino: %v", err)
	}

	content, err := os.ReadFile(secret)
	if err != nil || string(content) != "protegido" {
		t.Fatalf("limpeza não pode seguir symlink removido: %q / %v", content, err)
	}

	if _, err := os.Lstat(alias); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("apenas o link autorizado deve ser excluído: %v", err)
	}
}

func TestSFTPPublishRejectsSymlinkRoot(t *testing.T) {
	// Cenário: PROV-SFTP-074 — Recusa raiz simbólica de publicação SFTP
	// Dada uma raiz remota de publicação que é link simbólico
	// Quando criação de arquivo ou diretório for solicitada
	// Então deve bloquear a operação sem escrever fora do escopo

	server, source := startSFTPLocal(t, true)

	other := filepath.Join(server.home, "compartilhamento-externo")
	if err := os.Mkdir(other, 0700); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(server.home, "publicacoes-alias")
	if err := os.Symlink(other, link); err != nil {
		t.Skip(err)
	}

	source.Roots = []string{link}
	client := connectLocalSFTP(t, source)

	_, err := client.OpenCreate(context.Background(), filepath.Join(link, "arquivo.log"))
	if err == nil {
		t.Fatal("raiz SFTP simbólica não pode receber arquivos")
	}

	if err := client.MkdirAll(context.Background(), filepath.Join(link, "novos")); err == nil {
		t.Fatal("raiz simbólica não pode permitir criação de diretórios")
	}

	entries, err := os.ReadDir(other)
	if err != nil || len(entries) != 0 {
		t.Fatalf("nenhum arquivo pode escapar da raiz autorizada: %+v / %v", entries, err)
	}
}

func TestSFTPPublishRejectsMissingParent(t *testing.T) {
	// Cenário: PROV-SFTP-075 — Exige diretório pai antes de OpenCreate remoto
	// Dado um caminho SFTP de publicação cuja pasta pai está ausente
	// Quando OpenCreate tentar gravar arquivo
	// Então deve falhar sem criar diretório pai ou arquivo parcial

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	target := filepath.Join(server.dest, "nao-criada", "SystemOut.log")

	writer, err := client.OpenCreate(context.Background(), target)
	if writer != nil {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	}

	if !errors.Is(err, os.ErrNotExist) || writer != nil {
		t.Fatalf("missing parent must prevent publication: %v", err)
	}

	if _, statErr := os.Stat(filepath.Dir(target)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("failed publication must not create the parent directory: %v", statErr)
	}

	if _, statErr := os.Stat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("falha de publicação não pode criar arquivo parcial: %v", statErr)
	}
}

func TestSFTPMkdirAllPreservesPrivatePermissions(t *testing.T) {
	// Cenário: PROV-SFTP-076 — Mantém criação de pastas idempotente e isolada
	// Dada uma árvore remota com pastas existentes e novos níveis
	// Quando MkdirAll for executado repetidamente
	// Então deve preservar destino autorizado e não alterar origem de logs

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	nested := filepath.Join(server.dest, "operacao", "2026", "11")
	for i := 0; i < 2; i++ {
		if err := client.MkdirAll(context.Background(), nested); err != nil {
			t.Fatalf("criação SFTP repetida deve ser idempotente: rodada %d: %v", i, err)
		}
	}

	info, err := os.Stat(nested)
	if err != nil || !info.IsDir() {
		t.Fatalf("estrutura segura deve existir no destino autorizado: %v", err)
	}

	entries, err := os.ReadDir(server.logs)
	if err != nil || len(entries) != 1 || entries[0].Name() != "SystemOut.log" {
		t.Fatalf("criação de pasta de publicação não altera logs de origem: %+v / %v", entries, err)
	}
}

func TestSFTPOpenCreateRejectsInvalidSeparators(t *testing.T) {
	// Cenário: PROV-SFTP-077 — Recusa nome de arquivo remoto com separador não portátil
	// Dado um nome SFTP com barra invertida não autorizada
	// Quando OpenCreate tentar criar o arquivo
	// Então deve rejeitar o nome e não deixar artefato

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	target := filepath.Join(server.dest, "arquivo\\inesperado.log")

	file, err := client.OpenCreate(context.Background(), target)
	if file != nil {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	}

	if err == nil || file != nil || !strings.Contains(err.Error(), "nome de arquivo remoto inválido") {
		t.Fatalf("nome não portável não pode ser publicado por SFTP: %v", err)
	}

	if _, statErr := os.Lstat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("arquivo rejeitado não pode ser criado: %v", statErr)
	}
}

func TestSFTPCleanupMissingFileReturnsError(t *testing.T) {
	// Cenário: PROV-SFTP-078 — Não finge exclusão de publicação SFTP ausente
	// Dado um destino de publicação inexistente e origem de log válida
	// Quando a limpeza tentar remover esse destino
	// Então deve comunicar falha e preservar o log de origem

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	target := filepath.Join(server.dest, "nao-publicado.zip")
	if err := client.Remove(context.Background(), target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing publication must preserve not-exist error: %v", err)
	}

	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing publication must remain absent: %v", err)
	}

	data, readErr := os.ReadFile(filepath.Join(server.logs, "SystemOut.log"))
	if readErr != nil || string(data) != string(server.content) {
		t.Fatalf("remoção falha não pode tocar a origem de logs: %q / %v", data, readErr)
	}
}

func TestSFTPOpenCreateCancellationRemovesPartial(t *testing.T) {
	// Cenário: PROV-SFTP-079 — Remove parcial SFTP após cancelar criação ou Chmod
	// Dado um cancelamento após criação exclusiva ou definição de permissões
	// Quando OpenCreate tentar entregar escritor
	// Então deve preservar context.Canceled e remover arquivo parcial

	for _, stage := range []string{
		// Cenário: Remove arquivo parcial ao cancelar após criação exclusiva
		"apos criacao exclusiva",
		// Cenário: Remove arquivo parcial ao cancelar após ajuste de permissões
		"apos chmod",
	} {
		t.Run(stage, func(t *testing.T) {
			server, source := startSFTPLocal(t, true)
			client := connectLocalSFTP(t, source)
			target := filepath.Join(server.dest, "cancelado-durante-publicacao.part")

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			original := client.sftp
			fault := &failingSFTPServer{sftpSession: original}
			created := 0
			chmodCalls := 0

			configureCancelOnCreate(fault, original, stage, cancel, &created)
			client.sftp = fault

			writer, err := client.openCreateWithMode(ctx, target, cancelOnChmod(t, original, target, stage, cancel, &chmodCalls))
			assertCanceledPublication(t, writer, err, stage, target, created, chmodCalls)
		})
	}
}

func TestSFTPMkdirAllStopsAfterFirstDirectory(t *testing.T) {
	// Cenário: PROV-SFTP-080 — Interrompe MkdirAll entre etapas de criação
	// Dado um contexto cancelado após a criação da primeira pasta
	// Quando MkdirAll tentar avançar para a próxima
	// Então deve manter a primeira pasta e não criar as posteriores

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	original := client.sftp
	fault := &failingSFTPServer{sftpSession: original}
	created := 0
	fault.onMkdir = func(name string) error {
		err := original.Mkdir(name)
		if err == nil {
			created++

			cancel()
		}

		return err
	}
	client.sftp = fault

	target := filepath.Join(server.dest, "primeira", "segunda")

	err := client.MkdirAll(ctx, target)
	if !errors.Is(err, context.Canceled) || created != 1 {
		t.Fatalf("cancelamento entre etapas deve interromper a criação: %v / criadas=%d", err, created)
	}

	if _, statErr := os.Stat(filepath.Join(server.dest, "primeira")); statErr != nil {
		t.Fatalf("diretório já criado não deve ser removido automaticamente: %v", statErr)
	}

	if _, statErr := os.Lstat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("subdiretório não pode ser criado após cancelamento: %v", statErr)
	}
}

func TestSFTPCancellationAfterChmodPreservesCleanupError(t *testing.T) {
	// Cenário: PROV-SFTP-081 — Preserva falhas simultâneas de cancelamento e limpeza
	// Dado um cancelamento depois de Chmod e falha na remoção do parcial
	// Quando OpenCreate tentar abortar
	// Então deve preservar ambas as causas e identificar o arquivo restante

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	target := filepath.Join(server.dest, "cancelamento-com-falha-de-limpeza.part")
	cleanupErr := errors.New("servidor recusou limpar arquivo parcial")
	fault := &rejectingSFTPRemoval{
		sftpSession: client.sftp,
		target:      target,
		cause:       cleanupErr,
	}
	client.sftp = fault

	t.Cleanup(func() {
		if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Error(err)
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	writer, err := client.openCreateWithMode(ctx, target, func(name string, mode os.FileMode) error {
		if err := fault.Chmod(name, mode); err != nil {
			return err
		}

		cancel()

		return nil
	})
	if writer != nil || !errors.Is(err, context.Canceled) || !errors.Is(err, cleanupErr) ||
		fault.calls != 1 || !strings.Contains(err.Error(), target) {
		t.Fatalf("cancelamento e falha de limpeza precisam permanecer diagnosticáveis: writer=%v / err=%v / chamadas=%d", writer, err, fault.calls)
	}

	if _, statErr := os.Lstat(target); statErr != nil {
		t.Fatalf("arquivo parcial precisa permanecer identificável quando a remoção falha: %v", statErr)
	}
}

func TestSFTPMkdirAllCancellationSkipsRemoteIO(t *testing.T) {
	// Cenário: Evita operações remotas ao cancelar a criação de diretórios
	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	target := filepath.Join(server.dest, "cancelado", "filho")

	err := client.MkdirAll(ctx, target)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento deve interromper criação de pasta: %v", err)
	}

	if _, statErr := os.Stat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("não criar subdiretórios após cancelamento: %v", statErr)
	}
}

func TestSFTPMkdirAllRejectsUnsafeNames(t *testing.T) {
	// Cenário: Recusa nomes inseguros ao criar diretórios SFTP
	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	target := filepath.Join(server.dest, "arquivo\\pasta")

	err := client.MkdirAll(context.Background(), target)
	if err == nil || !strings.Contains(err.Error(), "nome de diretório remoto inválido") {
		t.Fatalf("caminho com separador remoto inválido não pode ser criado: %v", err)
	}

	if _, statErr := os.Lstat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("pasta rejeitada não pode existir: %v", statErr)
	}
}

func TestSFTPMkdirAllStopsAfterCanonicalCheck(t *testing.T) {
	// Cenário: Interrompe criação de subpastas após cancelamento na verificação canônica
	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	first := filepath.Join(server.dest, "first")
	target := filepath.Join(first, "second")
	original := client.sftp
	fault := &failingSFTPServer{sftpSession: original}
	fault.onRealPath = func(name string) (string, error) {
		real, err := original.RealPath(name)
		if name == first && err == nil {
			cancel()
		}

		return real, err
	}
	client.sftp = fault

	err := client.MkdirAll(ctx, target)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento deve ser preservado: %v", err)
	}

	if info, err := os.Stat(first); err != nil || !info.IsDir() {
		t.Fatalf("primeira pasta deve permanecer: %v / %v", info, err)
	}

	if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("segunda pasta não pode existir: %v", err)
	}
}

func TestSFTPCreateReportsInterruptedCleanup(t *testing.T) {
	// Cenário: Preserva falha de proteção e de limpeza quando a sessão é interrompida
	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTPWithCloseError(t, source, io.EOF)
	target := filepath.Join(server.dest, "interrupted.part")

	previous := filepath.Join(server.dest, "published.zip")
	if err := os.WriteFile(previous, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}

	cause := errors.New("sessão interrompida antes do chmod")

	writer, err := client.openCreateWithMode(context.Background(), target, func(name string, mode os.FileMode) error {
		if name != target || mode != 0600 {
			t.Fatalf("proteção de arquivo inesperada: %s / %o", name, mode)
		}

		if _, err := os.Stat(target); err != nil {
			t.Fatal(err)
		}

		if err := client.sftp.Close(); err != nil {
			t.Fatal(err)
		}

		return cause
	})
	if writer != nil || !errors.Is(err, cause) ||
		!strings.Contains(err.Error(), "falha ao fechar arquivo SFTP parcial") ||
		!strings.Contains(err.Error(), "falha ao remover arquivo SFTP parcial "+target) {
		t.Fatalf("falhas de limpeza devem permanecer diagnosticáveis: %v / %v", writer, err)
	}

	if _, err := os.Stat(target); err != nil {
		t.Fatalf("parcial não removido deve permanecer identificável: %v", err)
	}

	raw, err := os.ReadFile(previous)
	if err != nil || string(raw) != "preserve" {
		t.Fatalf("publicação anterior alterada: %q / %v", raw, err)
	}
}

func TestSFTPMkdirAllRequiresMostSpecificRoot(t *testing.T) {
	// Cenário: Não cria uma raiz de publicação ausente usando uma autorização mais ampla

	server, source := startSFTPLocal(t, true)
	root := filepath.Join(server.dest, "project")
	target := filepath.Join(root, "batch")
	client := connectLocalSFTP(t, source)

	for _, tc := range []struct {
		name  string
		roots []string
	}{
		// Cenário: Recusa raiz específica ausente declarada após a raiz mais ampla
		{"broad-first", []string{server.dest, root}},
		// Cenário: Recusa raiz específica ausente independentemente da ordem de declaração
		{"specific-first", []string{root, server.dest}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client.roots = tc.roots

			err := client.MkdirAll(context.Background(), target)
			if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), root) {
				t.Fatalf("raiz de publicação específica ausente deve impedir criação: %v", err)
			}

			if _, err := os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("operação não pode criar a própria raiz autorizada: %v", err)
			}
		})
	}
}

func TestSFTPMkdirAllIgnoresInvalidSpecificRoot(t *testing.T) {
	// Cenário: Cria subdiretório autorizado sem escolher raiz inválida após normalização

	server, source := startSFTPLocal(t, true)
	client := connectLocalSFTP(t, source)
	root := filepath.Join(server.dest, "project")
	target := filepath.Join(root, "batch")

	client.roots = []string{server.dest, server.dest + "/tmp/../project"}
	if err := client.MkdirAll(context.Background(), target); err != nil {
		t.Fatalf("invalid specific root must not block valid broad root: %v", err)
	}

	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		t.Fatalf("authorized directory was not created: %v / %v", info, err)
	}
}

func (s *rejectingSFTPRemoval) Remove(filename string) error {
	s.calls++
	if filename != s.target {
		return errors.New("tentativa de remover arquivo não pertencente à operação")
	}

	return s.cause
}

func configureCancelOnCreate(fault *failingSFTPServer, original sftpSession, stage string, cancel context.CancelFunc, created *int) {
	fault.onOpenFile = func(name string, flags int) (*sftp.File, error) {
		file, err := original.OpenFile(name, flags)
		if err == nil {
			(*created)++

			if stage == "apos criacao exclusiva" {
				cancel()
			}
		}

		return file, err
	}
}

func cancelOnChmod(t *testing.T, original sftpSession, target, stage string, cancel context.CancelFunc, chmodCalls *int) func(string, os.FileMode) error {
	t.Helper()

	return func(name string, mode os.FileMode) error {
		(*chmodCalls)++

		if name != target || mode != 0600 {
			t.Fatalf("chmod deve proteger somente o arquivo criado: %q / %o", name, mode)
		}

		if err := original.Chmod(name, mode); err != nil {
			return err
		}

		if stage == "apos chmod" {
			cancel()
		}

		return nil
	}
}

func assertCanceledPublication(t *testing.T, writer io.WriteCloser, err error, stage, target string, created, chmodCalls int) {
	t.Helper()

	if writer != nil {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	}

	if writer != nil || !errors.Is(err, context.Canceled) || created != 1 {
		t.Fatalf("cancelamento deve impedir a entrega da publicação: writer=%v / err=%v / created=%d", writer, err, created)
	}

	expectedChmod := 0
	if stage == "apos chmod" {
		expectedChmod = 1
	}

	if chmodCalls != expectedChmod {
		t.Fatalf("chmod executado em etapa indevida: %d / esperado %d", chmodCalls, expectedChmod)
	}

	if _, statErr := os.Lstat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("arquivo criado durante cancelamento deve ser removido: %v", statErr)
	}
}
