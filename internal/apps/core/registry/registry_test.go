package registry

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Set(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func findStatus(t *testing.T, statuses []domain.FeatureStatus, id string) domain.FeatureStatus {
	t.Helper()
	for _, status := range statuses {
		if status.ID == id {
			return status
		}
	}
	t.Fatalf("feature status %q not found in %v", id, statuses)
	return domain.FeatureStatus{}
}

func hasFeature(statuses []domain.FeatureStatus, id string) bool {
	for _, status := range statuses {
		if status.ID == id {
			return true
		}
	}
	return false
}

func TestInitialCoreFeaturesActive(t *testing.T) {
	clock := newFakeClock()
	reg := New(Options{
		LeaseTTL:         10 * time.Second,
		Clock:            clock.Now,
		DisabledFeatures: map[string]bool{},
	})

	statuses := reg.ListFeatures()
	var ids []string
	active := 0
	for _, status := range statuses {
		ids = append(ids, status.ID)
		if status.Service != domain.ServiceCore {
			t.Errorf("feature %q service = %q, want core", status.ID, status.Service)
		}
		if !status.Enabled {
			if status.State != domain.FeatureStateInactive || status.Reason != domain.FeatureReasonDisabled {
				t.Errorf("reserved feature %q status = %+v, want inactive disabled", status.ID, status)
			}
			continue
		}
		active++
		if status.State != domain.FeatureStateActive || status.Reason != "" {
			t.Errorf("feature %q status = %+v, want active without reason", status.ID, status)
		}
		if status.ContractVersion != domain.FeatureContractVersion {
			t.Errorf("feature %q declaration = %+v", status.ID, status)
		}
	}
	if !slices.IsSorted(ids) {
		t.Errorf("status ids are not sorted: %v", ids)
	}
	if len(statuses) != 11 || active != 11 {
		t.Fatalf("core feature count = %d (active %d), want 11 (active 11)", len(statuses), active)
	}
	for _, activeFeature := range []string{
		domain.FeatureCoreServerModules, domain.FeatureCoreEvents, domain.FeatureCoreScriptLibrary,
	} {
		if status := findStatus(t, statuses, activeFeature); !status.Enabled || status.State != domain.FeatureStateActive {
			t.Errorf("active feature %q status = %+v", activeFeature, status)
		}
	}
	if hasFeature(statuses, domain.FeatureAdminPanel) {
		t.Error("admin.panel must not be listed before the admin service registers")
	}
	if hasFeature(statuses, domain.FeatureGatewayExtensions) || hasFeature(statuses, domain.FeatureGatewayScriptLibrary) || hasFeature(statuses, domain.FeatureGatewayServerModules) {
		t.Error("gateway features must not be listed before gateway registers")
	}
	ext := findStatus(t, statuses, domain.FeatureCoreExtensions)
	if ext.State != domain.FeatureStateActive || !ext.Enabled {
		t.Errorf("core.extensions = %+v, want active", ext)
	}

	status, ok := reg.Status(domain.FeatureCorePages)
	if !ok || status.State != domain.FeatureStateActive {
		t.Errorf("Status(core.pages) = %+v, %v", status, ok)
	}
	if _, ok := reg.Status("core.missing"); ok {
		t.Error("Status(core.missing) = true, want false")
	}
}

func TestNewDefaults(t *testing.T) {
	reg := New(Options{})
	ttl, statuses, err := reg.Register(RegisterRequest{
		Service:    "renderer",
		InstanceID: "r1",
		Features: []domain.Feature{{
			ID:              domain.FeatureRendererRobots,
			ContractVersion: domain.FeatureContractVersion,
			Enabled:         true,
		}},
	})
	if err != nil {
		t.Fatalf("Register error: %v", err)
	}
	if ttl != 30*time.Second {
		t.Errorf("ttl = %v, want 30s", ttl)
	}
	if got := findStatus(t, statuses, domain.FeatureRendererRobots); got.State != domain.FeatureStateActive {
		t.Errorf("renderer.robots = %+v, want active", got)
	}
}

func TestNewFromEnv(t *testing.T) {
	clock := newFakeClock()
	reg, err := NewFromEnv(envMap(nil), clock.Now)
	if err != nil {
		t.Fatalf("NewFromEnv defaults error: %v", err)
	}
	ttl, _, err := reg.Register(RegisterRequest{
		Service:    "renderer",
		InstanceID: "r1",
		Features:   domain.Catalog(domain.ServiceRenderer),
	})
	if err != nil {
		t.Fatalf("Register error: %v", err)
	}
	if ttl != 30*time.Second {
		t.Errorf("default lease TTL = %v, want 30s", ttl)
	}

	reg, err = NewFromEnv(envMap(map[string]string{
		config.EnvFeatureLeaseTTL:  "12s",
		config.EnvDisabledFeatures: "core.content, renderer.pages",
	}), clock.Now)
	if err != nil {
		t.Fatalf("NewFromEnv overrides error: %v", err)
	}
	ttl, _, err = reg.Register(RegisterRequest{
		Service:    "renderer",
		InstanceID: "r1",
		Features:   domain.Catalog(domain.ServiceRenderer),
	})
	if err != nil {
		t.Fatalf("Register error: %v", err)
	}
	if ttl != 12*time.Second {
		t.Errorf("override lease TTL = %v, want 12s", ttl)
	}
	statuses := reg.ListFeatures()
	content := findStatus(t, statuses, domain.FeatureCoreContent)
	if content.State != domain.FeatureStateInactive || content.Reason != domain.FeatureReasonDisabled || content.Enabled {
		t.Errorf("core.content = %+v, want disabled", content)
	}
	pages := findStatus(t, statuses, domain.FeatureCorePages)
	if pages.State != domain.FeatureStateInactive || pages.Reason != domain.FeatureReasonDependencyInactive+": "+domain.FeatureCoreContent {
		t.Errorf("core.pages = %+v, want dependency inactive", pages)
	}
	cache := findStatus(t, statuses, domain.FeatureCoreCache)
	if cache.State != domain.FeatureStateActive {
		t.Errorf("core.cache = %+v, want active", cache)
	}
	rendererPages := findStatus(t, statuses, domain.FeatureRendererPages)
	if rendererPages.State != domain.FeatureStateInactive || rendererPages.Reason != domain.FeatureReasonDependencyInactive+": "+domain.FeatureCorePages {
		t.Errorf("renderer.pages = %+v, want dependency inactive", rendererPages)
	}

	if _, err := NewFromEnv(envMap(map[string]string{config.EnvFeatureLeaseTTL: "bad"}), clock.Now); err == nil {
		t.Error("NewFromEnv invalid TTL expected error")
	}
	if _, err := NewFromEnv(envMap(map[string]string{config.EnvDisabledFeatures: "core.missing"}), clock.Now); err == nil {
		t.Error("NewFromEnv invalid disabled feature expected error")
	}
}

func envMap(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestFeatureDependenciesAndReasons(t *testing.T) {
	clock := newFakeClock()
	reg := New(Options{LeaseTTL: time.Minute, Clock: clock.Now})

	inactive := domain.Feature{ID: "svc.a.disabled", ContractVersion: 1, Enabled: false}
	_, statuses, err := reg.Register(RegisterRequest{
		Service:    "svc-a",
		InstanceID: "a1",
		Features: []domain.Feature{
			inactive,
			{
				ID: "svc.a.dependent", ContractVersion: 1, Enabled: true,
				Requires: []domain.FeatureRequirement{{ID: inactive.ID, ContractVersion: 1}},
			},
			{
				ID: "svc.a.missing", ContractVersion: 1, Enabled: true,
				Requires: []domain.FeatureRequirement{{ID: "svc.b.target", ContractVersion: 1}},
			},
			{
				ID: "svc.a.version", ContractVersion: 1, Enabled: true,
				Requires: []domain.FeatureRequirement{{ID: domain.FeatureCorePages, ContractVersion: 2}},
			},
			{
				ID: "svc.a.t1", ContractVersion: 1, Enabled: true,
				Requires: []domain.FeatureRequirement{{ID: "svc.a.t2", ContractVersion: 1}},
			},
			{
				ID: "svc.a.t2", ContractVersion: 1, Enabled: true,
				Requires: []domain.FeatureRequirement{{ID: "svc.b.ghost", ContractVersion: 1}},
			},
		},
	})
	if err != nil {
		t.Fatalf("Register svc-a error: %v", err)
	}
	assertStatus := func(statuses []domain.FeatureStatus, id string, state domain.FeatureState, reason string) {
		t.Helper()
		got := findStatus(t, statuses, id)
		if got.State != state || got.Reason != reason {
			t.Errorf("%s = %+v, want state %q reason %q", id, got, state, reason)
		}
	}
	assertStatus(statuses, "svc.a.disabled", domain.FeatureStateInactive, domain.FeatureReasonDisabled)
	assertStatus(statuses, "svc.a.dependent", domain.FeatureStateInactive, domain.FeatureReasonDependencyInactive+": svc.a.disabled")
	assertStatus(statuses, "svc.a.missing", domain.FeatureStateInactive, domain.FeatureReasonUnknownDependency+": svc.b.target")
	assertStatus(statuses, "svc.a.version", domain.FeatureStateInactive, domain.FeatureReasonContractVersionMismatch+": core.pages")
	assertStatus(statuses, "svc.a.t1", domain.FeatureStateInactive, domain.FeatureReasonDependencyInactive+": svc.a.t2")
	assertStatus(statuses, "svc.a.t2", domain.FeatureStateInactive, domain.FeatureReasonUnknownDependency+": svc.b.ghost")

	_, statuses, err = reg.Register(RegisterRequest{
		Service:    "svc-b",
		InstanceID: "b1",
		Features: []domain.Feature{
			{ID: "svc.b.target", ContractVersion: 1, Enabled: true},
			{ID: "svc.b.ghost", ContractVersion: 1, Enabled: true},
		},
	})
	if err != nil {
		t.Fatalf("Register svc-b error: %v", err)
	}
	assertStatus(statuses, "svc.a.missing", domain.FeatureStateActive, "")
	assertStatus(statuses, "svc.a.t2", domain.FeatureStateActive, "")
	assertStatus(statuses, "svc.a.t1", domain.FeatureStateActive, "")
	assertStatus(statuses, "svc.b.target", domain.FeatureStateActive, "")
	assertStatus(statuses, "svc.b.ghost", domain.FeatureStateActive, "")
}

func TestDependencyCycle(t *testing.T) {
	clock := newFakeClock()
	reg := New(Options{LeaseTTL: time.Minute, Clock: clock.Now})

	_, statuses, err := reg.Register(RegisterRequest{
		Service:    "cyclic",
		InstanceID: "c1",
		Features: []domain.Feature{
			{
				ID: "cyc.a", ContractVersion: 1, Enabled: true,
				Requires: []domain.FeatureRequirement{{ID: "cyc.b", ContractVersion: 1}},
			},
			{
				ID: "cyc.b", ContractVersion: 1, Enabled: true,
				Requires: []domain.FeatureRequirement{{ID: "cyc.a", ContractVersion: 1}},
			},
			{
				ID: "cyc.c", ContractVersion: 1, Enabled: true,
				Requires: []domain.FeatureRequirement{{ID: "cyc.a", ContractVersion: 1}},
			},
		},
	})
	if err != nil {
		t.Fatalf("Register cyclic error: %v", err)
	}
	for _, id := range []string{"cyc.a", "cyc.b"} {
		got := findStatus(t, statuses, id)
		if got.State != domain.FeatureStateInactive || got.Reason != domain.FeatureReasonDependencyCycle {
			t.Errorf("%s = %+v, want cycle inactive", id, got)
		}
	}
	c := findStatus(t, statuses, "cyc.c")
	if c.State != domain.FeatureStateInactive || c.Reason != domain.FeatureReasonDependencyInactive+": cyc.a" {
		t.Errorf("cyc.c = %+v, want dependency inactive", c)
	}
}

func TestLeaseHeartbeatReplacementAndUnregister(t *testing.T) {
	clock := newFakeClock()
	start := clock.Now()
	reg := New(Options{LeaseTTL: 5 * time.Second, Clock: clock.Now})

	ttl, statuses, err := reg.Register(RegisterRequest{
		Service:    domain.ServiceRenderer,
		InstanceID: "r1",
		Features:   domain.Catalog(domain.ServiceRenderer),
	})
	if err != nil {
		t.Fatalf("Register error: %v", err)
	}
	if ttl != 5*time.Second {
		t.Errorf("ttl = %v, want 5s", ttl)
	}
	if got := findStatus(t, statuses, domain.FeatureRendererPages); got.State != domain.FeatureStateActive {
		t.Errorf("renderer.pages = %+v, want active", got)
	}

	clock.Set(start.Add(4 * time.Second))
	ttl, err = reg.Heartbeat(domain.ServiceRenderer, "r1")
	if err != nil {
		t.Fatalf("Heartbeat error: %v", err)
	}
	if ttl != 5*time.Second {
		t.Errorf("heartbeat ttl = %v, want 5s", ttl)
	}

	clock.Set(start.Add(8 * time.Second))
	if got := findStatus(t, reg.ListFeatures(), domain.FeatureRendererPages); got.State != domain.FeatureStateActive {
		t.Errorf("renderer.pages after renewal = %+v, want active", got)
	}

	clock.Set(start.Add(9 * time.Second))
	statuses = reg.ListFeatures()
	for _, id := range []string{domain.FeatureRendererPages, domain.FeatureRendererRobots, domain.FeatureRendererSitemap} {
		got := findStatus(t, statuses, id)
		if got.State != domain.FeatureStateInactive || got.Reason != domain.FeatureReasonLeaseExpired {
			t.Errorf("%s after expiry = %+v, want lease expired", id, got)
		}
	}
	if _, err := reg.Heartbeat(domain.ServiceRenderer, "r1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Heartbeat after expiry err = %v, want ErrNotFound", err)
	}
	if _, _, err := reg.Register(RegisterRequest{
		Service:    "other",
		InstanceID: "o1",
		Features:   []domain.Feature{{ID: domain.FeatureRendererPages, ContractVersion: 1, Enabled: true}},
	}); !errors.Is(err, ErrAlreadyExists) {
		t.Errorf("expired owner feature takeover err = %v, want ErrAlreadyExists", err)
	}

	ttl, statuses, err = reg.Register(RegisterRequest{
		Service:    domain.ServiceRenderer,
		InstanceID: "r1",
		Features:   domain.Catalog(domain.ServiceRenderer),
	})
	if err != nil {
		t.Fatalf("Re-register after expiry error: %v", err)
	}
	if ttl != 5*time.Second || findStatus(t, statuses, domain.FeatureRendererPages).State != domain.FeatureStateActive {
		t.Errorf("Re-register after expiry = ttl %v statuses %v", ttl, statuses)
	}

	_, statuses, err = reg.Register(RegisterRequest{
		Service:    domain.ServiceRenderer,
		InstanceID: "r2",
		Features:   domain.Catalog(domain.ServiceRenderer),
	})
	if err != nil {
		t.Fatalf("Replacement register error: %v", err)
	}
	if findStatus(t, statuses, domain.FeatureRendererPages).State != domain.FeatureStateActive {
		t.Error("replacement registration should be active")
	}
	if _, err := reg.Heartbeat(domain.ServiceRenderer, "r1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("old instance Heartbeat err = %v, want ErrNotFound", err)
	}
	if err := reg.Unregister(domain.ServiceRenderer, "r1"); err != nil {
		t.Fatalf("old instance Unregister error: %v", err)
	}
	if _, err := reg.Heartbeat(domain.ServiceRenderer, "r2"); err != nil {
		t.Errorf("new instance Heartbeat after old unregister error: %v", err)
	}
	clock.Advance(2 * time.Second)
	if err := reg.Unregister(domain.ServiceRenderer, "r2"); err != nil {
		t.Fatalf("Unregister r2 error: %v", err)
	}
	if hasFeature(reg.ListFeatures(), domain.FeatureRendererPages) {
		t.Error("renderer feature still listed after unregister")
	}
	if _, ok := reg.Status(domain.FeatureRendererPages); ok {
		t.Error("Status(renderer.pages) still present after unregister")
	}
}

func TestRegisterValidationAndDuplicates(t *testing.T) {
	clock := newFakeClock()
	reg := New(Options{LeaseTTL: time.Minute, Clock: clock.Now})

	invalid := []RegisterRequest{
		{Service: "", InstanceID: "i", Features: []domain.Feature{{ID: "x", ContractVersion: 1, Enabled: true}}},
		{Service: "s", InstanceID: "", Features: []domain.Feature{{ID: "x", ContractVersion: 1, Enabled: true}}},
		{Service: "s", InstanceID: "i", Features: []domain.Feature{{ID: "", ContractVersion: 1, Enabled: true}}},
		{Service: "s", InstanceID: "i", Features: []domain.Feature{
			{ID: "dup", ContractVersion: 1, Enabled: true},
			{ID: "dup", ContractVersion: 1, Enabled: true},
		}},
		{Service: "s", InstanceID: "i", Features: []domain.Feature{{
			ID: "req", ContractVersion: 1, Enabled: true,
			Requires: []domain.FeatureRequirement{{ID: "", ContractVersion: 1}},
		}}},
	}
	for _, req := range invalid {
		if _, _, err := reg.Register(req); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("Register(%+v) err = %v, want ErrInvalidArgument", req, err)
		}
	}

	_, _, err := reg.Register(RegisterRequest{
		Service:    "svc-s1",
		InstanceID: "i1",
		Features: []domain.Feature{
			{ID: "s1.f", ContractVersion: 1, Enabled: true},
		},
	})
	if err != nil {
		t.Fatalf("Register svc-s1 error: %v", err)
	}
	if _, _, err := reg.Register(RegisterRequest{
		Service:    "svc-other",
		InstanceID: "o1",
		Features:   []domain.Feature{{ID: "s1.f", ContractVersion: 1, Enabled: true}},
	}); !errors.Is(err, ErrAlreadyExists) {
		t.Errorf("duplicate across services err = %v, want ErrAlreadyExists", err)
	}
	if got := findStatus(t, reg.ListFeatures(), "s1.f"); got.Service != "svc-s1" || got.State != domain.FeatureStateActive {
		t.Errorf("s1.f after rejected duplicate = %+v", got)
	}
	if _, err := reg.Heartbeat("svc-other", "o1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("rejected service registered unexpectedly: %v", err)
	}

	_, _, err = reg.Register(RegisterRequest{
		Service:    "svc-other",
		InstanceID: "o1",
		Features:   []domain.Feature{{ID: "other.f", ContractVersion: 1, Enabled: true}},
	})
	if err != nil {
		t.Fatalf("Register svc-other error: %v", err)
	}
	_, _, err = reg.Register(RegisterRequest{
		Service:    "svc-s1",
		InstanceID: "i2",
		Features: []domain.Feature{
			{ID: "s1.g", ContractVersion: 1, Enabled: true},
			{ID: "other.f", ContractVersion: 1, Enabled: true},
		},
	})
	if err != nil && !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("conflicting replacement err = %v, want ErrAlreadyExists", err)
	}
	if err == nil {
		t.Fatal("conflicting replacement unexpectedly succeeded")
	}
	if got, ok := reg.Status("s1.f"); !ok || got.State != domain.FeatureStateActive {
		t.Errorf("s1.f after rejected replacement = %+v, %v", got, ok)
	}
	if _, ok := reg.Status("s1.g"); ok {
		t.Error("s1.g appeared after rejected replacement")
	}
	if _, err := reg.Heartbeat("svc-s1", "i1"); err != nil {
		t.Errorf("old svc-s1 registration lost after rejected replacement: %v", err)
	}

	_, statuses, err := reg.Register(RegisterRequest{
		Service:    "svc-s1",
		InstanceID: "i2",
		Features:   []domain.Feature{{ID: "s1.g", ContractVersion: 1, Enabled: true}},
	})
	if err != nil {
		t.Fatalf("valid replacement error: %v", err)
	}
	if !hasFeature(statuses, "s1.g") || hasFeature(statuses, "s1.f") {
		t.Errorf("replacement statuses = %v, want s1.g without s1.f", statuses)
	}

	if _, _, err := reg.Register(RegisterRequest{
		Service:    domain.ServiceCore,
		InstanceID: "remote-core",
		Features:   []domain.Feature{{ID: "core.extra", ContractVersion: 1, Enabled: true}},
	}); !errors.Is(err, ErrAlreadyExists) {
		t.Errorf("remote core register err = %v, want ErrAlreadyExists", err)
	}
	if _, ok := reg.Status("core.extra"); ok {
		t.Error("remote core feature appeared in registry")
	}

	if _, _, err := reg.Register(RegisterRequest{Service: "empty", InstanceID: "e1"}); err != nil {
		t.Fatalf("Register empty service error: %v", err)
	}
	if _, err := reg.Heartbeat("empty", "e1"); err != nil {
		t.Errorf("Heartbeat empty service error: %v", err)
	}
}

func TestValidationErrors(t *testing.T) {
	clock := newFakeClock()
	reg := New(Options{LeaseTTL: time.Minute, Clock: clock.Now})

	if _, err := reg.Heartbeat("", "i"); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("Heartbeat empty service err = %v", err)
	}
	if _, err := reg.Heartbeat("s", ""); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("Heartbeat empty instance err = %v", err)
	}
	if _, err := reg.Heartbeat("unknown", "i"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Heartbeat unknown err = %v", err)
	}
	if _, err := reg.Heartbeat(domain.ServiceCore, "anything"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Heartbeat local core err = %v", err)
	}
	if err := reg.Unregister("", "i"); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("Unregister empty service err = %v", err)
	}
	if err := reg.Unregister("s", ""); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("Unregister empty instance err = %v", err)
	}
	if err := reg.Unregister("unknown", "i"); err != nil {
		t.Errorf("Unregister unknown err = %v", err)
	}
	if err := reg.Unregister(domain.ServiceCore, "anything"); err != nil {
		t.Errorf("Unregister local core err = %v", err)
	}
	if got := findStatus(t, reg.ListFeatures(), domain.FeatureCoreContent); got.State != domain.FeatureStateActive {
		t.Errorf("local core feature changed by unregister: %+v", got)
	}
}

func TestDisabledConfigAndLease(t *testing.T) {
	clock := newFakeClock()
	reg := New(Options{LeaseTTL: 5 * time.Second, Clock: clock.Now})
	disabled := domain.Feature{ID: "svc.feature", ContractVersion: 1, Enabled: false}
	_, statuses, err := reg.Register(RegisterRequest{
		Service:    "svc",
		InstanceID: "i1",
		Features:   []domain.Feature{disabled},
	})
	if err != nil {
		t.Fatalf("Register disabled error: %v", err)
	}
	if got := findStatus(t, statuses, "svc.feature"); got.State != domain.FeatureStateInactive ||
		got.Reason != domain.FeatureReasonDisabled {
		t.Errorf("disabled feature = %+v, want disabled reason", got)
	}

	clock.Advance(5 * time.Second)
	if got := findStatus(t, reg.ListFeatures(), "svc.feature"); got.State != domain.FeatureStateInactive ||
		got.Reason != domain.FeatureReasonLeaseExpired {
		t.Errorf("disabled feature after lease expiry = %+v, want lease expired reason", got)
	}

	enabled := disabled
	enabled.Enabled = true
	_, statuses, err = reg.Register(RegisterRequest{
		Service:    "svc",
		InstanceID: "i2",
		Features:   []domain.Feature{enabled},
	})
	if err != nil {
		t.Fatalf("Re-register enabled error: %v", err)
	}
	if got := findStatus(t, statuses, "svc.feature"); got.State != domain.FeatureStateActive || got.Reason != "" {
		t.Errorf("re-enabled feature = %+v, want active", got)
	}
}

func TestConcurrentDisabledAndLease(t *testing.T) {
	clock := newFakeClock()
	reg := New(Options{
		LeaseTTL:         5 * time.Second,
		Clock:            clock.Now,
		DisabledFeatures: map[string]bool{domain.FeatureCoreCache: true},
	})
	workerFeatures := domain.Catalog(domain.ServiceWorker)
	workerFeatures[0].Enabled = false

	var wg sync.WaitGroup
	for worker := 0; worker < 6; worker++ {
		worker := worker
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				instance := "w" + string(rune('a'+worker))
				switch (i + worker) % 5 {
				case 0:
					_, _, _ = reg.Register(RegisterRequest{
						Service:    domain.ServiceWorker,
						InstanceID: instance,
						Features:   workerFeatures,
					})
				case 1:
					_, _ = reg.Heartbeat(domain.ServiceWorker, instance)
				case 2:
					_ = reg.Unregister(domain.ServiceWorker, instance)
				case 3:
					_ = reg.ListFeatures()
				case 4:
					clock.Advance(2 * time.Second)
				}
				for _, status := range reg.ListFeatures() {
					if status.State != domain.FeatureStateActive && status.Reason == "" {
						t.Errorf("inactive feature %q without reason", status.ID)
					}
				}
			}
		}()
	}
	wg.Wait()

	_, _, err := reg.Register(RegisterRequest{
		Service:    domain.ServiceWorker,
		InstanceID: "final",
		Features:   workerFeatures,
	})
	if err != nil {
		t.Fatalf("final Register error: %v", err)
	}
	status := findStatus(t, reg.ListFeatures(), domain.FeatureWorkerCacheCleanup)
	if status.State != domain.FeatureStateInactive || status.Reason != domain.FeatureReasonDisabled {
		t.Errorf("worker.cache-cleanup = %+v, want disabled", status)
	}
}

func TestAdminFeaturesActivateWhenAdminRegisters(t *testing.T) {
	clock := newFakeClock()
	reg := New(Options{LeaseTTL: time.Minute, Clock: clock.Now})
	if _, ok := reg.Status(domain.FeatureAdminPanel); ok {
		t.Fatal("admin.panel must not be listed before the admin service registers")
	}
	_, statuses, err := reg.Register(RegisterRequest{
		Service:    domain.ServiceAdmin,
		InstanceID: "a1",
		Features:   domain.Catalog(domain.ServiceAdmin),
	})
	if err != nil {
		t.Fatalf("register admin: %v", err)
	}
	panel := findStatus(t, statuses, domain.FeatureAdminPanel)
	if panel.State != domain.FeatureStateActive || !panel.Enabled {
		t.Errorf("admin.panel = %+v, want active", panel)
	}
	extensions := findStatus(t, statuses, domain.FeatureAdminExtensions)
	if extensions.State != domain.FeatureStateInactive || !extensions.Enabled || extensions.Reason != domain.FeatureReasonUnknownDependency+": "+domain.FeatureGatewayExtensions {
		t.Errorf("admin.extensions = %+v, want inactive without gateway", extensions)
	}
	// Registering admin does not change core server modules activation.
	got := findStatus(t, statuses, domain.FeatureCoreServerModules)
	if got.State != domain.FeatureStateActive || !got.Enabled {
		t.Errorf("core.server-modules = %+v, want active", got)
	}
}
