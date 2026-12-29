package admin

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	if strings.ContainsAny(r.URL.Path, "\\\x00") {
		http.NotFound(w, r)
		return
	}
	clean := path.Clean("/" + r.URL.Path)
	rel := strings.TrimPrefix(clean, "/")
	asset := strings.HasPrefix(rel, "assets/")
	if rel == "" {
		rel = "index.html"
	}
	filePath, info, ok := s.resolveStaticPath(rel)
	if !ok && !asset {
		filePath, info, ok = s.resolveStaticPath("index.html")
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(filePath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = file.Close() }()
	if asset {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, filepath.Base(filePath), info.ModTime(), file)
}

func (s *Server) resolveStaticPath(rel string) (string, os.FileInfo, bool) {
	if s.staticDir == "" {
		return "", nil, false
	}
	rootReal, err := filepath.EvalSymlinks(s.staticDir)
	if err != nil {
		return "", nil, false
	}
	full := filepath.Join(s.staticDir, filepath.FromSlash(rel))
	info, err := os.Lstat(full)
	if err != nil || info.IsDir() {
		return "", nil, false
	}
	realPath, err := filepath.EvalSymlinks(full)
	if err != nil || !withinStaticRoot(rootReal, realPath) {
		return "", nil, false
	}
	realInfo, err := os.Stat(realPath)
	if err != nil || realInfo.IsDir() {
		return "", nil, false
	}
	return realPath, realInfo, true
}

func withinStaticRoot(root, full string) bool {
	prefix := strings.TrimSuffix(root, "/") + "/"
	return full == root || strings.HasPrefix(full, prefix)
}
