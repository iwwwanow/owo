package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultPort           = 3000
	DefaultPublicDir      = "/var/www/owo/uploads"
	DefaultStaticDir      = "/var/www/owo/static"
	DefaultCacheDir       = "/var/www/owo/cache"
	DefaultTemplatesDir   = "/var/www/owo/templates"
	DefaultBackupMaxBytes = 1073741824
	DefaultBackupMaxFiles = 10000

	DefaultCacheCleanupInterval = 120 * time.Hour
)

type Config struct {
	Port                 int
	PublicDir            string
	StaticDir            string
	CacheDir             string
	TemplatesDir         string
	PublicURL            string
	AdminToken           string
	BackupMaxBytes       int64
	BackupMaxFiles       int64
	CacheCleanupInterval time.Duration
}

// Load reads the runtime configuration from getenv. Invalid values fail fast
// instead of producing a server that cannot bind or is silently misconfigured.
func Load(getenv func(string) string) (Config, error) {
	port, err := parsePort(getenv("PORT"))
	if err != nil {
		return Config{}, err
	}
	maxBytes, err := parsePositiveInt("BACKUP_MAX_BYTES", getenv("BACKUP_MAX_BYTES"), DefaultBackupMaxBytes)
	if err != nil {
		return Config{}, err
	}
	maxFiles, err := parsePositiveInt("BACKUP_MAX_FILES", getenv("BACKUP_MAX_FILES"), DefaultBackupMaxFiles)
	if err != nil {
		return Config{}, err
	}
	cleanupInterval, err := parsePositiveDuration("CACHE_CLEANUP_INTERVAL", getenv("CACHE_CLEANUP_INTERVAL"), DefaultCacheCleanupInterval)
	if err != nil {
		return Config{}, err
	}

	publicURL := getenv("PUBLIC_URL")
	if publicURL == "" {
		publicURL = getenv("SITE_URL")
	}
	if publicURL != "" && !strings.HasPrefix(publicURL, "http://") && !strings.HasPrefix(publicURL, "https://") {
		return Config{}, fmt.Errorf("invalid PUBLIC_URL/SITE_URL %q: must start with http:// or https://", publicURL)
	}

	return Config{
		Port:                 port,
		PublicDir:            valueOrDefault(getenv("PUBLIC_DIR"), DefaultPublicDir),
		StaticDir:            valueOrDefault(getenv("STATIC_DIR"), DefaultStaticDir),
		CacheDir:             valueOrDefault(getenv("CACHE_DIR"), DefaultCacheDir),
		TemplatesDir:         valueOrDefault(getenv("TEMPLATES_DIR"), DefaultTemplatesDir),
		PublicURL:            publicURL,
		AdminToken:           getenv("ADMIN_TOKEN"),
		BackupMaxBytes:       maxBytes,
		BackupMaxFiles:       maxFiles,
		CacheCleanupInterval: cleanupInterval,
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

func parsePositiveInt(name, raw string, fallback int64) (int64, error) {
	if raw == "" {
		return fallback, nil
	}

	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid %s %q: must be a positive integer", name, raw)
	}

	return value, nil
}

func parsePositiveDuration(name, raw string, fallback time.Duration) (time.Duration, error) {
	if raw == "" {
		return fallback, nil
	}

	value, err := time.ParseDuration(raw)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid %s %q: must be a positive duration", name, raw)
	}

	return value, nil
}

func valueOrDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
