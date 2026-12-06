package collect

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"dex/internal/providers/remote"
	"dex/internal/shared/inventory"
)

// WASMatcher aplica somente padrões informados no cadastro do projeto.
// Nomes de clientes, projetos ou instâncias não ficam no binário.
type WASMatcher struct {
	jvm         *regexp.Regexp
	appPrefixes []string
}

var wasLog = regexp.MustCompile(`(?i)\.log(\.[0-9]+)?(\.gz)?$`)

func NewWASMatcher(profile inventory.LogProfile) (*WASMatcher, error) {
	if profile.Format != "was" || len(profile.AppPrefixes) == 0 {
		return nil, fmt.Errorf("perfil de logs WAS incompleto")
	}

	rx, err := regexp.Compile(profile.JVMRegex)
	if err != nil {
		return nil, fmt.Errorf("logs.jvm_regex inválido: %w", err)
	}

	var prefixes []string

	for _, prefix := range profile.AppPrefixes {
		if strings.TrimSpace(prefix) == "" {
			return nil, fmt.Errorf("prefixo de arquivo de log vazio")
		}

		prefixes = append(prefixes, strings.ToLower(prefix))
	}

	return &WASMatcher{jvm: rx, appPrefixes: prefixes}, nil
}

func IsWASProfile(profile *inventory.LogProfile, kind string) bool {
	return profile != nil && profile.Format == "was" &&
		(strings.EqualFold(kind, "ibm-was") || strings.EqualFold(kind, "was"))
}

// SupportsCategory impede aplicar categorias do perfil WAS a outras plataformas.
// A validação do valor da categoria cabe ao contrato de opções dos comandos.
func SupportsCategory(profile *inventory.LogProfile, kind, category string) bool {
	return category == "" || category == "all" || IsWASProfile(profile, kind)
}

// Category identifica a origem de um arquivo pela pasta relativa à raiz.
func (m *WASMatcher) Category(root, filename string) string {
	root = path.Clean(root)
	filename = path.Clean(filename)

	prefix := strings.TrimSuffix(root, "/") + "/"
	if filename == root || !strings.HasPrefix(filename, prefix) {
		return ""
	}

	folder := strings.SplitN(strings.TrimPrefix(filename, prefix), "/", 2)[0]
	switch strings.ToLower(folder) {
	case "app":
		return "app"
	case "ffdc":
		return "ffdc"
	case "nodeagent":
		return "nodeagent"
	default:
		if m.jvm.MatchString(folder) {
			return "jvm"
		}

		return ""
	}
}

// Matches aplica, de forma idêntica para listagem e coleta, a classificação
// WAS e a categoria selecionada. O predicado funciona para pastas durante
// a travessia e para arquivos durante a seleção, sem decidir se a listagem
// deve exibir diretórios.
func (m *WASMatcher) Matches(root string, entry remote.Entry, category string) bool {
	actual := m.Category(root, entry.Path)
	return (category == "" || category == "all" || actual == category) && m.relevantCategory(actual, entry)
}

// Relevant seleciona logs de aplicação, JVM, FFDC e nodeagent, inclusive
// rotações, sem incluir arquivos auxiliares ou seguir links simbólicos.
func (m *WASMatcher) Relevant(root string, item remote.Entry) bool {
	return m.relevantCategory(m.Category(root, item.Path), item)
}

// relevantCategory aplica as regras de seleção à categoria já identificada.
// Categorias desconhecidas não autorizam arquivos nem diretórios.
func (m *WASMatcher) relevantCategory(category string, item remote.Entry) bool {
	if item.Link {
		return false
	}

	filename := strings.ToLower(path.Base(item.Path))

	switch category {
	case "app":
		return m.relevantApp(filename, item.Directory)
	case "ffdc":
		if item.Directory {
			return true
		}

		if strings.HasSuffix(filename, ".txt") || wasLog.MatchString(filename) {
			// O prefixo de um FFDC identifica a JVM que gerou o incidente.
			instance := strings.SplitN(path.Base(item.Path), "_", 2)[0]
			return m.jvm.MatchString(instance)
		}

		return false
	case "jvm", "nodeagent":
		return item.Directory || wasLog.MatchString(filename)
	default:
		return false
	}
}

func (m *WASMatcher) relevantApp(filename string, directory bool) bool {
	if directory {
		return true
	}

	if !wasLog.MatchString(filename) {
		return false
	}

	for _, prefix := range m.appPrefixes {
		// O identificador pode iniciar o arquivo ou surgir após um
		// separador, como em access-gefor.log. Não usar Contains puro:
		// "eaigefor" contém "gefor", mas pertence a outro projeto.
		if strings.HasPrefix(filename, prefix) ||
			strings.Contains(filename, "-"+prefix) ||
			strings.Contains(filename, "_"+prefix) {
			return true
		}
	}

	return false
}
