package server

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/iwwwanow/owo/internal/content"
	"github.com/iwwwanow/owo/internal/imagecache"
	"github.com/iwwwanow/owo/internal/render"
	"github.com/iwwwanow/owo/internal/site"
)

type Server struct {
	store     *content.Store
	site      *site.Service
	renderer  *render.Renderer
	cache     *imagecache.Cache
	staticDir string
	logger    *slog.Logger
}

func New(
	store *content.Store,
	siteService *site.Service,
	renderer *render.Renderer,
	cache *imagecache.Cache,
	staticDir string,
	logger *slog.Logger,
) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{
		store:     store,
		site:      siteService,
		renderer:  renderer,
		cache:     cache,
		staticDir: staticDir,
		logger:    logger,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.recoveryMiddleware(s.processRequest))
	return mux
}

func (s *Server) recoveryMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				s.logger.Error("panic recovered", "error", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next(w, r)
	}
}

func (s *Server) resolveRequestPath(requestPath string) (string, bool) {
	resolved := content.ResolveTransliteratedPath(s.store.Root(), requestPath)
	if requestPath != "" && resolved == "" {
		return "", false
	}
	return resolved, true
}

func (s *Server) processRequest(w http.ResponseWriter, r *http.Request) {
	hostName := r.Host
	requestPath := strings.TrimPrefix(r.URL.Path, "/")

	if requestPath == "backup" {
		s.handleBackup(w, r)
		return
	}

	if requestPath == "cache/clear" && r.Method == http.MethodPost {
		s.handleCacheClear(w, r)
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
		http.NotFound(w, r)
		return
	}
	if s.redirectLink(w, r, resolvedPath) {
		return
	}
	s.handleResource(w, r, resolvedPath, hostName)
}
