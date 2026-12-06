package sshfs

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// authMethods oferece os métodos compatíveis com o perfil, sem expor segredos.
func authMethods(p *Auth, password string) ([]ssh.AuthMethod, io.Closer, error) {
	switch p.Method {
	case "password":
		if password == "" {
			return nil, nil, errors.New("senha SSH indisponível no cofre de credenciais")
		}

		return []ssh.AuthMethod{ssh.Password(password), ssh.KeyboardInteractive(passwordChallenge(password))}, nil, nil
	case "ssh-key":
		return keyAuth(p.Key)
	case "ssh-agent":
		return agentAuth()
	default:
		return nil, nil, fmt.Errorf("método de autenticação SSH %q não suportado", p.Method)
	}
}

// passwordChallenge responde à pergunta de senha sem eco.
// O protocolo permite rodadas sem perguntas (mensagens informativas).
// Desafios MFA e perguntas inesperadas nunca recebem a senha automaticamente.
func passwordChallenge(password string) ssh.KeyboardInteractiveChallenge {
	return func(_ string, _ string, questions []string, echos []bool) ([]string, error) {
		if len(questions) == 0 && len(echos) == 0 {
			return []string{}, nil
		}

		if len(questions) != 1 || len(echos) != 1 {
			return nil, fmt.Errorf("desafio SSH interativo não suportado (%d perguntas, %d indicadores de eco)",
				len(questions), len(echos))
		}

		if echos[0] {
			return nil, errors.New("pergunta SSH com eco habilitado não suportada")
		}

		prompt := strings.ToLower(strings.TrimSpace(questions[0]))
		if !strings.Contains(prompt, "password") && !strings.Contains(prompt, "senha") {
			return nil, errors.New("pergunta SSH diferente de senha não suportada")
		}

		return []string{password}, nil
	}
}

func keyAuth(key string) ([]ssh.AuthMethod, io.Closer, error) {
	file := key
	if strings.HasPrefix(file, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, nil, err
		}

		file = filepath.Join(home, file[2:])
	}

	b, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, fmt.Errorf("chave privada SSH: %w", err)
	}

	signer, err := ssh.ParsePrivateKey(b)
	if err != nil {
		return nil, nil, errors.New("chave privada SSH inválida; use ssh-agent para chaves protegidas por senha")
	}

	return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil, nil
}

func agentAuth() ([]ssh.AuthMethod, io.Closer, error) {
	sock := os.Getenv("SSH_AUTH_SOCK")
	if sock == "" {
		return nil, nil, errors.New("SSH_AUTH_SOCK não configurado; configure ssh-agent")
	}

	conn, err := net.DialTimeout("unix", sock, 5*time.Second)
	if err != nil {
		return nil, nil, errors.New("agente SSH inacessível")
	}

	signers, err := agent.NewClient(conn).Signers()
	if err != nil || len(signers) == 0 {
		return nil, nil, errors.Join(errors.New("agente SSH sem identidade utilizável"), conn.Close())
	}

	return []ssh.AuthMethod{ssh.PublicKeys(signers...)}, conn, nil
}
