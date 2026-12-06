package v5

import (
	"encoding/json"
	"errors"
)

// UnmarshalJSON preserves provider-specific fields after JSON Schema has
// validated the shape. Common resource references remain typed for semantic
// validation; individual adapters decode the exact provider spec they need.
func (s *ResourceSpec) UnmarshalJSON(raw []byte) error {
	type fields ResourceSpec

	var value fields
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}

	*s = ResourceSpec(value)

	s.Raw = append([]byte(nil), raw...)

	return nil
}

// Decode decodes a schema-validated resource spec into a provider-specific Go
// type. It does not interpret arbitrary operations from YAML.
func (s ResourceSpec) Decode(destination any) error {
	if len(s.Raw) == 0 {
		return errors.New("spec do recurso não foi carregado do inventário")
	}

	return json.Unmarshal(s.Raw, destination)
}
