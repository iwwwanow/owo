// Package diaglog writes per-scope JSONL diagnostic logs.
package diaglog

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	mu          sync.Mutex
	now         = func() time.Time { return time.Now().UTC() }
	eventRegexp = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	writeFn     = func(f *os.File, b []byte) (int, error) { return f.Write(b) }
)

const (
	dirPerm  = 0o755
	filePerm = 0o644
)

// Write appends one JSON object line to logsDir/<scope>/<event>.jsonl.
func Write(logsDir, scope, event string, fields map[string]any) error {
	if logsDir == "" {
		return errors.New("diaglog: empty logs directory")
	}
	if err := validateScope(scope); err != nil {
		return err
	}
	if !eventRegexp.MatchString(event) {
		return fmt.Errorf("diaglog: invalid event %q", event)
	}
	entry := make(map[string]any, len(fields)+4)
	for k, v := range fields {
		if isSensitiveKey(k) {
			entry[k] = "[REDACTED]"
			continue
		}
		entry[k] = v
	}
	level := "info"
	if v, ok := entry["level"].(string); ok && v != "" {
		level = v
	}
	entry["level"] = level
	entry["time"] = now().Format(time.RFC3339Nano)
	entry["scope"] = scope
	entry["event"] = event
	line, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("diaglog: encode: %w", err)
	}
	line = append(line, '\n')

	dir := filepath.Join(logsDir, filepath.FromSlash(scope))
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return fmt.Errorf("diaglog: create directory: %w", err)
	}
	path := filepath.Join(dir, event+".jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, filePerm)
	if err != nil {
		return fmt.Errorf("diaglog: open: %w", err)
	}
	defer f.Close()
	if _, err := writeFn(f, line); err != nil {
		return fmt.Errorf("diaglog: write: %w", err)
	}
	return nil
}

func validateScope(scope string) error {
	if scope == "" || strings.HasPrefix(scope, "/") || strings.HasSuffix(scope, "/") ||
		strings.Contains(scope, "\\") || strings.ContainsRune(scope, 0) {
		return fmt.Errorf("diaglog: invalid scope %q", scope)
	}
	for _, segment := range strings.Split(scope, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return fmt.Errorf("diaglog: invalid scope %q", scope)
		}
	}
	return nil
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, part := range []string{"secret", "password", "token", "authorization", "cookie"} {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}
