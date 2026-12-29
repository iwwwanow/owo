package admin

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/text"
)

const (
	longOpTimeout = 10 * time.Minute
	uploadTimeout = 10 * time.Minute
)

// FeatureSource reports feature availability from the core registry.
type FeatureSource interface {
	FeatureStatus(ctx context.Context, featureID string) (domain.FeatureStatus, bool, error)
}

// Options configures the admin HTTP server.
type Options struct {
	Backend        FileBackend
	Features       FeatureSource
	PublicURL      string
	PreviewBaseURL string
	GatewayURL     string
	AdminToken     string
	StaticDir      string
	MaxEditBytes   int64
	MaxUploadBytes int64
	Logger         *slog.Logger
	HTTPClient     *http.Client
}

// Server is the admin HTTP service and API.
type Server struct {
	backend        FileBackend
	features       FeatureSource
	publicURL      string
	previewBaseURL string
	gatewayURL     string
	adminToken     string
	staticDir      string
	maxEditBytes   int64
	maxUploadBytes int64
	logger         *slog.Logger
	httpClient     *http.Client
}

// New creates an admin server with defaults for optional fields.
func New(opts Options) *Server {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.MaxEditBytes <= 0 {
		opts.MaxEditBytes = 2 << 20
	}
	if opts.MaxUploadBytes <= 0 {
		opts.MaxUploadBytes = 1 << 30
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = &http.Client{}
	}
	return &Server{
		backend:        opts.Backend,
		features:       opts.Features,
		publicURL:      strings.TrimRight(opts.PublicURL, "/"),
		previewBaseURL: strings.TrimRight(opts.PreviewBaseURL, "/"),
		gatewayURL:     strings.TrimRight(opts.GatewayURL, "/"),
		adminToken:     opts.AdminToken,
		staticDir:      opts.StaticDir,
		maxEditBytes:   opts.MaxEditBytes,
		maxUploadBytes: opts.MaxUploadBytes,
		logger:         opts.Logger,
		httpClient:     opts.HTTPClient,
	}
}

// Handler returns the admin HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.withSecurityHeaders(http.HandlerFunc(s.processRequest))
}

func (s *Server) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()
		headers.Set("Content-Security-Policy", s.contentSecurityPolicy())
		headers.Set("X-Content-Type-Options", "nosniff")
		headers.Set("Referrer-Policy", "same-origin")
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			headers.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) contentSecurityPolicy() string {
	return "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"style-src-attr 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; " +
		"connect-src 'self'; media-src 'self'; object-src 'none'; base-uri 'self'; " +
		"form-action 'self'; frame-src " + s.previewBaseURL + "; frame-ancestors 'none'"
}

func (s *Server) processRequest(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path == "/api" || strings.HasPrefix(path, "/api/") {
		s.handleAPI(w, r)
		return
	}
	s.handleStatic(w, r)
}

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	if isMutation(r.Method) && !s.sameOrigin(r) {
		writeJSONError(w, http.StatusForbidden, "cross-origin request rejected")
		return
	}
	escaped := r.URL.EscapedPath()
	if escaped == "/api/extensions" || strings.HasPrefix(escaped, "/api/extensions/") {
		s.handleExtensionsProxy(w, r)
		return
	}
	if escaped == "/api/backup" || strings.HasPrefix(escaped, "/api/backup/") {
		s.handleBackupProxy(w, r)
		return
	}
	switch r.URL.Path {
	case "/api/health":
		s.handleHealth(w, r)
	case "/api/files":
		s.handleFiles(w, r)
	case "/api/files/stat":
		s.handleFileStat(w, r)
	case "/api/file":
		s.handleFile(w, r)
	case "/api/files/create":
		s.handleCreateFile(w, r)
	case "/api/files/mkdir":
		s.handleMkdir(w, r)
	case "/api/files/rename":
		s.handleRename(w, r)
	case "/api/files/upload":
		s.handleUpload(w, r)
	case "/api/files/download":
		s.handleDownload(w, r)
	case "/api/files/symlink":
		s.handleSymlink(w, r)
	case "/api/preview":
		s.handlePreview(w, r)
	case "/api/cache/clear":
		s.handleCacheClearProxy(w, r)
	default:
		writeJSONError(w, http.StatusNotFound, "not found")
	}
}

func isMutation(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func (s *Server) sameOrigin(r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" {
		return origin == s.publicURL
	}
	return r.Header.Get("Sec-Fetch-Site") == "same-origin"
}

func (s *Server) requireFeature(w http.ResponseWriter, r *http.Request, featureID string) bool {
	status, ok, err := s.features.FeatureStatus(r.Context(), featureID)
	if err != nil {
		s.logger.Warn("feature status unavailable", "feature", featureID, "error", err)
		writeJSONError(w, http.StatusServiceUnavailable, "feature status unavailable")
		return false
	}
	if !ok || status.State != domain.FeatureStateActive {
		writeJSONError(w, http.StatusServiceUnavailable, "feature unavailable")
		return false
	}
	return true
}

type healthFeature struct {
	Active bool   `json:"active"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

type healthResponse struct {
	Status   string                   `json:"status"`
	Features map[string]healthFeature `json:"features"`
}

func (s *Server) featureHealth(r *http.Request, featureID string) healthFeature {
	status, ok, err := s.features.FeatureStatus(r.Context(), featureID)
	if err != nil || !ok {
		return healthFeature{Active: false, State: string(domain.FeatureStateInactive), Reason: "unavailable"}
	}
	return healthFeature{
		Active: status.State == domain.FeatureStateActive,
		State:  string(status.State),
		Reason: status.Reason,
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	panel := s.featureHealth(r, domain.FeatureAdminPanel)
	extensions := s.featureHealth(r, domain.FeatureAdminExtensions)
	status := "ok"
	if !panel.Active || !extensions.Active {
		status = "degraded"
	}
	writeJSON(w, http.StatusOK, healthResponse{
		Status: status,
		Features: map[string]healthFeature{
			domain.FeatureAdminPanel:      panel,
			domain.FeatureAdminExtensions: extensions,
		},
	})
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.requireFeature(w, r, domain.FeatureAdminPanel) {
		return
	}
	rel := r.URL.Query().Get("path")
	if err := validatePathOrRoot(rel); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	escaped := text.TransliteratePathSegments(rel)
	url := s.previewBaseURL + "/" + escaped
	writeJSON(w, http.StatusOK, map[string]string{"url": url})
}

func (s *Server) checkMethod(w http.ResponseWriter, r *http.Request, methods ...string) bool {
	for _, method := range methods {
		if r.Method == method {
			return true
		}
	}
	w.Header().Set("Allow", strings.Join(methods, ", "))
	writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	return false
}

func (s *Server) requireAdminToken(w http.ResponseWriter) bool {
	if s.adminToken == "" {
		writeJSONError(w, http.StatusServiceUnavailable, "admin token is not configured")
		return false
	}
	return true
}

type deadlineResponseWriter struct {
	http.ResponseWriter
	timeout time.Duration
}

func (w *deadlineResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *deadlineResponseWriter) WriteHeader(status int) {
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(time.Now().Add(w.timeout))
	w.ResponseWriter.WriteHeader(status)
}

func (w *deadlineResponseWriter) Write(p []byte) (int, error) {
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(time.Now().Add(w.timeout))
	return w.ResponseWriter.Write(p)
}

type deadlineReader struct {
	io.ReadCloser
	controller *http.ResponseController
	timeout    time.Duration
}

func (r *deadlineReader) Read(p []byte) (int, error) {
	_ = r.controller.SetReadDeadline(time.Now().Add(r.timeout))
	return r.ReadCloser.Read(p)
}

func (s *Server) extendDeadlines(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(longOpTimeout))
}

func (s *Server) extendUploadDeadlines(w http.ResponseWriter) *http.ResponseController {
	controller := http.NewResponseController(w)
	deadline := time.Now().Add(uploadTimeout)
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline)
	return controller
}

type apiError struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, apiError{Error: message})
}
