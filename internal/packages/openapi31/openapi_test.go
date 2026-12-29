package openapi31

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGenerateAndErrors(t *testing.T) {
	data, err := Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(string(data), `"openapi": "3.1.0"`) {
		t.Fatalf("unexpected spec: %s", data)
	}
	if len(GatewayJSON()) == 0 {
		t.Fatal("GatewayJSON empty")
	}
	orig := gatewaySpecJSON
	defer func() { gatewaySpecJSON = orig }()
	gatewaySpecJSON = `{bad`
	if _, err := Generate(); err == nil {
		t.Fatal("expected parse error")
	}
	gatewaySpecJSON = `{"openapi":"3.0.0","paths":{},"components":{}}`
	if _, err := Generate(); err == nil {
		t.Fatal("expected version error")
	}
	gatewaySpecJSON = `{"openapi":"3.1.0","components":{}}`
	if _, err := Generate(); err == nil {
		t.Fatal("expected paths error")
	}
	gatewaySpecJSON = `{"openapi":"3.1.0","paths":{}}`
	if _, err := Generate(); err == nil {
		t.Fatal("expected components error")
	}
	gatewaySpecJSON = `{bad`
	if _, err := MergeModulePaths(nil); err == nil {
		t.Fatal("expected MergeModulePaths generate error")
	}
}

func TestMergeSpec(t *testing.T) {
	if _, err := MergeModulePaths([]byte(`{"paths":{"/x":{}}}`)); err != nil {
		t.Fatalf("MergeModulePaths: %v", err)
	}
	if _, err := MergeSpec([]byte(`{bad`), []byte(`{"paths":{}}`)); err == nil {
		t.Fatal("expected invalid base error")
	}
	if _, err := MergeSpec([]byte(`{"openapi":"3.1.0"}`), []byte(`{"paths":{"/x":{}}}`)); err != nil {
		t.Fatalf("MergeSpec without paths: %v", err)
	}
	if merged, err := MergeSpec([]byte(`{"openapi":"3.1.0","paths":{}}`), nil); err != nil || string(merged) != `{"openapi":"3.1.0","paths":{}}` {
		t.Fatalf("empty fragment = %q, %v", merged, err)
	}
	if _, err := MergeSpec([]byte(`{"openapi":"3.1.0","paths":{}}`), []byte(`{bad`)); err == nil {
		t.Fatal("expected invalid fragment error")
	}
	if _, err := MergeSpec([]byte(`{"openapi":"3.1.0","paths":{"/x":{}}}`), []byte(`{"paths":{"/x":{}}}`)); err == nil {
		t.Fatal("expected duplicate error")
	}
	merged, err := MergeSpec([]byte(`{"openapi":"3.1.0","paths":{}}`), []byte(`{"paths":{"/y":{}}}`))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(merged, &doc); err != nil {
		t.Fatal(err)
	}
}
