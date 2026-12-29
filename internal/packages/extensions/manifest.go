// Package extensions implements the shared extension manifest, owner config
// and marker contract.
package extensions

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Error kinds for extension validation.
var (
	ErrInvalidManifest    = errors.New("invalid extension manifest")
	ErrInvalidOwnerConfig = errors.New("invalid extension owner config")
	ErrInvalidMarker      = errors.New("invalid extension marker")
)

// Error carries a typed validation kind and a field label.
type Error struct {
	Kind   error
	Field  string
	Reason string
}

func (e *Error) Error() string {
	if e.Field == "" {
		return fmt.Sprintf("%s: %s", e.Kind, e.Reason)
	}
	return fmt.Sprintf("%s: %s: %s", e.Kind, e.Field, e.Reason)
}

func (e *Error) Unwrap() error { return e.Kind }

func manifestErr(field, format string, args ...any) error {
	return &Error{Kind: ErrInvalidManifest, Field: field, Reason: fmt.Sprintf(format, args...)}
}

func ownerErr(field, format string, args ...any) error {
	return &Error{Kind: ErrInvalidOwnerConfig, Field: field, Reason: fmt.Sprintf(format, args...)}
}

func markerErr(format string, args ...any) error {
	return &Error{Kind: ErrInvalidMarker, Reason: fmt.Sprintf(format, args...)}
}

// ManifestType is the extension kind from config.yaml.
type ManifestType string

const (
	TypeClient ManifestType = "client"
	TypeServer ManifestType = "server"
)

// ParamType is a supported parameter scalar type.
type ParamType string

const (
	ParamString  ParamType = "string"
	ParamInteger ParamType = "integer"
	ParamNumber  ParamType = "number"
	ParamBoolean ParamType = "boolean"
)

// ParamSpec is one manifest parameter schema.
type ParamSpec struct {
	Type        ParamType
	Required    bool
	HasDefault  bool
	Default     any
	Description string
}

// Scope configures extension scope flags.
type Scope struct {
	Children bool `json:"children"`
}

// Manifest is the package-owned part of config.yaml.
type Manifest struct {
	Name        string
	Description string
	Type        ManifestType
	Version     string
	APIVersion  int
	Permissions []string
	Events      []string
	Params      map[string]ParamSpec
	Scope       Scope
}

// HTTPConfig is the owner-configured outbound HTTP allowlist.
type HTTPConfig struct {
	Allowlist []string
}

// OwnerConfig is the owner-controlled part of config.yaml and the effective
// parameter values.
type OwnerConfig struct {
	Enabled bool
	Trusted bool
	HTTP    HTTPConfig
	Params  map[string]any
}

// ParsedConfig is a strict parse of one combined config.yaml.
type ParsedConfig struct {
	Manifest Manifest
	Owner    OwnerConfig
}

var (
	identPattern    = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z0-9-]+)*$`)
	eventPattern    = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z0-9-]+)+$`)
	paramNameRegex  = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	hostnamePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)
)

// DefaultOwner returns owner defaults for a fresh install.
func DefaultOwner() OwnerConfig {
	return OwnerConfig{Enabled: true, Trusted: false, Params: map[string]any{}}
}

// ParseConfig strictly parses config.yaml with manifest and owner fields.
func ParseConfig(data []byte) (ParsedConfig, error) {
	if !utf8.Valid(data) {
		return ParsedConfig{}, manifestErr("", "invalid UTF-8")
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if len(bytes.TrimSpace(data)) == 0 {
		return ParsedConfig{}, manifestErr("", "empty config")
	}

	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return ParsedConfig{}, manifestErr("", "empty config")
		}
		return ParsedConfig{}, manifestErr("", "yaml: %v", err)
	}
	var extra yaml.Node
	err := dec.Decode(&extra)
	if err == nil {
		return ParsedConfig{}, manifestErr("", "multiple YAML documents are not allowed")
	}
	if !errors.Is(err, io.EOF) {
		return ParsedConfig{}, manifestErr("", "yaml: %v", err)
	}
	var root *yaml.Node
	if len(doc.Content) > 0 {
		root = doc.Content[0]
	}
	if root == nil || root.Kind != yaml.MappingNode {
		return ParsedConfig{}, manifestErr("", "expected object")
	}
	if err := validateYAMLTree(root); err != nil {
		return ParsedConfig{}, err
	}
	entries, err := mappingEntries(root, manifestErr, "")
	if err != nil {
		return ParsedConfig{}, err
	}
	allowed := map[string]bool{
		"name": true, "description": true, "type": true, "version": true,
		"apiVersion": true, "permissions": true, "events": true, "params": true,
		"scope": true, "enabled": true, "trusted": true, "http": true,
	}
	for _, key := range sortedKeys(entries) {
		if !allowed[key] {
			return ParsedConfig{}, manifestErr(key, "unknown key")
		}
	}

	parsed, ownerParams, err := parseManifestFields(entries)
	if err != nil {
		return ParsedConfig{}, err
	}
	owner, err := parseOwnerFields(entries, parsed, ownerParams)
	if err != nil {
		return ParsedConfig{}, err
	}
	return ParsedConfig{Manifest: parsed, Owner: owner}, nil
}

func validateYAMLTree(node *yaml.Node) error {
	if node == nil {
		return nil
	}
	if node.Anchor != "" {
		return manifestErr("", "YAML anchors are not allowed")
	}
	if node.Kind == yaml.AliasNode {
		return manifestErr("", "YAML aliases are not allowed")
	}
	if node.Kind == yaml.ScalarNode && node.Tag == "!!merge" {
		return manifestErr("", "YAML merge keys are not allowed")
	}
	for _, child := range node.Content {
		if err := validateYAMLTree(child); err != nil {
			return err
		}
	}
	return nil
}

func mappingEntries(node *yaml.Node, mkErr func(string, string, ...any) error, field string) (map[string]*yaml.Node, error) {
	if node.Kind != yaml.MappingNode {
		return nil, mkErr(field, "expected object")
	}
	entries := make(map[string]*yaml.Node, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		valueNode := node.Content[i+1]
		if keyNode.Kind != yaml.ScalarNode || keyNode.Tag != "!!str" {
			return nil, mkErr(field, "object keys must be strings")
		}
		if keyNode.Value == "<<" || keyNode.Tag == "!!merge" {
			return nil, mkErr(field, "YAML merge keys are not allowed")
		}
		if _, exists := entries[keyNode.Value]; exists {
			return nil, mkErr(keyNode.Value, "duplicate YAML key")
		}
		entries[keyNode.Value] = valueNode
	}
	return entries, nil
}

func parseManifestFields(entries map[string]*yaml.Node) (Manifest, map[string]any, error) {
	m := Manifest{Params: map[string]ParamSpec{}}
	ownerParams := map[string]any{}
	var err error
	if node, ok := entries["name"]; !ok {
		return m, nil, manifestErr("name", "required field is missing")
	} else if m.Name, err = parseName(node); err != nil {
		return m, nil, err
	}
	if node, ok := entries["type"]; !ok {
		return m, nil, manifestErr("type", "required field is missing")
	} else if m.Type, err = parseType(node); err != nil {
		return m, nil, err
	}
	if node, ok := entries["version"]; !ok {
		return m, nil, manifestErr("version", "required field is missing")
	} else if m.Version, err = parseVersion(node); err != nil {
		return m, nil, err
	}
	if node, ok := entries["apiVersion"]; !ok {
		return m, nil, manifestErr("apiVersion", "required field is missing")
	} else if m.APIVersion, err = parseAPIVersion(node); err != nil {
		return m, nil, err
	}
	if node, ok := entries["description"]; ok {
		if m.Description, err = parseString(node, "description"); err != nil {
			return m, nil, err
		}
	}
	if node, ok := entries["permissions"]; ok {
		if m.Permissions, err = parseStringList(node, "permissions", identPattern); err != nil {
			return m, nil, err
		}
	}
	if node, ok := entries["events"]; ok {
		if m.Events, err = parseStringList(node, "events", eventPattern); err != nil {
			return m, nil, err
		}
		if m.Type == TypeClient && len(m.Events) > 0 {
			return m, nil, manifestErr("events", "events are only allowed for server extensions")
		}
	}
	if node, ok := entries["params"]; ok {
		if m.Params, ownerParams, err = parseParams(node); err != nil {
			return m, nil, err
		}
	}
	if node, ok := entries["scope"]; ok {
		if m.Type != TypeServer {
			return m, nil, manifestErr("scope", "scope is only allowed for server extensions")
		}
		if m.Scope, err = parseScope(node); err != nil {
			return m, nil, err
		}
	}
	return m, ownerParams, nil
}

func parseOwnerFields(entries map[string]*yaml.Node, parsed Manifest, ownerParams map[string]any) (OwnerConfig, error) {
	owner := DefaultOwner()
	var err error
	if node, ok := entries["enabled"]; ok {
		if owner.Enabled, err = parseBool(node, "enabled"); err != nil {
			return owner, err
		}
	}
	if node, ok := entries["trusted"]; ok {
		if owner.Trusted, err = parseBool(node, "trusted"); err != nil {
			return owner, err
		}
	}
	if node, ok := entries["http"]; ok {
		if owner.HTTP, err = parseHTTP(node); err != nil {
			return owner, err
		}
	}
	owner.Params = ownerParams
	if _, err := ValidateOwner(parsed, owner); err != nil {
		return DefaultOwner(), err
	}
	return owner, nil
}

func parseName(node *yaml.Node) (string, error) {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", manifestErr("name", "expected string")
	}
	value := node.Value
	if value == "" {
		return "", manifestErr("name", "must not be empty")
	}
	if strings.ContainsAny(value, "\r\n") {
		return "", manifestErr("name", "must be a single line")
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", manifestErr("name", "must not contain control characters")
		}
	}
	return value, nil
}

func parseType(node *yaml.Node) (ManifestType, error) {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", manifestErr("type", "expected string")
	}
	switch ManifestType(node.Value) {
	case TypeClient:
		return TypeClient, nil
	case TypeServer:
		return TypeServer, nil
	case "prerender":
		return "", manifestErr("type", "prerender is reserved until a separate iteration")
	default:
		return "", manifestErr("type", "unsupported type %q", node.Value)
	}
}

func parseVersion(node *yaml.Node) (string, error) {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", manifestErr("version", "expected string")
	}
	value := node.Value
	if value == "" {
		return "", manifestErr("version", "must not be empty")
	}
	for _, r := range value {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", manifestErr("version", "must not contain whitespace or control characters")
		}
	}
	return value, nil
}

func parseAPIVersion(node *yaml.Node) (int, error) {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!int" {
		return 0, manifestErr("apiVersion", "expected integer 1")
	}
	var value int64
	if err := node.Decode(&value); err != nil {
		return 0, manifestErr("apiVersion", "expected integer 1")
	}
	if value != 1 {
		return 0, manifestErr("apiVersion", "unsupported apiVersion %d", value)
	}
	return int(value), nil
}

func parseString(node *yaml.Node, field string) (string, error) {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", manifestErr(field, "expected string")
	}
	return node.Value, nil
}

func parseBool(node *yaml.Node, field string) (bool, error) {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!bool" {
		return false, manifestErr(field, "expected boolean")
	}
	var value bool
	if err := node.Decode(&value); err != nil {
		return false, manifestErr(field, "expected boolean")
	}
	return value, nil
}

func parseStringList(node *yaml.Node, field string, pattern *regexp.Regexp) ([]string, error) {
	if node.Kind != yaml.SequenceNode {
		return nil, manifestErr(field, "expected list")
	}
	out := make([]string, 0, len(node.Content))
	seen := make(map[string]bool, len(node.Content))
	for i, item := range node.Content {
		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
			return nil, manifestErr(fmt.Sprintf("%s[%d]", field, i), "expected string")
		}
		if !pattern.MatchString(item.Value) {
			return nil, manifestErr(fmt.Sprintf("%s[%d]", field, i), "invalid identifier %q", item.Value)
		}
		if seen[item.Value] {
			return nil, manifestErr(field, "duplicate entry %q", item.Value)
		}
		seen[item.Value] = true
		out = append(out, item.Value)
	}
	return out, nil
}

func parseParams(node *yaml.Node) (map[string]ParamSpec, map[string]any, error) {
	entries, err := mappingEntries(node, manifestErr, "params")
	if err != nil {
		return nil, nil, err
	}
	params := make(map[string]ParamSpec, len(entries))
	ownerParams := map[string]any{}
	for _, name := range sortedKeys(entries) {
		if !paramNameRegex.MatchString(name) {
			return nil, nil, manifestErr("params."+name, "invalid parameter name")
		}
		obj, err := mappingEntries(entries[name], manifestErr, "params."+name)
		if err != nil {
			return nil, nil, err
		}
		allowed := map[string]bool{
			"type": true, "required": true, "default": true, "description": true, "value": true,
		}
		for _, key := range sortedKeys(obj) {
			if !allowed[key] {
				return nil, nil, manifestErr("params."+name+"."+key, "unknown key")
			}
		}
		typeNode, ok := obj["type"]
		if !ok {
			return nil, nil, manifestErr("params."+name+".type", "required field is missing")
		}
		if typeNode.Kind != yaml.ScalarNode || typeNode.Tag != "!!str" {
			return nil, nil, manifestErr("params."+name+".type", "expected string")
		}
		ptype := ParamType(typeNode.Value)
		switch ptype {
		case ParamString, ParamInteger, ParamNumber, ParamBoolean:
		default:
			return nil, nil, manifestErr("params."+name+".type", "unsupported parameter type %q", ptype)
		}
		spec := ParamSpec{Type: ptype}
		if requiredNode, ok := obj["required"]; ok {
			if spec.Required, err = parseBool(requiredNode, "params."+name+".required"); err != nil {
				return nil, nil, err
			}
		}
		if descNode, ok := obj["description"]; ok {
			if spec.Description, err = parseString(descNode, "params."+name+".description"); err != nil {
				return nil, nil, err
			}
		}
		if defaultNode, ok := obj["default"]; ok {
			value, err := parseTypedValue(defaultNode, ptype, "params."+name+".default", manifestErr)
			if err != nil {
				return nil, nil, err
			}
			spec.HasDefault = true
			spec.Default = value
		}
		if valueNode, ok := obj["value"]; ok {
			value, err := parseTypedValue(valueNode, ptype, "params."+name+".value", manifestErr)
			if err != nil {
				return nil, nil, err
			}
			ownerParams[name] = value
		}
		params[name] = spec
	}
	return params, ownerParams, nil
}

func parseScope(node *yaml.Node) (Scope, error) {
	obj, err := mappingEntries(node, manifestErr, "scope")
	if err != nil {
		return Scope{}, err
	}
	for _, key := range sortedKeys(obj) {
		if key != "children" {
			return Scope{}, manifestErr("scope."+key, "unknown key")
		}
	}
	scope := Scope{}
	if childNode, ok := obj["children"]; ok {
		if scope.Children, err = parseBool(childNode, "scope.children"); err != nil {
			return Scope{}, err
		}
	}
	return scope, nil
}

func parseHTTP(node *yaml.Node) (HTTPConfig, error) {
	obj, err := mappingEntries(node, ownerErr, "http")
	if err != nil {
		return HTTPConfig{}, err
	}
	for _, key := range sortedKeys(obj) {
		if key != "allowlist" {
			return HTTPConfig{}, ownerErr("http."+key, "unknown key")
		}
	}
	cfg := HTTPConfig{Allowlist: []string{}}
	if node, ok := obj["allowlist"]; ok {
		allow, err := parseAllowlist(node)
		if err != nil {
			return HTTPConfig{}, err
		}
		cfg.Allowlist = allow
	}
	return cfg, nil
}

func parseAllowlist(node *yaml.Node) ([]string, error) {
	if node.Kind != yaml.SequenceNode {
		return nil, ownerErr("http.allowlist", "expected list")
	}
	out := make([]string, 0, len(node.Content))
	seen := make(map[string]bool, len(node.Content))
	for i, item := range node.Content {
		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
			return nil, ownerErr(fmt.Sprintf("http.allowlist[%d]", i), "expected string")
		}
		if seen[item.Value] {
			return nil, ownerErr("http.allowlist", "duplicate entry %q", item.Value)
		}
		if err := validateAllowlistEntry(item.Value); err != nil {
			return nil, ownerErr(fmt.Sprintf("http.allowlist[%d]", i), "%v", err)
		}
		seen[item.Value] = true
		out = append(out, item.Value)
	}
	return out, nil
}

// ValidateAllowlist validates explicit host or host:port allowlist entries.
func ValidateAllowlist(entries []string) error {
	seen := make(map[string]bool, len(entries))
	for i, entry := range entries {
		if seen[entry] {
			return fmt.Errorf("allowlist[%d]: duplicate entry %q", i, entry)
		}
		if err := validateAllowlistEntry(entry); err != nil {
			return fmt.Errorf("allowlist[%d]: %w", i, err)
		}
		seen[entry] = true
	}
	return nil
}

var allowlistForbidden = " \t\r\n/\\@?#*"

func validateAllowlistEntry(entry string) error {
	if entry == "" {
		return errors.New("entry must not be empty")
	}
	if strings.ContainsAny(entry, allowlistForbidden) || strings.Contains(entry, "://") {
		return fmt.Errorf("invalid host %q", entry)
	}
	var host, port string
	bracketed := false
	if strings.HasPrefix(entry, "[") {
		bracketed = true
		end := strings.Index(entry, "]")
		if end < 0 {
			return fmt.Errorf("invalid host %q", entry)
		}
		host = entry[1:end]
		rest := entry[end+1:]
		if rest != "" {
			if !strings.HasPrefix(rest, ":") || len(rest) == 1 {
				return fmt.Errorf("invalid host %q", entry)
			}
			port = rest[1:]
		}
	} else {
		colons := strings.Count(entry, ":")
		switch colons {
		case 0:
			host = entry
		case 1:
			idx := strings.Index(entry, ":")
			host = entry[:idx]
			port = entry[idx+1:]
			if port == "" {
				return fmt.Errorf("invalid host %q", entry)
			}
		default:
			// A bare IPv6 literal may contain multiple colons but no port.
			host = entry
		}
	}
	if port != "" {
		if strings.Contains(port, ":") {
			return fmt.Errorf("invalid host %q", entry)
		}
		for _, r := range port {
			if r < '0' || r > '9' {
				return fmt.Errorf("invalid port in %q", entry)
			}
		}
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("invalid port in %q", entry)
		}
	}
	if host == "" {
		return fmt.Errorf("invalid host %q", entry)
	}
	if ip := net.ParseIP(host); ip != nil {
		if strings.ToLower(host) != host {
			return fmt.Errorf("IP literal must be lowercase in %q", entry)
		}
		return nil
	}
	if bracketed {
		return fmt.Errorf("invalid host %q", entry)
	}
	if strings.ToLower(host) != host {
		return fmt.Errorf("hostname must be lowercase in %q", entry)
	}
	if len(host) > 253 || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return fmt.Errorf("invalid hostname %q", host)
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || !hostnamePattern.MatchString(label) {
			return fmt.Errorf("invalid hostname %q", host)
		}
	}
	if allDigitsDots(host) {
		return fmt.Errorf("invalid host %q", host)
	}
	return nil
}

func allDigitsDots(s string) bool {
	for _, r := range s {
		if (r < '0' || r > '9') && r != '.' {
			return false
		}
	}
	return true
}

func parseTypedValue(node *yaml.Node, ptype ParamType, field string, mkErr func(string, string, ...any) error) (any, error) {
	if node.Kind != yaml.ScalarNode {
		return nil, mkErr(field, "expected %s scalar", ptype)
	}
	switch ptype {
	case ParamString:
		if node.Tag != "!!str" {
			return nil, mkErr(field, "expected string")
		}
		return node.Value, nil
	case ParamInteger:
		if node.Tag != "!!int" {
			return nil, mkErr(field, "expected integer")
		}
		var value int64
		if err := node.Decode(&value); err != nil {
			return nil, mkErr(field, "expected integer")
		}
		return value, nil
	case ParamBoolean:
		if node.Tag != "!!bool" {
			return nil, mkErr(field, "expected boolean")
		}
		var value bool
		if err := node.Decode(&value); err != nil {
			return nil, mkErr(field, "expected boolean")
		}
		return value, nil
	case ParamNumber:
		if node.Tag != "!!int" && node.Tag != "!!float" {
			return nil, mkErr(field, "expected number")
		}
		var value float64
		if err := node.Decode(&value); err != nil {
			return nil, mkErr(field, "expected number")
		}
		return value, nil
	default:
		return nil, mkErr(field, "unsupported parameter type %q", ptype)
	}
}

// CoerceValue coerces a raw Go scalar (from JSON/proto) to a typed param value.
func CoerceValue(ptype ParamType, raw any) (any, error) {
	switch ptype {
	case ParamString:
		v, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("expected string")
		}
		return v, nil
	case ParamInteger:
		switch v := raw.(type) {
		case int64:
			return v, nil
		case int:
			return int64(v), nil
		case int32:
			return int64(v), nil
		default:
			return nil, fmt.Errorf("expected integer")
		}
	case ParamNumber:
		switch v := raw.(type) {
		case float64:
			return v, nil
		case float32:
			return float64(v), nil
		case int64:
			return float64(v), nil
		case int:
			return float64(v), nil
		case int32:
			return float64(v), nil
		default:
			return nil, fmt.Errorf("expected number")
		}
	case ParamBoolean:
		v, ok := raw.(bool)
		if !ok {
			return nil, fmt.Errorf("expected boolean")
		}
		return v, nil
	default:
		return nil, fmt.Errorf("unsupported parameter type %q", ptype)
	}
}

// ValidateOwner checks owner values against the manifest and required params.
func ValidateOwner(manifest Manifest, owner OwnerConfig) (OwnerConfig, error) {
	out := DefaultOwner()
	out.Enabled = owner.Enabled
	out.Trusted = owner.Trusted
	out.HTTP.Allowlist = append([]string{}, owner.HTTP.Allowlist...)
	if err := ValidateAllowlist(out.HTTP.Allowlist); err != nil {
		return OwnerConfig{}, ownerErr("http.allowlist", "%v", err)
	}
	for name, raw := range owner.Params {
		spec, ok := manifest.Params[name]
		if !ok {
			return OwnerConfig{}, ownerErr("params."+name, "unknown parameter")
		}
		value, err := CoerceValue(spec.Type, raw)
		if err != nil {
			return OwnerConfig{}, ownerErr("params."+name+".value", "%v", err)
		}
		out.Params[name] = value
	}
	for name, spec := range manifest.Params {
		if spec.Required && !spec.HasDefault {
			if _, ok := out.Params[name]; !ok {
				return OwnerConfig{}, ownerErr("params."+name, "required parameter needs a default or owner value")
			}
		}
	}
	return out, nil
}

// MergeOwnerConfig validates and returns owner config for a newly installed
// package: package owner fields are ignored, existing owner fields are kept,
// and fresh installs use defaults.
func MergeOwnerConfig(manifest Manifest, existing *OwnerConfig) (OwnerConfig, error) {
	owner := DefaultOwner()
	if existing != nil {
		owner = *existing
	}
	merged, err := ValidateOwner(manifest, owner)
	if err != nil {
		return OwnerConfig{}, err
	}
	return merged, nil
}

// MarshalConfig renders a canonical strict config.yaml.
func MarshalConfig(manifest Manifest, owner OwnerConfig) ([]byte, error) {
	owner, err := ValidateOwner(manifest, owner)
	if err != nil {
		return nil, err
	}
	return marshalManifestNode(manifest, &owner), nil
}

// MarshalManifest renders the package manifest without owner fields. It is
// used for the normalized payload hash and immutable revision copies.
func MarshalManifest(manifest Manifest) []byte {
	return marshalManifestNode(manifest, nil)
}

func marshalManifestNode(manifest Manifest, owner *OwnerConfig) []byte {
	root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	addScalar := func(m *yaml.Node, key, tag, value string) {
		valueNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value}
		if tag == "!!str" {
			valueNode.Style = yaml.DoubleQuotedStyle
		}
		m.Content = append(m.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
			valueNode,
		)
	}
	addNode := func(m *yaml.Node, key string, value *yaml.Node) {
		m.Content = append(m.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
			value,
		)
	}
	addScalar(root, "name", "!!str", manifest.Name)
	if manifest.Description != "" {
		addScalar(root, "description", "!!str", manifest.Description)
	}
	addScalar(root, "type", "!!str", string(manifest.Type))
	addScalar(root, "version", "!!str", manifest.Version)
	addScalar(root, "apiVersion", "!!int", strconv.Itoa(manifest.APIVersion))
	if len(manifest.Permissions) > 0 {
		addNode(root, "permissions", stringSequence(manifest.Permissions))
	}
	if len(manifest.Events) > 0 {
		addNode(root, "events", stringSequence(manifest.Events))
	}
	if len(manifest.Params) > 0 {
		paramsNode := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, name := range sortedParamNames(manifest.Params) {
			spec := manifest.Params[name]
			paramNode := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			addScalar(paramNode, "type", "!!str", string(spec.Type))
			req := "false"
			if spec.Required {
				req = "true"
			}
			addScalar(paramNode, "required", "!!bool", req)
			if spec.HasDefault {
				addNode(paramNode, "default", valueNode(spec.Type, spec.Default))
			}
			if spec.Description != "" {
				addScalar(paramNode, "description", "!!str", spec.Description)
			}
			if owner != nil {
				if value, ok := owner.Params[name]; ok {
					addNode(paramNode, "value", valueNode(spec.Type, value))
				}
			}
			addNode(paramsNode, name, paramNode)
		}
		addNode(root, "params", paramsNode)
	}
	if manifest.Type == TypeServer {
		scopeNode := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		children := "false"
		if manifest.Scope.Children {
			children = "true"
		}
		addScalar(scopeNode, "children", "!!bool", children)
		addNode(root, "scope", scopeNode)
	}
	if owner == nil {
		return encodeYAML(root)
	}
	addScalar(root, "enabled", "!!bool", strconv.FormatBool(owner.Enabled))
	addScalar(root, "trusted", "!!bool", strconv.FormatBool(owner.Trusted))
	if len(owner.HTTP.Allowlist) > 0 {
		httpNode := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		addNode(httpNode, "allowlist", stringSequence(owner.HTTP.Allowlist))
		addNode(root, "http", httpNode)
	}
	return encodeYAML(root)
}

func encodeYAML(root *yaml.Node) []byte {
	doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	_ = enc.Encode(doc)
	_ = enc.Close()
	return buf.Bytes()
}

func stringSequence(values []string) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, value := range values {
		seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
	}
	return seq
}

func valueNode(ptype ParamType, value any) *yaml.Node {
	scalar := func(tag, text string) *yaml.Node {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: text}
	}
	switch ptype {
	case ParamString:
		node := scalar("!!str", value.(string))
		node.Style = yaml.DoubleQuotedStyle
		return node
	case ParamInteger:
		return scalar("!!int", strconv.FormatInt(value.(int64), 10))
	case ParamNumber:
		return scalar("!!float", strconv.FormatFloat(value.(float64), 'g', -1, 64))
	case ParamBoolean:
		return scalar("!!bool", strconv.FormatBool(value.(bool)))
	default:
		return scalar("!!str", "")
	}
}

func sortedKeys(m map[string]*yaml.Node) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortedParamNames(m map[string]ParamSpec) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
