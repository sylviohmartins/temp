package v5

import "encoding/json"

// Inventory is a validated, offline snapshot. It never contains secret values.
type Inventory struct {
	Manifest     Manifest
	Projects     []Project
	Environments []Environment
	Contexts     []Context
	Connections  []Connection
	Integrations []Integration
	Resources    []Resource
	Repositories []ProjectRepository
	Logs         []LogBinding
	Deployments  []DeploymentBinding
	Health       []HealthBinding
	Monitoring   []MonitoringBinding
	Releases     []ReleaseBinding
	Transfers    []TransferBinding
	Presets      []Preset
	Policies     []Policy

	// Effective values are calculated after references and policies resolve.
	LogProfiles      map[string]LogParams
	HealthPolicies   map[string]HealthPolicy
	TransferPolicies map[string]TransferPolicy
}

type Manifest struct {
	Version      int `json:"version"`
	Organization struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"organization"`
	Includes []string `json:"includes"`
	Defaults Defaults `json:"defaults"`
}

type Defaults struct {
	Logs     LogParams      `json:"logs"`
	Transfer TransferParams `json:"transfer"`
	Health   HealthParams   `json:"health"`
}

type LogParams struct {
	Format      string   `json:"format"`
	Timezone    string   `json:"timezone"`
	AppPrefixes []string `json:"app_prefixes"`
	JVMRegex    string   `json:"jvm_regex"`
}

type TransferParams struct {
	MinFreeGiB    *int64  `json:"min_free_gib"`
	MaxBatchBytes *int64  `json:"max_batch_bytes"`
	Mode          *string `json:"mode"`
}

type HealthParams struct {
	TimeoutMs *int64 `json:"timeout_ms"`
}

type Project struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Kind        string   `json:"kind"`
	Owner       string   `json:"owner"`
	Tags        []string `json:"tags"`
	Defaults    Defaults `json:"defaults"`
}
type Environment struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Tier        string   `json:"tier"`
	Defaults    Defaults `json:"defaults"`
}
type Context struct {
	ProjectRef     string   `json:"project_ref"`
	EnvironmentRef string   `json:"environment_ref"`
	Label          string   `json:"label"`
	Description    string   `json:"description"`
	Defaults       Defaults `json:"defaults"`
}

type Endpoint struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	URL  string `json:"url"`
}
type Auth struct {
	Method   string `json:"method"`
	Ref      string `json:"ref"`
	User     string `json:"user"`
	KeyFile  string `json:"key_file"`
	CertFile string `json:"cert_file"`
}
type Connection struct {
	ID            string   `json:"id"`
	Transport     string   `json:"transport"`
	TargetRef     string   `json:"target_ref"`
	Endpoint      Endpoint `json:"endpoint"`
	Auth          Auth     `json:"auth"`
	AllowInsecure bool     `json:"allow_insecure"`
}
type Integration struct {
	ID            string          `json:"id"`
	Label         string          `json:"label"`
	Provider      string          `json:"provider"`
	ConnectionRef string          `json:"connection_ref"`
	Spec          json.RawMessage `json:"spec"`
}
type ResourceSpec struct {
	Raw           json.RawMessage `json:"-"`
	Hostname      string          `json:"hostname"`
	ClusterRef    string          `json:"cluster_ref"`
	Namespace     string          `json:"namespace"`
	WorkloadKind  string          `json:"workload_kind"`
	Name          string          `json:"name"`
	ConnectionRef string          `json:"connection_ref"`
	StorageType   string          `json:"storage_type"`
	Protocol      string          `json:"protocol"`
	URL           string          `json:"url"`
	Port          int             `json:"port"`
}
type Resource struct {
	ID             string       `json:"id"`
	Label          string       `json:"label"`
	Description    string       `json:"description"`
	Tags           []string     `json:"tags"`
	Kind           string       `json:"kind"`
	Provider       string       `json:"provider"`
	IntegrationRef string       `json:"integration_ref"`
	ParentRef      string       `json:"parent_ref"`
	Spec           ResourceSpec `json:"spec"`
}

type ProjectRepository struct {
	ID            string   `json:"id"`
	Role          string   `json:"role"`
	ProjectRef    string   `json:"project_ref"`
	RepositoryRef string   `json:"repository_ref"`
	Subdirectory  string   `json:"subdirectory"`
	Actions       []string `json:"actions"`
}

type LogSource struct {
	Kind             string   `json:"kind"`
	Container        string   `json:"container"`
	ResourceRef      string   `json:"resource_ref"`
	ConnectionRef    string   `json:"connection_ref"`
	MonitorTargetRef string   `json:"monitor_target_ref"`
	Roots            []string `json:"roots"`
}

type LogBinding struct {
	ID         string      `json:"id"`
	ContextRef string      `json:"context_ref"`
	Actions    []string    `json:"actions"`
	Sources    []LogSource `json:"sources"`
	PresetRef  string      `json:"preset_ref"`
	Profile    LogParams   `json:"profile"`
	Settings   LogParams   `json:"settings"`
}
type DeploymentSource struct {
	Kind                 string `json:"kind"`
	RepositoryBindingRef string `json:"repository_binding_ref"`
}

type DeploymentBinding struct {
	ID         string           `json:"id"`
	ContextRef string           `json:"context_ref"`
	TargetRef  string           `json:"target_ref"`
	Actions    []string         `json:"actions"`
	Source     DeploymentSource `json:"source"`
	PresetRef  string           `json:"preset_ref"`
}
type HealthCheck struct {
	Kind             string `json:"kind"`
	Method           string `json:"method"`
	ExpectedStatuses []int  `json:"expected_statuses"`
	CheckType        string `json:"check_type"`
	TimeoutMs        *int64 `json:"timeout_ms"`
}
type HealthBinding struct {
	ID               string       `json:"id"`
	ContextRef       string       `json:"context_ref"`
	ResourceScopeRef string       `json:"resource_scope_ref"`
	TargetRef        string       `json:"target_ref"`
	Check            HealthCheck  `json:"check"`
	PresetRef        string       `json:"preset_ref"`
	Settings         HealthParams `json:"settings"`
}
type MonitoringBinding struct {
	ID                 string `json:"id"`
	ContextRef         string `json:"context_ref"`
	MonitorTargetRef   string `json:"monitor_target_ref"`
	ServiceResourceRef string `json:"service_resource_ref"`
}
type ReleaseBinding struct {
	ID                   string   `json:"id"`
	Actions              []string `json:"actions"`
	ProjectRef           string   `json:"project_ref"`
	RepositoryBindingRef string   `json:"repository_binding_ref"`
	PresetRef            string   `json:"preset_ref"`
}
type TransferEndpoint struct {
	ResourceRef   string   `json:"resource_ref"`
	ConnectionRef string   `json:"connection_ref"`
	ReadRoots     []string `json:"read_roots"`
	PublishRoots  []string `json:"publish_roots"`
}
type Scope struct {
	Kind       string `json:"kind"`
	Ref        string `json:"ref"`
	ContextRef string `json:"context_ref"`
}
type TransferBinding struct {
	ID          string           `json:"id"`
	Scope       Scope            `json:"scope"`
	Source      TransferEndpoint `json:"source"`
	Destination TransferEndpoint `json:"destination"`
	PresetRef   string           `json:"preset_ref"`
	Settings    TransferParams   `json:"settings"`
}
type Preset struct {
	ID          string          `json:"id"`
	Label       string          `json:"label"`
	Description string          `json:"description"`
	Kind        string          `json:"kind"`
	Version     int64           `json:"version"`
	Params      json.RawMessage `json:"params"`
}
type PolicyRules struct {
	MinFreeGiB          *int64   `json:"min_free_gib"`
	MaxBatchBytes       *int64   `json:"max_batch_bytes"`
	Mode                *string  `json:"mode"`
	MaxTimeoutMs        *int64   `json:"max_timeout_ms"`
	AllowedOperations   []string `json:"allowed_operations"`
	DeniedOperations    []string `json:"denied_operations"`
	AllowedTargets      []string `json:"allowed_targets"`
	ReadRoots           []string `json:"read_roots"`
	PublishRoots        []string `json:"publish_roots"`
	RequireConfirmation *bool    `json:"require_confirmation"`
	RequireAudit        *bool    `json:"require_audit"`
}
type Policy struct {
	ID          string      `json:"id"`
	Description string      `json:"description"`
	Kind        string      `json:"kind"`
	Scope       Scope       `json:"scope"`
	Rules       PolicyRules `json:"rules"`
}

// HealthPolicy stores the effective timeout and cumulative audit restriction.
type HealthPolicy struct {
	TimeoutMs    int64
	RequireAudit bool
}

// TransferPolicy is an effective restriction, not a grant of remote permissions.
type TransferPolicy struct {
	MinFreeGiB          int64
	MaxBatchBytes       int64
	Mode                string
	RequireConfirmation bool
	RequireAudit        bool
}

func (r Resource) Ref() string { return r.Kind + "/" + r.ID }
