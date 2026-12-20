package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVideoRoutes(t *testing.T) {
	s, uploads, _, cache := setupServerTest(t)

	writeTestFile(t, filepath.Join(uploads, "clip.mp4"), "0123456789")
	writeTestFile(t, filepath.Join(uploads, "clip.webm"), "webm-body")
	writeTestFile(t, filepath.Join(uploads, "clip.mov"), "mov-body")
	writeTestFile(t, filepath.Join(uploads, "covered", ".meta", "cover.mp4"), "cover-body")

	process := s.Handler()

	t.Run("video page", func(t *testing.T) {
		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/clip.mp4", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /clip.mp4 status = %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `<video src="/clip.mp4?static" controls autoplay loop muted playsinline`) {
			t.Errorf("video page missing video component\n%s", rec.Body.String())
		}
	})

	t.Run("static video with range", func(t *testing.T) {
		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/clip.mp4?static", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "0123456789" {
			t.Fatalf("GET /clip.mp4?static = %d %q", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "video/mp4" {
			t.Errorf("static video Content-Type = %q", ct)
		}

		req := httptest.NewRequest(http.MethodGet, "/clip.mp4?static", nil)
		req.Header.Set("Range", "bytes=0-1")
		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, req)
		if rec.Code != http.StatusPartialContent {
			t.Fatalf("range status = %d, want 206", rec.Code)
		}
		if rec.Body.String() != "01" {
			t.Errorf("range body = %q, want 01", rec.Body.String())
		}
		if got := rec.Header().Get("Content-Range"); got != "bytes 0-1/10" {
			t.Errorf("Content-Range = %q", got)
		}
	})

	t.Run("video resize returns original", func(t *testing.T) {
		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/clip.mp4?static&width=10&height=10", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "0123456789" {
			t.Fatalf("video resize = %d %q", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "video/mp4" {
			t.Errorf("video resize Content-Type = %q", ct)
		}
		entries, err := os.ReadDir(cache)
		if err != nil {
			t.Fatalf("read cache dir: %v", err)
		}
		if len(entries) != 0 {
			t.Errorf("video resize created cache entries: %v", entries)
		}
	})

	t.Run("video MIME types", func(t *testing.T) {
		cases := []struct {
			path string
			want string
			body string
		}{
			{"/clip.webm?static", "video/webm", "webm-body"},
			{"/clip.mov?static", "video/quicktime", "mov-body"},
			{"/clip.webm?static&width=10", "video/webm", "webm-body"},
			{"/clip.mov?static&height=10", "video/quicktime", "mov-body"},
		}
		for _, tc := range cases {
			rec := httptest.NewRecorder()
			process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK || rec.Body.String() != tc.body {
				t.Errorf("%s = %d %q", tc.path, rec.Code, rec.Body.String())
				continue
			}
			if ct := rec.Header().Get("Content-Type"); ct != tc.want {
				t.Errorf("%s Content-Type = %q, want %q", tc.path, ct, tc.want)
			}
		}
	})

	t.Run("missing video", func(t *testing.T) {
		for _, path := range []string{"/missing.mp4?static", "/missing.mp4?static&width=10&height=10"} {
			rec := httptest.NewRecorder()
			process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s status = %d, want 404", path, rec.Code)
			}
		}
	})

	t.Run("directory video cover", func(t *testing.T) {
		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET / status = %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `src="/covered/.meta/cover.mp4?static"`) {
			t.Errorf("GET / missing video cover card\n%s", rec.Body.String())
		}
	})
}
