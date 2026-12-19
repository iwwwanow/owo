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

	want := Config{
		Port:           DefaultPort,
		PublicDir:      DefaultPublicDir,
		StaticDir:      DefaultStaticDir,
		CacheDir:       DefaultCacheDir,
		TemplatesDir:   DefaultTemplatesDir,
		AdminToken:     "",
		BackupMaxBytes: DefaultBackupMaxBytes,
		BackupMaxFiles: DefaultBackupMaxFiles,
	}
	if cfg != want {
		t.Errorf("Load defaults = %+v, want %+v", cfg, want)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load(envMap(map[string]string{
		"PORT":             "8080",
		"PUBLIC_DIR":       "/srv/uploads",
		"STATIC_DIR":       "/srv/static",
		"CACHE_DIR":        "/srv/cache",
		"TEMPLATES_DIR":    "web/templates",
		"ADMIN_TOKEN":      "secret-token",
		"BACKUP_MAX_BYTES": "1048576",
		"BACKUP_MAX_FILES": "42",
	}))
	if err != nil {
		t.Fatalf("Load overrides error: %v", err)
	}

	want := Config{
		Port:           8080,
		PublicDir:      "/srv/uploads",
		StaticDir:      "/srv/static",
		CacheDir:       "/srv/cache",
		TemplatesDir:   "web/templates",
		AdminToken:     "secret-token",
		BackupMaxBytes: 1048576,
		BackupMaxFiles: 42,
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
