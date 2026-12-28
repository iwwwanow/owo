package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
)

func envMap(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestLoadWorkerDefaults(t *testing.T) {
	cfg, err := LoadWorker(envMap(nil))
	if err != nil {
		t.Fatalf("LoadWorker defaults error: %v", err)
	}
	want := WorkerConfig{
		CoreAddr:             config.DefaultCoreAddr,
		CacheCleanupInterval: DefaultCacheCleanupInterval,
		DisabledFeatures:     map[string]bool{},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("LoadWorker defaults = %+v, want %+v", cfg, want)
	}
}

func TestLoadWorkerOverrides(t *testing.T) {
	cfg, err := LoadWorker(envMap(map[string]string{
		"CORE_ADDR":              "127.0.0.1:9101",
		"CACHE_CLEANUP_INTERVAL": "30m",
		"OWO_DISABLED_FEATURES":  "worker.cache-cleanup",
	}))
	if err != nil {
		t.Fatalf("LoadWorker overrides error: %v", err)
	}
	want := WorkerConfig{
		CoreAddr:             "127.0.0.1:9101",
		CacheCleanupInterval: 30 * time.Minute,
		DisabledFeatures:     map[string]bool{domain.FeatureWorkerCacheCleanup: true},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("LoadWorker overrides = %+v, want %+v", cfg, want)
	}
}

func TestLoadWorkerValidation(t *testing.T) {
	for _, raw := range []string{"abc", "0s", "-1h", "5d", "120"} {
		t.Run(raw, func(t *testing.T) {
			if _, err := LoadWorker(envMap(map[string]string{"CACHE_CLEANUP_INTERVAL": raw})); err == nil {
				t.Fatalf("LoadWorker(CACHE_CLEANUP_INTERVAL=%q) expected error", raw)
			}
		})
	}
	for _, tc := range []struct {
		raw  string
		want time.Duration
	}{
		{"", DefaultCacheCleanupInterval},
		{"48h", 48 * time.Hour},
		{"90s", 90 * time.Second},
	} {
		t.Run("valid/"+tc.raw, func(t *testing.T) {
			cfg, err := LoadWorker(envMap(map[string]string{"CACHE_CLEANUP_INTERVAL": tc.raw}))
			if err != nil {
				t.Fatalf("LoadWorker error: %v", err)
			}
			if cfg.CacheCleanupInterval != tc.want {
				t.Errorf("CacheCleanupInterval = %v, want %v", cfg.CacheCleanupInterval, tc.want)
			}
		})
	}
	if _, err := LoadWorker(envMap(map[string]string{"OWO_DISABLED_FEATURES": "worker.missing"})); err == nil {
		t.Fatal("LoadWorker unknown feature expected error")
	}
	if _, err := LoadWorker(envMap(map[string]string{"PORT": "bad", "BACKUP_MAX_BYTES": "bad"})); err != nil {
		t.Fatalf("LoadWorker read unrelated env: %v", err)
	}
}
