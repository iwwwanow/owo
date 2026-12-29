package domain

import "slices"

// FeatureContractVersion is the contract version implemented by every service
// in the initial feature catalog.
const FeatureContractVersion uint32 = 1

// Service names that own features in the registry.
const (
	ServiceCore     = "core"
	ServiceRenderer = "renderer"
	ServiceGateway  = "gateway"
	ServiceWorker   = "worker"
	ServiceAdmin    = "admin"
)

// Feature identifiers from the initial catalog.
const (
	FeatureCoreContent = "core.content"
	FeatureCorePages   = "core.pages"
	FeatureCoreFiles   = "core.files"
	FeatureCoreCache   = "core.cache"
	FeatureCoreBackup  = "core.backup"
	FeatureCoreSitemap = "core.sitemap"
	FeatureCoreGit     = "core.git"

	FeatureCoreExtensions    = "core.extensions"
	FeatureCoreServerModules = "core.server-modules"
	FeatureCoreEvents        = "core.events"
	FeatureCoreScriptLibrary = "core.script-library"

	FeatureRendererPages   = "renderer.pages"
	FeatureRendererRobots  = "renderer.robots"
	FeatureRendererSitemap = "renderer.sitemap"

	FeatureGatewayAssets        = "gateway.assets"
	FeatureGatewayPages         = "gateway.pages"
	FeatureGatewayAPI           = "gateway.api"
	FeatureGatewayFiles         = "gateway.files"
	FeatureGatewayBackup        = "gateway.backup"
	FeatureGatewayCache         = "gateway.cache"
	FeatureGatewayRobots        = "gateway.robots"
	FeatureGatewaySitemap       = "gateway.sitemap"
	FeatureGatewayExtensions    = "gateway.extensions"
	FeatureGatewayScriptLibrary = "gateway.script-library"
	FeatureGatewayServerModules = "gateway.server-modules"

	FeatureWorkerCacheCleanup = "worker.cache-cleanup"
	FeatureWorkerGit          = "worker.git"
	FeatureWorkerPrivate      = "worker.private"

	FeatureAdminPanel = "admin.panel"
)

// FeatureState is the runtime availability of a feature.
type FeatureState string

const (
	FeatureStateActive   FeatureState = "active"
	FeatureStateInactive FeatureState = "inactive"
)

// FeatureRequirement references a required feature and the contract version
// the requiring feature expects from it.
type FeatureRequirement struct {
	ID              string
	ContractVersion uint32
}

// Feature is a feature declaration published by a service.
type Feature struct {
	ID              string
	ContractVersion uint32
	Requires        []FeatureRequirement
	Enabled         bool
}

// FeatureStatus is the core-computed runtime state of a feature.
type FeatureStatus struct {
	ID              string
	ContractVersion uint32
	Requires        []FeatureRequirement
	Enabled         bool
	State           FeatureState
	Reason          string
	Service         string
}

// Inactive reasons reported by the feature registry.
const (
	FeatureReasonDisabled                = "disabled by config"
	FeatureReasonLeaseExpired            = "service lease expired"
	FeatureReasonUnknownDependency       = "unknown dependency"
	FeatureReasonDependencyCycle         = "dependency cycle"
	FeatureReasonContractVersionMismatch = "contract version mismatch"
	FeatureReasonDependencyInactive      = "dependency inactive"
)

func requires(ids ...string) []FeatureRequirement {
	if len(ids) == 0 {
		return nil
	}
	out := make([]FeatureRequirement, len(ids))
	for i, id := range ids {
		out[i] = FeatureRequirement{ID: id, ContractVersion: FeatureContractVersion}
	}
	return out
}

func feature(id string, deps ...string) Feature {
	return Feature{
		ID:              id,
		ContractVersion: FeatureContractVersion,
		Requires:        requires(deps...),
		Enabled:         true,
	}
}

func reservedFeature(id string, deps ...string) Feature {
	f := feature(id, deps...)
	f.Enabled = false
	return f
}

var featureCatalog = map[string][]Feature{
	ServiceCore: {
		feature(FeatureCoreContent),
		feature(FeatureCorePages, FeatureCoreContent),
		feature(FeatureCoreFiles, FeatureCoreContent),
		feature(FeatureCoreCache),
		feature(FeatureCoreBackup, FeatureCoreContent),
		feature(FeatureCoreSitemap, FeatureCoreContent),
		feature(FeatureCoreGit, FeatureCoreContent),
		feature(FeatureCoreExtensions, FeatureCoreContent),
		feature(FeatureCoreServerModules, FeatureCoreExtensions),
		feature(FeatureCoreEvents, FeatureCoreContent),
		feature(FeatureCoreScriptLibrary, FeatureCoreExtensions),
	},
	ServiceRenderer: {
		feature(FeatureRendererPages, FeatureCorePages),
		feature(FeatureRendererRobots),
		feature(FeatureRendererSitemap, FeatureCoreSitemap),
	},
	ServiceGateway: {
		feature(FeatureGatewayAssets),
		feature(FeatureGatewayPages, FeatureRendererPages),
		feature(FeatureGatewayAPI, FeatureCorePages),
		feature(FeatureGatewayFiles, FeatureCoreFiles),
		feature(FeatureGatewayBackup, FeatureCoreBackup),
		feature(FeatureGatewayCache, FeatureCoreCache),
		feature(FeatureGatewayRobots, FeatureRendererRobots),
		feature(FeatureGatewaySitemap, FeatureRendererSitemap),
		feature(FeatureGatewayExtensions, FeatureCoreExtensions),
		feature(FeatureGatewayServerModules, FeatureCoreServerModules),
		feature(FeatureGatewayScriptLibrary, FeatureGatewayExtensions, FeatureCoreScriptLibrary),
	},
	ServiceWorker: {
		feature(FeatureWorkerCacheCleanup, FeatureCoreCache),
		feature(FeatureWorkerGit, FeatureCoreGit),
		feature(FeatureWorkerPrivate, FeatureCoreServerModules),
	},
	ServiceAdmin: {
		reservedFeature(FeatureAdminPanel, FeatureCoreExtensions),
	},
}

// Catalog returns a copy of the feature declarations for service. Unknown
// services return nil.
func Catalog(service string) []Feature {
	defs, ok := featureCatalog[service]
	if !ok {
		return nil
	}
	out := slices.Clone(defs)
	for i := range out {
		out[i].Requires = slices.Clone(out[i].Requires)
	}
	return out
}

// KnownFeature reports whether id exists in any service catalog.
func KnownFeature(id string) bool {
	for _, features := range featureCatalog {
		for _, f := range features {
			if f.ID == id {
				return true
			}
		}
	}
	return false
}
