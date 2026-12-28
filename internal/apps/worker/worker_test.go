package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type featureSourceFunc func(string) (domain.FeatureStatus, bool, error)

func (f featureSourceFunc) FeatureStatus(_ context.Context, id string) (domain.FeatureStatus, bool, error) {
	return f(id)
}

type cacheFunc func(context.Context) error

func (f cacheFunc) ClearCache(ctx context.Context) error {
	return f(ctx)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func activeFeatures() FeatureSource {
	return featureSourceFunc(func(id string) (domain.FeatureStatus, bool, error) {
		return domain.FeatureStatus{ID: id, State: domain.FeatureStateActive}, true, nil
	})
}

func TestNewDefaultsLogger(t *testing.T) {
	w := New(Options{})
	if w.logger == nil {
		t.Fatal("New with nil logger should use default logger")
	}
}

func TestCleanupOnce(t *testing.T) {
	t.Run("active clears cache", func(t *testing.T) {
		cleared := false
		cache := cacheFunc(func(context.Context) error {
			cleared = true
			return nil
		})
		w := New(Options{Features: activeFeatures(), Cache: cache, Logger: discardLogger()})
		w.CleanupOnce(context.Background())
		if !cleared {
			t.Fatal("ClearCache not called")
		}
	})

	t.Run("status error skips", func(t *testing.T) {
		called := false
		features := featureSourceFunc(func(string) (domain.FeatureStatus, bool, error) {
			return domain.FeatureStatus{}, false, errors.New("core down")
		})
		w := New(Options{
			Features: features,
			Cache: cacheFunc(func(context.Context) error {
				called = true
				return nil
			}),
			Logger: discardLogger(),
		})
		w.CleanupOnce(context.Background())
		if called {
			t.Fatal("ClearCache called on status error")
		}
	})

	t.Run("missing status skips", func(t *testing.T) {
		called := false
		features := featureSourceFunc(func(string) (domain.FeatureStatus, bool, error) {
			return domain.FeatureStatus{}, false, nil
		})
		w := New(Options{
			Features: features,
			Cache: cacheFunc(func(context.Context) error {
				called = true
				return nil
			}),
			Logger: discardLogger(),
		})
		w.CleanupOnce(context.Background())
		if called {
			t.Fatal("ClearCache called on missing status")
		}
	})

	t.Run("inactive empty reason skips", func(t *testing.T) {
		called := false
		features := featureSourceFunc(func(id string) (domain.FeatureStatus, bool, error) {
			return domain.FeatureStatus{ID: id, State: domain.FeatureStateInactive}, true, nil
		})
		w := New(Options{
			Features: features,
			Cache: cacheFunc(func(context.Context) error {
				called = true
				return nil
			}),
			Logger: discardLogger(),
		})
		w.CleanupOnce(context.Background())
		if called {
			t.Fatal("ClearCache called on inactive feature")
		}
	})

	t.Run("inactive reason skips", func(t *testing.T) {
		called := false
		features := featureSourceFunc(func(id string) (domain.FeatureStatus, bool, error) {
			return domain.FeatureStatus{ID: id, State: domain.FeatureStateInactive, Reason: "disabled by config"}, true, nil
		})
		w := New(Options{
			Features: features,
			Cache: cacheFunc(func(context.Context) error {
				called = true
				return nil
			}),
			Logger: discardLogger(),
		})
		w.CleanupOnce(context.Background())
		if called {
			t.Fatal("ClearCache called on inactive feature with reason")
		}
	})

	t.Run("clear failed precondition logged as skip", func(t *testing.T) {
		w := New(Options{
			Features: activeFeatures(),
			Cache: cacheFunc(func(context.Context) error {
				return status.Error(codes.FailedPrecondition, "core cache inactive")
			}),
			Logger: discardLogger(),
		})
		w.CleanupOnce(context.Background())
	})

	t.Run("clear error logged", func(t *testing.T) {
		w := New(Options{
			Features: activeFeatures(),
			Cache: cacheFunc(func(context.Context) error {
				return status.Error(codes.Internal, "clear failed")
			}),
			Logger: discardLogger(),
		})
		w.CleanupOnce(context.Background())
	})
}

func TestRun(t *testing.T) {
	t.Run("cleans on ticks until canceled", func(t *testing.T) {
		done := make(chan struct{})
		cache := cacheFunc(func(context.Context) error {
			select {
			case <-done:
			default:
				close(done)
			}
			return nil
		})
		w := New(Options{Features: activeFeatures(), Cache: cache, Interval: time.Millisecond, Logger: discardLogger()})
		ctx, cancel := context.WithCancel(context.Background())
		runDone := make(chan struct{})
		go func() {
			defer close(runDone)
			w.Run(ctx)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("cleanup tick not observed")
		}
		cancel()
		select {
		case <-runDone:
		case <-time.After(2 * time.Second):
			t.Fatal("Run did not stop after cancel")
		}
	})

	t.Run("canceled context returns", func(t *testing.T) {
		w := New(Options{Features: activeFeatures(), Cache: cacheFunc(func(context.Context) error { return nil }), Interval: time.Hour, Logger: discardLogger()})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		w.Run(ctx)
	})
}
