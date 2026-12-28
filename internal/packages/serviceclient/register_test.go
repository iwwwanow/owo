package serviceclient

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
)

type fakeRegistryClient struct {
	registerFn   func(context.Context, *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error)
	heartbeatFn  func(context.Context, *contracts.HeartbeatRequest) (*contracts.HeartbeatResponse, error)
	unregisterFn func(context.Context, *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error)
	listFn       func(context.Context, *contracts.ListFeaturesRequest) (*contracts.ListFeaturesResponse, error)
}

func (f *fakeRegistryClient) RegisterService(ctx context.Context, req *contracts.RegisterServiceRequest, _ ...grpc.CallOption) (*contracts.RegisterServiceResponse, error) {
	if f.registerFn != nil {
		return f.registerFn(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func (f *fakeRegistryClient) Heartbeat(ctx context.Context, req *contracts.HeartbeatRequest, _ ...grpc.CallOption) (*contracts.HeartbeatResponse, error) {
	if f.heartbeatFn != nil {
		return f.heartbeatFn(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func (f *fakeRegistryClient) Unregister(ctx context.Context, req *contracts.UnregisterRequest, _ ...grpc.CallOption) (*contracts.UnregisterResponse, error) {
	if f.unregisterFn != nil {
		return f.unregisterFn(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func (f *fakeRegistryClient) ListFeatures(ctx context.Context, req *contracts.ListFeaturesRequest, _ ...grpc.CallOption) (*contracts.ListFeaturesResponse, error) {
	if f.listFn != nil {
		return f.listFn(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for channel value")
		var zero T
		return zero
	}
}

func waitDone(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Run to stop")
	}
}

func TestNewInstanceID(t *testing.T) {
	id := NewInstanceID()
	if len(id) != 32 {
		t.Errorf("instance id length = %d, want 32", len(id))
	}
	other := NewInstanceID()
	if id == other {
		t.Error("consecutive instance ids are equal")
	}

	old := randRead
	randRead = func([]byte) (int, error) { return 0, errors.New("no entropy") }
	t.Cleanup(func() { randRead = old })
	if fallback := NewInstanceID(); !strings.HasPrefix(fallback, "instance-") {
		t.Errorf("fallback id = %q", fallback)
	}
}

func TestNewRegistrarDefaultsAndOptions(t *testing.T) {
	features := []domain.Feature{{ID: domain.FeatureRendererPages, ContractVersion: 1, Enabled: true}}
	r := NewRegistrar(RegistrarOptions{
		Registry: &fakeRegistryClient{},
		Service:  domain.ServiceRenderer,
		Features: features,
	})
	if r.logger == nil || r.initialBackoff != defaultInitialBackoff ||
		r.maxBackoff != defaultMaxBackoff || r.unregisterTimeout != defaultUnregisterTimeout ||
		len(r.instanceID) != 32 || r.InstanceID() != r.instanceID {
		t.Errorf("registrar defaults = %+v", r)
	}
	if len(r.features) != 1 || r.features[0].GetId() != domain.FeatureRendererPages {
		t.Errorf("registrar features = %+v", r.features)
	}

	logger := discardLogger()
	custom := NewRegistrar(RegistrarOptions{
		Registry:          &fakeRegistryClient{},
		Service:           domain.ServiceGateway,
		InstanceID:        "custom",
		Logger:            logger,
		InitialBackoff:    time.Millisecond,
		MaxBackoff:        2 * time.Millisecond,
		UnregisterTimeout: 3 * time.Millisecond,
	})
	if custom.logger != logger || custom.instanceID != "custom" ||
		custom.initialBackoff != time.Millisecond || custom.maxBackoff != 2*time.Millisecond ||
		custom.unregisterTimeout != 3*time.Millisecond {
		t.Errorf("custom registrar = %+v", custom)
	}
}

func TestRegistrarRunHeartbeatAndUnregister(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	registerCh := make(chan *contracts.RegisterServiceRequest, 4)
	heartbeatCh := make(chan *contracts.HeartbeatRequest, 4)
	unregisterCh := make(chan *contracts.UnregisterRequest, 1)
	registry := &fakeRegistryClient{
		registerFn: func(_ context.Context, req *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error) {
			registerCh <- req
			return &contracts.RegisterServiceResponse{LeaseTtl: durationpb.New(12 * time.Millisecond)}, nil
		},
		heartbeatFn: func(_ context.Context, req *contracts.HeartbeatRequest) (*contracts.HeartbeatResponse, error) {
			heartbeatCh <- req
			return &contracts.HeartbeatResponse{LeaseTtl: durationpb.New(12 * time.Millisecond)}, nil
		},
		unregisterFn: func(_ context.Context, req *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error) {
			unregisterCh <- req
			return &contracts.UnregisterResponse{}, nil
		},
	}
	r := NewRegistrar(RegistrarOptions{
		Registry: registry, Service: domain.ServiceRenderer, InstanceID: "r1",
		Features:       domain.Catalog(domain.ServiceRenderer),
		Logger:         discardLogger(),
		InitialBackoff: time.Millisecond, MaxBackoff: 2 * time.Millisecond,
		UnregisterTimeout: 50 * time.Millisecond,
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.Run(ctx)
	}()

	regReq := receive(t, registerCh)
	if regReq.GetService() != domain.ServiceRenderer || regReq.GetInstanceId() != "r1" ||
		len(regReq.GetFeatures()) != len(domain.Catalog(domain.ServiceRenderer)) {
		t.Errorf("register request = %+v", regReq)
	}
	hbReq := receive(t, heartbeatCh)
	if hbReq.GetService() != domain.ServiceRenderer || hbReq.GetInstanceId() != "r1" {
		t.Errorf("heartbeat request = %+v", hbReq)
	}
	cancel()
	waitDone(t, done)
	unregReq := receive(t, unregisterCh)
	if unregReq.GetService() != domain.ServiceRenderer || unregReq.GetInstanceId() != "r1" {
		t.Errorf("unregister request = %+v", unregReq)
	}
}

func TestRegistrarRunCanceledBeforeStartAndUnregisterError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var mu sync.Mutex
	registerCalled := false
	unregisterCalled := false
	registry := &fakeRegistryClient{
		registerFn: func(context.Context, *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error) {
			mu.Lock()
			registerCalled = true
			mu.Unlock()
			return nil, nil
		},
		unregisterFn: func(context.Context, *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error) {
			mu.Lock()
			unregisterCalled = true
			mu.Unlock()
			return nil, status.Error(codes.Unavailable, "unregister failed")
		},
	}
	r := NewRegistrar(RegistrarOptions{
		Registry: registry, Service: domain.ServiceRenderer, InstanceID: "r1",
		Logger: discardLogger(), UnregisterTimeout: 50 * time.Millisecond,
	})
	r.Run(ctx)
	mu.Lock()
	defer mu.Unlock()
	if registerCalled {
		t.Error("RegisterService called with canceled context")
	}
	if !unregisterCalled {
		t.Error("Unregister not called on exit")
	}
}

func TestRegistrarRunRegisterErrors(t *testing.T) {
	t.Run("cancel during backoff", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		registerCalled := make(chan struct{}, 1)
		registry := &fakeRegistryClient{
			registerFn: func(context.Context, *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error) {
				select {
				case registerCalled <- struct{}{}:
				default:
				}
				return nil, status.Error(codes.Unavailable, "down")
			},
			unregisterFn: func(context.Context, *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error) {
				return &contracts.UnregisterResponse{}, nil
			},
		}
		r := NewRegistrar(RegistrarOptions{
			Registry: registry, Service: domain.ServiceWorker, InstanceID: "w1",
			Logger: discardLogger(), InitialBackoff: time.Hour, MaxBackoff: time.Hour,
			UnregisterTimeout: 50 * time.Millisecond,
		})
		done := make(chan struct{})
		go func() {
			defer close(done)
			r.Run(ctx)
		}()
		receive(t, registerCalled)
		cancel()
		waitDone(t, done)
	})

	t.Run("register returns after cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		registry := &fakeRegistryClient{
			registerFn: func(ctx context.Context, _ *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error) {
				close(started)
				<-ctx.Done()
				return nil, ctx.Err()
			},
			unregisterFn: func(context.Context, *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error) {
				return &contracts.UnregisterResponse{}, nil
			},
		}
		r := NewRegistrar(RegistrarOptions{
			Registry: registry, Service: domain.ServiceWorker, InstanceID: "w1",
			Logger: discardLogger(), UnregisterTimeout: 50 * time.Millisecond,
		})
		done := make(chan struct{})
		go func() {
			defer close(done)
			r.Run(ctx)
		}()
		receive(t, started)
		cancel()
		waitDone(t, done)
	})
}

func TestRegistrarRunRetryAndHeartbeatError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	registerCh := make(chan int, 8)
	heartbeatCh := make(chan int, 8)
	unregisterCh := make(chan struct{}, 1)
	var mu sync.Mutex
	registers := 0
	heartbeats := 0
	registry := &fakeRegistryClient{
		registerFn: func(context.Context, *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error) {
			mu.Lock()
			registers++
			n := registers
			mu.Unlock()
			registerCh <- n
			if n == 1 {
				return nil, status.Error(codes.Unavailable, "down")
			}
			return &contracts.RegisterServiceResponse{LeaseTtl: durationpb.New(9 * time.Millisecond)}, nil
		},
		heartbeatFn: func(context.Context, *contracts.HeartbeatRequest) (*contracts.HeartbeatResponse, error) {
			mu.Lock()
			heartbeats++
			n := heartbeats
			mu.Unlock()
			heartbeatCh <- n
			if n == 1 {
				return nil, status.Error(codes.NotFound, "expired")
			}
			return &contracts.HeartbeatResponse{LeaseTtl: durationpb.New(9 * time.Millisecond)}, nil
		},
		unregisterFn: func(context.Context, *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error) {
			unregisterCh <- struct{}{}
			return &contracts.UnregisterResponse{}, nil
		},
	}
	r := NewRegistrar(RegistrarOptions{
		Registry: registry, Service: domain.ServiceGateway, InstanceID: "g1",
		Logger: discardLogger(), InitialBackoff: time.Millisecond, MaxBackoff: 2 * time.Millisecond,
		UnregisterTimeout: 50 * time.Millisecond,
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.Run(ctx)
	}()

	if n := receive(t, registerCh); n != 1 {
		t.Fatalf("register call = %d, want 1", n)
	}
	if n := receive(t, registerCh); n != 2 {
		t.Fatalf("register call = %d, want 2", n)
	}
	if n := receive(t, heartbeatCh); n != 1 {
		t.Fatalf("heartbeat call = %d, want 1", n)
	}
	if n := receive(t, registerCh); n != 3 {
		t.Fatalf("register call = %d, want 3", n)
	}
	if n := receive(t, heartbeatCh); n != 2 {
		t.Fatalf("heartbeat call = %d, want 2", n)
	}
	cancel()
	waitDone(t, done)
	receive(t, unregisterCh)
}

func TestRegistrarRunCancelDuringHeartbeatBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	heartbeatCalled := make(chan struct{}, 1)
	registry := &fakeRegistryClient{
		registerFn: func(context.Context, *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error) {
			return &contracts.RegisterServiceResponse{LeaseTtl: durationpb.New(3 * time.Millisecond)}, nil
		},
		heartbeatFn: func(context.Context, *contracts.HeartbeatRequest) (*contracts.HeartbeatResponse, error) {
			select {
			case heartbeatCalled <- struct{}{}:
			default:
			}
			return nil, status.Error(codes.NotFound, "expired")
		},
		unregisterFn: func(context.Context, *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error) {
			return &contracts.UnregisterResponse{}, nil
		},
	}
	r := NewRegistrar(RegistrarOptions{
		Registry: registry, Service: domain.ServiceWorker, InstanceID: "w1",
		Logger: discardLogger(), InitialBackoff: time.Hour, MaxBackoff: time.Hour,
		UnregisterTimeout: 50 * time.Millisecond,
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.Run(ctx)
	}()
	receive(t, heartbeatCalled)
	cancel()
	waitDone(t, done)
}

func TestRegistrarRunHeartbeatCanceledAndLeaseFallbacks(t *testing.T) {
	t.Run("heartbeat canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		registry := &fakeRegistryClient{
			registerFn: func(context.Context, *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error) {
				return &contracts.RegisterServiceResponse{LeaseTtl: durationpb.New(6 * time.Millisecond)}, nil
			},
			heartbeatFn: func(ctx context.Context, _ *contracts.HeartbeatRequest) (*contracts.HeartbeatResponse, error) {
				close(started)
				<-ctx.Done()
				return nil, ctx.Err()
			},
			unregisterFn: func(context.Context, *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error) {
				return &contracts.UnregisterResponse{}, nil
			},
		}
		r := NewRegistrar(RegistrarOptions{
			Registry: registry, Service: domain.ServiceWorker, InstanceID: "w1",
			Logger: discardLogger(), UnregisterTimeout: 50 * time.Millisecond,
		})
		done := make(chan struct{})
		go func() {
			defer close(done)
			r.Run(ctx)
		}()
		receive(t, started)
		cancel()
		waitDone(t, done)
	})

	t.Run("tiny lease ttl", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		heartbeatCh := make(chan struct{}, 1)
		registry := &fakeRegistryClient{
			registerFn: func(context.Context, *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error) {
				return &contracts.RegisterServiceResponse{LeaseTtl: durationpb.New(time.Nanosecond)}, nil
			},
			heartbeatFn: func(context.Context, *contracts.HeartbeatRequest) (*contracts.HeartbeatResponse, error) {
				heartbeatCh <- struct{}{}
				return &contracts.HeartbeatResponse{}, nil
			},
			unregisterFn: func(context.Context, *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error) {
				return &contracts.UnregisterResponse{}, nil
			},
		}
		r := NewRegistrar(RegistrarOptions{
			Registry: registry, Service: domain.ServiceWorker, InstanceID: "w1",
			Logger: discardLogger(), UnregisterTimeout: 50 * time.Millisecond,
		})
		done := make(chan struct{})
		go func() {
			defer close(done)
			r.Run(ctx)
		}()
		receive(t, heartbeatCh)
		cancel()
		waitDone(t, done)
	})

	t.Run("nil lease ttl", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		registered := make(chan struct{}, 1)
		registry := &fakeRegistryClient{
			registerFn: func(context.Context, *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error) {
				select {
				case registered <- struct{}{}:
				default:
				}
				return &contracts.RegisterServiceResponse{}, nil
			},
			unregisterFn: func(context.Context, *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error) {
				return &contracts.UnregisterResponse{}, nil
			},
		}
		r := NewRegistrar(RegistrarOptions{
			Registry: registry, Service: domain.ServiceWorker, InstanceID: "w1",
			Logger: discardLogger(), UnregisterTimeout: 50 * time.Millisecond,
		})
		done := make(chan struct{})
		go func() {
			defer close(done)
			r.Run(ctx)
		}()
		receive(t, registered)
		cancel()
		waitDone(t, done)
	})
}
