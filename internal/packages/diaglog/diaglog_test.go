package diaglog

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteAppendsAndRedacts(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, "mod/child", "module", map[string]any{
		"level":         "warn",
		"message":       "hello",
		"password":      "pw",
		"API_TOKEN":     "tok",
		"authorization": "Bearer x",
		"cookie":        "c",
		"mySecret":      "s",
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := Write(dir, "mod/child", "module", map[string]any{"message": "second"}); err != nil {
		t.Fatalf("Write second: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "mod", "child", "module.jsonl"))
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %d", len(lines))
	}
	var first map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("decode line: %v", err)
	}
	if first["level"] != "warn" || first["scope"] != "mod/child" || first["event"] != "module" || first["message"] != "hello" {
		t.Fatalf("unexpected log entry: %#v", first)
	}
	for _, key := range []string{"password", "API_TOKEN", "authorization", "cookie", "mySecret"} {
		if first[key] != "[REDACTED]" {
			t.Fatalf("key %s not redacted: %#v", key, first[key])
		}
	}
	if ts, ok := first["time"].(string); !ok || ts == "" {
		t.Fatalf("missing time: %#v", first["time"])
	}
	var second map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatalf("decode second: %v", err)
	}
	if second["level"] != "info" {
		t.Fatalf("default level = %v", second["level"])
	}
}

func TestWriteValidationAndErrors(t *testing.T) {
	dir := t.TempDir()
	if err := Write("", "scope", "module", nil); err == nil {
		t.Fatal("expected empty logs dir error")
	}
	for _, scope := range []string{"", "/abs", "trail/", "a\\b", "a\x00b", ".", "..", "a//b", "a/../b"} {
		if err := Write(dir, scope, "module", nil); err == nil {
			t.Fatalf("expected invalid scope error for %q", scope)
		}
	}
	for _, event := range []string{"", "bad/event", "..", "-bad"} {
		if err := Write(dir, "scope", event, nil); err == nil {
			t.Fatalf("expected invalid event error for %q", event)
		}
	}
	if err := Write(dir, "scope", "module", map[string]any{"bad": make(chan int)}); err == nil {
		t.Fatal("expected encode error")
	}
	notDir := filepath.Join(dir, "file")
	if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Write(notDir, "scope", "module", nil); err == nil {
		t.Fatal("expected mkdir error")
	}
	if err := os.MkdirAll(filepath.Join(dir, "open", "module.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, "open", "module", nil); err == nil {
		t.Fatal("expected open error")
	}
	origWrite := writeFn
	writeFn = func(*os.File, []byte) (int, error) { return 0, errors.New("disk full") }
	defer func() { writeFn = origWrite }()
	if err := Write(dir, "writefail", "module", nil); err == nil {
		t.Fatal("expected write error")
	}
}
