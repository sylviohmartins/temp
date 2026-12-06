package audit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type failingAuditFile struct {
	*os.File
	stage string
	cause error
}

type unavailableEntropy struct{ err error }

func TestAuditAppendIsPrivateAndStructured(t *testing.T) {
	// Cenário: CORE-AUDIT-001 — Registra eventos de auditoria estruturados em arquivo privado
	// Dado um arquivo de auditoria novo e um identificador válido de execução
	// Quando eventos de início e conclusão forem adicionados
	// Então deve gravar dois registros JSON com identificador e horário
	// E deve preservar a permissão privada 0600 do arquivo

	path := filepath.Join(t.TempDir(), "audit.log")

	id, err := NewID()
	if err != nil || id == "" {
		t.Fatalf("new id: %v", err)
	}

	w := Writer{Path: path}

	for _, status := range []string{"started", "success"} {
		event := "start"
		if status == "success" {
			event = "finish"
		}

		if err := w.Append(Event{RunID: id, Namespace: "logs", Command: "dex logs list", Task: "list", Event: event, Status: status, DurationMS: 12}); err != nil {
			t.Fatal(err)
		}
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0600 {
		t.Fatalf("audit permissions: %v", info.Mode().Perm())
	}

	assertAuditRecords(t, path, id)
}
func TestAuditLogRejectsSymlink(t *testing.T) {
	// Cenário: CORE-AUDIT-002 — Recusa escrever auditoria por link simbólico
	// Dado um link simbólico usado como caminho de auditoria
	// Quando um evento de execução for registrado
	// Então deve rejeitar o destino por não ser arquivo regular

	dir := t.TempDir()

	target := filepath.Join(dir, "real.log")
	if err := os.WriteFile(target, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(dir, "audit.log")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}

	err := (Writer{Path: link}).Append(Event{RunID: "x", Namespace: "logs", Command: "dex logs list", Task: "list", Event: "start", Status: "started", Timestamp: time.Now()})
	if err == nil || !strings.Contains(err.Error(), "arquivo regular") {
		t.Fatalf("expected symlink rejection, got %v", err)
	}
}

func TestAuditPropagatesLogDirectoryAccessFailure(t *testing.T) {
	// Cenário: CORE-AUDIT-004 — Recusa auditoria sem permissão de acesso
	// Dado um diretório de auditoria sem acesso de escrita
	// Quando o evento for registrado
	// Então deve propagar a falha e preservar os arquivos existentes

	if os.Geteuid() == 0 {
		t.Skip("root pode atravessar diretórios protegidos; requer usuário sem privilégios")
	}

	root := t.TempDir()

	private := filepath.Join(root, "auditoria-protegida")
	if err := os.Mkdir(private, 0700); err != nil {
		t.Fatal(err)
	}

	marker := filepath.Join(root, "arquivo-do-operador")

	original := []byte("o registro privado anterior deve permanecer")
	if err := os.WriteFile(marker, original, 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(private, 0000); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.Chmod(private, 0700); err != nil {
			t.Error(err)
		}
	})

	err := (Writer{Path: filepath.Join(private, "audit.log")}).Append(sampleAuditEvent())
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("auditoria precisa reportar falta de permissão, nunca registrar sucesso: %v", err)
	}

	after, readErr := os.ReadFile(marker)
	if readErr != nil || !bytes.Equal(after, original) {
		t.Fatalf("erro de acesso não pode modificar arquivos adjacentes: %q / %v", after, readErr)
	}
}

func TestAuditPropagatesPermissionWriteAndSyncFailures(t *testing.T) {
	// Cenário: CORE-AUDIT-005 — Propaga falhas de gravação e sincronização de auditoria
	// Dado um arquivo de auditoria com falha de permissão, escrita parcial ou sincronização
	// Quando o evento for persistido
	// Então deve preservar a causa sem anunciar registro concluído

	for _, stage := range []string{
		// Cenário: Propaga falha ao ajustar permissões do log de auditoria
		"chmod",
		// Cenário: Propaga falha ao gravar evento de auditoria
		"write",
		// Cenário: Detecta escrita incompleta do evento de auditoria
		"short-write",
		// Cenário: Propaga falha ao sincronizar arquivo de auditoria
		"sync",
		// Cenário: Propaga falha ao fechar arquivo de auditoria
		"close",
	} {
		t.Run(stage, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "audit.log")
			cause := errors.New("volume negou persistência do evento")
			fs := systemAuditIO()
			opened, called := false, 0
			fs.openFile = func(path string, flag int, perm os.FileMode) (auditFile, error) {
				opened = true

				if path != filename || flag != os.O_WRONLY|os.O_APPEND|os.O_CREATE || perm != 0600 {
					t.Fatalf("auditoria deve abrir exclusivamente seu arquivo privado: %q / %o / %o", path, flag, perm)
				}

				actual, err := os.OpenFile(path, flag, perm)
				if err != nil {
					return nil, err
				}

				called++

				return &failingAuditFile{File: actual, stage: stage, cause: cause}, nil
			}

			err := (Writer{Path: filename}).appendWithIO(Event{
				RunID: "exec-001", Namespace: "logs", Command: "dex logs list",
				Task: "list", Event: "start", Status: "started",
			}, fs)
			if err == nil || !opened || called != 1 {
				t.Fatalf("falha em %s não pode ser registrada como auditoria concluída: %v", stage, err)
			}

			assertAuditWriteFailure(t, stage, filename, cause, err)
		})
	}
}

func TestAuditRejectsInvalidEventsBeforeFileCreation(t *testing.T) {
	// Cenário: CORE-AUDIT-006 — Recusa evento inválido antes de criar log de auditoria
	// Dado um evento sem campos obrigatórios válidos
	// Quando a auditoria tentar gravá-lo
	// Então deve retornar erro sem criar arquivo de registro

	for _, scenario := range []struct {
		name   string
		change func(*Event)
		want   string
	}{
		// Cenário: Recusa evento sem identificador antes de criar arquivo
		{"identificador ausente", func(e *Event) { e.RunID = "" }, "evento de auditoria incompleto"},
		// Cenário: Recusa evento sem namespace antes de criar arquivo
		{"namespace ausente", func(e *Event) { e.Namespace = "" }, "evento de auditoria incompleto"},
		// Cenário: Recusa evento sem comando antes de criar arquivo
		{"comando ausente", func(e *Event) { e.Command = "" }, "evento de auditoria incompleto"},
		// Cenário: Recusa registro sem tipo de evento antes de criar arquivo
		{"evento ausente", func(e *Event) { e.Event = "" }, "evento de auditoria incompleto"},
		// Cenário: Recusa tipo de evento de auditoria não suportado
		{"unsupported event type", func(e *Event) { e.Event = "password" }, "evento de auditoria não suportado"},
		// Cenário: Recusa status de auditoria desconhecido
		{"invalid status", func(e *Event) { e.Status = "unknown" }, "status de auditoria inválido"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "audit.log")
			e := sampleAuditEvent()
			scenario.change(&e)

			err := (Writer{Path: path}).Append(e)
			if err == nil || !strings.Contains(err.Error(), scenario.want) {
				t.Fatalf("evento inválido não pode passar pela auditoria: %v", err)
			}

			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("evento inválido não pode criar o log de auditoria: %v", err)
			}
		})
	}
}

func TestAuditWritesFailuresAndCancellationsPrivately(t *testing.T) {
	// Cenário: CORE-AUDIT-007 — Registra cancelamento e falha em arquivo privado
	// Dado eventos finais de falha e cancelamento
	// Quando a auditoria persistir os estados
	// Então deve registrar uma ocorrência por término em arquivo privado

	directory := t.TempDir()
	t.Setenv("XDG_STATE_HOME", directory)

	writer := Writer{}

	for _, status := range []string{"failed", "canceled"} {
		event := sampleAuditEvent()
		event.Event = "finish"
		event.Status = status

		event.DurationMS = 7
		if err := writer.Append(event); err != nil {
			t.Fatal(err)
		}
	}

	file := filepath.Join(directory, "dex", "audit.log")

	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("auditoria deve registrar estados finais em arquivo privado: %v / %v", info, err)
	}

	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) != 2 {
		t.Fatalf("cada término deve gerar exatamente um evento: %s", data)
	}

	for n, line := range lines {
		var stored Event
		if err := json.Unmarshal(line, &stored); err != nil ||
			stored.Status != []string{"failed", "canceled"}[n] ||
			stored.Timestamp.IsZero() || stored.DurationMS != 7 {
			t.Fatalf("evento auditado inválido: %+v / %v", stored, err)
		}
	}
}

func TestAuditEnforcesPrivateFilePermissions(t *testing.T) {
	// Cenário: CORE-AUDIT-008 — Restringe arquivo de auditoria com permissão pública
	// Dado um log de auditoria existente com permissão excessiva
	// Quando um novo evento for registrado
	// Então deve restaurar a permissão 0600 no arquivo

	file := filepath.Join(t.TempDir(), "audit.log")
	if err := os.WriteFile(file, []byte(""), 0644); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(file, 0644); err != nil {
		t.Fatal(err)
	}

	if err := (Writer{Path: file}).Append(sampleAuditEvent()); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("evento auditado deve corrigir permissão excessiva: %v", err)
	}
}

func TestAuditRejectsDirectoryReplacingLog(t *testing.T) {
	// Cenário: CORE-AUDIT-009 — Recusa diretório no lugar do arquivo de auditoria
	// Dado um diretório ocupando o caminho esperado do log
	// Quando um evento for anexado
	// Então deve recusar a origem por não ser arquivo regular

	dir := t.TempDir()

	path := filepath.Join(dir, "audit.log")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}

	if err := (Writer{Path: path}).Append(sampleAuditEvent()); err == nil || !strings.Contains(err.Error(), "arquivo regular") {
		t.Fatalf("diretório não pode ser tratado como arquivo de auditoria: %v", err)
	}
}

func TestAuditFailsWhenStateDirectoryCannotBeCreated(t *testing.T) {
	// Cenário: CORE-AUDIT-010 — Preserva arquivo bloqueador ao falhar criação do estado
	// Dado um arquivo ocupando o caminho do diretório de estado
	// Quando a auditoria tentar preparar sua pasta
	// Então deve falhar sem modificar o arquivo existente

	dir := t.TempDir()

	block := filepath.Join(dir, "bloqueio")
	if err := os.WriteFile(block, []byte("preservar"), 0600); err != nil {
		t.Fatal(err)
	}

	filename := filepath.Join(block, "audit.log")
	if err := (Writer{Path: filename}).Append(sampleAuditEvent()); err == nil {
		t.Fatal("pasta inválida deve impedir gravação e execução auditada")
	}

	data, err := os.ReadFile(block)
	if err != nil || string(data) != "preservar" {
		t.Fatalf("auditoria não deve alterar arquivo bloqueador: %v", err)
	}
}

func TestAuditFailsWithoutXDGStateDirectory(t *testing.T) {
	// Cenário: CORE-AUDIT-011 — Recusa auditoria sem caminho de estado XDG
	// Dado um ambiente sem localização válida para dados de estado
	// Quando um evento auditável for registrado
	// Então deve retornar erro em vez de simular registro concluído

	t.Setenv("HOME", "")
	t.Setenv("XDG_STATE_HOME", "")

	event := sampleAuditEvent()

	err := (Writer{}).Append(event)
	if err == nil {
		t.Fatal("auditoria não pode afirmar registro sem caminho de estado válido")
	}
}

func TestAuditRejectsInvalidTimestampWithoutPartialEvent(t *testing.T) {
	// Cenário: CORE-AUDIT-012 — Recusa horário não serializável sem deixar evento parcial
	// Dado um evento com timestamp fora do intervalo de JSON
	// Quando o registro for serializado
	// Então deve preservar a causa e não gravar evento incompleto

	filename := filepath.Join(t.TempDir(), "audit.jsonl")
	event := sampleAuditEvent()
	event.Timestamp = time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC)

	err := (Writer{Path: filename}).Append(event)
	if err == nil || !strings.Contains(err.Error(), "year outside of range") {
		t.Fatalf("timestamp que não pode ser serializado como JSON deve falhar: %v", err)
	}

	data, readErr := os.ReadFile(filename)
	if readErr != nil || len(bytes.TrimSpace(data)) != 0 {
		t.Fatalf("erro de serialização não pode deixar evento parcial no arquivo: %q / %v", data, readErr)
	}
}

func TestAuditRejectsUnwritableExistingLog(t *testing.T) {
	// Cenário: CORE-AUDIT-013 — Preserva auditoria anterior quando escrita é negada
	// Dado um log existente protegido contra escrita
	// Quando outro evento tentar ser anexado
	// Então deve retornar falha e preservar os eventos anteriores

	if os.Geteuid() == 0 {
		t.Skip("root pode sobrescrever permissões Unix; teste exige usuário sem privilégio")
	}

	filename := filepath.Join(t.TempDir(), "audit.jsonl")

	original := []byte("registro anterior que deve ser preservado\n")
	if err := os.WriteFile(filename, original, 0400); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(filename, 0400); err != nil {
		t.Fatal(err)
	}

	err := (Writer{Path: filename}).Append(sampleAuditEvent())
	if err == nil {
		t.Fatal("auditoria não pode registrar sucesso ao abrir arquivo sem permissão de escrita")
	}

	actual, readErr := os.ReadFile(filename)
	if readErr != nil || !bytes.Equal(actual, original) {
		t.Fatalf("falha de abertura não pode alterar eventos anteriores: %q / %v", actual, readErr)
	}
}

func TestAuditIDRejectsInsufficientEntropy(t *testing.T) {
	// Cenário: CORE-AUDIT-014 — Recusa ID de auditoria sem entropia suficiente
	// Dado um gerador aleatório que falha ou devolve bytes insuficientes
	// Quando o identificador de auditoria for criado
	// Então deve retornar erro sem emitir identificador parcial ou previsível

	failure := errors.New("fonte de entropia indisponível")
	for _, tc := range []struct {
		name  string
		input io.Reader
		want  error
	}{
		// Cenário: Propaga falha da fonte de entropia sem emitir identificador
		{"unavailable entropy source", unavailableEntropy{err: failure}, failure},
		// Cenário: Recusa entropia insuficiente sem emitir identificador
		{"entropia incompleta", strings.NewReader("curto"), io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, err := newIDFrom(tc.input)
			if !errors.Is(err, tc.want) || id != "" {
				t.Fatalf("não gerar ID previsível ou parcial após falha: %q / %v", id, err)
			}
		})
	}
}

func TestAuditRejectsTimestampOutsideJSONRange(t *testing.T) {
	// Cenário: CORE-AUDIT-003 — Recusa data inválida sem persistir JSON parcial
	// Dado um evento com ano fora do intervalo serializável em JSON
	// Quando a auditoria tentar persistir o evento
	// Então deve retornar erro de serialização
	// E não deve escrever dados parciais nem expor permissões públicas

	target := filepath.Join(t.TempDir(), "audit.log")
	event := Event{
		Timestamp: time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC),
		RunID:     "run-001", Event: "start", Namespace: "logs", Command: "dex logs list",
		Task: "list", Status: "started",
	}

	err := (Writer{Path: target}).Append(event)
	if err == nil || !strings.Contains(err.Error(), "year outside") {
		t.Fatalf("erro ao serializar timestamp precisa ser propagado: %v", err)
	}

	payload, readErr := os.ReadFile(target)
	if readErr != nil || len(payload) != 0 {
		t.Fatalf("auditoria não pode escrever JSON parcial de evento inválido: %q / %v", payload, readErr)
	}

	stat, statErr := os.Stat(target)
	if statErr != nil || stat.Mode().Perm() != 0600 {
		t.Fatalf("arquivo de auditoria criado deve manter permissão privada: %v / %v", stat, statErr)
	}
}

func TestAuditPreservesProvidedEventTimestamp(t *testing.T) {
	// Cenário: Preserva o horário original informado no evento de auditoria
	path := filepath.Join(t.TempDir(), "audit.log")
	event := sampleAuditEvent()

	event.Timestamp = time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	if err := (Writer{Path: path}).Append(event); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var persisted Event
	if err := json.Unmarshal(bytes.TrimSpace(data), &persisted); err != nil || !persisted.Timestamp.Equal(event.Timestamp) {
		t.Fatalf("auditoria deve manter timestamp do evento original: %v / %+v", err, persisted)
	}
}

func TestAuditIDPreservesTwelveByteEntropy(t *testing.T) {
	// Cenário: Codifica integralmente os doze bytes de entropia do identificador
	id, err := newIDFrom(strings.NewReader("abcdefghijkl"))
	if err != nil || id != "6162636465666768696a6b6c" {
		t.Fatalf("identificador deve codificar os 12 bytes completos, sem truncar: %q / %v", id, err)
	}
}

func (f *failingAuditFile) Chmod(mode os.FileMode) error {
	if f.stage == "chmod" {
		return f.cause
	}

	return f.File.Chmod(mode)
}

func (f *failingAuditFile) Write(data []byte) (int, error) {
	switch f.stage {
	case "write":
		return 0, f.cause
	case "short-write":
		return len(data) - 1, nil
	default:
		return f.File.Write(data)
	}
}

func (f *failingAuditFile) Sync() error {
	if f.stage == "sync" {
		return f.cause
	}

	return f.File.Sync()
}

func (f *failingAuditFile) Close() error {
	err := f.File.Close()
	if f.stage == "close" {
		return errors.Join(err, f.cause)
	}

	return err
}

func sampleAuditEvent() Event {
	return Event{RunID: "execucao-qa", Event: "start", Namespace: "logs",
		Command: "dex logs get", Task: "get", Status: "started"}
}

func (r unavailableEntropy) Read([]byte) (int, error) { return 0, r.err }

func assertAuditRecords(t *testing.T, path, id string) {
	t.Helper()

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()

	scanner := bufio.NewScanner(f)

	lines := 0
	for scanner.Scan() {
		lines++

		var event Event
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			t.Fatal(err)
		}

		if event.RunID != id || event.Timestamp.IsZero() {
			t.Fatalf("bad event: %+v", event)
		}
	}

	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}

	if lines != 2 {
		t.Fatalf("expected 2 events, got %d", lines)
	}
}

func assertAuditWriteFailure(t *testing.T, stage, filename string, cause, err error) {
	t.Helper()

	if stage == "short-write" {
		if !strings.Contains(err.Error(), "escrita de auditoria incompleta") {
			t.Fatalf("escrita incompleta sem erro explícito precisa ser reconhecida: %v", err)
		}
	} else if !errors.Is(err, cause) {
		t.Fatalf("erro de %s precisa preservar a causa: %v", stage, err)
	}

	info, statErr := os.Stat(filename)
	if statErr != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		t.Fatalf("auditoria deve permanecer arquivo privado mesmo quando I/O falha: %v / %v", info, statErr)
	}
}
