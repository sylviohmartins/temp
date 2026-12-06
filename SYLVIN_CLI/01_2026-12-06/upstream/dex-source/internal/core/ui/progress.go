package ui

import (
	"io"
	"os"
	"strings"
	"time"

	"dex/internal/core/output"
)

// Progress apresenta estados sequenciais e anima apenas a saída interativa.
type Progress struct {
	writer      *output.Printer
	interactive bool
	started     time.Time
	title       string
	done        chan struct{}
	stopped     chan struct{}
	active      bool
	heading     string
	context     string
	lines       int
}

// ReportedError identifica erros já mostrados na apresentação do terminal.
type ReportedError struct {
	Err error
}

// NewProgress cria um progresso seguro também para saída redirecionada.
func NewProgress(w io.Writer) *Progress {
	interactive := false

	if file, ok := w.(*os.File); ok && os.Getenv("TERM") != "dumb" && os.Getenv("NO_COLOR") == "" {
		if stat, err := file.Stat(); err == nil {
			interactive = stat.Mode()&os.ModeCharDevice != 0
		}
	}

	return &Progress{writer: output.NewPrinter(w), interactive: interactive}
}

// Animated informa se a saída permite animações no mesmo lugar do terminal.
func (p *Progress) Animated() bool { return p.interactive }

// FreezeHeading mantém o cabeçalho existente fixo após saídas externas
// (como formulários), evitando redesenhá-lo sobre linhas fora do spinner.
func (p *Progress) FreezeHeading() {
	p.Stop()
	p.heading = ""
}

// Heading informa a ação e seu contexto em uma única linha, sem subtítulo.
func (p *Progress) Heading(action, context string) {
	p.heading = safeProgressText(action)
	p.context = safeProgressText(context)
	p.writer.Println(p.headingLine(true))
}

// SetContext atualiza o contexto depois da seleção do inventário.
func (p *Progress) SetContext(value string) {
	p.context = safeProgressText(value)
	if p.interactive && !p.active && p.heading != "" {
		p.redrawHeading(true)
	}
}

// Start inicia uma etapa, mantendo o indicador na mesma linha.
func (p *Progress) Start(title string) {
	if p.active {
		p.Stop()
	}

	p.title = safeProgressText(title)
	p.started = time.Now()

	p.active = true
	if !p.interactive {
		return
	}

	p.done = make(chan struct{})
	p.stopped = make(chan struct{})

	p.drawFrame(0)
	go func(done <-chan struct{}, stopped chan<- struct{}) {
		defer close(stopped)

		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

		ticker := time.NewTicker(90 * time.Millisecond)
		defer ticker.Stop()

		frame := 1

		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				p.drawFrame(frame)
				frame = (frame + 1) % len(frames)
			}
		}
	}(p.done, p.stopped)
}

// Success substitui o spinner por check e a duração medida da etapa.
func (p *Progress) Success(label string) {
	if !p.active {
		return
	}

	p.SuccessDuration(label, time.Since(p.started))
}

// SuccessDuration mantém a duração real mesmo quando a animação é demonstrada.
func (p *Progress) SuccessDuration(label string, elapsed time.Duration) {
	if !p.active {
		return
	}

	p.clear()
	p.RecordSuccessDuration(label, elapsed)
}

// RecordSuccessDuration registra uma etapa concluída fora do spinner,
// como uma confirmação respondida em formulário, preservando o tempo real.
func (p *Progress) RecordSuccessDuration(label string, elapsed time.Duration) {
	p.writer.Println("    " + paint(DefaultGlyphs.Success, DefaultPalette.Success) + " " +
		safeProgressText(label) + "  " + paint(Duration(elapsed), DefaultPalette.Muted))
	p.lines++
}

// FailureCurrent identifica a etapa em execução antes de registrar a falha.
// A causa completa é preservada no detalhe, mesmo se o rótulo for abreviado.
func (p *Progress) FailureCurrent(fallback, reason string) {
	label := fallback
	if p.active && p.title != "" {
		label = p.title + " · " + fallback
	}

	p.Failure(label, reason)
}

// Failure registra uma única falha com causa, sem fingir conclusão.
func (p *Progress) Failure(label, reason string) {
	if p.active {
		p.clear()
	}

	p.Finish()
	p.writer.Print("    " + paint(DefaultGlyphs.Failure, DefaultPalette.Error) + " " + safeProgressText(label))

	if reason != "" {
		for _, line := range progressDetailLines(reason) {
			p.writer.Print("\n      " + paint(line, DefaultPalette.Muted))
		}
	}

	p.writer.Println()
}

// Finish congela o ponto do cabeçalho antes da saída final.
func (p *Progress) Finish() {
	p.Stop()

	if p.interactive {
		p.redrawHeading(true)
	}
}

// Stop interrompe a animação sem inventar um estado de sucesso.
func (p *Progress) Stop() {
	if p.active {
		p.clear()
	}
}

// Err retorna a primeira falha de apresentação. Encerra a etapa ativa antes
// da leitura para sincronizar com a goroutine de animação.
func (p *Progress) Err() error {
	p.Stop()

	return p.writer.Err()
}

func (p *Progress) headingLine(bright bool) string {
	circleColor := DefaultPalette.Accent
	if !bright {
		// O pulso altera apenas a intensidade do círculo: a ação
		// permanece verde e em negrito durante toda a execução.
		circleColor = "2;" + DefaultPalette.Accent
	}

	label := "  " + paint(DefaultGlyphs.Brand, circleColor) + " " +
		paint(p.heading, "1;"+DefaultPalette.Accent)
	if p.context != "" {
		label += " " + paint("· "+p.context, DefaultPalette.Muted)
	}

	return label
}

// drawFrame anima o ponto da primeira linha e o spinner da etapa atual.
// A posição do cursor é restaurada antes de atualizar a etapa.
func (p *Progress) drawFrame(frame int) {
	if p.heading != "" && p.lines < 20 {
		p.redrawHeading(frame%10 < 5)
	}

	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	p.writer.Printf("\r\x1b[2K    %s %s...",
		paint(frames[frame%len(frames)], DefaultPalette.Accent), p.title)
}

func (p *Progress) redrawHeading(bright bool) {
	if p.heading == "" {
		return
	}

	up := p.lines + 1
	p.writer.Printf("\x1b[%dA\r\x1b[2K%s\x1b[%dB\r",
		up, p.headingLine(bright), up)
}

// progressDetailLines preserva a causa técnica e mantém o recuo no terminal.
// Diferente dos rótulos curtos, os detalhes não são truncados em 80 caracteres.
func progressDetailLines(value string) []string {
	const lineWidth = 100

	message := cleanProgressDetail(value)
	if message == "" {
		return nil
	}

	var lines []string

	remaining := []rune(message)
	for len(remaining) > 0 {
		if len(remaining) <= lineWidth {
			lines = append(lines, string(remaining))
			break
		}

		breakAt := lineWidth
		for i := lineWidth; i > 0; i-- {
			if remaining[i] == ' ' {
				breakAt = i
				break
			}
		}

		lines = append(lines, string(remaining[:breakAt]))

		remaining = remaining[breakAt:]
		for len(remaining) > 0 && remaining[0] == ' ' {
			remaining = remaining[1:]
		}
	}

	return lines
}

func (p *Progress) clear() {
	if p.interactive {
		close(p.done)
		<-p.stopped
		p.writer.Print("\r\x1b[2K")
	}

	p.active = false
}

// safeProgressText impede controles de terminal e evita títulos excessivamente longos.
func safeProgressText(value string) string {
	var clean []rune

	for _, r := range strings.TrimSpace(value) {
		if r < 32 || r == 127 || (r >= 0x202a && r <= 0x202e) ||
			(r >= 0x2066 && r <= 0x2069) {
			continue
		}

		clean = append(clean, r)
		if len(clean) == 80 {
			break
		}
	}

	return string(clean)
}

func (e *ReportedError) Error() string { return e.Err.Error() }
func (e *ReportedError) Unwrap() error { return e.Err }

func cleanProgressDetail(value string) string {
	const maxLength = 4096

	var clean []rune

	truncated := false

	for _, r := range strings.TrimSpace(value) {
		if len(clean) == maxLength {
			truncated = true
			break
		}

		if r == '\n' || r == '\r' || r == '\t' {
			r = ' '
		}

		if r < 32 || r == 127 || (r >= 0x202a && r <= 0x202e) ||
			(r >= 0x2066 && r <= 0x2069) {
			continue
		}

		clean = append(clean, r)
	}

	message := strings.Join(strings.Fields(string(clean)), " ")
	if truncated {
		message += " … (detalhes limitados)"
	}

	return message
}
