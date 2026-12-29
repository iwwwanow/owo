package main

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/layout"
)

const (
	DefaultCacheCleanupInterval = 120 * time.Hour
	DefaultScanInterval         = 15 * time.Minute
	DefaultGitPullTimeout       = 2 * time.Minute
	DefaultGitWatchDebounce     = time.Second
	DefaultWorkerPollInterval   = 2 * time.Second
	DefaultGitBackoffMin        = 5 * time.Minute
	DefaultGitBackoffMax        = time.Hour
	DefaultPrivateScanInterval  = 30 * time.Second
)

// WorkerConfig is the runtime configuration of the worker service.
type WorkerConfig struct {
	CoreAddr             string
	CacheCleanupInterval time.Duration
	PublicDir            string
	PrivateDir           string
	KeysDir              string
	WorkerDBPath         string
	ScanInterval         time.Duration
	PrivateScanInterval  time.Duration
	GitPullTimeout       time.Duration
	GitWatchDebounce     time.Duration
	WorkerPollInterval   time.Duration
	GitBackoffMin        time.Duration
	GitBackoffMax        time.Duration
	DisabledFeatures     map[string]bool
}

// LoadWorker reads the runtime configuration of the worker service. It reads
// only worker environment variables; invalid values fail fast.
func LoadWorker(getenv func(string) string) (WorkerConfig, error) {
	interval, err := config.ParsePositiveDuration("CACHE_CLEANUP_INTERVAL", getenv("CACHE_CLEANUP_INTERVAL"), DefaultCacheCleanupInterval)
	if err != nil {
		return WorkerConfig{}, err
	}
	scanInterval, err := config.ParsePositiveDuration("SCAN_INTERVAL", getenv("SCAN_INTERVAL"), DefaultScanInterval)
	if err != nil {
		return WorkerConfig{}, err
	}
	pullTimeout, err := config.ParsePositiveDuration("GIT_PULL_TIMEOUT", getenv("GIT_PULL_TIMEOUT"), DefaultGitPullTimeout)
	if err != nil {
		return WorkerConfig{}, err
	}
	watchDebounce, err := config.ParsePositiveDuration("GIT_WATCH_DEBOUNCE", getenv("GIT_WATCH_DEBOUNCE"), DefaultGitWatchDebounce)
	if err != nil {
		return WorkerConfig{}, err
	}
	pollInterval, err := config.ParsePositiveDuration("WORKER_POLL_INTERVAL", getenv("WORKER_POLL_INTERVAL"), DefaultWorkerPollInterval)
	if err != nil {
		return WorkerConfig{}, err
	}
	backoffMin, err := config.ParsePositiveDuration("GIT_PULL_BACKOFF_MIN", getenv("GIT_PULL_BACKOFF_MIN"), DefaultGitBackoffMin)
	if err != nil {
		return WorkerConfig{}, err
	}
	backoffMax, err := config.ParsePositiveDuration("GIT_PULL_BACKOFF_MAX", getenv("GIT_PULL_BACKOFF_MAX"), DefaultGitBackoffMax)
	if err != nil {
		return WorkerConfig{}, err
	}
	if backoffMax < backoffMin {
		return WorkerConfig{}, fmt.Errorf("GIT_PULL_BACKOFF_MAX must be >= GIT_PULL_BACKOFF_MIN")
	}
	privateScanInterval, err := config.ParsePositiveDuration("PRIVATE_SCAN_INTERVAL", getenv("PRIVATE_SCAN_INTERVAL"), DefaultPrivateScanInterval)
	if err != nil {
		return WorkerConfig{}, err
	}
	layoutPaths := layout.FromEnv(getenv)
	publicDir := layoutPaths.Uploads
	dbPath := getenv("WORKER_DB_PATH")
	if dbPath == "" {
		dbPath = filepath.Join(layoutPaths.Data, "worker.db")
	}
	disabled, err := config.ParseDisabledFeatures(domain.ServiceWorker, getenv(config.EnvDisabledFeatures))
	if err != nil {
		return WorkerConfig{}, err
	}
	return WorkerConfig{
		CoreAddr:             config.ValueOrDefault(getenv("CORE_ADDR"), config.DefaultCoreAddr),
		CacheCleanupInterval: interval,
		PublicDir:            publicDir,
		PrivateDir:           layoutPaths.Private,
		KeysDir:              layoutPaths.Keys,
		WorkerDBPath:         dbPath,
		ScanInterval:         scanInterval,
		PrivateScanInterval:  privateScanInterval,
		GitPullTimeout:       pullTimeout,
		GitWatchDebounce:     watchDebounce,
		WorkerPollInterval:   pollInterval,
		GitBackoffMin:        backoffMin,
		GitBackoffMax:        backoffMax,
		DisabledFeatures:     disabled,
	}, nil
}
