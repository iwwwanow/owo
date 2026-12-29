package gateway

import (
	"io"
	"net/http"
	"strings"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/openapi31"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Server) featureActive(r *http.Request, featureID string) bool {
	feature, ok, err := s.features.FeatureStatus(r.Context(), featureID)
	return err == nil && ok && feature.State == domain.FeatureStateActive
}

func (s *Server) handleModuleRoute(w http.ResponseWriter, r *http.Request, requestPath string) bool {
	if s.modules == nil {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, s.moduleMaxRequestBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apiError{Error: "invalid request body"})
		return true
	}
	if int64(len(body)) > s.moduleMaxRequestBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, apiError{Error: "module request too large"})
		return true
	}
	modulePath := "/" + strings.TrimPrefix(requestPath, "/")
	if err := domain.ValidateRequestPath(modulePath); err != nil {
		return false
	}
	resp, err := s.modules.InvokeModuleRoute(r.Context(), r.Method, modulePath, r.URL.RawQuery, body)
	if err != nil {
		switch status.Code(err) {
		case codes.FailedPrecondition:
			return false
		case codes.InvalidArgument:
			writeJSON(w, http.StatusBadRequest, apiError{Error: "invalid module request"})
			return true
		case codes.OutOfRange, codes.ResourceExhausted:
			writeJSON(w, http.StatusRequestEntityTooLarge, apiError{Error: "module limit exceeded"})
			return true
		default:
			s.logger.Error("module route error", "error", err, "path", requestPath)
			writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal server error"})
			return true
		}
	}
	if !resp.Matched {
		return false
	}
	for name, value := range resp.Headers {
		w.Header().Set(name, value)
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	code := resp.Status
	if code == 0 {
		code = http.StatusOK
	}
	w.WriteHeader(code)
	_, _ = w.Write(resp.Body)
	return true
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, domain.FeatureGatewayAPI) {
		return
	}
	doc := openapi31.GatewayJSON()
	if s.modules != nil && s.featureActive(r, domain.FeatureGatewayServerModules) {
		fragment, err := s.modules.GetModuleOpenAPI(r.Context())
		if err != nil {
			s.logger.Warn("module openapi unavailable", "error", err)
		} else if len(fragment) > 0 {
			merged, mergeErr := openapi31.MergeModulePaths(fragment)
			if mergeErr != nil {
				s.logger.Warn("module openapi merge failed", "error", mergeErr)
			} else {
				doc = merged
			}
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(doc)
}
