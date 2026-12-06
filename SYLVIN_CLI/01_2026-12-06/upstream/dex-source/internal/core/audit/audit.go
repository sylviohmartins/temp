// Package audit registra eventos operacionais em JSONL, sem dados sensíveis.
// Não recebe argumentos originais, credenciais nem a saída dos comandos.
package audit

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"dex/internal/core/paths"
)

// Event representa um evento operacional sem informações sensíveis. Nunca incluir argumentos,
// mensagens de erro, variáveis de ambiente ou metadados livres neste contrato.
type Event struct {
	Timestamp  time.Time `json:"timestamp"`
	RunID      string    `json:"run_id"`
	Event      string    `json:"event"`
	Namespace  string    `json:"namespace"`
	Command    string    `json:"command"`
	Task       string    `json:"task"`
	Status     string    `json:"status"`
	DurationMS int64     `json:"duration_ms,omitempty"`
}

type Writer struct{ Path string }

// auditFile contém apenas as operações necessárias para persistir um evento.
type auditFile interface {
	Chmod(os.FileMode) error
	Write([]byte) (int, error)
	Sync() error
	Close() error
}

type auditIO struct {
	mkdirAll func(string, os.FileMode) error
	lstat    func(string) (os.FileInfo, error)
	openFile func(string, int, os.FileMode) (auditFile, error)
}

func NewID() (string, error) {
	return newIDFrom(rand.Reader)
}

func systemAuditIO() auditIO {
	return auditIO{
		mkdirAll: os.MkdirAll,
		lstat:    os.Lstat,
		openFile: func(name string, flag int, perm os.FileMode) (auditFile, error) {
			return os.OpenFile(name, flag, perm)
		},
	}
}

// newIDFrom permite validar falhas da fonte criptográfica sem substituir
// variáveis globais nem enfraquecer a geração usada em produção.
func newIDFrom(entropy io.Reader) (string, error) {
	var b [12]byte
	if _, err := io.ReadFull(entropy, b[:]); err != nil {
		return "", err
	}

	return hex.EncodeToString(b[:]), nil
}
func (w Writer) Append(e Event) error {
	return w.appendWithIO(e, systemAuditIO())
}

// appendWithIO testa recusas do volume e escritas parciais sem trocar
// descritores globais nem exigir privilégios na máquina de CI.
func (w Writer) appendWithIO(e Event, fs auditIO) (resultErr error) {
	if err := validateEvent(e); err != nil {
		return err
	}

	if e.Timestamp.IsZero() {
		e.Timestamp = time.Now().UTC()
	}

	path := w.Path
	if path == "" {
		var err error

		path, err = paths.AuditFile()
		if err != nil {
			return err
		}
	}

	if err := fs.mkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}

	if err := validateAuditPath(path, fs); err != nil {
		return err
	}

	f, err := fs.openFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return err
	}

	defer func() {
		if err := f.Close(); err != nil {
			resultErr = errors.Join(resultErr, err)
		}
	}()

	if err := f.Chmod(0600); err != nil {
		return err
	}

	b, err := json.Marshal(e)
	if err != nil {
		return err
	}

	b = append(b, '\n')

	n, err := f.Write(b)
	if err != nil {
		return err
	}

	if n != len(b) {
		return fmt.Errorf("escrita de auditoria incompleta")
	}

	return f.Sync()
}

func validateEvent(e Event) error {
	if e.RunID == "" || e.Event == "" || e.Command == "" || e.Namespace == "" {
		return errors.New("evento de auditoria incompleto")
	}

	if e.Event != "start" && e.Event != "finish" {
		return errors.New("evento de auditoria não suportado")
	}

	if e.Status != "started" && e.Status != "success" && e.Status != "failed" && e.Status != "canceled" {
		return errors.New("status de auditoria inválido")
	}

	return nil
}

func validateAuditPath(path string, fs auditIO) error {
	// Rejeitar links simbólicos no arquivo de auditoria para evitar destinos indevidos.
	if info, err := fs.lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("log de auditoria deve ser um arquivo regular")
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	return nil
}
