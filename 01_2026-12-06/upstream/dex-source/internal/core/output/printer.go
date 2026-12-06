package output

import (
	"fmt"
	"io"
)

// Printer escreve uma sequência de saída e conserva a primeira falha.
// Após uma falha, não tenta escrever novamente. O chamador deve consultar Err
// antes de declarar sucesso ou iniciar efeitos dependentes da saída.
// Use uma instância por sequência de escrita; não é segura para uso concorrente.
type Printer struct {
	destination io.Writer
	err         error
}

func NewPrinter(destination io.Writer) *Printer {
	return &Printer{destination: destination}
}

func (p *Printer) Err() error {
	return p.err
}

func (p *Printer) Print(values ...any) {
	p.emit(fmt.Append(nil, values...))
}

func (p *Printer) Printf(format string, values ...any) {
	p.emit(fmt.Appendf(nil, format, values...))
}

func (p *Printer) Println(values ...any) {
	p.emit(fmt.Appendln(nil, values...))
}

// Write permite compor a saída com renderizadores que recebem io.Writer.
func (p *Printer) Write(data []byte) (int, error) {
	n := p.emit(data)

	return n, p.err
}

func (p *Printer) emit(data []byte) int {
	if p.err != nil {
		return 0
	}

	n, err := p.destination.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}

	p.err = err

	return n
}
