package service

// Options define os filtros e limites da pesquisa, sem depender de Cobra.
type Options struct {
	Path       string
	Query      string
	Regex      bool
	IgnoreCase bool
	MaxResults int
}
