package gateway

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/iwwwanow/owo/internal/packages/serviceclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func parseDimension(raw string) int32 {
	value, _ := strconv.Atoi(raw)
	return int32(value)
}

func (s *Server) handleUploadStatic(w http.ResponseWriter, r *http.Request, requestPath string) {
	width := r.URL.Query().Get("width")
	height := r.URL.Query().Get("height")
	req := serviceclient.OpenUploadRequest{
		Path:   requestPath,
		Resize: width != "" || height != "",
		Width:  parseDimension(width),
		Height: parseDimension(height),
	}
	upload, err := s.core.OpenUpload(r.Context(), req)
	if err != nil {
		switch status.Code(err) {
		case codes.FailedPrecondition, codes.NotFound, codes.InvalidArgument:
			http.NotFound(w, r)
		default:
			s.logger.Error("open upload failed", "error", err, "path", requestPath)
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}
		return
	}
	defer upload.Close()

	meta := upload.Metadata()
	if meta.ContentType != "" {
		w.Header().Set("Content-Type", meta.ContentType)
	}
	seeker := newUploadSeeker(r.Context(), s.core, req, upload)
	http.ServeContent(w, r, meta.Filename, meta.ModTime, seeker)
}

type uploadSeeker struct {
	ctx       context.Context
	core      CoreClient
	req       serviceclient.OpenUploadRequest
	size      uint64
	pos       uint64
	readerPos uint64
	reader    *serviceclient.UploadReader
}

func newUploadSeeker(ctx context.Context, core CoreClient, req serviceclient.OpenUploadRequest, initial *serviceclient.UploadReader) *uploadSeeker {
	return &uploadSeeker{
		ctx:    ctx,
		core:   core,
		req:    req,
		size:   initial.Metadata().Size,
		reader: initial,
	}
}

func (u *uploadSeeker) Read(p []byte) (int, error) {
	if u.pos >= u.size {
		return 0, io.EOF
	}
	if u.reader != nil && u.pos != u.readerPos {
		_ = u.reader.Close()
		u.reader = nil
	}
	if u.reader == nil {
		req := u.req
		req.Offset = u.pos
		reader, err := u.core.OpenUpload(u.ctx, req)
		if err != nil {
			return 0, err
		}
		u.reader = reader
		u.readerPos = u.pos
	}
	n, err := u.reader.Read(p)
	u.pos += uint64(n)
	u.readerPos += uint64(n)
	return n, err
}

func (u *uploadSeeker) Seek(offset int64, whence int) (int64, error) {
	var next int64
	switch whence {
	case io.SeekStart:
		next = offset
	case io.SeekCurrent:
		next = int64(u.pos) + offset
	case io.SeekEnd:
		next = int64(u.size) + offset
	default:
		return 0, errors.New("upload: invalid seek whence")
	}
	if next < 0 {
		return 0, errors.New("upload: negative position")
	}
	u.pos = uint64(next)
	return next, nil
}

func (u *uploadSeeker) Close() error {
	if u.reader == nil {
		return nil
	}
	return u.reader.Close()
}

func (s *Server) safeStaticPath(staticDir, requestPath string) (string, bool) {
	fullPath, err := safeJoin(staticDir, requestPath)
	if err != nil {
		return "", false
	}
	if _, err := os.Lstat(fullPath); err != nil {
		return "", false
	}
	realPath, err := resolveWithinRoot(staticDir, fullPath)
	if err != nil {
		s.logger.Warn("static path rejected", "path", requestPath, "error", err)
		return "", false
	}
	return realPath, true
}

func safeJoin(baseDir, rel string) (string, error) {
	cleanRel := filepath.Clean(filepath.FromSlash(rel))
	if filepath.IsAbs(cleanRel) || cleanRel == ".." ||
		strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes base directory %q", rel, baseDir)
	}
	return filepath.Join(baseDir, cleanRel), nil
}

func resolveWithinRoot(root, fullPath string) (string, error) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve root %q: %w", root, err)
	}
	realPath, err := filepath.EvalSymlinks(fullPath)
	if err != nil {
		return "", fmt.Errorf("resolve %q: %w", fullPath, err)
	}
	rel, err := filepath.Rel(realRoot, realPath)
	if err != nil {
		return "", fmt.Errorf("relative path for %q: %w", realPath, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes root %q", fullPath, root)
	}
	if fullPath != root {
		realParent, _ := filepath.EvalSymlinks(filepath.Dir(fullPath))
		relParent, _ := filepath.Rel(realPath, realParent)
		if relParent != ".." && !strings.HasPrefix(relParent, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("path %q points to ancestor %q", fullPath, realPath)
		}
	}
	return realPath, nil
}

// handleStatic serves static application files and raw uploads.
//
// @Summary  Serve a static file
// @Description  Serves application static files from STATIC_DIR under /assets/ without a page render. Symlinks resolving outside the static root are rejected with 404. Only GET is documented; the handler does not reject other methods.
// @Tags     static
// @Produce  text/css
// @Produce  application/javascript
// @Produce  image/png
// @Produce  image/jpeg
// @Produce  image/svg+xml
// @Produce  video/mp4
// @Produce  video/webm
// @Produce  video/quicktime
// @Param    path  path  string  true  "Static file path under /assets/"
// @Success  200   {file}  file     "Static file"
// @Failure  404   {string}  string  "not found"
// @Router   /assets/{path} [get]
func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request, requestPath string) {
	realPath, ok := s.safeStaticPath(s.staticDir, requestPath)
	if !ok {
		http.NotFound(w, r)
		return
	}

	setStaticContentType(w, filepath.Ext(realPath))
	http.ServeFile(w, r, realPath)
}
