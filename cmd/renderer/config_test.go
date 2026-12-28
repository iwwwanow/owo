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

func TestLoadRendererDefaults(t *testing.T) {
	cfg, err := LoadRenderer(envMap(nil))
	if err != nil {
		t.Fatalf("LoadRenderer defaults error: %v", err)
	}
	want := RendererConfig{
		ListenAddr:       config.DefaultRendererListenAddr,
		TemplatesDir:     DefaultTemplatesDir,
		CoreAddr:         config.DefaultCoreAddr,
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
