package domain

import (
	"reflect"
	"testing"
)

func featureReq(id string, version uint32) FeatureRequirement {
	return FeatureRequirement{ID: id, ContractVersion: version}
}

func TestFeatureCatalogMatchesPlan(t *testing.T) {
	want := map[string][]Feature{
		ServiceCore: {
			{ID: FeatureCoreContent, ContractVersion: 1, Enabled: true},
			{ID: FeatureCorePages, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreContent, 1)}, Enabled: true},
			{ID: FeatureCoreFiles, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreContent, 1)}, Enabled: true},
			{ID: FeatureCoreCache, ContractVersion: 1, Enabled: true},
			{ID: FeatureCoreBackup, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreContent, 1)}, Enabled: true},
			{ID: FeatureCoreSitemap, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreContent, 1)}, Enabled: true},
			{ID: FeatureCoreGit, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreContent, 1)}, Enabled: true},
			{ID: FeatureCoreExtensions, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreContent, 1)}, Enabled: true},
			{ID: FeatureCoreServerModules, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreExtensions, 1)}, Enabled: true},
			{ID: FeatureCoreEvents, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreContent, 1)}, Enabled: true},
			{ID: FeatureCoreScriptLibrary, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreExtensions, 1)}, Enabled: true},
		},
		ServiceRenderer: {
			{ID: FeatureRendererPages, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCorePages, 1)}, Enabled: true},
			{ID: FeatureRendererRobots, ContractVersion: 1, Enabled: true},
			{ID: FeatureRendererSitemap, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreSitemap, 1)}, Enabled: true},
		},
		ServiceGateway: {
			{ID: FeatureGatewayAssets, ContractVersion: 1, Enabled: true},
			{ID: FeatureGatewayPages, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureRendererPages, 1)}, Enabled: true},
			{ID: FeatureGatewayAPI, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCorePages, 1)}, Enabled: true},
			{ID: FeatureGatewayFiles, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreFiles, 1)}, Enabled: true},
			{ID: FeatureGatewayBackup, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreBackup, 1)}, Enabled: true},
			{ID: FeatureGatewayCache, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreCache, 1)}, Enabled: true},
			{ID: FeatureGatewayRobots, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureRendererRobots, 1)}, Enabled: true},
			{ID: FeatureGatewaySitemap, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureRendererSitemap, 1)}, Enabled: true},
			{ID: FeatureGatewayExtensions, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreExtensions, 1)}, Enabled: true},
			{ID: FeatureGatewayServerModules, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreServerModules, 1)}, Enabled: true},
			{ID: FeatureGatewayScriptLibrary, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureGatewayExtensions, 1), featureReq(FeatureCoreScriptLibrary, 1)}, Enabled: true},
		},
		ServiceWorker: {
			{ID: FeatureWorkerCacheCleanup, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreCache, 1)}, Enabled: true},
			{ID: FeatureWorkerGit, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreGit, 1)}, Enabled: true},
			{ID: FeatureWorkerPrivate, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreServerModules, 1)}, Enabled: true},
		},
		ServiceAdmin: {
			{ID: FeatureAdminPanel, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureCoreContent, 1)}, Enabled: true},
			{ID: FeatureAdminExtensions, ContractVersion: 1, Requires: []FeatureRequirement{featureReq(FeatureGatewayExtensions, 1)}, Enabled: true},
		},
	}

	for service, wantFeatures := range want {
		got := Catalog(service)
		if !reflect.DeepEqual(got, wantFeatures) {
			t.Errorf("Catalog(%q) = %#v, want %#v", service, got, wantFeatures)
		}
	}

	if got := Catalog("unknown"); got != nil {
		t.Errorf("Catalog(unknown) = %#v, want nil", got)
	}

	first := Catalog(ServiceCore)
	first[0].Enabled = false
	for i := range first {
		if len(first[i].Requires) > 0 {
			first[i].Requires[0].ID = "mutated"
		}
	}
	fresh := Catalog(ServiceCore)
	if !reflect.DeepEqual(fresh, want[ServiceCore]) {
		t.Errorf("Catalog copies must be isolated, got %#v", fresh)
	}
}

func TestKnownFeature(t *testing.T) {
	for _, service := range []string{ServiceCore, ServiceRenderer, ServiceGateway, ServiceWorker, ServiceAdmin} {
		for _, f := range Catalog(service) {
			if !KnownFeature(f.ID) {
				t.Errorf("KnownFeature(%q) = false, want true", f.ID)
			}
		}
	}
	if KnownFeature("core.missing") {
		t.Error("KnownFeature(core.missing) = true, want false")
	}
}
