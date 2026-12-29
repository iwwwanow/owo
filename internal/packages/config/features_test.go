package config

import (
	"reflect"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

func TestParseFeatureLeaseTTL(t *testing.T) {
	ttl, err := ParseFeatureLeaseTTL("")
	if err != nil {
		t.Fatalf("ParseFeatureLeaseTTL default error: %v", err)
	}
	if ttl != 30*time.Second {
		t.Errorf("default lease TTL = %v, want 30s", ttl)
	}

	ttl, err = ParseFeatureLeaseTTL("45s")
	if err != nil {
		t.Fatalf("ParseFeatureLeaseTTL valid error: %v", err)
	}
	if ttl != 45*time.Second {
		t.Errorf("lease TTL = %v, want 45s", ttl)
	}

	for _, raw := range []string{"bad", "0s", "-1s"} {
		if _, err := ParseFeatureLeaseTTL(raw); err == nil {
			t.Errorf("ParseFeatureLeaseTTL(%q) expected error", raw)
		}
	}
}

func TestParseDisabledFeatures(t *testing.T) {
	disabled, err := ParseDisabledFeatures(domain.ServiceCore, "")
	if err != nil {
		t.Fatalf("empty ParseDisabledFeatures error: %v", err)
	}
	if len(disabled) != 0 {
		t.Errorf("empty disabled = %v, want empty", disabled)
	}

	disabled, err = ParseDisabledFeatures(domain.ServiceCore, " core.pages , core.pages, gateway.pages ")
	if err != nil {
		t.Fatalf("ParseDisabledFeatures own/foreign error: %v", err)
	}
	want := map[string]bool{domain.FeatureCorePages: true}
	if !reflect.DeepEqual(disabled, want) {
		t.Errorf("disabled = %v, want %v", disabled, want)
	}

	disabled, err = ParseDisabledFeatures(domain.ServiceCore, "core.server-modules, core.events, admin.panel")
	if err != nil {
		t.Fatalf("ParseDisabledFeatures reserved/foreign error: %v", err)
	}
	wantReserved := map[string]bool{domain.FeatureCoreServerModules: true, domain.FeatureCoreEvents: true}
	if !reflect.DeepEqual(disabled, wantReserved) {
		t.Errorf("reserved disabled = %v, want %v", disabled, wantReserved)
	}
	disabled, err = ParseDisabledFeatures(domain.ServiceAdmin, "admin.panel")
	if err != nil {
		t.Fatalf("ParseDisabledFeatures admin error: %v", err)
	}
	if !disabled[domain.FeatureAdminPanel] {
		t.Errorf("admin disabled = %v", disabled)
	}

	if _, err := ParseDisabledFeatures(domain.ServiceCore, "core.missing"); err == nil {
		t.Error("ParseDisabledFeatures unknown id expected error")
	}
	for _, raw := range []string{"core.pages,", ",core.pages", " "} {
		if _, err := ParseDisabledFeatures(domain.ServiceCore, raw); err == nil {
			t.Errorf("ParseDisabledFeatures(%q) expected empty-id error", raw)
		}
	}
}
