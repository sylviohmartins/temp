package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"path"
	"strings"

	"dex/internal/core/storage"
	"dex/internal/providers/keyring"
	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

type Destination struct {
	Remote bool
	Host   string
	Path   string
}

func ParseDestination(value string) (Destination, error) {
	if value == "" {
		return Destination{}, errors.New("informe --output")
	}

	if strings.ContainsAny(value, "\x00\r\n") {
		return Destination{}, errors.New("--output contém caracteres inválidos")
	}

	var host, directory string
	if h, p, ok := strings.Cut(value, ":"); ok && h != "" && strings.HasPrefix(p, "/") {
		host, directory = h, p
	} else if h, p, ok := strings.Cut(value, "/"); ok && net.ParseIP(h) != nil {
		host, directory = h, "/"+p
	} else {
		if h, _, ok := strings.Cut(value, ":"); ok && net.ParseIP(h) != nil {
			return Destination{}, errors.New("destino remoto exige caminho absoluto: IP:/pasta")
		}

		return Destination{Path: value}, nil
	}

	if strings.ContainsAny(host, "/\\ ") || host == "." || host == ".." {
		return Destination{}, errors.New("servidor de destino inválido")
	}

	if err := remote.CheckAllowedPath([]string{"/"}, directory); err != nil {
		return Destination{}, fmt.Errorf("caminho remoto inválido: %w", err)
	}

	return Destination{Remote: true, Host: host, Path: path.Clean(directory)}, nil
}

// verifyDestination confere espaço local ou autentica o destino remoto autorizado.
func (c *collection) verifyDestination() error {
	return c.verifyDestinationWithProbe(storage.Probe)
}

// verifyDestinationWithProbe verifica a reserva em bytes antes de publicar,
// permitindo reproduzir volumes sem espaço ou indisponíveis sem montar discos.
func (c *collection) verifyDestinationWithProbe(probe func(string) (int64, string, error)) error {
	ctx, output, destinationSource := c.ctx, c.output, c.destinationSource
	if err := ctx.Err(); err != nil {
		return err
	}

	connector, stage, clients := c.writeConnector, c.stage, c.clients

	var remoteWriter remote.WriteClient

	destStep := "Conferindo destino e espaço livre local"
	if destinationSource != nil {
		destStep = "Autenticando no destino SFTP autorizado"
	}

	stage(true, destStep)

	if destinationSource == nil {
		if err := c.verifyLocalDestination(probe, output.Path); err != nil {
			return err
		}
	} else {
		var err error

		remoteWriter, err = authenticateDestination(ctx, connector, destinationSource, clients)
		if err != nil {
			return err
		}
	}

	if destinationSource == nil {
		stage(false, "Destino local e espaço livre conferidos")
	} else {
		stage(false, "Conexão e política de escrita SFTP conferidas")
	}

	c.remoteWriter = remoteWriter

	return nil
}

func (c *collection) verifyLocalDestination(probe func(string) (int64, string, error), directory string) error {
	free, _, err := probe(directory)
	if err != nil {
		return fmt.Errorf("destino local: %w", err)
	}

	if free <= int64(c.minFreeGiB())*storage.GiB {
		return fmt.Errorf("destino local precisa manter %d GiB livres", c.minFreeGiB())
	}

	return nil
}

func authenticateDestination(ctx context.Context, connector Connector, destinationSource *inventory.Source, clients map[string]remote.Client) (remote.WriteClient, error) {
	targetClient, err := connector(ctx, *destinationSource, keyring.Store{}, false)
	if err != nil {
		return nil, fmt.Errorf("destino remoto %s: %w", destinationSource.Name, err)
	}

	clients["__destination__"] = targetClient

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	remoteWriter, ok := targetClient.(remote.WriteClient)
	if !ok {
		return nil, errors.New("provedor remoto não oferece escrita SFTP segura")
	}

	return remoteWriter, nil
}
