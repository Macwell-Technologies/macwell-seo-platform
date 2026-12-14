package openapi

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"gopkg.in/yaml.v3"
)

//go:embed openapi.yaml
var SpecYAML []byte

// SpecJSON converts the embedded OpenAPI 3.1 YAML specification into formatted JSON bytes.
func SpecJSON() ([]byte, error) {
	var parsed any
	if err := yaml.Unmarshal(SpecYAML, &parsed); err != nil {
		return nil, fmt.Errorf("parse openapi yaml: %w", err)
	}
	normalized := normalizeYAML(parsed)
	return json.MarshalIndent(normalized, "", "  ")
}

func normalizeYAML(v any) any {
	switch val := v.(type) {
	case map[any]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[fmt.Sprint(k)] = normalizeYAML(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = normalizeYAML(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = normalizeYAML(item)
		}
		return out
	default:
		return v
	}
}
