package extensions

import (
	"context"
	"errors"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// FeatureRegistry reports feature availability for gating.
type FeatureRegistry interface {
	Status(featureID string) (domain.FeatureStatus, bool)
}

// ManagerAPI is the extension manager surface exposed over gRPC.
type ManagerAPI interface {
	List() ([]ext.Status, error)
	Get(rel string) (ext.Status, error)
	Install(req ext.InstallRequest) (ext.Status, error)
	Update(req ext.InstallRequest) (ext.Status, error)
	SetConfig(rel string, patch ext.ConfigPatch) (ext.Status, error)
	ListCatalog(sourceKind, pin string) ([]ext.CatalogEntry, error)
}

// GRPCServerOptions configures the ExtensionManager gRPC service.
type GRPCServerOptions struct {
	Manager  ManagerAPI
	Registry FeatureRegistry
}

// GRPCServer implements owo.v1.ExtensionManager.
type GRPCServer struct {
	contracts.UnimplementedExtensionManagerServer
	manager  ManagerAPI
	registry FeatureRegistry
}

// NewGRPCServer creates the ExtensionManager gRPC service.
func NewGRPCServer(opts GRPCServerOptions) *GRPCServer {
	return &GRPCServer{manager: opts.Manager, registry: opts.Registry}
}

func (s *GRPCServer) requireFeature() error {
	return s.requireFeatureID(domain.FeatureCoreExtensions)
}

func (s *GRPCServer) requireScriptLibraryFeature() error {
	return s.requireFeatureID(domain.FeatureCoreScriptLibrary)
}

func (s *GRPCServer) requireFeatureID(featureID string) error {
	feature, ok := s.registry.Status(featureID)
	if ok && feature.State == domain.FeatureStateActive {
		return nil
	}
	reason := "feature inactive"
	if ok && feature.Reason != "" {
		reason = feature.Reason
	}
	st := status.New(codes.FailedPrecondition, "feature "+featureID+" unavailable: "+reason)
	st, _ = st.WithDetails(&contracts.FeatureUnavailable{
		FeatureId: featureID,
		Reason:    reason,
	})
	return st.Err()
}

func mapManagerError(err error) error {
	switch {
	case errors.Is(err, ext.ErrInvalidArgument),
		errors.Is(err, ext.ErrInvalidManifest),
		errors.Is(err, ext.ErrInvalidOwnerConfig),
		errors.Is(err, ext.ErrInvalidMarker):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, ext.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, ext.ErrAlreadyExists):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, ext.ErrLimitExceeded):
		return status.Error(codes.ResourceExhausted, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func (s *GRPCServer) ListExtensions(_ context.Context, _ *contracts.ListExtensionsRequest) (*contracts.ListExtensionsResponse, error) {
	if err := s.requireFeature(); err != nil {
		return nil, err
	}
	statuses, err := s.manager.List()
	if err != nil {
		return nil, mapManagerError(err)
	}
	out := make([]*contracts.ExtensionStatus, len(statuses))
	for i, item := range statuses {
		out[i] = statusToProto(item)
	}
	return &contracts.ListExtensionsResponse{Extensions: out}, nil
}

func (s *GRPCServer) GetExtension(_ context.Context, req *contracts.GetExtensionRequest) (*contracts.GetExtensionResponse, error) {
	if err := s.requireFeature(); err != nil {
		return nil, err
	}
	item, err := s.manager.Get(req.GetPath())
	if err != nil {
		return nil, mapManagerError(err)
	}
	return &contracts.GetExtensionResponse{Extension: statusToProto(item)}, nil
}

func (s *GRPCServer) InstallExtension(_ context.Context, req *contracts.InstallExtensionRequest) (*contracts.ExtensionStatusResponse, error) {
	if err := s.requireFeature(); err != nil {
		return nil, err
	}
	if req.GetSourceKind() != ext.SourceLocal {
		if err := s.requireScriptLibraryFeature(); err != nil {
			return nil, err
		}
	}
	item, err := s.manager.Install(ext.InstallRequest{
		Path: req.GetPath(), SourceKind: req.GetSourceKind(), Location: req.GetLocation(), Pin: req.GetPin(),
	})
	if err != nil {
		return nil, mapManagerError(err)
	}
	return &contracts.ExtensionStatusResponse{Extension: statusToProto(item)}, nil
}

func (s *GRPCServer) UpdateExtension(_ context.Context, req *contracts.UpdateExtensionRequest) (*contracts.ExtensionStatusResponse, error) {
	if err := s.requireFeature(); err != nil {
		return nil, err
	}
	if req.GetSourceKind() != ext.SourceLocal {
		if err := s.requireScriptLibraryFeature(); err != nil {
			return nil, err
		}
	}
	item, err := s.manager.Update(ext.InstallRequest{
		Path: req.GetPath(), SourceKind: req.GetSourceKind(), Location: req.GetLocation(), Pin: req.GetPin(),
	})
	if err != nil {
		return nil, mapManagerError(err)
	}
	return &contracts.ExtensionStatusResponse{Extension: statusToProto(item)}, nil
}

func (s *GRPCServer) ListCatalogExtensions(_ context.Context, req *contracts.ListCatalogExtensionsRequest) (*contracts.ListCatalogExtensionsResponse, error) {
	if err := s.requireFeature(); err != nil {
		return nil, err
	}
	if err := s.requireScriptLibraryFeature(); err != nil {
		return nil, err
	}
	entries, err := s.manager.ListCatalog(req.GetSourceKind(), req.GetPin())
	if err != nil {
		return nil, mapManagerError(err)
	}
	out := make([]*contracts.CatalogEntry, len(entries))
	for i, entry := range entries {
		out[i] = &contracts.CatalogEntry{
			Path: entry.Path, Name: entry.Name, Description: entry.Description,
			Type: string(entry.Type), Version: entry.Version,
			ApiVersion: int32(entry.APIVersion), Error: entry.Error,
		}
	}
	return &contracts.ListCatalogExtensionsResponse{Entries: out}, nil
}

func (s *GRPCServer) SetExtensionConfig(_ context.Context, req *contracts.SetExtensionConfigRequest) (*contracts.ExtensionStatusResponse, error) {
	if err := s.requireFeature(); err != nil {
		return nil, err
	}
	item, err := s.manager.SetConfig(req.GetPath(), configPatchFromProto(req.GetPatch()))
	if err != nil {
		return nil, mapManagerError(err)
	}
	return &contracts.ExtensionStatusResponse{Extension: statusToProto(item)}, nil
}

func configPatchFromProto(patch *contracts.ExtensionConfigPatch) ext.ConfigPatch {
	if patch == nil {
		return ext.ConfigPatch{}
	}
	out := ext.ConfigPatch{}
	if patch.Enabled != nil {
		value := *patch.Enabled
		out.Enabled = &value
	}
	if patch.Trusted != nil {
		value := *patch.Trusted
		out.Trusted = &value
	}
	if patch.Allowlist != nil {
		entries := append([]string{}, patch.Allowlist.GetEntries()...)
		out.Allowlist = &entries
	}
	if len(patch.Params) > 0 {
		out.Params = make(map[string]ext.ParamPatch, len(patch.Params))
		for name, value := range patch.Params {
			if value == nil || value.Value == nil {
				out.Params[name] = ext.ParamPatch{Reset: true}
				continue
			}
			out.Params[name] = ext.ParamPatch{Value: valueFromProto(value.Value)}
		}
	}
	return out
}

func valueFromProto(value *contracts.Value) any {
	if value == nil {
		return nil
	}
	switch kind := value.Kind.(type) {
	case *contracts.Value_StringValue:
		return kind.StringValue
	case *contracts.Value_IntegerValue:
		return kind.IntegerValue
	case *contracts.Value_NumberValue:
		return kind.NumberValue
	case *contracts.Value_BooleanValue:
		return kind.BooleanValue
	default:
		return nil
	}
}

func valueToProto(value any) *contracts.Value {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		return &contracts.Value{Kind: &contracts.Value_StringValue{StringValue: v}}
	case int64:
		return &contracts.Value{Kind: &contracts.Value_IntegerValue{IntegerValue: v}}
	case float64:
		return &contracts.Value{Kind: &contracts.Value_NumberValue{NumberValue: v}}
	case bool:
		return &contracts.Value{Kind: &contracts.Value_BooleanValue{BooleanValue: v}}
	default:
		return nil
	}
}

func statusToProto(item ext.Status) *contracts.ExtensionStatus {
	out := &contracts.ExtensionStatus{
		Path: item.Path, Name: item.Name, Description: item.Description, Type: string(item.Type),
		Version: item.Version, ApiVersion: int32(item.APIVersion),
		Permissions:   append([]string{}, item.Permissions...),
		Events:        append([]string{}, item.Events...),
		ScopeChildren: item.Scope.Children,
		Enabled:       item.Enabled, Trusted: item.Trusted,
		HttpAllowlist: append([]string{}, item.HTTPAllowlist...),
		Error:         item.Error,
	}
	if item.Revision != nil {
		rev := &contracts.RevisionInfo{
			SourceKind: item.Revision.SourceKind, Source: item.Revision.Source,
			Location: item.Revision.Location, Pin: item.Revision.Pin,
			ContentHash: item.Revision.ContentHash,
		}
		if !item.Revision.InstalledAt.IsZero() {
			rev.InstalledAt = timestamppb.New(item.Revision.InstalledAt)
		}
		if !item.Revision.CommittedAt.IsZero() {
			rev.CommittedAt = timestamppb.New(item.Revision.CommittedAt)
		}
		out.Revision = rev
	}
	for _, p := range item.Params {
		ps := &contracts.ParamStatus{
			Name: p.Name, Type: string(p.Type), Required: p.Required,
			HasDefault: p.HasDefault, DefaultValue: valueToProto(p.Default),
			Description: p.Description, HasValue: p.HasValue, Value: valueToProto(p.Value),
			HasEffective: p.HasEffective, Effective: valueToProto(p.Effective),
		}
		out.Params = append(out.Params, ps)
	}
	return out
}
