package config

import (
	"testing"
	"time"
)

func envMap(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(envMap(nil))
	if err != nil {
		t.Fatalf("Load defaults error: %v", err)
	}

	want := Config{
		Port:                 DefaultPort,
		PublicDir:            DefaultPublicDir,
		StaticDir:            DefaultStaticDir,
		CacheDir:             DefaultCacheDir,
		TemplatesDir:         DefaultTemplatesDir,
		AdminToken:           "",
		BackupMaxBytes:       DefaultBackupMaxBytes,
		BackupMaxFiles:       DefaultBackupMaxFiles,
		CacheCleanupInterval: DefaultCacheCleanupInterval,
	}
	if cfg != want {
		t.Errorf("Load defaults = %+v, want %+v", cfg, want)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load(envMap(map[string]string{
		"PORT":                   "8080",
		"PUBLIC_DIR":             "/srv/uploads",
		"STATIC_DIR":             "/srv/static",
		"CACHE_DIR":              "/srv/cache",
		"TEMPLATES_DIR":          "web/templates",
		"PUBLIC_URL":             "https://iwwwanow.ru",
		"ADMIN_TOKEN":            "secret-token",
		"BACKUP_MAX_BYTES":       "1048576",
		"BACKUP_MAX_FILES":       "42",
		"CACHE_CLEANUP_INTERVAL": "30m",
	}))
	if err != nil {
		t.Fatalf("Load overrides error: %v", err)
	}

	want := Config{
		Port:                 8080,
		PublicDir:            "/srv/uploads",
		StaticDir:            "/srv/static",
		CacheDir:             "/srv/cache",
		TemplatesDir:         "web/templates",
		PublicURL:            "https://iwwwanow.ru",
		AdminToken:           "secret-token",
		BackupMaxBytes:       1048576,
		BackupMaxFiles:       42,
		CacheCleanupInterval: 30 * time.Minute,
	}
	if cfg != want {
		t.Errorf("Load overrides = %+v, want %+v", cfg, want)
	}
}

func TestLoadPortValidation(t *testing.T) {
	for _, raw := range []string{"not-a-port", "0", "-1", "65536"} {
		t.Run(raw, func(t *testing.T) {
			if _, err := Load(envMap(map[string]string{"PORT": raw})); err == nil {
				t.Fatalf("Load(PORT=%q) expected error", raw)
			}
		})
	}
}

func TestLoadBackupLimitsValidation(t *testing.T) {
	for _, key := range []string{"BACKUP_MAX_BYTES", "BACKUP_MAX_FILES"} {
		for _, raw := range []string{"not-a-number", "0", "-1", "1.5"} {
			t.Run(key+"/"+raw, func(t *testing.T) {
				if _, err := Load(envMap(map[string]string{key: raw})); err == nil {
					t.Fatalf("Load(%s=%q) expected error", key, raw)
				}
			})
		}
	}
}

func TestLoadCacheCleanupIntervalValidation(t *testing.T) {
	for _, raw := range []string{"abc", "0s", "-1h", "5d", "120"} {
		t.Run(raw, func(t *testing.T) {
			if _, err := Load(envMap(map[string]string{"CACHE_CLEANUP_INTERVAL": raw})); err == nil {
				t.Fatalf("Load(CACHE_CLEANUP_INTERVAL=%q) expected error", raw)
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
			cfg, err := Load(envMap(map[string]string{"CACHE_CLEANUP_INTERVAL": tc.raw}))
			if err != nil {
				t.Fatalf("Load error: %v", err)
			}
			if cfg.CacheCleanupInterval != tc.want {
				t.Errorf("CacheCleanupInterval = %v, want %v", cfg.CacheCleanupInterval, tc.want)
			}
		})
	}
}

func TestLoadPublicURLFallback(t *testing.T) {
	cfg, err := Load(envMap(map[string]string{"SITE_URL": "https://site.example"}))
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if cfg.PublicURL != "https://site.example" {
		t.Errorf("PublicURL = %q, want SITE_URL fallback", cfg.PublicURL)
	}
	cfg, err = Load(envMap(map[string]string{
		"PUBLIC_URL": "https://public.example",
		"SITE_URL":   "https://site.example",
	}))
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if cfg.PublicURL != "https://public.example" {
		t.Errorf("PublicURL = %q, want PUBLIC_URL priority", cfg.PublicURL)
	}
}

func TestLoadPublicURLValidation(t *testing.T) {
	for _, key := range []string{"PUBLIC_URL", "SITE_URL"} {
		for _, raw := range []string{"iwwwanow.ru", "ftp://example.org", "://bad"} {
			if _, err := Load(envMap(map[string]string{key: raw})); err == nil {
				t.Fatalf("Load(%s=%q) expected validation error", key, raw)
			}
		}
	}
	cfg, err := Load(envMap(map[string]string{"PUBLIC_URL": "http://localhost:3000"}))
	if err != nil {
		t.Fatalf("Load(http PUBLIC_URL) error: %v", err)
	}
	if cfg.PublicURL != "http://localhost:3000" {
		t.Errorf("PublicURL = %q", cfg.PublicURL)
	}
}
