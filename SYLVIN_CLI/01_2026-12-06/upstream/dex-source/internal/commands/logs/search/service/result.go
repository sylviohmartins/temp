package service

// Match identifica uma ocorrência sem carregar o arquivo inteiro.
type Match struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// Result resume os arquivos pesquisados e o limite de ocorrências.
type Result struct {
	Files   int  `json:"files"`
	Matches int  `json:"matches"`
	Limited bool `json:"limited"`
}
