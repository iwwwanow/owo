package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/iwwwanow/owo/internal/apps/core/modules"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ModulesServer exposes the core Lua server module runtime over gRPC.
type ModulesServer struct {
	contracts.UnimplementedServerModulesServer
	runtime  *modules.Runtime
	registry FeatureRegistry
}

// NewModulesServer creates the ServerModules gRPC adapter.
func NewModulesServer(runtime *modules.Runtime, registry FeatureRegistry) *ModulesServer {
	return &ModulesServer{runtime: runtime, registry: registry}
}

func (s *ModulesServer) requireFeature(featureID string) error {
	feature, ok := s.registry.Status(featureID)
	if ok && feature.State == domain.FeatureStateActive {
		return nil
	}
	reason := "feature inactive"
	if ok && feature.Reason != "" {
		reason = feature.Reason
	}
	st := status.New(codes.FailedPrecondition, fmt.Sprintf("feature %s unavailable: %s", featureID, reason))
	st, _ = st.WithDetails(&contracts.FeatureUnavailable{FeatureId: featureID, Reason: reason})
	return st.Err()
}

// InvokeRoute invokes a declared server module route.
func (s *ModulesServer) InvokeRoute(ctx context.Context, req *contracts.InvokeRouteRequest) (*contracts.InvokeRouteResponse, error) {
	if err := s.requireFeature(domain.FeatureCoreServerModules); err != nil {
		return nil, err
	}
	if s.runtime == nil {
		return nil, status.Error(codes.FailedPrecondition, "server module runtime unavailable")
	}
	query, err := url.ParseQuery(req.GetQuery())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid query string")
	}
	resp, err := s.runtime.Invoke(ctx, req.GetMethod(), req.GetPath(), query, req.GetBody())
	if err != nil {
		return nil, status.Error(codes.Internal, "module invocation failed")
	}
	if !resp.Matched {
		return &contracts.InvokeRouteResponse{Matched: false}, nil
	}
	headers := make(map[string]string, len(resp.Headers))
	for name, values := range resp.Headers {
		headers[name] = strings.Join(values, ", ")
	}
	return &contracts.InvokeRouteResponse{
		Matched: true,
		Status:  int32(resp.Status),
		Headers: headers,
		Body:    resp.Body,
	}, nil
}

// GetOpenAPI returns the OpenAPI 3.1 fragment of active server modules.
func (s *ModulesServer) GetOpenAPI(_ context.Context, _ *contracts.GetOpenAPIRequest) (*contracts.GetOpenAPIResponse, error) {
	if err := s.requireFeature(domain.FeatureCoreServerModules); err != nil {
		return nil, err
	}
	if s.runtime == nil {
		return nil, status.Error(codes.FailedPrecondition, "server module runtime unavailable")
	}
	data, _ := json.Marshal(s.runtime.OpenAPIPart())
	return &contracts.GetOpenAPIResponse{Spec: data}, nil
}
