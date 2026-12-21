package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/iwwwanow/owo/internal/content"
	"github.com/iwwwanow/owo/internal/imagecache"
	"github.com/iwwwanow/owo/internal/render"
	"github.com/iwwwanow/owo/internal/site"
)

type Server struct {
	store          *content.Store
	site           *site.Service
	renderer       *render.Renderer
	cache          *imagecache.Cache
	staticDir      string
	publicURL      string
	adminToken     string
	backupMaxBytes int64
	backupMaxFiles int64
	backupActive   atomic.Bool
	logger         *slog.Logger
}

func New(
	store *content.Store,
	siteService *site.Service,
	renderer *render.Renderer,
	cache *imagecache.Cache,
	staticDir string,
	publicURL string,
	adminToken string,
	backupMaxBytes int64,
	backupMaxFiles int64,
	logger *slog.Logger,
) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	if store != nil {
		store.SetLogger(logger)
	}
	return &Server{
		store:          store,
		site:           siteService,
		renderer:       renderer,
		cache:          cache,
		staticDir:      staticDir,
		publicURL:      publicURL,
		adminToken:     adminToken,
		backupMaxBytes: backupMaxBytes,
		backupMaxFiles: backupMaxFiles,
		logger:         logger,
	}
}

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

func (s *Server) resolveRequestPath(requestPath string) (string, bool) {
	resolved := content.ResolveTransliteratedPath(s.store.Root(), requestPath)
	if requestPath != "" && resolved == "" {
		return "", false
	}
	return resolved, true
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

	switch requestPath {
	case "robots.txt":
		s.handleRobots(w, r)
		return
	case "sitemap.xml":
		s.handleSitemap(w, r)
		return
	case "backup":
		s.handleAdminRoute(w, r, http.MethodGet, s.handleBackup)
		return
	case "cache/clear":
		s.handleAdminRoute(w, r, http.MethodPost, s.handleCacheClear)
		return
	}

	if r.URL.Query().Has("static") {
		resolvedPath, ok := s.resolveRequestPath(requestPath)
		if !ok {
			http.NotFound(w, r)
			return
		}
		width := r.URL.Query().Get("width")
		height := r.URL.Query().Get("height")
		if width != "" || height != "" {
			s.handleImageResize(w, r, resolvedPath, width, height)
			return
		}
		s.handleStatic(w, r, s.store.Root(), resolvedPath)
		return
	}

	if strings.HasPrefix(requestPath, "static/") {
		s.handleStatic(w, r, s.staticDir, strings.TrimPrefix(requestPath, "static/"))
		return
	}

	resolvedPath, ok := s.resolveRequestPath(requestPath)
	if !ok {
		if r.URL.Query().Has("api") {
			writeAPINotFound(w)
		} else {
			s.renderErrorPage(w, r, http.StatusNotFound, r.URL.Path)
		}
		return
	}
	s.handleResource(w, r, resolvedPath, hostName)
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
