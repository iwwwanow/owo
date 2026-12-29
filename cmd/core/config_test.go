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

		EventMaxAttempts:       DefaultEventMaxAttempts,
		EventPollInterval:      DefaultEventPollInterval,
		ModuleRequestTimeout:   DefaultModuleRequestTimeout,
		ModuleMaxInstructions:  DefaultModuleMaxInstructions,
		ModuleMaxRequestBytes:  DefaultModuleMaxRequestBytes,
		ModuleMaxResponseBytes: DefaultModuleMaxResponseBytes,
		ModuleMaxDataBytes:     DefaultModuleMaxDataBytes,
		ModuleHTTPTimeout:      DefaultModuleHTTPTimeout,
		ModuleHTTPMaxBytes:     DefaultModuleHTTPMaxBytes,

		CatalogArchiveMaxBytes:   config.DefaultCatalogArchiveMaxBytes,
		CatalogExtractedMaxBytes: config.DefaultCatalogExtractedMaxBytes,
		CatalogMaxFiles:          config.DefaultCatalogMaxFiles,
		CatalogHTTPTimeout:       config.DefaultCatalogHTTPTimeout,
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("LoadCore defaults = %+v, want %+v", cfg, want)
	}
}

func TestLoadCoreOverrides(t *testing.T) {
	cfg, err := LoadCore(envMap(map[string]string{
		"CORE_LISTEN_ADDR":            "0.0.0.0:9101",
		"PUBLIC_DIR":                  "/srv/uploads",
		"CACHE_DIR":                   "/srv/cache",
		"BACKUP_MAX_BYTES":            "1048576",
		"BACKUP_MAX_FILES":            "42",
		"FEATURE_LEASE_TTL":           "45s",
		"GIT_PULL_TTL":                "2m",
		"GIT_PULL_BACKOFF_MIN":        "1m",
		"GIT_PULL_BACKOFF_MAX":        "30m",
		"OWO_DISABLED_FEATURES":       "core.cache,gateway.pages",
		"EVENT_MAX_ATTEMPTS":          "7",
		"EVENT_POLL_INTERVAL":         "2s",
		"MODULE_REQUEST_TIMEOUT":      "7s",
		"MODULE_MAX_INSTRUCTIONS":     "100",
		"MODULE_MAX_REQUEST_BYTES":    "200",
		"MODULE_MAX_RESPONSE_BYTES":   "300",
		"MODULE_MAX_DATA_BYTES":       "400",
		"MODULE_HTTP_TIMEOUT":         "8s",
		"MODULE_HTTP_MAX_BYTES":       "500",
		"OWO_COMMUNITY_CATALOG_URL":   "https://github.com/iwwwanow/community-scripts/",
		"CATALOG_ARCHIVE_MAX_BYTES":   "1234",
		"CATALOG_EXTRACTED_MAX_BYTES": "5678",
		"CATALOG_MAX_FILES":           "9",
		"CATALOG_HTTP_TIMEOUT":        "15s",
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

		EventMaxAttempts:       7,
		EventPollInterval:      2 * time.Second,
		ModuleRequestTimeout:   7 * time.Second,
		ModuleMaxInstructions:  100,
		ModuleMaxRequestBytes:  200,
		ModuleMaxResponseBytes: 300,
		ModuleMaxDataBytes:     400,
		ModuleHTTPTimeout:      8 * time.Second,
		ModuleHTTPMaxBytes:     500,

		CommunityCatalogURL:      "https://github.com/iwwwanow/community-scripts",
		CatalogArchiveMaxBytes:   1234,
		CatalogExtractedMaxBytes: 5678,
		CatalogMaxFiles:          9,
		CatalogHTTPTimeout:       15 * time.Second,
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
		{"event attempts", map[string]string{"EVENT_MAX_ATTEMPTS": "0"}},
		{"event poll", map[string]string{"EVENT_POLL_INTERVAL": "bad"}},
		{"module request timeout", map[string]string{"MODULE_REQUEST_TIMEOUT": "0s"}},
		{"module instructions", map[string]string{"MODULE_MAX_INSTRUCTIONS": "bad"}},
		{"module request bytes", map[string]string{"MODULE_MAX_REQUEST_BYTES": "0"}},
		{"module response bytes", map[string]string{"MODULE_MAX_RESPONSE_BYTES": "bad"}},
		{"module data bytes", map[string]string{"MODULE_MAX_DATA_BYTES": "0"}},
		{"module http timeout", map[string]string{"MODULE_HTTP_TIMEOUT": "bad"}},
		{"module http bytes", map[string]string{"MODULE_HTTP_MAX_BYTES": "0"}},
		{"community url", map[string]string{"OWO_COMMUNITY_CATALOG_URL": "http://example.com/a/b"}},
		{"catalog archive bytes", map[string]string{"CATALOG_ARCHIVE_MAX_BYTES": "bad"}},
		{"catalog extracted bytes", map[string]string{"CATALOG_EXTRACTED_MAX_BYTES": "0"}},
		{"catalog max files", map[string]string{"CATALOG_MAX_FILES": "bad"}},
		{"catalog timeout", map[string]string{"CATALOG_HTTP_TIMEOUT": "bad"}},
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
