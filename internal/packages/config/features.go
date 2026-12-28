package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

const (
	EnvDisabledFeatures = "OWO_DISABLED_FEATURES"
	EnvFeatureLeaseTTL  = "FEATURE_LEASE_TTL"

	DefaultFeatureLeaseTTL = 30 * time.Second
)

// ParseFeatureLeaseTTL parses FEATURE_LEASE_TTL, defaulting to 30s.
func ParseFeatureLeaseTTL(raw string) (time.Duration, error) {
	return ParsePositiveDuration(EnvFeatureLeaseTTL, raw, DefaultFeatureLeaseTTL)
}

// ParseDisabledFeatures parses OWO_DISABLED_FEATURES for one service. Own
// feature ids are disabled; ids belonging to other services are ignored; ids
// unknown to the whole catalog are startup errors.
func ParseDisabledFeatures(service, raw string) (map[string]bool, error) {
	disabled := make(map[string]bool)
	if raw == "" {
		return disabled, nil
	}

	own := make(map[string]bool)
	for _, f := range domain.Catalog(service) {
		own[f.ID] = true
	}

	for _, token := range strings.Split(raw, ",") {
		id := strings.TrimSpace(token)
		if id == "" {
			return nil, fmt.Errorf("invalid %s: empty feature id", EnvDisabledFeatures)
		}
		if own[id] {
			disabled[id] = true
			continue
		}
		if domain.KnownFeature(id) {
			continue
		}
		return nil, fmt.Errorf("unknown feature id %q in %s for service %q", id, EnvDisabledFeatures, service)
	}

	return disabled, nil
}
