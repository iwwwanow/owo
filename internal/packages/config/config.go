package config

import (
	"fmt"
	"strconv"
	"time"
)

const (
	DefaultCoreAddr              = "127.0.0.1:9001"
	DefaultRendererListenAddr    = "127.0.0.1:9002"
	DefaultRendererAddr          = "127.0.0.1:9002"
	DefaultModuleMaxRequestBytes = int64(1 << 20)
)

// ParsePort parses an optional TCP port, falling back to fallback when raw is
// empty. Invalid ports fail fast.
func ParsePort(raw string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}

	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid PORT %q: must be an integer between 1 and 65535", raw)
	}

	return port, nil
}

// ParsePositiveInt parses an optional positive integer, falling back to
// fallback when raw is empty. Invalid values fail fast.
func ParsePositiveInt(name, raw string, fallback int64) (int64, error) {
	if raw == "" {
		return fallback, nil
	}

	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid %s %q: must be a positive integer", name, raw)
	}

	return value, nil
}

// ParsePositiveDuration parses an optional positive duration, falling back to
// fallback when raw is empty. Invalid values fail fast.
func ParsePositiveDuration(name, raw string, fallback time.Duration) (time.Duration, error) {
	if raw == "" {
		return fallback, nil
	}

	value, err := time.ParseDuration(raw)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid %s %q: must be a positive duration", name, raw)
	}

	return value, nil
}

// ValueOrDefault returns value, or fallback when value is empty.
func ValueOrDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
