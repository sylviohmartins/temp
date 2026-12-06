// Package keyring acessa o cofre do sistema pelo protocolo nativo de segredos.
// No Linux, a comunicação usa Secret Service via D-Bus, sem executáveis auxiliares.
package keyring

import (
	"context"
	"errors"
	"fmt"
	"strings"

	oskeyring "github.com/zalando/go-keyring"
)

// backend permite testar o provedor sem acessar o cofre real do computador.
type backend interface {
	Set(service, user, password string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

type nativeBackend struct{}

// Store mantém o contrato existente e utiliza o cofre nativo por padrão.
type Store struct {
	backend backend
}

const service = "dex"

var (
	ErrNotFound      = errors.New("credencial não encontrada")
	ErrUnavailable   = errors.New("cofre do sistema indisponível; verifique se o Secret Service da sessão está ativo e desbloqueado")
	ErrInvalidSecret = errors.New("credencial armazenada contém caracteres inválidos")
)

func (nativeBackend) Set(service, user, password string) error {
	return oskeyring.Set(service, user, password)
}
func (nativeBackend) Get(service, user string) (string, error) {
	return oskeyring.Get(service, user)
}

func (nativeBackend) Delete(service, user string) error {
	return oskeyring.Delete(service, user)
}

// Set salva a senha sem passá-la a outro processo ou gravá-la no projeto.
func (s Store) Set(ctx context.Context, ref, secret string) error {
	if !ValidRef(ref) {
		return errors.New("referência de credencial inválida")
	}

	if !validSecret(secret) {
		return errors.New("a senha deve ser preenchida e conter apenas uma linha")
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if err := s.client().Set(service, ref, secret); err != nil {
		return fmt.Errorf("não foi possível armazenar a credencial: %w", ErrUnavailable)
	}

	return ctx.Err()
}

// Get recupera a senha sem mostrá-la na saída ou nos argumentos da CLI.
func (s Store) Get(ctx context.Context, ref string) (string, error) {
	if !ValidRef(ref) {
		return "", errors.New("referência de credencial inválida")
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	secret, err := s.client().Get(service, ref)

	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", ctxErr
	}

	if errors.Is(err, oskeyring.ErrNotFound) {
		return "", ErrNotFound
	}

	if err != nil {
		return "", fmt.Errorf("não foi possível consultar a credencial: %w", ErrUnavailable)
	}

	if secret == "" {
		return "", ErrNotFound
	}

	if !validSecret(secret) {
		return "", ErrInvalidSecret
	}

	return secret, nil
}

// Delete remove a credencial indicada sem afetar outras referências do cofre.
func (s Store) Delete(ctx context.Context, ref string) error {
	if !ValidRef(ref) {
		return errors.New("referência de credencial inválida")
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	err := s.client().Delete(service, ref)
	if errors.Is(err, oskeyring.ErrNotFound) {
		return ErrNotFound
	}

	if err != nil {
		return fmt.Errorf("não foi possível remover a credencial: %w", ErrUnavailable)
	}

	return ctx.Err()
}

func (s Store) client() backend {
	if s.backend != nil {
		return s.backend
	}

	return nativeBackend{}
}

func ValidRef(ref string) bool {
	if len(ref) < 3 || len(ref) > 160 || strings.HasPrefix(ref, "/") || strings.HasSuffix(ref, "/") || strings.Contains(ref, "//") || strings.Contains(ref, "..") {
		return false
	}

	for _, c := range ref {
		if !validRefRune(c) {
			return false
		}
	}

	return true
}

// validSecret mantém a mesma exigência na escrita e na leitura de valores
// que também podem ter sido inseridos diretamente pelo cofre do sistema.
func validSecret(secret string) bool {
	return secret != "" && !strings.ContainsAny(secret, "\r\n")
}

func validRefRune(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '/' || c == '-' || c == '_' || c == '.'
}
