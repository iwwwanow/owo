package main

import (
	"reflect"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
)

func envMap(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestLoadGatewayDefaults(t *testing.T) {
	cfg, err := LoadGateway(envMap(nil))
	if err != nil {
		t.Fatalf("LoadGateway defaults error: %v", err)
	}
	want := GatewayConfig{
		Port:                  DefaultPort,
		StaticDir:             DefaultStaticDir,
		CoreAddr:              config.DefaultCoreAddr,
		RendererAddr:          config.DefaultRendererAddr,
		ModuleMaxRequestBytes: DefaultModuleMaxRequestBytes,
		DisabledFeatures:      map[string]bool{},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("LoadGateway defaults = %+v, want %+v", cfg, want)
	}
}

func TestLoadGatewayOverrides(t *testing.T) {
	cfg, err := LoadGateway(envMap(map[string]string{
		"PORT":                     "8080",
		"STATIC_DIR":               "/srv/static",
		"PUBLIC_URL":               "https://iwwwanow.ru",
		"ADMIN_TOKEN":              "secret-token",
		"CORE_ADDR":                "127.0.0.1:9101",
		"RENDERER_ADDR":            "127.0.0.1:9102",
		"MODULE_MAX_REQUEST_BYTES": "2048",
		"OWO_DISABLED_FEATURES":    "gateway.assets,core.pages",
	}))
	if err != nil {
		t.Fatalf("LoadGateway overrides error: %v", err)
	}
	want := GatewayConfig{
		Port:                  8080,
		StaticDir:             "/srv/static",
		PublicURL:             "https://iwwwanow.ru",
		AdminToken:            "secret-token",
		CoreAddr:              "127.0.0.1:9101",
		RendererAddr:          "127.0.0.1:9102",
		ModuleMaxRequestBytes: 2048,
		DisabledFeatures:      map[string]bool{domain.FeatureGatewayAssets: true},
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
	if _, err := LoadGateway(envMap(map[string]string{"MODULE_MAX_REQUEST_BYTES": "0"})); err == nil {
		t.Fatal("LoadGateway invalid MODULE_MAX_REQUEST_BYTES expected error")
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
