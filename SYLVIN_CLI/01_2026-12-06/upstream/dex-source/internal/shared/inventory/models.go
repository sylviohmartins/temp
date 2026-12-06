// Package inventory contém somente contratos técnicos dos coletores de arquivos.
// O inventário YAML semântico e suas políticas pertencem ao pacote v5.
package inventory

type Access struct {
	Read   bool `json:"read"`
	Write  bool `json:"write"`
	Deploy bool `json:"deploy"`
}

type AuthProfile struct {
	Method string `json:"method"`
	User   string `json:"user,omitempty"`
	Ref    string `json:"ref,omitempty"`
	Key    string `json:"key,omitempty"`
}

type LogProfile struct {
	Format      string   `json:"format,omitempty"`
	Timezone    string   `json:"timezone,omitempty"`
	AppPrefixes []string `json:"app_prefixes,omitempty"`
	JVMRegex    string   `json:"jvm_regex,omitempty"`
}

type Source struct {
	Organization  string       `json:"organization,omitempty"`
	Environment   string       `json:"environment,omitempty"`
	Hostname      string       `json:"hostname,omitempty"`
	TLSServerName string       `json:"tls_server_name,omitempty"`
	Auth          *AuthProfile `json:"auth,omitempty"`
	Label         string       `json:"label,omitempty"`
	Kind          string       `json:"kind,omitempty"`
	Access        *Access      `json:"access,omitempty"`
	Name          string       `json:"name"`
	Protocol      string       `json:"protocol"`
	Address       string       `json:"address"`
	Port          int          `json:"port,omitempty"`
	Paths         []string     `json:"paths"`
	PublishPaths  []string     `json:"publish_paths,omitempty"`
	AllowInsecure bool         `json:"allow_insecure,omitempty"`
}

type Context struct {
	Organization string         `json:"organization,omitempty"`
	Project      string         `json:"project,omitempty"`
	Environment  string         `json:"environment,omitempty"`
	Transfer     TransferPolicy `json:"-"`
	Logs         *LogProfile    `json:"-"`
	Label        string         `json:"label,omitempty"`
	Name         string         `json:"name"`
	Description  string         `json:"description,omitempty"`
	Sources      []Source       `json:"sources,omitempty"`
}

type TransferPolicy struct {
	MinFreeGiB    int    `json:"min_free_gib,omitempty"`
	MaxBatchBytes int64  `json:"max_batch_bytes,omitempty"`
	Mode          string `json:"mode,omitempty"`
}
