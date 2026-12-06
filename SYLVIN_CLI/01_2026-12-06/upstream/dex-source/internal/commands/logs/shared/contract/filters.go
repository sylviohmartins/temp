package contract

import "regexp"

// CompileNamePattern compila o filtro de nome de arquivo usado na listagem e
// na coleta, independentemente de caixa. Cada comando decide se um filtro vazio
// deve ser aplicado; erros são apresentados pela borda que o recebeu.
func CompileNamePattern(pattern string) (*regexp.Regexp, error) {
	if pattern == "" {
		return nil, nil
	}

	return regexp.Compile("(?i)" + pattern)
}

// ValidDepth mantém o mesmo limite de navegação para a listagem e a coleta.
func ValidDepth(depth int) bool {
	return depth >= 0 && depth <= 3
}

// ValidCategory aceita as categorias do perfil WAS e a ausência de filtro.
// A normalização de "" para "all" permanece responsabilidade do comando.
func ValidCategory(category string) bool {
	switch category {
	case "", "all", "app", "jvm", "ffdc", "nodeagent":
		return true
	default:
		return false
	}
}
