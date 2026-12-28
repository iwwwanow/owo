package registry

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
)

var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrAlreadyExists   = errors.New("already exists")
	ErrNotFound        = errors.New("not found")
)

// Options configures the in-memory feature registry.
type Options struct {
	LeaseTTL         time.Duration
	Clock            func() time.Time
	DisabledFeatures map[string]bool
}

// Registry is the in-memory owner of service registrations, leases and
// computed feature availability.
type Registry struct {
	mu       sync.Mutex
	clock    func() time.Time
	leaseTTL time.Duration
	services map[string]*serviceRecord
}

type serviceRecord struct {
	service    string
	instanceID string
	features   []domain.Feature
	expiresAt  time.Time
	local      bool
}

// RegisterRequest describes one service registration.
type RegisterRequest struct {
	Service    string
	InstanceID string
	Features   []domain.Feature
}

// New creates a registry with local core features from the catalog.
func New(opts Options) *Registry {
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	if opts.LeaseTTL <= 0 {
		opts.LeaseTTL = config.DefaultFeatureLeaseTTL
	}
	r := &Registry{
		clock:    opts.Clock,
		leaseTTL: opts.LeaseTTL,
		services: make(map[string]*serviceRecord),
	}
	features := domain.Catalog(domain.ServiceCore)
	for i := range features {
		if opts.DisabledFeatures[features[i].ID] {
			features[i].Enabled = false
		}
	}
	r.services[domain.ServiceCore] = &serviceRecord{
		service:  domain.ServiceCore,
		features: cloneFeatures(features),
		local:    true,
	}
	return r
}

// NewFromEnv loads core feature settings from FEATURE_LEASE_TTL and
// OWO_DISABLED_FEATURES.
func NewFromEnv(getenv func(string) string, clock func() time.Time) (*Registry, error) {
	ttl, err := config.ParseFeatureLeaseTTL(getenv(config.EnvFeatureLeaseTTL))
	if err != nil {
		return nil, err
	}
	disabled, err := config.ParseDisabledFeatures(domain.ServiceCore, getenv(config.EnvDisabledFeatures))
	if err != nil {
		return nil, err
	}
	return New(Options{LeaseTTL: ttl, Clock: clock, DisabledFeatures: disabled}), nil
}

// Register stores a service registration and returns the lease TTL and the
// current feature statuses.
func (r *Registry) Register(req RegisterRequest) (time.Duration, []domain.FeatureStatus, error) {
	if req.Service == "" || req.InstanceID == "" {
		return 0, nil, fmt.Errorf("%w: service and instance_id are required", ErrInvalidArgument)
	}

	seen := make(map[string]bool, len(req.Features))
	for _, f := range req.Features {
		if f.ID == "" {
			return 0, nil, fmt.Errorf("%w: feature id is required", ErrInvalidArgument)
		}
		if seen[f.ID] {
			return 0, nil, fmt.Errorf("%w: duplicate feature id %q in registration", ErrInvalidArgument, f.ID)
		}
		seen[f.ID] = true
		for _, dep := range f.Requires {
			if dep.ID == "" {
				return 0, nil, fmt.Errorf("%w: required feature id is required", ErrInvalidArgument)
			}
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if existing, ok := r.services[req.Service]; ok && existing.local {
		return 0, nil, fmt.Errorf("%w: service %q is local", ErrAlreadyExists, req.Service)
	}
	// Feature ids stay owned by the last registration even after its lease
	// expires, so another service cannot take them over until this service
	// re-registers or unregisters.
	for _, rec := range r.services {
		if rec.service == req.Service {
			continue
		}
		for _, f := range rec.features {
			if seen[f.ID] {
				return 0, nil, fmt.Errorf("%w: feature id %q is owned by service %q", ErrAlreadyExists, f.ID, rec.service)
			}
		}
	}

	r.services[req.Service] = &serviceRecord{
		service:    req.Service,
		instanceID: req.InstanceID,
		features:   cloneFeatures(req.Features),
		expiresAt:  r.clock().Add(r.leaseTTL),
	}
	return r.leaseTTL, r.computeStatusesLocked(), nil
}

// Heartbeat renews an active service lease.
func (r *Registry) Heartbeat(service, instanceID string) (time.Duration, error) {
	if service == "" || instanceID == "" {
		return 0, fmt.Errorf("%w: service and instance_id are required", ErrInvalidArgument)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	rec, ok := r.services[service]
	now := r.clock()
	if !ok || rec.local || rec.instanceID != instanceID || !now.Before(rec.expiresAt) {
		return 0, fmt.Errorf("%w: active registration for service %q instance %q", ErrNotFound, service, instanceID)
	}
	rec.expiresAt = now.Add(r.leaseTTL)
	return r.leaseTTL, nil
}

// Unregister removes a matching registration. Unknown or stale instances are
// ignored without modifying the current registration.
func (r *Registry) Unregister(service, instanceID string) error {
	if service == "" || instanceID == "" {
		return fmt.Errorf("%w: service and instance_id are required", ErrInvalidArgument)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	rec, ok := r.services[service]
	if !ok || rec.local || rec.instanceID != instanceID {
		return nil
	}
	delete(r.services, service)
	return nil
}

// ListFeatures returns statuses of all features known to the registry.
func (r *Registry) ListFeatures() []domain.FeatureStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.computeStatusesLocked()
}

// Status returns the computed status for one feature id.
func (r *Registry) Status(featureID string) (domain.FeatureStatus, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, status := range r.computeStatusesLocked() {
		if status.ID == featureID {
			return status, true
		}
	}
	return domain.FeatureStatus{}, false
}

type featureEntry struct {
	feature     domain.Feature
	service     string
	leaseActive bool
}

func (r *Registry) computeStatusesLocked() []domain.FeatureStatus {
	now := r.clock()
	entries := make(map[string]featureEntry)
	for _, rec := range r.services {
		leaseActive := rec.local || now.Before(rec.expiresAt)
		for _, f := range rec.features {
			entries[f.ID] = featureEntry{
				feature:     f,
				service:     rec.service,
				leaseActive: leaseActive,
			}
		}
	}

	ids := make([]string, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	cyclic := findCycleIDs(entries)
	memo := make(map[string]domain.FeatureStatus, len(entries))
	statuses := make([]domain.FeatureStatus, 0, len(entries))
	for _, id := range ids {
		statuses = append(statuses, evaluateFeature(id, entries, cyclic, memo))
	}
	return statuses
}

func findCycleIDs(entries map[string]featureEntry) map[string]bool {
	cyclic := make(map[string]bool)
	for id := range entries {
		if reachesSelf(id, id, entries, make(map[string]bool)) {
			cyclic[id] = true
		}
	}
	return cyclic
}

func reachesSelf(start, current string, entries map[string]featureEntry, visited map[string]bool) bool {
	for _, req := range entries[current].feature.Requires {
		if _, ok := entries[req.ID]; !ok {
			continue
		}
		if req.ID == start {
			return true
		}
		if visited[req.ID] {
			continue
		}
		visited[req.ID] = true
		if reachesSelf(start, req.ID, entries, visited) {
			return true
		}
	}
	return false
}

func evaluateFeature(id string, entries map[string]featureEntry, cyclic map[string]bool, memo map[string]domain.FeatureStatus) domain.FeatureStatus {
	if status, ok := memo[id]; ok {
		return status
	}

	entry := entries[id]
	status := domain.FeatureStatus{
		ID:              entry.feature.ID,
		ContractVersion: entry.feature.ContractVersion,
		Requires:        slices.Clone(entry.feature.Requires),
		Enabled:         entry.feature.Enabled,
		State:           domain.FeatureStateActive,
		Service:         entry.service,
	}

	switch {
	case !entry.leaseActive:
		status.State = domain.FeatureStateInactive
		status.Reason = domain.FeatureReasonLeaseExpired
	case !entry.feature.Enabled:
		status.State = domain.FeatureStateInactive
		status.Reason = domain.FeatureReasonDisabled
	case cyclic[id]:
		status.State = domain.FeatureStateInactive
		status.Reason = domain.FeatureReasonDependencyCycle
	default:
		for _, req := range entry.feature.Requires {
			dep, ok := entries[req.ID]
			if !ok {
				status.State = domain.FeatureStateInactive
				status.Reason = domain.FeatureReasonUnknownDependency + ": " + req.ID
				break
			}
			if dep.feature.ContractVersion != req.ContractVersion {
				status.State = domain.FeatureStateInactive
				status.Reason = domain.FeatureReasonContractVersionMismatch + ": " + req.ID
				break
			}
			depStatus := evaluateFeature(req.ID, entries, cyclic, memo)
			if depStatus.State != domain.FeatureStateActive {
				status.State = domain.FeatureStateInactive
				status.Reason = domain.FeatureReasonDependencyInactive + ": " + req.ID
				break
			}
		}
	}

	memo[id] = status
	return status
}

func cloneFeatures(features []domain.Feature) []domain.Feature {
	out := slices.Clone(features)
	for i := range out {
		out[i].Requires = slices.Clone(out[i].Requires)
	}
	return out
}
