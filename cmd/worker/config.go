package main

import (
	"time"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
)

const DefaultCacheCleanupInterval = 120 * time.Hour

// WorkerConfig is the runtime configuration of the worker service.
type WorkerConfig struct {
	CoreAddr             string
	CacheCleanupInterval time.Duration
	DisabledFeatures     map[string]bool
}

// LoadWorker reads the runtime configuration of the worker service. It reads
// only worker environment variables; invalid values fail fast.
func LoadWorker(getenv func(string) string) (WorkerConfig, error) {
	interval, err := config.ParsePositiveDuration("CACHE_CLEANUP_INTERVAL", getenv("CACHE_CLEANUP_INTERVAL"), DefaultCacheCleanupInterval)
	if err != nil {
		return WorkerConfig{}, err
	}
	disabled, err := config.ParseDisabledFeatures(domain.ServiceWorker, getenv(config.EnvDisabledFeatures))
	if err != nil {
		return WorkerConfig{}, err
	}
	return WorkerConfig{
		CoreAddr:             config.ValueOrDefault(getenv("CORE_ADDR"), config.DefaultCoreAddr),
		CacheCleanupInterval: interval,
		DisabledFeatures:     disabled,
	}, nil
}
