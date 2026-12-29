// Package openapi31 owns the declarative OpenAPI 3.1 gateway specification
// source and its deterministic generator.
package openapi31

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Generate returns the deterministic OpenAPI 3.1 gateway document bytes.
func Generate() ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(gatewaySpecJSON), &doc); err != nil {
		return nil, fmt.Errorf("openapi31: parse spec: %w", err)
	}
	if doc["openapi"] != "3.1.0" {
		return nil, errors.New("openapi31: spec must be OpenAPI 3.1.0")
	}
	if _, ok := doc["paths"].(map[string]any); !ok {
		return nil, errors.New("openapi31: spec has no paths")
	}
	if _, ok := doc["components"].(map[string]any); !ok {
		return nil, errors.New("openapi31: spec has no components")
	}
	return json.MarshalIndent(doc, "", "  ")
}

// MergeModulePaths merges a module OpenAPI fragment ({"paths": {...}}) into
// the built-in gateway specification and returns the merged JSON document.
func MergeModulePaths(moduleFragment []byte) ([]byte, error) {
	base, err := Generate()
	if err != nil {
		return nil, err
	}
	return MergeSpec(base, moduleFragment)
}

// MergeSpec merges a module OpenAPI fragment into an arbitrary base OpenAPI
// document and returns the merged JSON document.
func MergeSpec(base, moduleFragment []byte) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(base, &doc); err != nil {
		return nil, err
	}
	if len(moduleFragment) == 0 {
		return append([]byte(nil), base...), nil
	}
	var fragment struct {
		Paths map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(moduleFragment, &fragment); err != nil {
		return nil, fmt.Errorf("openapi31: parse module fragment: %w", err)
	}
	paths, _ := doc["paths"].(map[string]any)
	if paths == nil {
		paths = map[string]any{}
		doc["paths"] = paths
	}
	for path, item := range fragment.Paths {
		if _, exists := paths[path]; exists {
			return nil, fmt.Errorf("openapi31: duplicate path %q", path)
		}
		paths[path] = item
	}
	return json.MarshalIndent(doc, "", "  ")
}
