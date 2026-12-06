package output

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

type partialPrinterDestination struct {
	calls int
	err   error
}

func TestPrinterPreservesFormatting(t *testing.T) {
	// Cenário: Preserva a formatação e a ordem de saída
	// Dado um destino de escrita disponível
	// Quando mensagens formatadas e bytes forem emitidos
	// Então deve preservar o conteúdo e concluir sem erro

	var body bytes.Buffer

	p := NewPrinter(&body)
	p.Print("Dex", " CLI")
	p.Printf(" %d", 2)
	p.Println(" resultados")

	n, err := p.Write([]byte("fim"))
	if err != nil || n != 3 || p.Err() != nil || body.String() != "Dex CLI 2 resultados\nfim" {
		t.Fatalf("saída divergente: %q / %d / %v / %v", body.String(), n, err, p.Err())
	}
}

func TestPrinterPreservesFirstFailure(t *testing.T) {
	// Cenário: Preserva a primeira falha de escrita
	// Dado um destino que aceita apenas parte dos dados
	// Quando novas escritas forem solicitadas após a falha
	// Então deve retornar a causa original sem repetir a escrita

	cause := errors.New("destino indisponível")
	destination := &partialPrinterDestination{err: cause}
	p := NewPrinter(destination)

	n, err := p.Write([]byte("resultado"))
	if n != 1 || !errors.Is(err, cause) || !errors.Is(p.Err(), cause) {
		t.Fatalf("falha parcial não preservada: %d / %v / %v", n, err, p.Err())
	}

	p.Print("nova tentativa")
	p.Printf("%s", "nova tentativa")
	p.Println("nova tentativa")

	n, err = p.Write([]byte("nova tentativa"))
	if n != 0 || !errors.Is(err, cause) || !errors.Is(p.Err(), cause) || destination.calls != 1 {
		t.Fatalf("primeira falha deve impedir novas escritas: %d / %v / %d", n, err, destination.calls)
	}
}

func TestPrinterRejectsShortWrite(t *testing.T) {
	// Cenário: Detecta escrita parcial sem erro explícito
	// Dado um escritor que informa menos bytes que os solicitados
	// Quando a saída for emitida
	// Então deve sinalizar escrita incompleta e impedir novos envios

	destination := &partialPrinterDestination{}
	p := NewPrinter(destination)

	p.Println("resultado")
	p.Println("nova tentativa")

	if !errors.Is(p.Err(), io.ErrShortWrite) || destination.calls != 1 {
		t.Fatalf("escrita incompleta não detectada: %v / %d", p.Err(), destination.calls)
	}
}

func (w *partialPrinterDestination) Write([]byte) (int, error) {
	w.calls++

	return 1, w.err
}
