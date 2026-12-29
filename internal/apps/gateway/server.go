// Package gateway implements the thin HTTP gateway service.
package gateway

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
)

// FeatureSource provides feature statuses from the core registry.
type FeatureSource interface {
	FeatureStatus(ctx context.Context, featureID string) (domain.FeatureStatus, bool, error)
}

// CoreClient is the core gRPC surface used by the gateway.
type CoreClient interface {
	GetPageData(ctx context.Context, path, host string) (domain.PageData, error)
	OpenUpload(ctx context.Context, req serviceclient.OpenUploadRequest) (*serviceclient.UploadReader, error)
	GetBackupIndex(ctx context.Context) ([]serviceclient.BackupGroupInfo, error)
	BackupGroup(ctx context.Context, group string) (*serviceclient.BackupReader, error)
	ClearCache(ctx context.Context) error
	ListSitemapEntries(ctx context.Context) ([]domain.SitemapEntry, error)
}

// RendererClient is the renderer gRPC surface used by the gateway.
type RendererClient interface {
	RenderResourcePage(ctx context.Context, page domain.PageData, host, baseURL string) (string, error)
	RenderErrorPage(ctx context.Context, statusCode int, statusText, message, path, host, baseURL string) (string, error)
	RenderSitemap(ctx context.Context, entries []domain.SitemapEntry, baseURL string) (string, error)
	RenderRobots(ctx context.Context, baseURL string) (string, error)
}

// ModuleClient is the core server module runtime surface used by the gateway.
type ModuleClient interface {
	InvokeModuleRoute(ctx context.Context, method, path, query string, body []byte) (serviceclient.ModuleRouteResponse, error)
	GetModuleOpenAPI(ctx context.Context) ([]byte, error)
}

// Options configures the gateway server.
type Options struct {
	Features              FeatureSource
	Core                  CoreClient
	Renderer              RendererClient
	Extensions            ExtensionClient
	Modules               ModuleClient
	StaticDir             string
	PublicURL             string
	AdminToken            string
	ModuleMaxRequestBytes int64
	Logger                *slog.Logger
}

// Server is the HTTP gateway over core and renderer.
type Server struct {
	features              FeatureSource
	core                  CoreClient
	renderer              RendererClient
	extensions            ExtensionClient
	modules               ModuleClient
	staticDir             string
	publicURL             string
	adminToken            string
	moduleMaxRequestBytes int64
	logger                *slog.Logger
}

// New creates a gateway server.
func New(opts Options) *Server {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.ModuleMaxRequestBytes <= 0 {
		opts.ModuleMaxRequestBytes = config.DefaultModuleMaxRequestBytes
	}
	return &Server{
		features:              opts.Features,
		core:                  opts.Core,
		renderer:              opts.Renderer,
		extensions:            opts.Extensions,
		modules:               opts.Modules,
		staticDir:             opts.StaticDir,
		publicURL:             opts.PublicURL,
		adminToken:            opts.AdminToken,
		moduleMaxRequestBytes: opts.ModuleMaxRequestBytes,
		logger:                opts.Logger,
	}
}

// Handler returns the gateway HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.recoveryMiddleware(s.processRequest))
	return mux
}

type trackingResponseWriter struct {
	http.ResponseWriter
	wroteHeader bool
	wroteBody   bool
}

func (w *trackingResponseWriter) WriteHeader(statusCode int) {
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *trackingResponseWriter) Write(p []byte) (int, error) {
	w.wroteBody = true
	return w.ResponseWriter.Write(p)
}

func (w *trackingResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (s *Server) recoveryMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tracker := &trackingResponseWriter{ResponseWriter: w}
		defer func() {
			if err := recover(); err != nil {
				s.logger.Error("panic recovered", "error", err)
				if tracker.wroteHeader || tracker.wroteBody {
					return
				}
				s.renderErrorPage(tracker, r, http.StatusInternalServerError, "")
			}
		}()
		next(tracker, r)
	}
}

func (s *Server) requireFeature(w http.ResponseWriter, r *http.Request, featureID string) bool {
	status, ok, err := s.features.FeatureStatus(r.Context(), featureID)
	if err != nil {
		s.logger.Warn("feature status unavailable", "feature", featureID, "error", err)
		http.NotFound(w, r)
		return false
	}
	if !ok || status.State != domain.FeatureStateActive {
		reason := status.Reason
		if !ok || reason == "" {
			reason = "feature inactive"
		}
		s.logger.Info("feature unavailable", "feature", featureID, "reason", reason)
		http.NotFound(w, r)
		return false
	}
	return true
}

// processRequest dispatches all owo routes.
//
// The root page route is documented separately from /{path} so tools see the
// root URL explicitly.
//
// @Summary  Render the uploads root page
// @Description  Same handler as GET /{path} with the empty path: renders the uploads root HTML page, page items JSON with api, or the raw/resized file with static. Only GET is documented; the handler does not reject other methods.
// @Tags     pages
// @Produce  html
// @Produce  json
// @Param    api     query  bool  false  "Return page items JSON (presence flag)"
// @Param    static  query  bool  false  "Serve a raw file from uploads root (presence flag)"
// @Param    width   query  int   false  "Target image width for resize (requires static)"
// @Param    height  query  int   false  "Target image height for resize (requires static)"
// @Success  200  {object}  apiPageItems  "Page items JSON when api is present; HTML page or raw/resized file otherwise"
// @Failure  404  {object}  apiError      "JSON error when api is present; HTML 404 page otherwise"
// @Failure  500  {string}  string        "Internal server error (HTML page for page render errors)"
// @Router   / [get]
func (s *Server) processRequest(w http.ResponseWriter, r *http.Request) {
	hostName := r.Host
	requestPath := strings.TrimPrefix(r.URL.Path, "/")

	if requestPath == "admin/extensions" || strings.HasPrefix(requestPath, "admin/extensions/") {
		s.handleExtensions(w, r)
		return
	}
	if requestPath == "backup" || strings.HasPrefix(requestPath, "backup/") {
		if !s.requireFeature(w, r, domain.FeatureGatewayBackup) {
			return
		}
		s.handleAdminRoute(w, r, http.MethodGet, s.handleBackup)
		return
	}

	switch requestPath {
	case "robots.txt":
		if !s.requireFeature(w, r, domain.FeatureGatewayRobots) {
			return
		}
		s.handleRobots(w, r)
		return
	case "sitemap.xml":
		if !s.requireFeature(w, r, domain.FeatureGatewaySitemap) {
			return
		}
		s.handleSitemap(w, r)
		return
	case "openapi.json":
		s.handleOpenAPI(w, r)
		return
	case "cache/clear":
		if !s.requireFeature(w, r, domain.FeatureGatewayCache) {
			return
		}
		s.handleAdminRoute(w, r, http.MethodPost, s.handleCacheClear)
		return
	}

	if r.URL.Query().Has("static") {
		if !s.requireFeature(w, r, domain.FeatureGatewayFiles) {
			return
		}
		s.handleUploadStatic(w, r, requestPath)
		return
	}

	if strings.HasPrefix(requestPath, "assets/") {
		if !s.requireFeature(w, r, domain.FeatureGatewayAssets) {
			return
		}
		s.handleAsset(w, r, strings.TrimPrefix(requestPath, "assets/"))
		return
	}

	if r.URL.Query().Has("api") {
		if !s.requireFeature(w, r, domain.FeatureGatewayAPI) {
			return
		}
	} else if s.featureActive(r, domain.FeatureGatewayServerModules) {
		if s.handleModuleRoute(w, r, requestPath) {
			return
		}
		if !s.requireFeature(w, r, domain.FeatureGatewayPages) {
			return
		}
	} else if !s.requireFeature(w, r, domain.FeatureGatewayPages) {
		return
	}
	s.handleResource(w, r, requestPath, hostName)
}

func (s *Server) handleAdminRoute(w http.ResponseWriter, r *http.Request, method string, next http.HandlerFunc) {
	if s.adminToken == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	if !validBearer(r.Header.Get("Authorization"), s.adminToken) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	next(w, r)
}

func validBearer(header, token string) bool {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	gotHash := sha256.Sum256([]byte(strings.TrimPrefix(header, prefix)))
	wantHash := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(gotHash[:], wantHash[:]) == 1
}
