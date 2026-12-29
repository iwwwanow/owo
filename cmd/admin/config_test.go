package main

import (
	"strings"
	"testing"
	"time"
)

func envMap(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func minimalEnv() map[string]string {
	return map[string]string{
		"ADMIN_PUBLIC_URL": "https://admin.example",
		"PREVIEW_BASE_URL": "https://site.example",
		"SFTP_ADDR":        "127.0.0.1:2222",
		"SFTP_KEY_PATH":    "/run/secrets/admin_key",
		"SFTP_KNOWN_HOSTS": "/run/secrets/known_hosts",
	}
}

func TestLoadAdminDefaults(t *testing.T) {
	cfg, err := LoadAdmin(envMap(minimalEnv()))
	if err != nil {
		t.Fatalf("LoadAdmin error: %v", err)
	}
	if cfg.Port != DefaultAdminPort || cfg.PublicURL != "https://admin.example" ||
		cfg.PreviewBaseURL != "https://site.example" || cfg.GatewayURL != DefaultGatewayURL ||
		cfg.CoreAddr != "127.0.0.1:9001" || cfg.AdminToken != "" ||
		cfg.SFTPAddr != "127.0.0.1:2222" || cfg.SFTPUser != DefaultSFTPUser ||
		cfg.SFTPKeyPath != "/run/secrets/admin_key" || cfg.SFTPKnownHosts != "/run/secrets/known_hosts" ||
		cfg.SFTPRoot != DefaultSFTPRoot || cfg.SFTPTimeout != DefaultAdminSFTPTimeout ||
		cfg.MaxEditBytes != DefaultMaxEditBytes || cfg.MaxUploadBytes != DefaultMaxUploadBytes ||
		cfg.StaticDir != DefaultAdminStaticDir ||
		len(cfg.DisabledFeatures) != 0 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadAdminCustomValues(t *testing.T) {
	env := minimalEnv()
	env["ADMIN_PORT"] = "3101"
	env["ADMIN_PUBLIC_URL"] = "https://admin.example/"
	env["PREVIEW_BASE_URL"] = "http://preview.example:8080/"
	env["GATEWAY_URL"] = "http://gateway:8080/"
	env["CORE_ADDR"] = "core:9001"
	env["ADMIN_TOKEN"] = "secret-token"
	env["SFTP_ADDR"] = "core:2222"
	env["SFTP_USER"] = "admin"
	env["SFTP_ROOT"] = "/srv/uploads"
	env["ADMIN_MAX_EDIT_BYTES"] = "4096"
	env["ADMIN_MAX_UPLOAD_BYTES"] = "8192"
	env["ADMIN_STATIC_DIR"] = "/srv/web"
	env["ADMIN_SFTP_TIMEOUT"] = "3s"
	env["OWO_DISABLED_FEATURES"] = "admin.panel, admin.extensions, core.events"
	cfg, err := LoadAdmin(envMap(env))
	if err != nil {
		t.Fatalf("LoadAdmin error: %v", err)
	}
	if cfg.Port != 3101 || cfg.PublicURL != "https://admin.example" ||
		cfg.PreviewBaseURL != "http://preview.example:8080" || cfg.GatewayURL != "http://gateway:8080" ||
		cfg.CoreAddr != "core:9001" || cfg.AdminToken != "secret-token" ||
		cfg.SFTPAddr != "core:2222" || cfg.SFTPUser != "admin" || cfg.SFTPRoot != "/srv/uploads" ||
		cfg.MaxEditBytes != 4096 || cfg.MaxUploadBytes != 8192 || cfg.StaticDir != "/srv/web" || cfg.SFTPTimeout != 3*time.Second {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if !cfg.DisabledFeatures["admin.panel"] || !cfg.DisabledFeatures["admin.extensions"] || cfg.DisabledFeatures["core.events"] {
		t.Fatalf("disabled features = %+v", cfg.DisabledFeatures)
	}
}

func TestLoadAdminErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]string)
		want   string
	}{
		{"port not int", func(e map[string]string) { e["ADMIN_PORT"] = "x" }, "ADMIN_PORT"},
		{"port zero", func(e map[string]string) { e["ADMIN_PORT"] = "0" }, "ADMIN_PORT"},
		{"port high", func(e map[string]string) { e["ADMIN_PORT"] = "70000" }, "ADMIN_PORT"},
		{"public url missing", func(e map[string]string) { delete(e, "ADMIN_PUBLIC_URL") }, "ADMIN_PUBLIC_URL"},
		{"public url parse", func(e map[string]string) { e["ADMIN_PUBLIC_URL"] = "://bad" }, "ADMIN_PUBLIC_URL"},
		{"public url scheme", func(e map[string]string) { e["ADMIN_PUBLIC_URL"] = "ftp://admin.example" }, "ADMIN_PUBLIC_URL"},
		{"public url host", func(e map[string]string) { e["ADMIN_PUBLIC_URL"] = "https://" }, "ADMIN_PUBLIC_URL"},
		{"public url user", func(e map[string]string) { e["ADMIN_PUBLIC_URL"] = "https://u:p@admin.example" }, "ADMIN_PUBLIC_URL"},
		{"public url query", func(e map[string]string) { e["ADMIN_PUBLIC_URL"] = "https://admin.example?x=1" }, "ADMIN_PUBLIC_URL"},
		{"public url fragment", func(e map[string]string) { e["ADMIN_PUBLIC_URL"] = "https://admin.example#x" }, "ADMIN_PUBLIC_URL"},
		{"public url path", func(e map[string]string) { e["ADMIN_PUBLIC_URL"] = "https://admin.example/sub" }, "ADMIN_PUBLIC_URL"},
		{"preview missing", func(e map[string]string) { delete(e, "PREVIEW_BASE_URL") }, "PREVIEW_BASE_URL"},
		{"preview invalid", func(e map[string]string) { e["PREVIEW_BASE_URL"] = "not-a-url" }, "PREVIEW_BASE_URL"},
		{"gateway invalid", func(e map[string]string) { e["GATEWAY_URL"] = "ftp://gateway" }, "GATEWAY_URL"},
		{"gateway parse", func(e map[string]string) { e["GATEWAY_URL"] = "://bad" }, "GATEWAY_URL"},
		{"gateway user", func(e map[string]string) { e["GATEWAY_URL"] = "http://u:p@gateway" }, "GATEWAY_URL"},
		{"gateway query", func(e map[string]string) { e["GATEWAY_URL"] = "http://gateway?x=1" }, "GATEWAY_URL"},
		{"gateway fragment", func(e map[string]string) { e["GATEWAY_URL"] = "http://gateway#x" }, "GATEWAY_URL"},
		{"gateway path", func(e map[string]string) { e["GATEWAY_URL"] = "http://gateway/api" }, "GATEWAY_URL"},
		{"sftp addr missing", func(e map[string]string) { delete(e, "SFTP_ADDR") }, "SFTP_ADDR"},
		{"sftp key missing", func(e map[string]string) { delete(e, "SFTP_KEY_PATH") }, "SFTP_KEY_PATH"},
		{"sftp known hosts missing", func(e map[string]string) { delete(e, "SFTP_KNOWN_HOSTS") }, "SFTP_KNOWN_HOSTS"},
		{"max edit invalid", func(e map[string]string) { e["ADMIN_MAX_EDIT_BYTES"] = "0" }, "ADMIN_MAX_EDIT_BYTES"},
		{"max upload invalid", func(e map[string]string) { e["ADMIN_MAX_UPLOAD_BYTES"] = "0" }, "ADMIN_MAX_UPLOAD_BYTES"},
		{"sftp timeout invalid", func(e map[string]string) { e["ADMIN_SFTP_TIMEOUT"] = "bad" }, "ADMIN_SFTP_TIMEOUT"},
		{"disabled feature unknown", func(e map[string]string) { e["OWO_DISABLED_FEATURES"] = "unknown.feature" }, "OWO_DISABLED_FEATURES"},
		{"disabled feature empty", func(e map[string]string) { e["OWO_DISABLED_FEATURES"] = "admin.panel,,admin.extensions" }, "OWO_DISABLED_FEATURES"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := minimalEnv()
			tc.mutate(env)
			_, err := LoadAdmin(envMap(env))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want contains %q", err, tc.want)
			}
		})
	}
}
