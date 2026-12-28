package renderer

import (
	"context"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// FeatureSource provides feature statuses from core without caching.
type FeatureSource interface {
	FeatureStatus(ctx context.Context, featureID string) (domain.FeatureStatus, bool, error)
}

// GRPCServer exposes the renderer over the owo.v1.Renderer contract.
type GRPCServer struct {
	contracts.UnimplementedRendererServer
	renderer *Renderer
	features FeatureSource
}

// NewGRPCServer creates the renderer gRPC service.
func NewGRPCServer(renderer *Renderer, features FeatureSource) *GRPCServer {
	return &GRPCServer{renderer: renderer, features: features}
}

func (s *GRPCServer) requireFeature(ctx context.Context, featureID string) error {
	feature, ok, err := s.features.FeatureStatus(ctx, featureID)
	if err != nil {
		return featureUnavailableError(featureID, "feature status unavailable")
	}
	if !ok || feature.State != domain.FeatureStateActive {
		reason := feature.Reason
		if !ok || reason == "" {
			reason = "feature inactive"
		}
		return featureUnavailableError(featureID, reason)
	}
	return nil
}

func featureUnavailableError(featureID, reason string) error {
	st := status.New(codes.FailedPrecondition, "feature "+featureID+" unavailable: "+reason)
	st, _ = st.WithDetails(&contracts.FeatureUnavailable{
		FeatureId: featureID,
		Reason:    reason,
	})
	return st.Err()
}

func (s *GRPCServer) RenderResourcePage(ctx context.Context, req *contracts.RenderResourcePageRequest) (*contracts.RenderHTMLResponse, error) {
	if err := s.requireFeature(ctx, domain.FeatureRendererPages); err != nil {
		return nil, err
	}
	html, err := s.renderer.RenderResourcePage(serviceclient.PageDataFromProto(req.GetPage()), req.GetHost(), req.GetBaseUrl())
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &contracts.RenderHTMLResponse{Html: string(html)}, nil
}

func (s *GRPCServer) RenderErrorPage(ctx context.Context, req *contracts.RenderErrorPageRequest) (*contracts.RenderHTMLResponse, error) {
	if err := s.requireFeature(ctx, domain.FeatureRendererPages); err != nil {
		return nil, err
	}
	statusText := req.GetStatusText()
	message := req.GetMessage()
	page := ErrorPageData{
		Header: domain.Header{Title: req.GetHost()},
		Page:   domain.Page{Title: statusText},
		SEO: SEO{
			Title:       statusText,
			Description: message,
			SiteName:    req.GetHost(),
			Locale:      defaultLocale,
			Noindex:     true,
		},
		StatusCode: int(req.GetStatusCode()),
		StatusText: statusText,
		Message:    message,
		Path:       req.GetPath(),
	}
	html, err := s.renderer.RenderErrorPage(page)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &contracts.RenderHTMLResponse{Html: string(html)}, nil
}

func (s *GRPCServer) RenderSitemap(ctx context.Context, req *contracts.RenderSitemapRequest) (*contracts.RenderTextResponse, error) {
	if err := s.requireFeature(ctx, domain.FeatureRendererSitemap); err != nil {
		return nil, err
	}
	entries := make([]domain.SitemapEntry, len(req.GetEntries()))
	for i, entry := range req.GetEntries() {
		item := domain.SitemapEntry{Path: entry.GetPath()}
		if entry.GetLastMod() != nil {
			item.LastMod = entry.GetLastMod().AsTime()
		}
		entries[i] = item
	}
	return &contracts.RenderTextResponse{Body: s.renderer.RenderSitemap(entries, req.GetBaseUrl())}, nil
}

func (s *GRPCServer) RenderRobots(ctx context.Context, req *contracts.RenderRobotsRequest) (*contracts.RenderTextResponse, error) {
	if err := s.requireFeature(ctx, domain.FeatureRendererRobots); err != nil {
		return nil, err
	}
	return &contracts.RenderTextResponse{Body: s.renderer.RenderRobots(req.GetBaseUrl())}, nil
}
