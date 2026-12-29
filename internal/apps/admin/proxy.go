package admin

import (
	"io"
	"net/http"
	"strings"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

func (s *Server) handleExtensionsProxy(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, domain.FeatureAdminExtensions) {
		return
	}
	if !s.requireAdminToken(w) {
		return
	}
	escaped := r.URL.EscapedPath()
	suffix := strings.TrimPrefix(escaped, "/api/extensions")
	s.proxyRequest(w, r, "/admin/extensions"+suffix)
}

func (s *Server) handleBackupProxy(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, domain.FeatureAdminPanel) {
		return
	}
	if !s.requireAdminToken(w) {
		return
	}
	escaped := r.URL.EscapedPath()
	suffix := strings.TrimPrefix(escaped, "/api/backup")
	s.proxyRequest(w, r, "/backup"+suffix)
}

func (s *Server) handleCacheClearProxy(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, domain.FeatureAdminPanel) {
		return
	}
	if !s.requireAdminToken(w) {
		return
	}
	s.proxyRequest(w, r, "/cache/clear")
}

func (s *Server) proxyRequest(w http.ResponseWriter, r *http.Request, upstreamEscaped string) {
	var body io.Reader
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		body = r.Body
	}
	rawTarget := s.gatewayURL + upstreamEscaped
	if r.URL.RawQuery != "" {
		rawTarget += "?" + r.URL.RawQuery
	}
	request, err := http.NewRequestWithContext(r.Context(), r.Method, rawTarget, body)
	if err != nil {
		s.logger.Error("gateway proxy request build error", "error", err)
		writeJSONError(w, http.StatusBadGateway, "gateway request failed")
		return
	}
	if r.ContentLength >= 0 {
		request.ContentLength = r.ContentLength
	}
	request.Header.Set("Authorization", "Bearer "+s.adminToken)
	if contentType := r.Header.Get("Content-Type"); contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if accept := r.Header.Get("Accept"); accept != "" {
		request.Header.Set("Accept", accept)
	}
	out := &deadlineResponseWriter{ResponseWriter: w, timeout: longOpTimeout}
	s.extendDeadlines(out)
	response, err := s.httpClient.Do(request)
	if err != nil {
		s.logger.Warn("gateway proxy failed", "error", err)
		writeJSONError(out, http.StatusBadGateway, "gateway unavailable")
		return
	}
	defer func() { _ = response.Body.Close() }()
	for _, name := range []string{"Content-Type", "Content-Disposition", "Allow", "WWW-Authenticate", "Retry-After"} {
		if value := response.Header.Get(name); value != "" {
			out.Header().Set(name, value)
		}
	}
	out.WriteHeader(response.StatusCode)
	if _, err := io.Copy(out, response.Body); err != nil {
		s.logger.Warn("gateway proxy stream error", "error", err)
	}
}
