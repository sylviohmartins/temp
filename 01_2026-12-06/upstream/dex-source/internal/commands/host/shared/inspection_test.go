package shared

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestReadingDistinguishesEvidence(t *testing.T) {
	// Cenário: HOST-READING-001 — Distingue evidência configurada, observada e ausente
	// Dado valores conhecidos e informações sem medição
	// Quando o contrato for consultado e serializado
	// Então deve preservar a evidência e não confundir ausência com zero

	for _, tc := range []struct {
		name    string
		reading Reading[int]
		state   State
		value   int
		known   bool
		json    string
	}{
		{"configured", Configured(7), StateConfigured, 7, true, `{"state":"configured","value":7}`},
		{"observed zero", Observed(0), StateObserved, 0, true, `{"state":"observed","value":0}`},
		{"unavailable", Unavailable[int](), StateUnavailable, 0, false, `{"state":"unavailable"}`},
		{"not verified", Reading[int]{}, StateNotVerified, 0, false, `{"state":"not_verified"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value, known := tc.reading.Value()
			if tc.reading.State() != tc.state || value != tc.value || known != tc.known {
				t.Fatalf("evidência incorreta: %s / %d / %t", tc.reading.State(), value, known)
			}

			raw, err := json.Marshal(tc.reading)
			if err != nil || string(raw) != tc.json {
				t.Fatalf("JSON incorreto: %s / %v", raw, err)
			}
		})
	}
}

func TestInspectionPreservesPartialResults(t *testing.T) {
	// Cenário: HOST-READING-002 — Preserva medições válidas em resultado parcial
	// Dado um resultado com medições válidas e informações indisponíveis
	// Quando o resultado for serializado
	// Então deve preservar valores, estados e falhas parciais no JSON

	inspection := Inspection{
		Target: LocalTarget,
		Identity: Identity{
			Hostname: Configured("app.example.test"),
			OS:       Observed("Linux"),
		},
		UptimeSeconds: Observed(uint64(0)),
		Memory: Capacity{
			TotalBytes:     Observed(uint64(1024)),
			AvailableBytes: Unavailable[uint64](),
		},
		Processes: Observed([]Process{}),
		Capabilities: []Capability{
			{Name: "storage", Available: Observed(false)},
		},
		Failures: []Failure{{Section: "memory", Message: "informação indisponível"}},
	}

	raw, err := json.Marshal(inspection)
	if err != nil {
		t.Fatal(err)
	}

	for _, expected := range []string{
		`"target":"local"`,
		`"hostname":{"state":"configured","value":"app.example.test"}`,
		`"os":{"state":"observed","value":"Linux"}`,
		`"architecture":{"state":"not_verified"}`,
		`"uptime_seconds":{"state":"observed","value":0}`,
		`"total_bytes":{"state":"observed","value":1024}`,
		`"available_bytes":{"state":"unavailable"}`,
		`"storage":{"state":"not_verified"}`,
		`"processes":{"state":"observed","value":[]}`,
		`"available":{"state":"observed","value":false}`,
		`"failures":[{"section":"memory","message":"informação indisponível"}]`,
	} {
		if !strings.Contains(string(raw), expected) {
			t.Errorf("resultado deve preservar %s: %s", expected, raw)
		}
	}
}

func TestInspectionPreservesMetricContracts(t *testing.T) {
	// Cenário: HOST-READING-004 — Preserva unidades e identificação nas métricas
	// Dado medições sintéticas de CPU, armazenamento e processos
	// Quando o resultado for serializado
	// Então deve preservar percentuais, bytes e identificação sem argumentos de execução

	inspection := Inspection{
		Target: LocalTarget,
		CPU:    CPU{LogicalCount: Observed(4), UsagePercent: Observed(12.5)},
		Storage: Observed([]Filesystem{{MountPoint: "/", Capacity: Capacity{
			TotalBytes: Observed(uint64(4096)), AvailableBytes: Observed(uint64(2048)),
		}}}),
		Processes: Observed([]Process{{PID: 42, Name: "worker", CPUPercent: Observed(3.25), MemoryBytes: Observed(uint64(512))}}),
	}

	raw, err := json.Marshal(inspection)
	if err != nil {
		t.Fatal(err)
	}

	for _, expected := range []string{
		`"cpu":{"logical_count":{"state":"observed","value":4},"usage_percent":{"state":"observed","value":12.5}}`,
		`"storage":{"state":"observed","value":[{"mount_point":"/","capacity":{"total_bytes":{"state":"observed","value":4096},"available_bytes":{"state":"observed","value":2048}}}]}`,
		`"processes":{"state":"observed","value":[{"pid":42,"name":"worker","cpu_percent":{"state":"observed","value":3.25},"memory_bytes":{"state":"observed","value":512}}]}`,
	} {
		if !strings.Contains(string(raw), expected) {
			t.Errorf("resultado deve preservar %s: %s", expected, raw)
		}
	}
}

func TestReadingRejectsNonJSONValues(t *testing.T) {
	// Cenário: HOST-READING-003 — Não simula valores numéricos não representáveis
	// Dado uma medição numérica não representável em JSON
	// Quando a leitura for serializada
	// Então deve retornar erro em vez de substituir a medição por um valor fictício

	if _, err := json.Marshal(Observed(math.NaN())); err == nil {
		t.Fatal("uma medição não representável em JSON deve retornar erro")
	}
}
