// Package worker implements background tasks for the owo worker service.
package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// FeatureSource provides feature statuses from the core registry.
type FeatureSource interface {
	FeatureStatus(ctx context.Context, featureID string) (domain.FeatureStatus, bool, error)
}

// CacheClearer clears the core image cache.
type CacheClearer interface {
	ClearCache(ctx context.Context) error
}

// Options configures the worker.
type Options struct {
	Features FeatureSource
	Cache    CacheClearer
	Interval time.Duration
	Logger   *slog.Logger
}

// Worker runs periodic background tasks.
type Worker struct {
	features FeatureSource
	cache    CacheClearer
	interval time.Duration
	logger   *slog.Logger
}

// New creates a worker.
func New(opts Options) *Worker {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &Worker{
		features: opts.Features,
		cache:    opts.Cache,
		interval: opts.Interval,
		logger:   opts.Logger,
	}
}

// Run performs cache cleanup on every Interval tick until ctx is canceled.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.CleanupOnce(ctx)
		}
	}
}

// CleanupOnce runs one cache cleanup if worker.cache-cleanup is active.
func (w *Worker) CleanupOnce(ctx context.Context) {
	feature, ok, err := w.features.FeatureStatus(ctx, domain.FeatureWorkerCacheCleanup)
	if err != nil {
		w.logger.Warn("worker feature status unavailable", "error", err)
		return
	}
	if !ok || feature.State != domain.FeatureStateActive {
		reason := feature.Reason
		if !ok || reason == "" {
			reason = "feature inactive"
		}
		w.logger.Info("cache cleanup skipped", "feature", domain.FeatureWorkerCacheCleanup, "reason", reason)
		return
	}
	if err := w.cache.ClearCache(ctx); err != nil {
		if status.Code(err) == codes.FailedPrecondition {
			w.logger.Info("cache cleanup skipped", "reason", status.Convert(err).Message())
			return
		}
		w.logger.Warn("cache cleanup failed", "error", err)
	}
}
