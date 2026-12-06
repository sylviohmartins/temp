// Package collect reúne operações de descoberta, leitura, filtragem e
// transferência de logs, reutilizadas pelos comandos do namespace logs.
package collect

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"dex/internal/commands/logs/shared/credentials"
	"dex/internal/providers/ftpfs"
	"dex/internal/providers/remote"
	"dex/internal/providers/sshfs"
	"dex/internal/shared/inventory"
)

// writeOnlyClient mantém a capacidade de publicação e fechamento da sessão,
// mas impede que um destino com access.read=false seja usado para ler arquivos.
type writeOnlyClient struct {
	remote.Client
	remote.WriteClient
}

// Connect autentica fontes autorizadas para leitura de logs.
func Connect(ctx context.Context, src inventory.Source, vault credentials.Vault, allowInsecure bool) (remote.Client, error) {
	if src.Access != nil && !src.Access.Read {
		return nil, fmt.Errorf("servidor %q não permite leitura", src.Name)
	}

	if src.Auth == nil {
		return nil, fmt.Errorf("servidor %q não possui autenticação configurada", src.Name)
	}

	switch src.Protocol {
	case "ssh", "sftp":
		return connectSSH(ctx, src, vault)
	case "ftp", "ftps":
		return connectFTP(ctx, src, vault, allowInsecure)
	default:
		return nil, fmt.Errorf("nenhum provider de logs remoto disponível para o protocolo %q", src.Protocol)
	}
}

// ConnectWrite autentica apenas destinos SSH/SFTP com escrita explicitamente
// autorizada. As raízes do cliente são as de publicação, não as de leitura.
func ConnectWrite(ctx context.Context, src inventory.Source, vault credentials.Vault, _ bool) (remote.Client, error) {
	return connectWriteWith(ctx, src, vault, connectSSH)
}

// connectWriteWith verifica as capacidades de publicação mesmo quando o
// transporte autentica, mas não implementa a interface SFTP de escrita.
// A execução real continua usando connectSSH.
func connectWriteWith(
	ctx context.Context, src inventory.Source, vault credentials.Vault,
	connect func(context.Context, inventory.Source, credentials.Vault) (remote.Client, error),
) (remote.Client, error) {
	if src.Access == nil || !src.Access.Write {
		return nil, fmt.Errorf("servidor %q não permite publicação", src.Name)
	}

	if src.Protocol != "ssh" && src.Protocol != "sftp" {
		return nil, fmt.Errorf("servidor %q não oferece publicação por SFTP", src.Name)
	}

	if len(src.PublishPaths) == 0 {
		return nil, fmt.Errorf("servidor %q não declara publish_paths", src.Name)
	}

	if src.Auth == nil {
		return nil, fmt.Errorf("servidor %q não possui autenticação configurada", src.Name)
	}

	publish := src
	publish.Paths = append([]string(nil), src.PublishPaths...)

	client, err := connect(ctx, publish, vault)
	if err != nil {
		return nil, err
	}

	writer, ok := client.(remote.WriteClient)
	if !ok {
		return nil, errors.Join(fmt.Errorf("servidor %q não oferece publicação SFTP segura", src.Name), client.Close())
	}

	if !src.Access.Read {
		return &writeOnlyClient{Client: client, WriteClient: writer}, nil
	}

	return client, nil
}

func connectFTP(ctx context.Context, src inventory.Source, vault credentials.Vault, allowInsecure bool) (remote.Client, error) {
	if err := validateFTPAccess(src, allowInsecure); err != nil {
		return nil, err
	}

	secret, err := credentials.ResolvePassword(ctx, src.Auth, vault)
	if err != nil {
		return nil, fmt.Errorf("credencial FTP %q indisponível: %w", src.Auth.Ref, err)
	}

	client, err := ftpfs.Connect(ctx, ftpfs.Options{
		Host: src.Address, Port: src.Port, User: src.Auth.User,
		Password: secret, TLSServerName: src.TLSServerName,
		TLSRequired: src.Protocol == "ftps",
	})
	if err != nil {
		return nil, err
	}

	return client, nil
}

func validateFTPAccess(src inventory.Source, allowInsecure bool) error {
	if src.Auth.Method != "password" {
		return errors.New("FTP/FTPS exige referência de autenticação por senha")
	}

	if src.Protocol == "ftp" {
		env := strings.ToLower(src.Environment)
		if env == "production" || env == "prd" || env == "prod" {
			return errors.New("FTP sem criptografia não é permitido em produção")
		}

		if !src.AllowInsecure || !allowInsecure {
			return errors.New("FTP sem criptografia exige allow_insecure no YAML e --allow-insecure")
		}
	}

	return nil
}

func connectSSH(ctx context.Context, src inventory.Source, vault credentials.Vault) (remote.Client, error) {
	secret := ""

	if src.Auth.Method == "password" {
		var err error

		secret, err = credentials.ResolvePassword(ctx, src.Auth, vault)
		if err != nil {
			return nil, fmt.Errorf("credencial SSH %q indisponível: %w", src.Auth.Ref, err)
		}
	}

	client, err := sshfs.Connect(ctx, sshOptions(src), secret)
	if err != nil {
		return nil, err
	}

	return client, nil
}

// sshOptions traduz o inventário do Dex para a configuração técnica do SFTP.
// Esta borda é responsável por escolher as raízes e o tipo de autenticação.
func sshOptions(src inventory.Source) sshfs.Options {
	options := sshfs.Options{
		Address: src.Address,
		Port:    src.Port,
		Roots:   append([]string(nil), src.Paths...),
	}
	if src.Auth != nil {
		options.Auth = &sshfs.Auth{
			Method: src.Auth.Method,
			User:   src.Auth.User,
			Key:    src.Auth.Key,
		}
	}

	return options
}

func (*writeOnlyClient) List(context.Context, string) ([]remote.Entry, error) {
	return nil, errors.New("leitura não autorizada no destino SFTP")
}

func (*writeOnlyClient) Open(context.Context, string, int64) (io.ReadCloser, error) {
	return nil, errors.New("leitura não autorizada no destino SFTP")
}
