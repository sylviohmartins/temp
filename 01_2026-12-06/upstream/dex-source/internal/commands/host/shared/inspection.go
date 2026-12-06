package shared

import "encoding/json"

// State distingue a origem e a disponibilidade de uma informação.
type State string

// Reading contém uma informação com evidência explícita. O valor zero indica
// que a informação não foi verificada; ausência nunca equivale a uma medição zero.
type Reading[T any] struct {
	state State
	value *T
}

// Identity reúne informações de identificação da máquina.
type Identity struct {
	Hostname     Reading[string] `json:"hostname"`
	OS           Reading[string] `json:"os"`
	Architecture Reading[string] `json:"architecture"`
}

// CPU contém a quantidade de CPUs lógicas e o percentual de utilização.
type CPU struct {
	LogicalCount Reading[int]     `json:"logical_count"`
	UsagePercent Reading[float64] `json:"usage_percent"`
}

// Capacity representa espaço total e disponível em bytes.
type Capacity struct {
	TotalBytes     Reading[uint64] `json:"total_bytes"`
	AvailableBytes Reading[uint64] `json:"available_bytes"`
}

// Filesystem identifica um ponto de montagem e sua capacidade.
type Filesystem struct {
	MountPoint string   `json:"mount_point"`
	Capacity   Capacity `json:"capacity"`
}

// Process contém somente identificação e consumo, sem argumentos de execução.
type Process struct {
	PID         int              `json:"pid"`
	Name        string           `json:"name"`
	CPUPercent  Reading[float64] `json:"cpu_percent"`
	MemoryBytes Reading[uint64]  `json:"memory_bytes"`
}

// Capability indica se uma capacidade de coleta foi verificada.
type Capability struct {
	Name      string        `json:"name"`
	Available Reading[bool] `json:"available"`
}

// Failure descreve uma falha parcial com mensagem segura para apresentação.
type Failure struct {
	Section string `json:"section"`
	Message string `json:"message"`
}

// Inspection reúne resultados independentes da apresentação. Leituras ausentes
// não descartam valores observados em outras seções.
type Inspection struct {
	Target        Target                `json:"target"`
	Identity      Identity              `json:"identity"`
	UptimeSeconds Reading[uint64]       `json:"uptime_seconds"`
	CPU           CPU                   `json:"cpu"`
	Memory        Capacity              `json:"memory"`
	Storage       Reading[[]Filesystem] `json:"storage"`
	Processes     Reading[[]Process]    `json:"processes"`
	Capabilities  []Capability          `json:"capabilities,omitempty"`
	Failures      []Failure             `json:"failures,omitempty"`
}

const (
	StateConfigured  State = "configured"
	StateObserved    State = "observed"
	StateUnavailable State = "unavailable"
	StateNotVerified State = "not_verified"
)

// Configured registra um valor declarado, sem apresentá-lo como medição.
func Configured[T any](value T) Reading[T] {
	return Reading[T]{state: StateConfigured, value: &value}
}

// Observed registra um valor efetivamente medido ou consultado.
func Observed[T any](value T) Reading[T] {
	return Reading[T]{state: StateObserved, value: &value}
}

// Unavailable indica que a informação não pôde ser obtida.
func Unavailable[T any]() Reading[T] {
	return Reading[T]{state: StateUnavailable}
}

// State retorna a evidência associada à informação.
func (r Reading[T]) State() State {
	if r.state == "" {
		return StateNotVerified
	}

	return r.state
}

// Value retorna o valor conhecido, quando houver, inclusive zero ou false.
func (r Reading[T]) Value() (T, bool) {
	if r.value == nil {
		var zero T
		return zero, false
	}

	return *r.value, true
}

// MarshalJSON preserva a distinção entre valores conhecidos e ausentes.
func (r Reading[T]) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		State State `json:"state"`
		Value *T    `json:"value,omitempty"`
	}{State: r.State(), Value: r.value})
}
