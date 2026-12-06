package ui

// Palette reúne as cores semânticas da apresentação no terminal.
// A apresentação não deve ser implementada nos providers nem no domínio.
type Palette struct {
	AccentHex string
	MutedHex  string
	Accent    string
	Success   string
	Warning   string
	Error     string
	Muted     string
	Brand     string
	Highlight string
	Border    string
}

// Glyphs reúne os símbolos usados para indicar os estados do terminal.
type Glyphs struct {
	Brand   string
	Success string
	Warning string
	Failure string
	Bullet  string
	Next    string
}

var DefaultPalette = Palette{
	AccentHex: "#19B98C",
	MutedHex:  "#8A939D",
	Accent:    "38;5;42",
	Success:   "38;5;42",
	Warning:   "38;5;214",
	Error:     "38;5;203",
	Muted:     "38;5;245",
	Brand:     "38;5;42",
	Highlight: "38;5;214",
	Border:    "38;5;240",
}

var DefaultGlyphs = Glyphs{
	Brand:   "●",
	Success: "✓",
	Warning: "!",
	Failure: "✕",
	Bullet:  "·",
	Next:    "›",
}
