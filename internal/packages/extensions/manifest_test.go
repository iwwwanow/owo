package extensions

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const validServerConfig = `name: demo
description: Demo module
type: server
version: 1.2.3
apiVersion: 1
permissions:
  - content.read
  - ext.write
events:
  - resource.changed
  - instance.started
params:
  threshold:
    type: integer
    required: true
    default: 10
    description: Max threshold
    value: 20
  ratio:
    type: number
    default: 1.5
  label:
    type: string
    default: hello
  active:
    type: boolean
    required: true
    value: true
scope:
  children: true
enabled: false
trusted: true
http:
  allowlist:
    - example.com
    - api.example.com:443
    - 127.0.0.1:8080
    - "[::1]:8443"
`

func TestParseConfigValidServer(t *testing.T) {
	parsed, err := ParseConfig([]byte("\xef\xbb\xbf" + validServerConfig))
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	m := parsed.Manifest
	if m.Name != "demo" || m.Description != "Demo module" || m.Type != TypeServer || m.Version != "1.2.3" || m.APIVersion != 1 {
		t.Fatalf("manifest = %+v", m)
	}
	if len(m.Permissions) != 2 || m.Permissions[0] != "content.read" || m.Permissions[1] != "ext.write" {
		t.Errorf("permissions = %v", m.Permissions)
	}
	if len(m.Events) != 2 || m.Events[0] != "resource.changed" {
		t.Errorf("events = %v", m.Events)
	}
	if len(m.Params) != 4 {
		t.Fatalf("params = %+v", m.Params)
	}
	thr := m.Params["threshold"]
	if thr.Type != ParamInteger || !thr.Required || !thr.HasDefault || thr.Default != int64(10) || thr.Description != "Max threshold" {
		t.Errorf("threshold spec = %+v", thr)
	}
	if m.Params["ratio"].Default != float64(1.5) || m.Params["ratio"].Type != ParamNumber {
		t.Errorf("ratio spec = %+v", m.Params["ratio"])
	}
	if m.Params["label"].Default != "hello" {
		t.Errorf("label spec = %+v", m.Params["label"])
	}
	if !m.Scope.Children {
		t.Error("scope.children = false, want true")
	}
	o := parsed.Owner
	if o.Enabled || !o.Trusted {
		t.Errorf("owner enabled/trusted = %v/%v", o.Enabled, o.Trusted)
	}
	if o.Params["threshold"] != int64(20) || o.Params["active"] != true {
		t.Errorf("owner params = %+v", o.Params)
	}
	wantAllow := []string{"example.com", "api.example.com:443", "127.0.0.1:8080", "[::1]:8443"}
	if !reflect.DeepEqual(o.HTTP.Allowlist, wantAllow) {
		t.Errorf("allowlist = %v, want %v", o.HTTP.Allowlist, wantAllow)
	}
}

func TestParseConfigMinimalAndDefaults(t *testing.T) {
	parsed, err := ParseConfig([]byte("name: mini\ntype: client\nversion: v1\napiVersion: 1\n"))
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	if parsed.Manifest.Description != "" || len(parsed.Manifest.Permissions) != 0 || len(parsed.Manifest.Events) != 0 || len(parsed.Manifest.Params) != 0 || parsed.Manifest.Scope.Children {
		t.Errorf("defaults = %+v", parsed.Manifest)
	}
	if !parsed.Owner.Enabled || parsed.Owner.Trusted || parsed.Owner.HTTP.Allowlist != nil || len(parsed.Owner.Params) != 0 {
		t.Errorf("owner defaults = %+v", parsed.Owner)
	}

	// Explicit empty lists/objects are accepted.
	_, err = ParseConfig([]byte("name: mini\ntype: server\nversion: v1\napiVersion: 1\npermissions: []\nevents: []\nparams: {}\nscope: {}\nhttp: {allowlist: []}\n"))
	if err != nil {
		t.Fatalf("explicit empty config: %v", err)
	}
}

func TestParseConfigErrors(t *testing.T) {
	base := "name: demo\ntype: server\nversion: v1\napiVersion: 1\n"
	cases := []struct {
		name string
		data []byte
		kind error
		sub  string
	}{
		{"invalid utf8", []byte("name: \xff"), ErrInvalidManifest, "invalid UTF-8"},
		{"empty", []byte("  \n"), ErrInvalidManifest, "empty config"},
		{"only comment", []byte("# just a comment\n"), ErrInvalidManifest, "empty config"},
		{"empty document", []byte("---\n"), ErrInvalidManifest, "expected object"},
		{"yaml syntax", []byte("name: ["), ErrInvalidManifest, "yaml"},
		{"multiple docs", []byte(base + "---\nname: other\n"), ErrInvalidManifest, "multiple YAML documents"},
		{"trailing separator", []byte(base + "---\n"), ErrInvalidManifest, "multiple YAML documents"},
		{"second doc invalid", []byte(base + "---\n[\n"), ErrInvalidManifest, "yaml"},
		{"anchor", []byte("name: &a demo\n" + "type: server\nversion: v1\napiVersion: 1\n"), ErrInvalidManifest, "anchors"},
		{"merge key", []byte("<<: {}\n" + base), ErrInvalidManifest, "merge"},
		{"root sequence", []byte("- a\n"), ErrInvalidManifest, "expected object"},
		{"duplicate key", []byte(base + "name: other\n"), ErrInvalidManifest, "duplicate YAML key"},
		{"non-string key", []byte("1: x\n"), ErrInvalidManifest, "keys must be strings"},
		{"unknown key", []byte(base + "unknown: x\n"), ErrInvalidManifest, "unknown key"},
		{"missing name", []byte("type: server\nversion: v1\napiVersion: 1\n"), ErrInvalidManifest, "name"},
		{"name empty", []byte("name: \"\"\ntype: server\nversion: v1\napiVersion: 1\n"), ErrInvalidManifest, "must not be empty"},
		{"name newline", []byte("name: \"a\\nb\"\ntype: server\nversion: v1\napiVersion: 1\n"), ErrInvalidManifest, "single line"},
		{"name control", []byte("name: \"a\\u0001b\"\ntype: server\nversion: v1\napiVersion: 1\n"), ErrInvalidManifest, "control"},
		{"name type", []byte("name: 1\ntype: server\nversion: v1\napiVersion: 1\n"), ErrInvalidManifest, "expected string"},
		{"missing type", []byte("name: demo\nversion: v1\napiVersion: 1\n"), ErrInvalidManifest, "type"},
		{"type type", []byte("name: demo\ntype: 1\nversion: v1\napiVersion: 1\n"), ErrInvalidManifest, "expected string"},
		{"type prerender", []byte("name: demo\ntype: prerender\nversion: v1\napiVersion: 1\n"), ErrInvalidManifest, "prerender is reserved"},
		{"type bad", []byte("name: demo\ntype: other\nversion: v1\napiVersion: 1\n"), ErrInvalidManifest, "unsupported type"},
		{"missing version", []byte("name: demo\ntype: server\napiVersion: 1\n"), ErrInvalidManifest, "version"},
		{"version empty", []byte("name: demo\ntype: server\nversion: \"\"\napiVersion: 1\n"), ErrInvalidManifest, "must not be empty"},
		{"version space", []byte("name: demo\ntype: server\nversion: 1 2\napiVersion: 1\n"), ErrInvalidManifest, "whitespace"},
		{"version type", []byte("name: demo\ntype: server\nversion: 1.0\napiVersion: 1\n"), ErrInvalidManifest, "expected string"},
		{"missing apiVersion", []byte("name: demo\ntype: server\nversion: v1\n"), ErrInvalidManifest, "apiVersion"},
		{"apiVersion type", []byte("name: demo\ntype: server\nversion: v1\napiVersion: \"1\"\n"), ErrInvalidManifest, "expected integer"},
		{"apiVersion value", []byte("name: demo\ntype: server\nversion: v1\napiVersion: 2\n"), ErrInvalidManifest, "unsupported apiVersion"},
		{"description type", []byte(base + "description: 1\n"), ErrInvalidManifest, "expected string"},
		{"permissions type", []byte(base + "permissions: x\n"), ErrInvalidManifest, "expected list"},
		{"permissions item type", []byte(base + "permissions: [1]\n"), ErrInvalidManifest, "expected string"},
		{"permissions pattern", []byte(base + "permissions: [Bad]\n"), ErrInvalidManifest, "invalid identifier"},
		{"permissions duplicate", []byte(base + "permissions: [a.b, a.b]\n"), ErrInvalidManifest, "duplicate entry"},
		{"events type", []byte(base + "events: x\n"), ErrInvalidManifest, "expected list"},
		{"events item type", []byte(base + "events: [1]\n"), ErrInvalidManifest, "expected string"},
		{"events pattern", []byte(base + "events: [single]\n"), ErrInvalidManifest, "invalid identifier"},
		{"events duplicate", []byte(base + "events: [a.b, a.b]\n"), ErrInvalidManifest, "duplicate entry"},
		{"client events", []byte("name: demo\ntype: client\nversion: v1\napiVersion: 1\nevents: [a.b]\n"), ErrInvalidManifest, "only allowed for server"},
		{"params type", []byte(base + "params: []\n"), ErrInvalidManifest, "expected object"},
		{"param name", []byte(base + "params:\n  Bad: {type: string}\n"), ErrInvalidManifest, "invalid parameter name"},
		{"param object", []byte(base + "params:\n  p: []\n"), ErrInvalidManifest, "expected object"},
		{"param unknown", []byte(base + "params:\n  p: {type: string, extra: 1}\n"), ErrInvalidManifest, "unknown key"},
		{"param missing type", []byte(base + "params:\n  p: {default: x}\n"), ErrInvalidManifest, "type"},
		{"param type type", []byte(base + "params:\n  p: {type: 1}\n"), ErrInvalidManifest, "expected string"},
		{"param bad type", []byte(base + "params:\n  p: {type: object}\n"), ErrInvalidManifest, "unsupported parameter type"},
		{"param required type", []byte(base + "params:\n  p: {type: string, required: x}\n"), ErrInvalidManifest, "expected boolean"},
		{"param desc type", []byte(base + "params:\n  p: {type: string, description: 1}\n"), ErrInvalidManifest, "expected string"},
		{"param default type", []byte(base + "params:\n  p: {type: integer, default: x}\n"), ErrInvalidManifest, "expected integer"},
		{"param default number", []byte(base + "params:\n  p: {type: number, default: x}\n"), ErrInvalidManifest, "expected number"},
		{"param default bool", []byte(base + "params:\n  p: {type: boolean, default: x}\n"), ErrInvalidManifest, "expected boolean"},
		{"param default string", []byte(base + "params:\n  p: {type: string, default: 1}\n"), ErrInvalidManifest, "expected string"},
		{"param default sequence", []byte(base + "params:\n  p: {type: string, default: [a]}\n"), ErrInvalidManifest, "scalar"},
		{"param value wrong", []byte(base + "params:\n  p: {type: integer, value: x}\n"), ErrInvalidManifest, "expected integer"},
		{"scope client", []byte("name: demo\ntype: client\nversion: v1\napiVersion: 1\nscope: {children: false}\n"), ErrInvalidManifest, "only allowed for server"},
		{"scope type", []byte(base + "scope: []\n"), ErrInvalidManifest, "expected object"},
		{"scope unknown", []byte(base + "scope: {other: true}\n"), ErrInvalidManifest, "unknown key"},
		{"scope children type", []byte(base + "scope: {children: x}\n"), ErrInvalidManifest, "expected boolean"},
		{"enabled type", []byte(base + "enabled: x\n"), ErrInvalidManifest, "expected boolean"},
		{"trusted type", []byte(base + "trusted: 1\n"), ErrInvalidManifest, "expected boolean"},
		{"http type", []byte(base + "http: []\n"), ErrInvalidOwnerConfig, "expected object"},
		{"http unknown", []byte(base + "http: {other: []}\n"), ErrInvalidOwnerConfig, "unknown key"},
		{"allowlist type", []byte(base + "http: {allowlist: x}\n"), ErrInvalidOwnerConfig, "expected list"},
		{"allowlist item type", []byte(base + "http: {allowlist: [1]}\n"), ErrInvalidOwnerConfig, "expected string"},
		{"allowlist duplicate", []byte(base + "http: {allowlist: [a.com, a.com]}\n"), ErrInvalidOwnerConfig, "duplicate"},
		{"allowlist invalid", []byte(base + "http: {allowlist: [\"https://a.com\"]}\n"), ErrInvalidOwnerConfig, "invalid host"},
		{"allowlist empty host", []byte(base + "http: {allowlist: [\":80\"]}\n"), ErrInvalidOwnerConfig, "invalid host"},
		{"allowlist bracket bad port", []byte(base + "http: {allowlist: [\"[::1]:1:2\"]}\n"), ErrInvalidOwnerConfig, "invalid host"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseConfig(tc.data)
			if err == nil {
				t.Fatal("ParseConfig expected error")
			}
			if !errors.Is(err, tc.kind) {
				t.Errorf("error %v does not match %v", err, tc.kind)
			}
			if !strings.Contains(err.Error(), tc.sub) {
				t.Errorf("error %q does not contain %q", err, tc.sub)
			}
		})
	}
}

func TestAllowlistValidation(t *testing.T) {
	valid := []string{
		"example.com", "sub.example.com", "localhost", "api.example.com:443",
		"127.0.0.1", "127.0.0.1:8080", "[::1]", "[::1]:8443", "::1",
		"a-b.c-d:1", "xn--bcher-kva.example",
	}
	for _, entry := range valid {
		if err := ValidateAllowlist([]string{entry}); err != nil {
			t.Errorf("ValidateAllowlist(%q) = %v", entry, err)
		}
	}
	invalid := []string{
		"", "Example.com", ".example.com", "example.com.", "-a.com", "a-.com",
		"a..b", "a_b.com", "a.com:0", "a.com:65536", "a.com:+1", "a.com:",
		"a.com:1:2", "a.com/path", "user@a.com", "a.com//b", "*.example.com",
		"https://example.com", "a b", "999.999.999.999", "2001:DB8::1",
		"[::1", "[::1]x", "[zz]:80", "a.com:abc", strings.Repeat("a", 64) + ".com",
	}
	for _, entry := range invalid {
		if err := ValidateAllowlist([]string{entry}); err == nil {
			t.Errorf("ValidateAllowlist(%q) expected error", entry)
		}
	}
	if err := ValidateAllowlist([]string{"a.com", "a.com"}); err == nil {
		t.Error("duplicate allowlist expected error")
	}
}

func TestParseConfigAllowsRequiredWithoutOwnerValue(t *testing.T) {
	parsed, err := ParseConfig([]byte("name: demo\ntype: server\nversion: v1\napiVersion: 1\nparams:\n  p: {type: string, required: true}\n"))
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	if len(parsed.Manifest.Params) != 1 || !parsed.Manifest.Params["p"].Required {
		t.Fatalf("manifest params = %+v", parsed.Manifest.Params)
	}
	if _, err := ValidateOwner(parsed.Manifest, parsed.Owner); !errors.Is(err, ErrInvalidOwnerConfig) {
		t.Fatalf("ValidateOwner error = %v, want owner config error", err)
	}
	// Package owner value is type-checked and parsed, but MergeOwnerConfig drops it.
	withValue, err := ParseConfig([]byte("name: demo\ntype: server\nversion: v1\napiVersion: 1\nparams:\n  p: {type: string, required: true, value: pkg}\n"))
	if err != nil {
		t.Fatalf("ParseConfig with value: %v", err)
	}
	if withValue.Owner.Params["p"] != "pkg" {
		t.Errorf("parsed owner value = %+v", withValue.Owner.Params)
	}
	if _, err := MergeOwnerConfig(withValue.Manifest, &withValue.Owner); err != nil {
		t.Fatalf("existing owner value should satisfy required: %v", err)
	}
	if _, err := MergeOwnerConfig(withValue.Manifest, nil); !errors.Is(err, ErrInvalidOwnerConfig) {
		t.Fatalf("fresh install owner value should be ignored: %v", err)
	}
}

func TestOwnerValidationAndMerge(t *testing.T) {
	manifest := Manifest{
		Name: "demo", Type: TypeServer, Version: "1", APIVersion: 1,
		Params: map[string]ParamSpec{
			"n":   {Type: ParamInteger, Required: true},
			"num": {Type: ParamNumber},
			"str": {Type: ParamString},
			"b":   {Type: ParamBoolean},
		},
	}
	owner, err := ValidateOwner(manifest, OwnerConfig{
		Enabled: true,
		HTTP:    HTTPConfig{Allowlist: []string{"a.com"}},
		Params:  map[string]any{"n": int(5), "num": int64(2), "str": "x", "b": true},
	})
	if err != nil {
		t.Fatalf("ValidateOwner: %v", err)
	}
	if owner.Params["n"] != int64(5) || owner.Params["num"] != float64(2) || owner.Params["str"] != "x" || owner.Params["b"] != true {
		t.Errorf("coerced owner params = %+v", owner.Params)
	}
	if _, err := ValidateOwner(manifest, OwnerConfig{Enabled: true}); err == nil {
		t.Error("missing required param expected error")
	}
	if _, err := ValidateOwner(manifest, OwnerConfig{Enabled: true, Params: map[string]any{"n": int64(1), "unknown": "x"}}); err == nil {
		t.Error("unknown owner param expected error")
	}
	if _, err := ValidateOwner(manifest, OwnerConfig{Enabled: true, Params: map[string]any{"n": "bad"}}); err == nil {
		t.Error("wrong owner param type expected error")
	}
	if _, err := ValidateOwner(manifest, OwnerConfig{Enabled: true, Params: map[string]any{"n": int64(1)}, HTTP: HTTPConfig{Allowlist: []string{"bad host"}}}); err == nil {
		t.Error("invalid allowlist expected error")
	}

	merged, err := MergeOwnerConfig(manifest, &OwnerConfig{Enabled: false, Trusted: true, Params: map[string]any{"n": int64(9), "num": 1.5, "str": "s", "b": false}})
	if err != nil {
		t.Fatalf("MergeOwnerConfig existing: %v", err)
	}
	if merged.Enabled != false || !merged.Trusted || merged.Params["n"] != int64(9) {
		t.Errorf("merged existing = %+v", merged)
	}
	merged, err = MergeOwnerConfig(manifest, nil)
	if err == nil || merged.Enabled {
		t.Fatalf("fresh required missing = %+v, %v", merged, err)
	}
	manifest.Params["n"] = ParamSpec{Type: ParamInteger, Required: true, HasDefault: true, Default: int64(3)}
	merged, err = MergeOwnerConfig(manifest, nil)
	if err != nil || !merged.Enabled || merged.Params["n"] != nil {
		t.Errorf("fresh defaults = %+v, %v", merged, err)
	}
}

func TestCoerceValue(t *testing.T) {
	cases := []struct {
		ptype ParamType
		raw   any
		want  any
		ok    bool
	}{
		{ParamString, "x", "x", true},
		{ParamString, 1, nil, false},
		{ParamInteger, int64(1), int64(1), true},
		{ParamInteger, int(2), int64(2), true},
		{ParamInteger, int32(3), int64(3), true},
		{ParamInteger, "x", nil, false},
		{ParamNumber, float64(1.5), float64(1.5), true},
		{ParamNumber, float32(2.5), float64(2.5), true},
		{ParamNumber, int64(2), float64(2), true},
		{ParamNumber, int(3), float64(3), true},
		{ParamNumber, int32(4), float64(4), true},
		{ParamNumber, "x", nil, false},
		{ParamBoolean, true, true, true},
		{ParamBoolean, "true", nil, false},
		{ParamType("bad"), "x", nil, false},
	}
	for _, tc := range cases {
		got, err := CoerceValue(tc.ptype, tc.raw)
		if tc.ok {
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("CoerceValue(%s,%v) = %v,%v want %v", tc.ptype, tc.raw, got, err, tc.want)
			}
		} else if err == nil {
			t.Errorf("CoerceValue(%s,%v) expected error", tc.ptype, tc.raw)
		}
	}
	if _, err := parseTypedValue(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"}, ParamType("bad"), "x", manifestErr); err == nil {
		t.Error("parseTypedValue bad type expected error")
	}
	for _, node := range []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!int", Value: "x"},
		{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "x"},
		{Kind: yaml.ScalarNode, Tag: "!!float", Value: "x"},
	} {
		ptype := ParamInteger
		switch node.Tag {
		case "!!bool":
			ptype = ParamBoolean
		case "!!float":
			ptype = ParamNumber
		}
		if _, err := parseTypedValue(node, ptype, "x", manifestErr); err == nil {
			t.Errorf("parseTypedValue decode error expected for %s", node.Tag)
		}
	}
	if _, err := parseAPIVersion(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "x"}); err == nil {
		t.Error("parseAPIVersion decode error expected")
	}
	if _, err := parseBool(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "x"}, "x"); err == nil {
		t.Error("parseBool decode error expected")
	}
	if err := validateYAMLTree(nil); err != nil {
		t.Errorf("validateYAMLTree(nil) = %v", err)
	}
	if err := validateYAMLTree(&yaml.Node{Kind: yaml.AliasNode}); err == nil || !strings.Contains(err.Error(), "aliases") {
		t.Errorf("validateYAMLTree alias error = %v", err)
	}
	if _, err := mappingEntries(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "<<"},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x"},
	}}, manifestErr, ""); err == nil || !strings.Contains(err.Error(), "merge") {
		t.Errorf("mappingEntries merge error = %v", err)
	}
	if node := valueNode(ParamType("bad"), ""); node.Value != "" {
		t.Errorf("valueNode default = %+v", node)
	}
}

func TestMarshalConfigRoundTrip(t *testing.T) {
	parsed, err := ParseConfig([]byte(validServerConfig))
	if err != nil {
		t.Fatal(err)
	}
	out, err := MarshalConfig(parsed.Manifest, parsed.Owner)
	if err != nil {
		t.Fatalf("MarshalConfig: %v", err)
	}
	round, err := ParseConfig(out)
	if err != nil {
		t.Fatalf("roundtrip ParseConfig: %v\n%s", err, out)
	}
	if !reflect.DeepEqual(parsed.Manifest, round.Manifest) || !reflect.DeepEqual(parsed.Owner, round.Owner) {
		t.Errorf("roundtrip mismatch\nmanifest %+v\nwant %+v\nowner %+v\nwant %+v\n%s",
			round.Manifest, parsed.Manifest, round.Owner, parsed.Owner, out)
	}

	client, err := ParseConfig([]byte("name: c\ntype: client\nversion: \"1\"\napiVersion: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	out, err = MarshalConfig(client.Manifest, client.Owner)
	if err != nil {
		t.Fatalf("client MarshalConfig: %v", err)
	}
	if strings.Contains(string(out), "scope:") || strings.Contains(string(out), "http:") {
		t.Errorf("client canonical config should omit scope/http:\n%s", out)
	}
	if _, err := ParseConfig(out); err != nil {
		t.Fatalf("client roundtrip: %v", err)
	}
	if _, err := MarshalConfig(parsed.Manifest, OwnerConfig{Enabled: true, Params: map[string]any{"threshold": "bad"}}); err == nil {
		t.Error("MarshalConfig invalid owner expected error")
	}
	manifestOut := MarshalManifest(parsed.Manifest)
	if strings.Contains(string(manifestOut), "enabled:") || strings.Contains(string(manifestOut), "value:") {
		t.Errorf("manifest-only output contains owner fields:\n%s", manifestOut)
	}
	clientManifestOut := MarshalManifest(client.Manifest)
	if strings.Contains(string(clientManifestOut), "enabled:") || strings.Contains(string(clientManifestOut), "scope:") {
		t.Errorf("client manifest-only output:\n%s", clientManifestOut)
	}
	manifestParsed, err := ParseConfig(clientManifestOut)
	if err != nil {
		t.Fatalf("manifest-only roundtrip: %v\n%s", err, clientManifestOut)
	}
	if !reflect.DeepEqual(manifestParsed.Manifest, client.Manifest) {
		t.Errorf("manifest-only roundtrip manifest mismatch")
	}
}

func TestParamStatuses(t *testing.T) {
	manifest := Manifest{Params: map[string]ParamSpec{
		"b": {Type: ParamString, Required: true, HasDefault: true, Default: "def", Description: "desc"},
		"a": {Type: ParamInteger},
		"c": {Type: ParamBoolean},
	}}
	owner := OwnerConfig{Params: map[string]any{"a": int64(7)}}
	statuses := ParamStatuses(manifest, owner)
	if len(statuses) != 3 || statuses[0].Name != "a" || statuses[1].Name != "b" || statuses[2].Name != "c" {
		t.Fatalf("statuses = %+v", statuses)
	}
	if !statuses[0].HasValue || statuses[0].Value != int64(7) || !statuses[0].HasEffective || statuses[0].Effective != int64(7) {
		t.Errorf("a status = %+v", statuses[0])
	}
	if statuses[1].HasValue || !statuses[1].HasDefault || !statuses[1].HasEffective || statuses[1].Effective != "def" || statuses[1].Description != "desc" {
		t.Errorf("b status = %+v", statuses[1])
	}
	if statuses[2].HasValue || statuses[2].HasDefault || statuses[2].HasEffective {
		t.Errorf("c status = %+v", statuses[2])
	}
	if got := SortedParams(manifest); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("SortedParams = %v", got)
	}
}

func TestMarkers(t *testing.T) {
	validJS := [][]byte{
		[]byte("// OWO\nconsole.log(1)"),
		[]byte("// OWO note\r\nconsole"),
		[]byte("// OWO\tdesc"),
		[]byte("\xef\xbb\xbf// OWO\n"),
		[]byte("// OWO"),
	}
	for _, data := range validJS {
		if err := CheckMarker(data, TypeClient); err != nil {
			t.Errorf("CheckMarker(%q) = %v", data, err)
		}
	}
	validLua := [][]byte{[]byte("-- OWO\nreturn {}"), []byte("-- OWO note\r\n"), []byte("-- OWO\tdesc")}
	for _, data := range validLua {
		if err := CheckMarker(data, TypeServer); err != nil {
			t.Errorf("CheckMarker(%q) = %v", data, err)
		}
	}
	invalid := [][]byte{
		[]byte("// OWOfoo"), []byte("//  OWO"), []byte("\n// OWO"), []byte("#!// OWO"),
		[]byte("/* // OWO */"), []byte("// OWO\n\xff"), []byte(""), []byte("-- OWO"),
	}
	for _, data := range invalid {
		if err := CheckMarker(data, TypeClient); err == nil {
			t.Errorf("CheckMarker(%q) expected error", data)
		}
	}
	if err := CheckMarker([]byte("// OWO"), TypeServer); err == nil {
		t.Error("lua marker with // expected error")
	}
	if err := CheckMarker([]byte("-- OWO"), TypeClient); err == nil {
		t.Error("js marker with -- expected error")
	}
	if err := CheckMarker([]byte("// OWO"), ManifestType("other")); err == nil {
		t.Error("unsupported type expected error")
	}
	if _, err := EntryFile(ManifestType("other")); err == nil {
		t.Error("EntryFile unsupported expected error")
	}
}

func TestCheckExtensionMarker(t *testing.T) {
	root := filepath.Join(t.TempDir(), "uploads")
	if err := os.MkdirAll(filepath.Join(root, "mod"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "mod", "index.js"), []byte("// OWO\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckExtensionMarker(root, "mod", TypeClient); err != nil {
		t.Fatalf("client marker: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "mod", ".meta"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "mod", ".meta", "index.lua"), []byte("-- OWO\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckExtensionMarker(root, "mod", TypeServer); err != nil {
		t.Fatalf("server marker: %v", err)
	}

	// Root symlink is allowed.
	linkRoot := filepath.Join(t.TempDir(), "uploads-link")
	if err := os.Symlink(root, linkRoot); err != nil {
		t.Fatal(err)
	}
	if err := CheckExtensionMarker(linkRoot, "mod", TypeClient); err != nil {
		t.Errorf("root symlink marker: %v", err)
	}
	brokenRoot := filepath.Join(t.TempDir(), "missing-link")
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), brokenRoot); err != nil {
		t.Fatal(err)
	}
	if err := CheckExtensionMarker(brokenRoot, "mod", TypeClient); err == nil {
		t.Error("broken root expected error")
	}
	if err := CheckExtensionMarker(root, "../../x", TypeClient); err == nil {
		t.Error("invalid module path expected error")
	}

	// Missing entry directory.
	if err := CheckExtensionMarker(root, "missing", TypeClient); err == nil {
		t.Error("missing module expected error")
	}
	// Entry is a directory.
	if err := os.MkdirAll(filepath.Join(root, "dir", "index.js"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := CheckExtensionMarker(root, "dir", TypeClient); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Errorf("directory entry error = %v", err)
	}
	// Entry is a symlink.
	if err := os.MkdirAll(filepath.Join(root, "sym", "target"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sym", "target", "index.js"), []byte("// OWO"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("target", "index.js"), filepath.Join(root, "sym", "index.js")); err != nil {
		t.Fatal(err)
	}
	if err := CheckExtensionMarker(root, "sym", TypeClient); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Errorf("symlink entry error = %v", err)
	}
	// Component symlink.
	if err := os.Symlink(filepath.Join(root, "mod"), filepath.Join(root, "symmod")); err != nil {
		t.Fatal(err)
	}
	if err := CheckExtensionMarker(root, "symmod", TypeClient); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Errorf("component symlink error = %v", err)
	}
	// Root missing.
	if err := CheckExtensionMarker(filepath.Join(t.TempDir(), "nope"), "mod", TypeClient); err == nil {
		t.Error("missing root expected error")
	}
	// Unsupported type.
	if err := CheckExtensionMarker(root, "mod", ManifestType("other")); err == nil {
		t.Error("unsupported type expected error")
	}
	// Permission error while reading entry.
	if err := os.MkdirAll(filepath.Join(root, "unreadable"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "unreadable", "index.js"), []byte("// OWO\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	if err := CheckExtensionMarker(root, "unreadable", TypeClient); err == nil {
		t.Error("unreadable entry expected error")
	}
	_ = os.Chmod(filepath.Join(root, "unreadable", "index.js"), 0o644)
	// Lstat permission error on a component.
	if err := os.MkdirAll(filepath.Join(root, "locked", "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "locked"), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "locked"), 0o755) })
	if err := CheckExtensionMarker(root, "locked/inner", TypeClient); err == nil {
		t.Error("locked component expected error")
	}
	// Bad marker content.
	if err := os.WriteFile(filepath.Join(root, "mod", "index.js"), []byte("// OWOfoo"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckExtensionMarker(root, "mod", TypeClient); err == nil {
		t.Error("bad marker expected error")
	}
}
