package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestStaticAndUploadRoutes(t *testing.T) {
	s, _, _, cache := setupServerTest(t)
	process := s.Handler()

	t.Run("upload static", func(t *testing.T) {
		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/plain.txt?static", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "plain" {
			t.Fatalf("plain static = %d %q", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fail.txt?static", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "cyrillic" {
			t.Fatalf("transliterated static = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("image resize", func(t *testing.T) {
		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/photo.png?static&width=10&height=10", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("resize status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
			t.Errorf("resize Content-Type = %q", ct)
		}
		if _, err := os.Stat(filepath.Join(cache, "10x10", "photo.png")); err != nil {
			t.Errorf("expected cached resized image: %v", err)
		}

		// Cached hit.
		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/photo.png?static&width=10&height=10", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("cached resize status = %d", rec.Code)
		}

		types := []struct {
			path string
			want string
		}{
			{"/bad.jpg?static&width=10&height=10", "image/jpeg"},
			{"/bad.jpeg?static&width=10&height=10", "image/jpeg"},
			{"/bad.webp?static&width=10&height=10", "image/webp"},
		}
		for _, tc := range types {
			rec = httptest.NewRecorder()
			process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s status = %d", tc.path, rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != tc.want {
				t.Errorf("%s Content-Type = %q, want %q", tc.path, ct, tc.want)
			}
		}

		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/anim.gif?static&width=10&height=10", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("gif resize status = %d", rec.Code)
		}

		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/anim.gif?static&width=10", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("gif width-only status = %d", rec.Code)
		}

		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing.png?static&width=10&height=10", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing resize status = %d, want 404", rec.Code)
		}
	})

	t.Run("static route", func(t *testing.T) {
		cases := []struct {
			path string
			want string
		}{
			{"/assets/style.css", "text/css"},
			{"/assets/app.js", "application/javascript"},
			{"/assets/img.png", "image/png"},
			{"/assets/img.jpg", "image/jpeg"},
			{"/assets/img.jpeg", "image/jpeg"},
			{"/assets/icon.svg", "image/svg+xml"},
			{"/assets/video.mp4", "video/mp4"},
			{"/assets/clip.webm", "video/webm"},
			{"/assets/movie.mov", "video/quicktime"},
		}
		for _, tc := range cases {
			rec := httptest.NewRecorder()
			process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s status = %d", tc.path, rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != tc.want {
				t.Errorf("%s Content-Type = %q, want %q", tc.path, ct, tc.want)
			}
		}

		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/data.bin", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "bin" {
			t.Fatalf("default static = %d %q", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/nope.css", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing static status = %d, want 404", rec.Code)
		}

		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/style.css", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("old static route status = %d, want 404", rec.Code)
		}
	})

	t.Run("static traversal rejected", func(t *testing.T) {
		for _, path := range []string{"/assets/../secret.css", "/assets//etc/passwd"} {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.URL.Path = path
			rec := httptest.NewRecorder()
			s.processRequest(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s status = %d, want 404", path, rec.Code)
			}
		}
	})
}
