package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/iwwwanow/owo/internal/packages/openapi31"
)

var (
	outputs    = []string{"docs/public/openapi.json", "internal/packages/openapi31/gateway.json"}
	exitFunc   = os.Exit
	generateFn = openapi31.Generate
)

func run() error {
	data, err := generateFn()
	if err != nil {
		return err
	}
	for _, out := range outputs {
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(out, append(append([]byte(nil), data...), '\n'), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		exitFunc(1)
	}
}
