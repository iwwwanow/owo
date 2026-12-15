package config

import "testing"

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

	if cfg.Port != DefaultPort {
		t.Errorf("Port = %d, want %d", cfg.Port, DefaultPort)
	}
	if cfg.PublicDir != DefaultPublicDir {
		t.Errorf("PublicDir = %q, want %q", cfg.PublicDir, DefaultPublicDir)
	}
	if cfg.StaticDir != DefaultStaticDir {
		t.Errorf("StaticDir = %q, want %q", cfg.StaticDir, DefaultStaticDir)
	}
	if cfg.CacheDir != DefaultCacheDir {
		t.Errorf("CacheDir = %q, want %q", cfg.CacheDir, DefaultCacheDir)
	}
	if cfg.TemplatesDir != DefaultTemplatesDir {
		t.Errorf("TemplatesDir = %q, want %q", cfg.TemplatesDir, DefaultTemplatesDir)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load(envMap(map[string]string{
		"PORT":          "8080",
		"PUBLIC_DIR":    "/srv/uploads",
		"STATIC_DIR":    "/srv/static",
		"CACHE_DIR":     "/srv/cache",
		"TEMPLATES_DIR": "web/templates",
	}))
	if err != nil {
		t.Fatalf("Load overrides error: %v", err)
	}

	want := Config{
		Port:         8080,
		PublicDir:    "/srv/uploads",
		StaticDir:    "/srv/static",
		CacheDir:     "/srv/cache",
		TemplatesDir: "web/templates",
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
