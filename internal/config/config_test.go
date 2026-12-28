package config

import (
	"reflect"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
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
		ListenAddr:       DefaultCoreAddr,
		PublicDir:        DefaultPublicDir,
		CacheDir:         DefaultCacheDir,
		BackupMaxBytes:   DefaultBackupMaxBytes,
		BackupMaxFiles:   DefaultBackupMaxFiles,
		FeatureLeaseTTL:  DefaultFeatureLeaseTTL,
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
		"OWO_DISABLED_FEATURES": "core.cache,gateway.pages",
	}))
	if err != nil {
		t.Fatalf("LoadCore overrides error: %v", err)
	}
	want := CoreConfig{
		ListenAddr:       "0.0.0.0:9101",
		PublicDir:        "/srv/uploads",
		CacheDir:         "/srv/cache",
		BackupMaxBytes:   1048576,
		BackupMaxFiles:   42,
		FeatureLeaseTTL:  45 * time.Second,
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
		{"disabled features", map[string]string{"OWO_DISABLED_FEATURES": "core.missing"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := LoadCore(envMap(tc.env)); err == nil {
				t.Fatalf("LoadCore(%v) expected error", tc.env)
			}
		})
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

func TestLoadGatewayDefaults(t *testing.T) {
	cfg, err := LoadGateway(envMap(nil))
	if err != nil {
		t.Fatalf("LoadGateway defaults error: %v", err)
	}
	want := GatewayConfig{
		Port:             DefaultPort,
		StaticDir:        DefaultStaticDir,
		CoreAddr:         DefaultCoreAddr,
		RendererAddr:     DefaultRendererAddr,
		DisabledFeatures: map[string]bool{},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("LoadGateway defaults = %+v, want %+v", cfg, want)
	}
}

func TestLoadGatewayOverrides(t *testing.T) {
	cfg, err := LoadGateway(envMap(map[string]string{
		"PORT":                  "8080",
		"STATIC_DIR":            "/srv/static",
		"PUBLIC_URL":            "https://iwwwanow.ru",
		"ADMIN_TOKEN":           "secret-token",
		"CORE_ADDR":             "127.0.0.1:9101",
		"RENDERER_ADDR":         "127.0.0.1:9102",
		"OWO_DISABLED_FEATURES": "gateway.assets,core.pages",
	}))
	if err != nil {
		t.Fatalf("LoadGateway overrides error: %v", err)
	}
	want := GatewayConfig{
		Port:             8080,
		StaticDir:        "/srv/static",
		PublicURL:        "https://iwwwanow.ru",
		AdminToken:       "secret-token",
		CoreAddr:         "127.0.0.1:9101",
		RendererAddr:     "127.0.0.1:9102",
		DisabledFeatures: map[string]bool{domain.FeatureGatewayAssets: true},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("LoadGateway overrides = %+v, want %+v", cfg, want)
	}
}

func TestLoadGatewayPublicURLFallback(t *testing.T) {
	cfg, err := LoadGateway(envMap(map[string]string{"SITE_URL": "https://site.example"}))
	if err != nil {
		t.Fatalf("LoadGateway error: %v", err)
	}
	if cfg.PublicURL != "https://site.example" {
		t.Errorf("PublicURL = %q, want SITE_URL fallback", cfg.PublicURL)
	}
	cfg, err = LoadGateway(envMap(map[string]string{
		"PUBLIC_URL": "https://public.example",
		"SITE_URL":   "https://site.example",
	}))
	if err != nil {
		t.Fatalf("LoadGateway error: %v", err)
	}
	if cfg.PublicURL != "https://public.example" {
		t.Errorf("PublicURL = %q, want PUBLIC_URL priority", cfg.PublicURL)
	}
}

func TestLoadGatewayValidation(t *testing.T) {
	for _, raw := range []string{"not-a-port", "0", "-1", "65536"} {
		t.Run("port/"+raw, func(t *testing.T) {
			if _, err := LoadGateway(envMap(map[string]string{"PORT": raw})); err == nil {
				t.Fatalf("LoadGateway(PORT=%q) expected error", raw)
			}
		})
	}
	for _, key := range []string{"PUBLIC_URL", "SITE_URL"} {
		for _, raw := range []string{"iwwwanow.ru", "ftp://example.org", "://bad"} {
			if _, err := LoadGateway(envMap(map[string]string{key: raw})); err == nil {
				t.Fatalf("LoadGateway(%s=%q) expected validation error", key, raw)
			}
		}
	}
	cfg, err := LoadGateway(envMap(map[string]string{"PUBLIC_URL": "http://localhost:3000"}))
	if err != nil {
		t.Fatalf("LoadGateway(http PUBLIC_URL) error: %v", err)
	}
	if cfg.PublicURL != "http://localhost:3000" {
		t.Errorf("PublicURL = %q", cfg.PublicURL)
	}
	if _, err := LoadGateway(envMap(map[string]string{"OWO_DISABLED_FEATURES": "gateway.missing"})); err == nil {
		t.Fatal("LoadGateway unknown feature expected error")
	}
}

func TestLoadGatewayIgnoresOtherServiceEnv(t *testing.T) {
	if _, err := LoadGateway(envMap(map[string]string{
		"BACKUP_MAX_BYTES":       "bad",
		"FEATURE_LEASE_TTL":      "bad",
		"CACHE_CLEANUP_INTERVAL": "bad",
		"TEMPLATES_DIR":          "",
	})); err != nil {
		t.Fatalf("LoadGateway read unrelated env: %v", err)
	}
}

func TestLoadRendererDefaults(t *testing.T) {
	cfg, err := LoadRenderer(envMap(nil))
	if err != nil {
		t.Fatalf("LoadRenderer defaults error: %v", err)
	}
	want := RendererConfig{
		ListenAddr:       DefaultRendererListenAddr,
		TemplatesDir:     DefaultTemplatesDir,
		CoreAddr:         DefaultCoreAddr,
		DisabledFeatures: map[string]bool{},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("LoadRenderer defaults = %+v, want %+v", cfg, want)
	}
}

func TestLoadRendererOverrides(t *testing.T) {
	cfg, err := LoadRenderer(envMap(map[string]string{
		"RENDERER_LISTEN_ADDR":  "0.0.0.0:9202",
		"TEMPLATES_DIR":         "web/templates",
		"CORE_ADDR":             "127.0.0.1:9101",
		"OWO_DISABLED_FEATURES": "renderer.sitemap",
	}))
	if err != nil {
		t.Fatalf("LoadRenderer overrides error: %v", err)
	}
	want := RendererConfig{
		ListenAddr:       "0.0.0.0:9202",
		TemplatesDir:     "web/templates",
		CoreAddr:         "127.0.0.1:9101",
		DisabledFeatures: map[string]bool{domain.FeatureRendererSitemap: true},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("LoadRenderer overrides = %+v, want %+v", cfg, want)
	}
}

func TestLoadRendererValidation(t *testing.T) {
	if _, err := LoadRenderer(envMap(map[string]string{"OWO_DISABLED_FEATURES": "renderer.missing"})); err == nil {
		t.Fatal("LoadRenderer unknown feature expected error")
	}
	if _, err := LoadRenderer(envMap(map[string]string{"PORT": "bad", "FEATURE_LEASE_TTL": "bad"})); err != nil {
		t.Fatalf("LoadRenderer read unrelated env: %v", err)
	}
}

func TestLoadWorkerDefaults(t *testing.T) {
	cfg, err := LoadWorker(envMap(nil))
	if err != nil {
		t.Fatalf("LoadWorker defaults error: %v", err)
	}
	want := WorkerConfig{
		CoreAddr:             DefaultCoreAddr,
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
