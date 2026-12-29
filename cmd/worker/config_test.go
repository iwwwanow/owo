package main

import (
	"path/filepath"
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

func TestLoadWorkerDefaults(t *testing.T) {
	cfg, err := LoadWorker(envMap(nil))
	if err != nil {
		t.Fatalf("LoadWorker defaults error: %v", err)
	}
	want := WorkerConfig{
		CoreAddr:             config.DefaultCoreAddr,
		CacheCleanupInterval: DefaultCacheCleanupInterval,
		PublicDir:            layout.FromEnv(envMap(nil)).Uploads,
		PrivateDir:           layout.FromEnv(envMap(nil)).Private,
		KeysDir:              layout.FromEnv(envMap(nil)).Keys,
		WorkerDBPath:         filepath.Join(layout.FromEnv(envMap(nil)).Data, "worker.db"),
		ScanInterval:         DefaultScanInterval,
		PrivateScanInterval:  DefaultPrivateScanInterval,
		GitPullTimeout:       DefaultGitPullTimeout,
		GitWatchDebounce:     DefaultGitWatchDebounce,
		WorkerPollInterval:   DefaultWorkerPollInterval,
		GitBackoffMin:        DefaultGitBackoffMin,
		GitBackoffMax:        DefaultGitBackoffMax,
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
		"PUBLIC_DIR":             "/srv/uploads",
		"PRIVATE_DIR":            "/srv/private",
		"KEYS_DIR":               "/srv/keys",
		"WORKER_DB_PATH":         "/srv/data/worker.db",
		"SCAN_INTERVAL":          "10m",
		"PRIVATE_SCAN_INTERVAL":  "1m",
		"GIT_PULL_TIMEOUT":       "30s",
		"GIT_WATCH_DEBOUNCE":     "2s",
		"WORKER_POLL_INTERVAL":   "5s",
		"GIT_PULL_BACKOFF_MIN":   "1m",
		"GIT_PULL_BACKOFF_MAX":   "20m",
		"OWO_DISABLED_FEATURES":  "worker.cache-cleanup,worker.git",
	}))
	if err != nil {
		t.Fatalf("LoadWorker overrides error: %v", err)
	}
	want := WorkerConfig{
		CoreAddr:             "127.0.0.1:9101",
		CacheCleanupInterval: 30 * time.Minute,
		PublicDir:            "/srv/uploads",
		PrivateDir:           "/srv/private",
		KeysDir:              "/srv/keys",
		WorkerDBPath:         "/srv/data/worker.db",
		ScanInterval:         10 * time.Minute,
		PrivateScanInterval:  time.Minute,
		GitPullTimeout:       30 * time.Second,
		GitWatchDebounce:     2 * time.Second,
		WorkerPollInterval:   5 * time.Second,
		GitBackoffMin:        time.Minute,
		GitBackoffMax:        20 * time.Minute,
		DisabledFeatures:     map[string]bool{domain.FeatureWorkerCacheCleanup: true, domain.FeatureWorkerGit: true},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("LoadWorker overrides = %+v, want %+v", cfg, want)
	}
}

func TestLoadWorkerRootLayout(t *testing.T) {
	cfg, err := LoadWorker(envMap(map[string]string{"OWO_ROOT": "/srv/owo"}))
	if err != nil {
		t.Fatalf("LoadWorker root error: %v", err)
	}
	if cfg.PublicDir != "/srv/owo/uploads" || cfg.PrivateDir != "/srv/owo/private" ||
		cfg.KeysDir != "/srv/owo/keys" || cfg.WorkerDBPath != "/srv/owo/data/worker.db" {
		t.Errorf("worker layout paths = %q, %q, %q, %q", cfg.PublicDir, cfg.PrivateDir, cfg.KeysDir, cfg.WorkerDBPath)
	}
	cfg, err = LoadWorker(envMap(map[string]string{
		"OWO_ROOT": "/srv/owo", "PUBLIC_DIR": "/custom/uploads", "PRIVATE_DIR": "/custom/private",
		"KEYS_DIR": "/custom/keys", "WORKER_DB_PATH": "/custom/db.sqlite",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicDir != "/custom/uploads" || cfg.PrivateDir != "/custom/private" ||
		cfg.KeysDir != "/custom/keys" || cfg.WorkerDBPath != "/custom/db.sqlite" {
		t.Errorf("worker overrides = %q, %q, %q, %q", cfg.PublicDir, cfg.PrivateDir, cfg.KeysDir, cfg.WorkerDBPath)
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
	for _, key := range []string{"SCAN_INTERVAL", "PRIVATE_SCAN_INTERVAL", "GIT_PULL_TIMEOUT", "GIT_WATCH_DEBOUNCE", "WORKER_POLL_INTERVAL", "GIT_PULL_BACKOFF_MIN", "GIT_PULL_BACKOFF_MAX"} {
		t.Run("invalid/"+key, func(t *testing.T) {
			if _, err := LoadWorker(envMap(map[string]string{key: "0s"})); err == nil {
				t.Fatalf("LoadWorker(%s=0s) expected error", key)
			}
		})
	}
	if _, err := LoadWorker(envMap(map[string]string{"GIT_PULL_BACKOFF_MIN": "10m", "GIT_PULL_BACKOFF_MAX": "5m"})); err == nil {
		t.Fatal("LoadWorker(backoff order) expected error")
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
