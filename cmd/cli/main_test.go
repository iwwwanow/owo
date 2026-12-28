package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantOutput string
	}{
		{"no args", nil, 0, "Usage: owo <command>"},
		{"help", []string{"help"}, 0, "Usage: owo <command>"},
		{"short help", []string{"-h"}, 0, "Usage: owo <command>"},
		{"long help", []string{"--help"}, 0, "Usage: owo <command>"},
		{"version", []string{"version"}, 0, version},
		{"short version", []string{"-v"}, 0, version},
		{"long version", []string{"--version"}, 0, version},
		{"unknown", []string{"init"}, 2, "unknown command: init"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			code := run(tc.args, &buf)
			if code != tc.wantCode {
				t.Fatalf("code = %d, want %d", code, tc.wantCode)
			}
			if !strings.Contains(buf.String(), tc.wantOutput) {
				t.Errorf("output = %q, want contains %q", buf.String(), tc.wantOutput)
			}
		})
	}
}

func TestMain(t *testing.T) {
	oldArgs := args
	oldStdout := stdout
	oldExit := exitFunc
	t.Cleanup(func() {
		args = oldArgs
		stdout = oldStdout
		exitFunc = oldExit
	})
	var buf bytes.Buffer
	stdout = &buf
	args = []string{"owo", "version"}
	got := -1
	exitFunc = func(code int) { got = code }
	main()
	if got != 0 {
		t.Fatalf("exit code = %d, want 0", got)
	}
	if strings.TrimSpace(buf.String()) != version {
		t.Errorf("output = %q", buf.String())
	}
}
