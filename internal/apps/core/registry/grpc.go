package registry

import (
	"context"
	"errors"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
)

// GRPCServer exposes the registry over the owo.v1.ServiceRegistry contract.
type GRPCServer struct {
	contracts.UnimplementedServiceRegistryServer
	registry *Registry
}

// NewGRPCServer wraps a Registry with the gRPC service adapter.
func NewGRPCServer(registry *Registry) *GRPCServer {
	return &GRPCServer{registry: registry}
}

func (s *GRPCServer) RegisterService(_ context.Context, req *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error) {
	features := make([]domain.Feature, len(req.GetFeatures()))
	for i, feature := range req.GetFeatures() {
		features[i] = featureFromProto(feature)
	}

	ttl, statuses, err := s.registry.Register(RegisterRequest{
		Service:    req.GetService(),
		InstanceID: req.GetInstanceId(),
		Features:   features,
	})
	if err != nil {
		return nil, toGRPCError(err)
	}

	return &contracts.RegisterServiceResponse{
		LeaseTtl: durationpb.New(ttl),
		Features: statusesToProto(statuses),
	}, nil
}

func (s *GRPCServer) Heartbeat(_ context.Context, req *contracts.HeartbeatRequest) (*contracts.HeartbeatResponse, error) {
	ttl, err := s.registry.Heartbeat(req.GetService(), req.GetInstanceId())
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &contracts.HeartbeatResponse{LeaseTtl: durationpb.New(ttl)}, nil
}

func (s *GRPCServer) Unregister(_ context.Context, req *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error) {
	if err := s.registry.Unregister(req.GetService(), req.GetInstanceId()); err != nil {
		return nil, toGRPCError(err)
	}
	return &contracts.UnregisterResponse{}, nil
}

func (s *GRPCServer) ListFeatures(_ context.Context, _ *contracts.ListFeaturesRequest) (*contracts.ListFeaturesResponse, error) {
	return &contracts.ListFeaturesResponse{Features: statusesToProto(s.registry.ListFeatures())}, nil
}

func toGRPCError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidArgument):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, ErrAlreadyExists):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func featureFromProto(feature *contracts.Feature) domain.Feature {
	requires := make([]domain.FeatureRequirement, len(feature.GetRequires()))
	for i, req := range feature.GetRequires() {
		requires[i] = domain.FeatureRequirement{
			ID:              req.GetId(),
			ContractVersion: req.GetContractVersion(),
		}
	}
	return domain.Feature{
		ID:              feature.GetId(),
		ContractVersion: feature.GetContractVersion(),
		Requires:        requires,
		Enabled:         feature.GetEnabled(),
	}
}

func statusesToProto(statuses []domain.FeatureStatus) []*contracts.FeatureStatus {
	out := make([]*contracts.FeatureStatus, len(statuses))
	for i, feature := range statuses {
		requires := make([]*contracts.FeatureRequirement, len(feature.Requires))
		for j, req := range feature.Requires {
			requires[j] = &contracts.FeatureRequirement{
				Id:              req.ID,
				ContractVersion: req.ContractVersion,
			}
		}
		out[i] = &contracts.FeatureStatus{
			Id:              feature.ID,
			ContractVersion: feature.ContractVersion,
			Requires:        requires,
			Enabled:         feature.Enabled,
			State:           stateToProto(feature.State),
			Reason:          feature.Reason,
			Service:         feature.Service,
		}
	}
	return out
}

func stateToProto(state domain.FeatureState) contracts.FeatureState {
	if state == domain.FeatureStateActive {
		return contracts.FeatureState_FEATURE_STATE_ACTIVE
	}
	return contracts.FeatureState_FEATURE_STATE_INACTIVE
}
