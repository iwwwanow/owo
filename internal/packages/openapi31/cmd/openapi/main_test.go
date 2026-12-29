package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRun(t *testing.T) {
	oldOutputs := outputs
	oldExit := exitFunc
	defer func() { outputs = oldOutputs; exitFunc = oldExit }()
	dir := t.TempDir()
	outputs = []string{filepath.Join(dir, "a", "openapi.json"), filepath.Join(dir, "b.json")}
	if err := run(); err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, p := range outputs {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("output missing %s: %v", p, err)
		}
	}
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	outputs = []string{filepath.Join(blocker, "x.json")}
	if err := run(); err == nil {
		t.Fatal("expected mkdir error")
	}
	outputs = []string{dir}
	if err := run(); err == nil {
		t.Fatal("expected write error")
	}
	exitCode := 0
	exitFunc = func(code int) { exitCode = code }
	outputs = []string{dir}
	main()
	if exitCode != 1 {
		t.Fatalf("exit code = %d", exitCode)
	}
	exitFunc = func(int) {}
	outputs = []string{filepath.Join(dir, "ok.json")}
	main()
	oldGen := generateFn
	generateFn = func() ([]byte, error) { return nil, errors.New("gen block") }
	defer func() { generateFn = oldGen }()
	if err := run(); err == nil {
		t.Fatal("expected generate error")
	}
}
