package shared

import (
	"context"
	"errors"
	"strings"
)

// Target identifica o modo de inspeção resolvido.
type Target string

// LocalTarget representa a própria máquina, sem dependência de inventário.
const LocalTarget Target = "local"

var (
	// ErrEmptyHost indica um seletor informado sem valor.
	ErrEmptyHost = errors.New("informe um ID, hostname ou IP em --host")
	// ErrRemoteUnavailable impede acesso remoto antes da capacidade autorizada.
	ErrRemoteUnavailable = errors.New("a inspeção remota ainda não está disponível")
)

// SelectInspectTarget resolve apenas o modo local. Um seletor não nulo
// representa --host explícito, mesmo quando vazio; nunca recorre ao modo local
// diante de um pedido remoto inválido ou ainda não suportado.
func SelectInspectTarget(ctx context.Context, host *string) (Target, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	if host == nil {
		return LocalTarget, nil
	}

	if strings.TrimSpace(*host) == "" {
		return "", ErrEmptyHost
	}

	return "", ErrRemoteUnavailable
}
