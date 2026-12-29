package admin

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

func decodeJSONBody(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) error {
	if maxBytes > 0 {
		r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return err
	}
	return nil
}

func writeInvalidJSON(w http.ResponseWriter, err error) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	writeJSONError(w, http.StatusBadRequest, "invalid request body")
}

func (s *Server) writeBackendError(w http.ResponseWriter, op string, err error) {
	switch {
	case errors.Is(err, ErrInvalidPath):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrNotFound):
		writeJSONError(w, http.StatusNotFound, "not found")
	case errors.Is(err, ErrConflict):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrTooLarge):
		writeJSONError(w, http.StatusRequestEntityTooLarge, "file too large")
	case errors.Is(err, ErrBinaryFile):
		writeJSONError(w, http.StatusBadRequest, "binary file")
	case errors.Is(err, ErrNotRegular):
		writeJSONError(w, http.StatusBadRequest, "not a regular file")
	case errors.Is(err, ErrNotSymlink):
		writeJSONError(w, http.StatusConflict, "not a symlink")
	case errors.Is(err, ErrInternal):
		s.logger.Error("file operation failed", "op", op, "error", err)
		writeJSONError(w, http.StatusBadGateway, "sftp operation failed")
	default:
		s.logger.Error("file operation failed", "op", op, "error", err)
		writeJSONError(w, http.StatusBadGateway, "operation failed")
	}
}

func queryBool(r *http.Request, name string) (bool, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return false, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, errors.New("invalid boolean query parameter " + name)
	}
	return value, nil
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	if !s.checkMethod(w, r, http.MethodGet, http.MethodDelete) {
		return
	}
	if !s.requireFeature(w, r, domain.FeatureAdminPanel) {
		return
	}
	if r.Method == http.MethodDelete {
		recursive, err := queryBool(r, "recursive")
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.backend.Delete(r.Context(), r.URL.Query().Get("path"), recursive); err != nil {
			s.writeBackendError(w, "delete", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	rel := r.URL.Query().Get("path")
	entries, err := s.backend.List(r.Context(), rel)
	if err != nil {
		s.writeBackendError(w, "list", err)
		return
	}
	if entries == nil {
		entries = []FileEntry{}
	}
	writeJSON(w, http.StatusOK, struct {
		Path    string      `json:"path"`
		Entries []FileEntry `json:"entries"`
	}{Path: rel, Entries: entries})
}

func (s *Server) handleFileStat(w http.ResponseWriter, r *http.Request) {
	if !s.checkMethod(w, r, http.MethodGet) {
		return
	}
	if !s.requireFeature(w, r, domain.FeatureAdminPanel) {
		return
	}
	stat, err := s.backend.Stat(r.Context(), r.URL.Query().Get("path"))
	if err != nil {
		s.writeBackendError(w, "stat", err)
		return
	}
	writeJSON(w, http.StatusOK, stat)
}

type fileResponse struct {
	Path    string    `json:"path"`
	Size    int64     `json:"size"`
	Mtime   time.Time `json:"mtime"`
	Content string    `json:"content"`
}

type fileWriteRequest struct {
	Content       string  `json:"content"`
	ExpectedMtime *string `json:"expectedMtime"`
	ExpectedSize  *int64  `json:"expectedSize"`
}

func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	if !s.checkMethod(w, r, http.MethodGet, http.MethodPut) {
		return
	}
	if !s.requireFeature(w, r, domain.FeatureAdminPanel) {
		return
	}
	rel := r.URL.Query().Get("path")
	if r.Method == http.MethodGet {
		content, stat, err := s.backend.Read(r.Context(), rel, s.maxEditBytes)
		if err != nil {
			s.writeBackendError(w, "read", err)
			return
		}
		writeJSON(w, http.StatusOK, fileResponse{
			Path: rel, Size: stat.Size, Mtime: stat.Mtime, Content: string(content),
		})
		return
	}
	var req fileWriteRequest
	if err := decodeJSONBody(w, r, s.maxEditBytes+(1<<20), &req); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if int64(len(req.Content)) > s.maxEditBytes {
		s.writeBackendError(w, "write", ErrTooLarge)
		return
	}
	var expected WritePrecondition
	expected.Size = req.ExpectedSize
	if req.ExpectedMtime != nil {
		parsed, err := time.Parse(time.RFC3339Nano, *req.ExpectedMtime)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid expectedMtime")
			return
		}
		expected.Mtime = &parsed
	}
	stat, err := s.backend.WriteAtomic(r.Context(), rel, []byte(req.Content), expected)
	if err != nil {
		s.writeBackendError(w, "write", err)
		return
	}
	writeJSON(w, http.StatusOK, stat)
}

type createFileRequest struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func (s *Server) handleCreateFile(w http.ResponseWriter, r *http.Request) {
	if !s.checkMethod(w, r, http.MethodPost) {
		return
	}
	if !s.requireFeature(w, r, domain.FeatureAdminPanel) {
		return
	}
	var req createFileRequest
	if err := decodeJSONBody(w, r, s.maxEditBytes+(1<<20), &req); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if int64(len(req.Content)) > s.maxEditBytes {
		s.writeBackendError(w, "create", ErrTooLarge)
		return
	}
	stat, err := s.backend.CreateFile(r.Context(), req.Path, []byte(req.Content))
	if err != nil {
		s.writeBackendError(w, "create", err)
		return
	}
	writeJSON(w, http.StatusCreated, stat)
}

type pathRequest struct {
	Path string `json:"path"`
}

func (s *Server) handleMkdir(w http.ResponseWriter, r *http.Request) {
	if !s.checkMethod(w, r, http.MethodPost) {
		return
	}
	if !s.requireFeature(w, r, domain.FeatureAdminPanel) {
		return
	}
	var req pathRequest
	if err := decodeJSONBody(w, r, 1<<20, &req); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if err := s.backend.Mkdir(r.Context(), req.Path); err != nil {
		s.writeBackendError(w, "mkdir", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"path": req.Path})
}

type renameRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func (s *Server) handleRename(w http.ResponseWriter, r *http.Request) {
	if !s.checkMethod(w, r, http.MethodPost) {
		return
	}
	if !s.requireFeature(w, r, domain.FeatureAdminPanel) {
		return
	}
	var req renameRequest
	if err := decodeJSONBody(w, r, 1<<20, &req); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if err := s.backend.Rename(r.Context(), req.From, req.To); err != nil {
		s.writeBackendError(w, "rename", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"from": req.From, "to": req.To})
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if !s.checkMethod(w, r, http.MethodPost) {
		return
	}
	if !s.requireFeature(w, r, domain.FeatureAdminPanel) {
		return
	}
	overwrite, err := queryBool(r, "overwrite")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	controller := s.extendUploadDeadlines(w)
	limited := &limitedBody{ReadCloser: r.Body, remaining: s.maxUploadBytes}
	body := &deadlineReader{ReadCloser: limited, controller: controller, timeout: uploadTimeout}
	stat, err := s.backend.Upload(r.Context(), r.URL.Query().Get("path"), body, overwrite)
	if err != nil {
		s.writeBackendError(w, "upload", err)
		return
	}
	writeJSON(w, http.StatusOK, stat)
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	if !s.checkMethod(w, r, http.MethodGet) {
		return
	}
	if !s.requireFeature(w, r, domain.FeatureAdminPanel) {
		return
	}
	rel := r.URL.Query().Get("path")
	handle, err := s.backend.OpenRead(r.Context(), rel)
	if err != nil {
		s.writeBackendError(w, "download", err)
		return
	}
	defer func() { _ = handle.Close() }()
	out := &deadlineResponseWriter{ResponseWriter: w, timeout: longOpTimeout}
	s.extendDeadlines(out)
	stat := handle.Stat()
	contentType := mime.TypeByExtension(path.Ext(rel))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	out.Header().Set("Content-Type", contentType)
	out.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(rel)}))
	if stat.Size >= 0 {
		out.Header().Set("Content-Length", strconv.FormatInt(stat.Size, 10))
	}
	out.WriteHeader(http.StatusOK)
	if _, err := io.Copy(out, handle); err != nil {
		s.logger.Warn("download stream error", "error", err)
	}
}

type limitedBody struct {
	io.ReadCloser
	remaining int64
}

func (l *limitedBody) Read(p []byte) (int, error) {
	if l.remaining < 0 {
		return 0, ErrTooLarge
	}
	if int64(len(p)) > l.remaining+1 {
		p = p[:l.remaining+1]
	}
	n, err := l.ReadCloser.Read(p)
	l.remaining -= int64(n)
	if l.remaining < 0 {
		return n, ErrTooLarge
	}
	return n, err
}

type symlinkRequest struct {
	Path   string `json:"path"`
	Target string `json:"target"`
}

func (s *Server) handleSymlink(w http.ResponseWriter, r *http.Request) {
	if !s.checkMethod(w, r, http.MethodPost, http.MethodDelete) {
		return
	}
	if !s.requireFeature(w, r, domain.FeatureAdminPanel) {
		return
	}
	if r.Method == http.MethodDelete {
		if err := s.backend.RemoveSymlink(r.Context(), r.URL.Query().Get("path")); err != nil {
			s.writeBackendError(w, "remove symlink", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var req symlinkRequest
	if err := decodeJSONBody(w, r, 1<<20, &req); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	relTarget, err := s.backend.Symlink(r.Context(), req.Path, req.Target)
	if err != nil {
		s.writeBackendError(w, "symlink", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"path": req.Path, "target": relTarget})
}
