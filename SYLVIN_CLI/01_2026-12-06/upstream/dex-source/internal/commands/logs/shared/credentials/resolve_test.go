package credentials

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dex/internal/shared/inventory"
)

type mockVault struct {
	value string
	err   error
	onGet func(context.Context, string)
}

func TestResolvePasswordPropagatesVaultError(t *testing.T) {
	// Cenário: LOG-CREDENTIALS-001 — Propaga falha do cofre ao resolver credencial
	// Dado um perfil de autenticação por senha com referência configurada
	// E um cofre simulado que retorna erro
	// Quando a senha for resolvida
	// Então deve preservar a causa retornada pelo cofre

	expected := errors.New("vault unavailable")

	_, err := ResolvePassword(context.Background(), &inventory.AuthProfile{Method: "password", Ref: "org/hml/ftp"}, mockVault{err: expected})
	if !errors.Is(err, expected) {
		t.Fatalf("expected vault error: %v", err)
	}
}

func TestResolvePasswordRejectsMissingVault(t *testing.T) {
	// Cenário: LOG-CREDENTIALS-003 — Recusa autenticação por senha sem cofre disponível
	// Dado um perfil que exige senha e não dispõe de backend de credenciais
	// Quando a senha for resolvida
	// Então deve retornar erro de indisponibilidade do cofre
	// E não deve inventar ou devolver qualquer segredo

	secret, err := ResolvePassword(context.Background(),
		&inventory.AuthProfile{Method: "password", Ref: "equipe/staging/servidor"}, nil)
	if secret != "" || err == nil || !strings.Contains(err.Error(), "provedor de credenciais indisponível") {
		t.Fatalf("sem cofre, nenhuma credencial pode ser inventada: %q / %v", secret, err)
	}
}

func TestResolvePasswordRejectsInvalidProfile(t *testing.T) {
	// Cenário: LOG-CREDENTIALS-002 — Recusa perfis sem referência de senha válida
	// Dados perfis ausentes, métodos incompatíveis ou sem referência
	// Quando a resolução de senha for solicitada
	// Então deve devolver erro de configuração em cada caso
	// E não deve retornar nenhum segredo

	for _, tc := range []struct {
		name string
		auth *inventory.AuthProfile
	}{
		// Cenário: Recusa resolução sem perfil de autenticação
		{"perfil ausente", nil},
		// Cenário: Recusa método de autenticação diferente de senha
		{"different authentication method", &inventory.AuthProfile{Method: "ssh-agent", Ref: "equipe/staging/servidor"}},
		// Cenário: Recusa autenticação por senha sem referência no cofre
		{"missing credential reference", &inventory.AuthProfile{Method: "password"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			secret, err := ResolvePassword(context.Background(), tc.auth, mockVault{onGet: func(context.Context, string) {
				t.Fatal("invalid authentication must not query the vault")
			}})
			if secret != "" || err == nil || !strings.Contains(err.Error(), "exige referência de credencial") {
				t.Fatalf("perfil inválido deve falhar antes de consultar cofre: %q / %v", secret, err)
			}
		})
	}
}
func TestResolvePasswordUsingVault(t *testing.T) {
	// Cenário: Obtém senha do cofre pela referência declarada
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const ref = "org/hml/ftp"

	calls := 0
	vault := mockVault{value: "session-secret", onGet: func(gotCtx context.Context, gotRef string) {
		calls++

		if gotCtx != ctx || gotRef != ref {
			t.Fatal("vault must receive the original context and credential reference")
		}
	}}

	secret, err := ResolvePassword(ctx, &inventory.AuthProfile{Method: "password", Ref: ref}, vault)
	if err != nil || secret != "session-secret" || calls != 1 {
		t.Fatalf("credential resolution failed: calls=%d err=%v", calls, err)
	}
}
func (m mockVault) Get(ctx context.Context, ref string) (string, error) {
	if m.onGet != nil {
		m.onGet(ctx, ref)
	}

	return m.value, m.err
}
