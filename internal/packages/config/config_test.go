package config

import (
	"testing"
	"time"
)

func TestParsePort(t *testing.T) {
	port, err := ParsePort("", 3000)
	if err != nil {
		t.Fatalf("ParsePort default error: %v", err)
	}
	if port != 3000 {
		t.Errorf("default port = %d, want 3000", port)
	}

	port, err = ParsePort("8080", 3000)
	if err != nil {
		t.Fatalf("ParsePort valid error: %v", err)
	}
	if port != 8080 {
		t.Errorf("port = %d, want 8080", port)
	}

	for _, raw := range []string{"bad", "0", "-1", "65536"} {
		if _, err := ParsePort(raw, 3000); err == nil {
			t.Errorf("ParsePort(%q) expected error", raw)
		}
	}
}

func TestParsePositiveInt(t *testing.T) {
	value, err := ParsePositiveInt("LIMIT", "", 42)
	if err != nil {
		t.Fatalf("ParsePositiveInt default error: %v", err)
	}
	if value != 42 {
		t.Errorf("default value = %d, want 42", value)
	}

	value, err = ParsePositiveInt("LIMIT", "7", 42)
	if err != nil {
		t.Fatalf("ParsePositiveInt valid error: %v", err)
	}
	if value != 7 {
		t.Errorf("value = %d, want 7", value)
	}

	for _, raw := range []string{"bad", "0", "-1"} {
		if _, err := ParsePositiveInt("LIMIT", raw, 42); err == nil {
			t.Errorf("ParsePositiveInt(%q) expected error", raw)
		}
	}
}

func TestParsePositiveDuration(t *testing.T) {
	value, err := ParsePositiveDuration("INTERVAL", "", time.Minute)
	if err != nil {
		t.Fatalf("ParsePositiveDuration default error: %v", err)
	}
	if value != time.Minute {
		t.Errorf("default value = %v, want 1m", value)
	}

	value, err = ParsePositiveDuration("INTERVAL", "90s", time.Minute)
	if err != nil {
		t.Fatalf("ParsePositiveDuration valid error: %v", err)
	}
	if value != 90*time.Second {
		t.Errorf("value = %v, want 90s", value)
	}

	for _, raw := range []string{"bad", "0s", "-1s"} {
		if _, err := ParsePositiveDuration("INTERVAL", raw, time.Minute); err == nil {
			t.Errorf("ParsePositiveDuration(%q) expected error", raw)
		}
	}
}

func TestValueOrDefault(t *testing.T) {
	if got := ValueOrDefault("", "fallback"); got != "fallback" {
		t.Errorf("ValueOrDefault empty = %q, want fallback", got)
	}
	if got := ValueOrDefault("value", "fallback"); got != "value" {
		t.Errorf("ValueOrDefault value = %q, want value", got)
	}
}
