package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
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

	DefaultCoreAddr           = "127.0.0.1:9001"
	DefaultRendererListenAddr = "127.0.0.1:9002"
	DefaultRendererAddr       = "127.0.0.1:9002"
)

// CoreConfig is the runtime configuration of the core service.
type CoreConfig struct {
	ListenAddr       string
	PublicDir        string
	CacheDir         string
	BackupMaxBytes   int64
	BackupMaxFiles   int64
	FeatureLeaseTTL  time.Duration
	DisabledFeatures map[string]bool
}

// GatewayConfig is the runtime configuration of the HTTP gateway service.
type GatewayConfig struct {
	Port             int
	StaticDir        string
	PublicURL        string
	AdminToken       string
	CoreAddr         string
	RendererAddr     string
	DisabledFeatures map[string]bool
}

// RendererConfig is the runtime configuration of the renderer service.
type RendererConfig struct {
	ListenAddr       string
	TemplatesDir     string
	CoreAddr         string
	DisabledFeatures map[string]bool
}

// WorkerConfig is the runtime configuration of the worker service.
type WorkerConfig struct {
	CoreAddr             string
	CacheCleanupInterval time.Duration
	DisabledFeatures     map[string]bool
}

// LoadCore reads the runtime configuration of the core service. It reads only
// core environment variables; invalid values fail fast.
func LoadCore(getenv func(string) string) (CoreConfig, error) {
	maxBytes, err := parsePositiveInt("BACKUP_MAX_BYTES", getenv("BACKUP_MAX_BYTES"), DefaultBackupMaxBytes)
	if err != nil {
		return CoreConfig{}, err
	}
	maxFiles, err := parsePositiveInt("BACKUP_MAX_FILES", getenv("BACKUP_MAX_FILES"), DefaultBackupMaxFiles)
	if err != nil {
		return CoreConfig{}, err
	}
	leaseTTL, err := ParseFeatureLeaseTTL(getenv(EnvFeatureLeaseTTL))
	if err != nil {
		return CoreConfig{}, err
	}
	disabled, err := ParseDisabledFeatures(domain.ServiceCore, getenv(EnvDisabledFeatures))
	if err != nil {
		return CoreConfig{}, err
	}
	return CoreConfig{
		ListenAddr:       valueOrDefault(getenv("CORE_LISTEN_ADDR"), DefaultCoreAddr),
		PublicDir:        valueOrDefault(getenv("PUBLIC_DIR"), DefaultPublicDir),
		CacheDir:         valueOrDefault(getenv("CACHE_DIR"), DefaultCacheDir),
		BackupMaxBytes:   maxBytes,
		BackupMaxFiles:   maxFiles,
		FeatureLeaseTTL:  leaseTTL,
		DisabledFeatures: disabled,
	}, nil
}

// LoadGateway reads the runtime configuration of the HTTP gateway service. It
// reads only gateway environment variables; invalid values fail fast.
func LoadGateway(getenv func(string) string) (GatewayConfig, error) {
	port, err := parsePort(getenv("PORT"))
	if err != nil {
		return GatewayConfig{}, err
	}
	publicURL := getenv("PUBLIC_URL")
	if publicURL == "" {
		publicURL = getenv("SITE_URL")
	}
	if publicURL != "" && !strings.HasPrefix(publicURL, "http://") && !strings.HasPrefix(publicURL, "https://") {
		return GatewayConfig{}, fmt.Errorf("invalid PUBLIC_URL/SITE_URL %q: must start with http:// or https://", publicURL)
	}
	disabled, err := ParseDisabledFeatures(domain.ServiceGateway, getenv(EnvDisabledFeatures))
	if err != nil {
		return GatewayConfig{}, err
	}
	return GatewayConfig{
		Port:             port,
		StaticDir:        valueOrDefault(getenv("STATIC_DIR"), DefaultStaticDir),
		PublicURL:        publicURL,
		AdminToken:       getenv("ADMIN_TOKEN"),
		CoreAddr:         valueOrDefault(getenv("CORE_ADDR"), DefaultCoreAddr),
		RendererAddr:     valueOrDefault(getenv("RENDERER_ADDR"), DefaultRendererAddr),
		DisabledFeatures: disabled,
	}, nil
}

// LoadRenderer reads the runtime configuration of the renderer service. It
// reads only renderer environment variables; invalid values fail fast.
func LoadRenderer(getenv func(string) string) (RendererConfig, error) {
	disabled, err := ParseDisabledFeatures(domain.ServiceRenderer, getenv(EnvDisabledFeatures))
	if err != nil {
		return RendererConfig{}, err
	}
	return RendererConfig{
		ListenAddr:       valueOrDefault(getenv("RENDERER_LISTEN_ADDR"), DefaultRendererListenAddr),
		TemplatesDir:     valueOrDefault(getenv("TEMPLATES_DIR"), DefaultTemplatesDir),
		CoreAddr:         valueOrDefault(getenv("CORE_ADDR"), DefaultCoreAddr),
		DisabledFeatures: disabled,
	}, nil
}

// LoadWorker reads the runtime configuration of the worker service. It reads
// only worker environment variables; invalid values fail fast.
func LoadWorker(getenv func(string) string) (WorkerConfig, error) {
	interval, err := parsePositiveDuration("CACHE_CLEANUP_INTERVAL", getenv("CACHE_CLEANUP_INTERVAL"), DefaultCacheCleanupInterval)
	if err != nil {
		return WorkerConfig{}, err
	}
	disabled, err := ParseDisabledFeatures(domain.ServiceWorker, getenv(EnvDisabledFeatures))
	if err != nil {
		return WorkerConfig{}, err
	}
	return WorkerConfig{
		CoreAddr:             valueOrDefault(getenv("CORE_ADDR"), DefaultCoreAddr),
		CacheCleanupInterval: interval,
		DisabledFeatures:     disabled,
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
