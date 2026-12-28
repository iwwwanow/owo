package main

import (
	"fmt"
	"time"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
)

const (
	DefaultPublicDir      = "/var/www/owo/uploads"
	DefaultCacheDir       = "/var/www/owo/cache"
	DefaultBackupMaxBytes = 1073741824
	DefaultBackupMaxFiles = 10000
	DefaultGitPullTTL     = 5 * time.Minute
	DefaultGitBackoffMin  = 5 * time.Minute
	DefaultGitBackoffMax  = time.Hour
)

// CoreConfig is the runtime configuration of the core service.
type CoreConfig struct {
	ListenAddr       string
	PublicDir        string
	CacheDir         string
	BackupMaxBytes   int64
	BackupMaxFiles   int64
	FeatureLeaseTTL  time.Duration
	GitPullTTL       time.Duration
	GitBackoffMin    time.Duration
	GitBackoffMax    time.Duration
	DisabledFeatures map[string]bool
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
	return CoreConfig{
		ListenAddr:       config.ValueOrDefault(getenv("CORE_LISTEN_ADDR"), config.DefaultCoreAddr),
		PublicDir:        config.ValueOrDefault(getenv("PUBLIC_DIR"), DefaultPublicDir),
		CacheDir:         config.ValueOrDefault(getenv("CACHE_DIR"), DefaultCacheDir),
		BackupMaxBytes:   maxBytes,
		BackupMaxFiles:   maxFiles,
		FeatureLeaseTTL:  leaseTTL,
		GitPullTTL:       gitPullTTL,
		GitBackoffMin:    gitBackoffMin,
		GitBackoffMax:    gitBackoffMax,
		DisabledFeatures: disabled,
	}, nil
}
