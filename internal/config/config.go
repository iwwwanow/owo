package config

import (
	"fmt"
	"strconv"
)

const (
	DefaultPort         = 3000
	DefaultPublicDir    = "/var/www/owo/uploads"
	DefaultStaticDir    = "/var/www/owo/static"
	DefaultCacheDir     = "/var/www/owo/cache"
	DefaultTemplatesDir = "/var/www/owo/templates"
)

type Config struct {
	Port         int
	PublicDir    string
	StaticDir    string
	CacheDir     string
	TemplatesDir string
}

// Load reads the runtime configuration from getenv. Invalid values fail fast
// instead of producing a server that cannot bind or is silently misconfigured.
func Load(getenv func(string) string) (Config, error) {
	port, err := parsePort(getenv("PORT"))
	if err != nil {
		return Config{}, err
	}

	return Config{
		Port:         port,
		PublicDir:    valueOrDefault(getenv("PUBLIC_DIR"), DefaultPublicDir),
		StaticDir:    valueOrDefault(getenv("STATIC_DIR"), DefaultStaticDir),
		CacheDir:     valueOrDefault(getenv("CACHE_DIR"), DefaultCacheDir),
		TemplatesDir: valueOrDefault(getenv("TEMPLATES_DIR"), DefaultTemplatesDir),
	}, nil
}

func parsePort(raw string) (int, error) {
	if raw == "" {
		return DefaultPort, nil
	}

	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid PORT %q: must be an integer between 1 and 65535", raw)
	}

	return port, nil
}

func valueOrDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
