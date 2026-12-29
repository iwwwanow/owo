package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/layout"
)

func envMap(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestLoadCoreDefaults(t *testing.T) {
	cfg, err := LoadCore(envMap(nil))
	if err != nil {
		t.Fatalf("LoadCore defaults error: %v", err)
	}
	want := CoreConfig{
		ListenAddr:       config.DefaultCoreAddr,
		Layout:           layout.FromEnv(envMap(nil)),
		BackupMaxBytes:   DefaultBackupMaxBytes,
		BackupMaxFiles:   DefaultBackupMaxFiles,
		FeatureLeaseTTL:  config.DefaultFeatureLeaseTTL,
		GitPullTTL:       DefaultGitPullTTL,
		GitBackoffMin:    DefaultGitBackoffMin,
		GitBackoffMax:    DefaultGitBackoffMax,
		DisabledFeatures: map[string]bool{},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("LoadCore defaults = %+v, want %+v", cfg, want)
	}
}

func TestLoadCoreOverrides(t *testing.T) {
	cfg, err := LoadCore(envMap(map[string]string{
		"CORE_LISTEN_ADDR":      "0.0.0.0:9101",
		"PUBLIC_DIR":            "/srv/uploads",
		"CACHE_DIR":             "/srv/cache",
		"BACKUP_MAX_BYTES":      "1048576",
		"BACKUP_MAX_FILES":      "42",
		"FEATURE_LEASE_TTL":     "45s",
		"GIT_PULL_TTL":          "2m",
		"GIT_PULL_BACKOFF_MIN":  "1m",
		"GIT_PULL_BACKOFF_MAX":  "30m",
		"OWO_DISABLED_FEATURES": "core.cache,gateway.pages",
	}))
	if err != nil {
		t.Fatalf("LoadCore overrides error: %v", err)
	}
	want := CoreConfig{
		ListenAddr:       "0.0.0.0:9101",
		Layout:           layout.FromEnv(envMap(map[string]string{"PUBLIC_DIR": "/srv/uploads", "CACHE_DIR": "/srv/cache"})),
		BackupMaxBytes:   1048576,
		BackupMaxFiles:   42,
		FeatureLeaseTTL:  45 * time.Second,
		GitPullTTL:       2 * time.Minute,
		GitBackoffMin:    time.Minute,
		GitBackoffMax:    30 * time.Minute,
		DisabledFeatures: map[string]bool{domain.FeatureCoreCache: true},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("LoadCore overrides = %+v, want %+v", cfg, want)
	}
}

func TestLoadCoreValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{"backup bytes", map[string]string{"BACKUP_MAX_BYTES": "bad"}},
		{"backup files", map[string]string{"BACKUP_MAX_FILES": "0"}},
		{"lease ttl", map[string]string{"FEATURE_LEASE_TTL": "bad"}},
		{"git pull ttl", map[string]string{"GIT_PULL_TTL": "bad"}},
		{"git backoff min", map[string]string{"GIT_PULL_BACKOFF_MIN": "0s"}},
		{"git backoff max", map[string]string{"GIT_PULL_BACKOFF_MAX": "bad"}},
		{"git backoff order", map[string]string{"GIT_PULL_BACKOFF_MIN": "10m", "GIT_PULL_BACKOFF_MAX": "5m"}},
		{"disabled features", map[string]string{"OWO_DISABLED_FEATURES": "core.missing"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := LoadCore(envMap(tc.env)); err == nil {
				t.Fatalf("LoadCore(%v) expected error", tc.env)
			}
		})
	}
}

func TestLoadCoreRootLayout(t *testing.T) {
	cfg, err := LoadCore(envMap(map[string]string{"OWO_ROOT": "/srv/owo"}))
	if err != nil {
		t.Fatalf("LoadCore root error: %v", err)
	}
	if cfg.Layout.Uploads != "/srv/owo/uploads" || cfg.Layout.Cache != "/srv/owo/cache" ||
		cfg.Layout.Data != "/srv/owo/data" || cfg.Layout.Keys != "/srv/owo/keys" ||
		cfg.Layout.Extensions != "/srv/owo/extensions" || cfg.Layout.Logs != "/srv/owo/logs" ||
		cfg.Layout.Private != "/srv/owo/private" {
		t.Errorf("layout = %+v", cfg.Layout)
	}
}

func TestLoadCoreIgnoresOtherServiceEnv(t *testing.T) {
	if _, err := LoadCore(envMap(map[string]string{
		"PORT":                   "bad",
		"PUBLIC_URL":             "bad",
		"CACHE_CLEANUP_INTERVAL": "bad",
		"RENDERER_LISTEN_ADDR":   "bad",
	})); err != nil {
		t.Fatalf("LoadCore read unrelated env: %v", err)
	}
}
