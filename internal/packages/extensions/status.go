package extensions

import "sort"

// ParamStatus is the effective state of one manifest parameter.
type ParamStatus struct {
	Name         string    `json:"name"`
	Type         ParamType `json:"type"`
	Required     bool      `json:"required"`
	HasDefault   bool      `json:"hasDefault"`
	Default      any       `json:"default"`
	Description  string    `json:"description"`
	HasValue     bool      `json:"hasValue"`
	Value        any       `json:"value"`
	HasEffective bool      `json:"hasEffective"`
	Effective    any       `json:"effective"`
}

// ParamStatuses returns parameter statuses sorted by name.
func ParamStatuses(manifest Manifest, owner OwnerConfig) []ParamStatus {
	names := sortedParamNames(manifest.Params)
	out := make([]ParamStatus, 0, len(names))
	for _, name := range names {
		spec := manifest.Params[name]
		status := ParamStatus{
			Name:        name,
			Type:        spec.Type,
			Required:    spec.Required,
			HasDefault:  spec.HasDefault,
			Default:     spec.Default,
			Description: spec.Description,
		}
		if value, ok := owner.Params[name]; ok {
			status.HasValue = true
			status.Value = value
			status.HasEffective = true
			status.Effective = value
		} else if spec.HasDefault {
			status.HasEffective = true
			status.Effective = spec.Default
		}
		out = append(out, status)
	}
	return out
}

// SortedParams returns sorted param names (helper for callers).
func SortedParams(manifest Manifest) []string {
	names := make([]string, 0, len(manifest.Params))
	for name := range manifest.Params {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
