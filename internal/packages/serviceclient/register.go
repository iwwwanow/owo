package serviceclient

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"time"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
)

const (
	defaultInitialBackoff    = 200 * time.Millisecond
	defaultMaxBackoff        = 5 * time.Second
	defaultUnregisterTimeout = 2 * time.Second
)

var randRead = rand.Read

// NewInstanceID returns a random service instance identifier.
func NewInstanceID() string {
	var b [16]byte
	if _, err := randRead(b[:]); err != nil {
		return fmt.Sprintf("instance-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// RegistrarOptions configures the service registration loop.
type RegistrarOptions struct {
	Registry          contracts.ServiceRegistryClient
	Service           string
	InstanceID        string
	Features          []domain.Feature
	Logger            *slog.Logger
	InitialBackoff    time.Duration
	MaxBackoff        time.Duration
	UnregisterTimeout time.Duration
}

// Registrar keeps a service registration alive with heartbeats and
// re-registers with backoff after core restarts or errors.
type Registrar struct {
	registry          contracts.ServiceRegistryClient
	service           string
	instanceID        string
	features          []*contracts.Feature
	logger            *slog.Logger
	initialBackoff    time.Duration
	maxBackoff        time.Duration
	unregisterTimeout time.Duration
}

// NewRegistrar creates a registration loop with defaults.
func NewRegistrar(opts RegistrarOptions) *Registrar {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.InitialBackoff <= 0 {
		opts.InitialBackoff = defaultInitialBackoff
	}
	if opts.MaxBackoff <= 0 {
		opts.MaxBackoff = defaultMaxBackoff
	}
	if opts.UnregisterTimeout <= 0 {
		opts.UnregisterTimeout = defaultUnregisterTimeout
	}
	if opts.InstanceID == "" {
		opts.InstanceID = NewInstanceID()
	}
	return &Registrar{
		registry:          opts.Registry,
		service:           opts.Service,
		instanceID:        opts.InstanceID,
		features:          FeaturesToProto(opts.Features),
		logger:            opts.Logger,
		initialBackoff:    opts.InitialBackoff,
		maxBackoff:        opts.MaxBackoff,
		unregisterTimeout: opts.UnregisterTimeout,
	}
}

// InstanceID returns the instance id published by this registrar.
func (r *Registrar) InstanceID() string {
	return r.instanceID
}

// Run registers the service, sends heartbeats and re-registers on errors until
// ctx is canceled. It unregisters on exit.
func (r *Registrar) Run(ctx context.Context) {
	defer r.unregister()
	backoff := r.initialBackoff
	for {
		if ctx.Err() != nil {
			return
		}
		resp, err := r.registry.RegisterService(ctx, &contracts.RegisterServiceRequest{
			Service:    r.service,
			InstanceId: r.instanceID,
			Features:   r.features,
		})
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			r.logger.Warn("service registration failed", "service", r.service, "error", err)
			if !sleepContext(ctx, backoff) {
				return
			}
			backoff = min(backoff*2, r.maxBackoff)
			continue
		}
		backoff = r.initialBackoff

		ttl := config.DefaultFeatureLeaseTTL
		if resp.GetLeaseTtl() != nil {
			if d := resp.GetLeaseTtl().AsDuration(); d > 0 {
				ttl = d
			}
		}
		interval := ttl / 3
		if interval <= 0 {
			interval = time.Millisecond
		}

		reRegister := false
		for !reRegister {
			timer := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			_, err := r.registry.Heartbeat(ctx, &contracts.HeartbeatRequest{
				Service:    r.service,
				InstanceId: r.instanceID,
			})
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				r.logger.Warn("service heartbeat failed", "service", r.service, "error", err)
				backoff = r.initialBackoff
				if !sleepContext(ctx, backoff) {
					return
				}
				backoff = min(backoff*2, r.maxBackoff)
				reRegister = true
			}
		}
	}
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (r *Registrar) unregister() {
	ctx, cancel := context.WithTimeout(context.Background(), r.unregisterTimeout)
	defer cancel()
	if _, err := r.registry.Unregister(ctx, &contracts.UnregisterRequest{
		Service:    r.service,
		InstanceId: r.instanceID,
	}); err != nil {
		r.logger.Warn("service unregister failed", "service", r.service, "error", err)
	}
}
