package main

import (
	"fmt"
	"time"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/layout"
)

const (
	DefaultBackupMaxBytes = 1073741824
	DefaultBackupMaxFiles = 10000
	DefaultGitPullTTL     = 5 * time.Minute
	DefaultGitBackoffMin  = 5 * time.Minute
	DefaultGitBackoffMax  = time.Hour

	DefaultEventMaxAttempts       int64 = 5
	DefaultEventPollInterval            = time.Second
	DefaultModuleRequestTimeout         = 5 * time.Second
	DefaultModuleMaxInstructions  int64 = 1_000_000
	DefaultModuleMaxRequestBytes  int64 = 1 << 20
	DefaultModuleMaxResponseBytes int64 = 1 << 20
	DefaultModuleMaxDataBytes     int64 = 10 << 20
	DefaultModuleHTTPTimeout            = 5 * time.Second
	DefaultModuleHTTPMaxBytes     int64 = 1 << 20
)

// CoreConfig is the runtime configuration of the core service.
type CoreConfig struct {
	ListenAddr       string
	Layout           layout.Paths
	BackupMaxBytes   int64
	BackupMaxFiles   int64
	FeatureLeaseTTL  time.Duration
	GitPullTTL       time.Duration
	GitBackoffMin    time.Duration
	GitBackoffMax    time.Duration
	DisabledFeatures map[string]bool

	EventMaxAttempts       int64
	EventPollInterval      time.Duration
	ModuleRequestTimeout   time.Duration
	ModuleMaxInstructions  int64
	ModuleMaxRequestBytes  int64
	ModuleMaxResponseBytes int64
	ModuleMaxDataBytes     int64
	ModuleHTTPTimeout      time.Duration
	ModuleHTTPMaxBytes     int64

	CommunityCatalogURL      string
	CatalogArchiveMaxBytes   int64
	CatalogExtractedMaxBytes int64
	CatalogMaxFiles          int64
	CatalogHTTPTimeout       time.Duration
}

// LoadCore reads the runtime configuration of the core service. It reads only
// core environment variables; invalid values fail fast.
func LoadCore(getenv func(string) string) (CoreConfig, error) {
	maxBytes, err := config.ParsePositiveInt("BACKUP_MAX_BYTES", getenv("BACKUP_MAX_BYTES"), DefaultBackupMaxBytes)
	if err != nil {
		return CoreConfig{}, err
	}
	maxFiles, err := config.ParsePositiveInt("BACKUP_MAX_FILES", getenv("BACKUP_MAX_FILES"), DefaultBackupMaxFiles)
	if err != nil {
		return CoreConfig{}, err
	}
	leaseTTL, err := config.ParseFeatureLeaseTTL(getenv(config.EnvFeatureLeaseTTL))
	if err != nil {
		return CoreConfig{}, err
	}
	gitPullTTL, err := config.ParsePositiveDuration("GIT_PULL_TTL", getenv("GIT_PULL_TTL"), DefaultGitPullTTL)
	if err != nil {
		return CoreConfig{}, err
	}
	gitBackoffMin, err := config.ParsePositiveDuration("GIT_PULL_BACKOFF_MIN", getenv("GIT_PULL_BACKOFF_MIN"), DefaultGitBackoffMin)
	if err != nil {
		return CoreConfig{}, err
	}
	gitBackoffMax, err := config.ParsePositiveDuration("GIT_PULL_BACKOFF_MAX", getenv("GIT_PULL_BACKOFF_MAX"), DefaultGitBackoffMax)
	if err != nil {
		return CoreConfig{}, err
	}
	if gitBackoffMax < gitBackoffMin {
		return CoreConfig{}, fmt.Errorf("GIT_PULL_BACKOFF_MAX must be >= GIT_PULL_BACKOFF_MIN")
	}
	disabled, err := config.ParseDisabledFeatures(domain.ServiceCore, getenv(config.EnvDisabledFeatures))
	if err != nil {
		return CoreConfig{}, err
	}
	eventMaxAttempts, err := config.ParsePositiveInt("EVENT_MAX_ATTEMPTS", getenv("EVENT_MAX_ATTEMPTS"), DefaultEventMaxAttempts)
	if err != nil {
		return CoreConfig{}, err
	}
	eventPollInterval, err := config.ParsePositiveDuration("EVENT_POLL_INTERVAL", getenv("EVENT_POLL_INTERVAL"), DefaultEventPollInterval)
	if err != nil {
		return CoreConfig{}, err
	}
	moduleRequestTimeout, err := config.ParsePositiveDuration("MODULE_REQUEST_TIMEOUT", getenv("MODULE_REQUEST_TIMEOUT"), DefaultModuleRequestTimeout)
	if err != nil {
		return CoreConfig{}, err
	}
	moduleMaxInstructions, err := config.ParsePositiveInt("MODULE_MAX_INSTRUCTIONS", getenv("MODULE_MAX_INSTRUCTIONS"), DefaultModuleMaxInstructions)
	if err != nil {
		return CoreConfig{}, err
	}
	moduleMaxRequestBytes, err := config.ParsePositiveInt("MODULE_MAX_REQUEST_BYTES", getenv("MODULE_MAX_REQUEST_BYTES"), DefaultModuleMaxRequestBytes)
	if err != nil {
		return CoreConfig{}, err
	}
	moduleMaxResponseBytes, err := config.ParsePositiveInt("MODULE_MAX_RESPONSE_BYTES", getenv("MODULE_MAX_RESPONSE_BYTES"), DefaultModuleMaxResponseBytes)
	if err != nil {
		return CoreConfig{}, err
	}
	moduleMaxDataBytes, err := config.ParsePositiveInt("MODULE_MAX_DATA_BYTES", getenv("MODULE_MAX_DATA_BYTES"), DefaultModuleMaxDataBytes)
	if err != nil {
		return CoreConfig{}, err
	}
	moduleHTTPTimeout, err := config.ParsePositiveDuration("MODULE_HTTP_TIMEOUT", getenv("MODULE_HTTP_TIMEOUT"), DefaultModuleHTTPTimeout)
	if err != nil {
		return CoreConfig{}, err
	}
	moduleHTTPMaxBytes, err := config.ParsePositiveInt("MODULE_HTTP_MAX_BYTES", getenv("MODULE_HTTP_MAX_BYTES"), DefaultModuleHTTPMaxBytes)
	if err != nil {
		return CoreConfig{}, err
	}
	communityURL, err := config.ParseCatalogURL(getenv(config.EnvCommunityCatalogURL))
	if err != nil {
		return CoreConfig{}, fmt.Errorf("%s: %w", config.EnvCommunityCatalogURL, err)
	}
	catalogArchiveMax, err := config.ParsePositiveInt(config.EnvCatalogArchiveMaxBytes, getenv(config.EnvCatalogArchiveMaxBytes), config.DefaultCatalogArchiveMaxBytes)
	if err != nil {
		return CoreConfig{}, err
	}
	catalogExtractedMax, err := config.ParsePositiveInt(config.EnvCatalogExtractedMaxBytes, getenv(config.EnvCatalogExtractedMaxBytes), config.DefaultCatalogExtractedMaxBytes)
	if err != nil {
		return CoreConfig{}, err
	}
	catalogMaxFiles, err := config.ParsePositiveInt(config.EnvCatalogMaxFiles, getenv(config.EnvCatalogMaxFiles), config.DefaultCatalogMaxFiles)
	if err != nil {
		return CoreConfig{}, err
	}
	catalogTimeout, err := config.ParsePositiveDuration(config.EnvCatalogHTTPTimeout, getenv(config.EnvCatalogHTTPTimeout), config.DefaultCatalogHTTPTimeout)
	if err != nil {
		return CoreConfig{}, err
	}
	return CoreConfig{
		ListenAddr:       config.ValueOrDefault(getenv("CORE_LISTEN_ADDR"), config.DefaultCoreAddr),
		Layout:           layout.FromEnv(getenv),
		BackupMaxBytes:   maxBytes,
		BackupMaxFiles:   maxFiles,
		FeatureLeaseTTL:  leaseTTL,
		GitPullTTL:       gitPullTTL,
		GitBackoffMin:    gitBackoffMin,
		GitBackoffMax:    gitBackoffMax,
		DisabledFeatures: disabled,

		EventMaxAttempts:       eventMaxAttempts,
		EventPollInterval:      eventPollInterval,
		ModuleRequestTimeout:   moduleRequestTimeout,
		ModuleMaxInstructions:  moduleMaxInstructions,
		ModuleMaxRequestBytes:  moduleMaxRequestBytes,
		ModuleMaxResponseBytes: moduleMaxResponseBytes,
		ModuleMaxDataBytes:     moduleMaxDataBytes,
		ModuleHTTPTimeout:      moduleHTTPTimeout,
		ModuleHTTPMaxBytes:     moduleHTTPMaxBytes,

		CommunityCatalogURL:      communityURL,
		CatalogArchiveMaxBytes:   catalogArchiveMax,
		CatalogExtractedMaxBytes: catalogExtractedMax,
		CatalogMaxFiles:          catalogMaxFiles,
		CatalogHTTPTimeout:       catalogTimeout,
	}, nil
}
