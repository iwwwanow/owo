package gateway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/serviceclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGatewayUploadRoutes(t *testing.T) {
	s, _, _, cache := setupServerTest(t)
	process := s.server.Handler()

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

		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/plain.txt?static&api", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "plain" {
			t.Fatalf("static over api = %d %q", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/plain.txt?static", nil)
		req.Header.Set("Range", "bytes=1-3")
		process.ServeHTTP(rec, req)
		if rec.Code != http.StatusPartialContent || rec.Body.String() != "lai" {
			t.Fatalf("range static = %d %q", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Range"); got != "bytes 1-3/5" {
			t.Errorf("Content-Range = %q", got)
		}

		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/plain.txt?static", nil))
		if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
			t.Fatalf("head static = %d %q", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Length"); got != "5" {
			t.Errorf("HEAD Content-Length = %q", got)
		}

		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing.txt?static", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing static = %d, want 404", rec.Code)
		}

		writeTestFile(t, filepath.Join(s.uploads, "blob.zzzunknown"), "binary body")
		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/blob.zzzunknown?static", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "binary body" {
			t.Fatalf("unknown type static = %d %q", rec.Code, rec.Body.String())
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
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/anim.gif?static&width=bad", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("gif invalid width status = %d", rec.Code)
		}

		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing.png?static&width=10&height=10", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing resize status = %d, want 404", rec.Code)
		}
	})

	t.Run("video resize fallback", func(t *testing.T) {
		cases := []struct {
			path string
			want string
			body string
		}{
			{"/clip.mp4?static&width=10&height=10", "video/mp4", "video"},
			{"/clip.webm?static&width=10", "video/webm", "video"},
			{"/movie.mov?static&height=10", "video/quicktime", "video"},
		}
		for _, tc := range cases {
			rec := httptest.NewRecorder()
			process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK || rec.Body.String() != tc.body {
				t.Fatalf("%s = %d %q", tc.path, rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != tc.want {
				t.Errorf("%s Content-Type = %q, want %q", tc.path, ct, tc.want)
			}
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
			s.server.processRequest(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s status = %d, want 404", path, rec.Code)
			}
		}
	})
}

func setupServerTest(t *testing.T) (*testStack, string, string, string) {
	t.Helper()
	s := newTestStack(t, stackOptions{})
	return s, s.uploads, s.static, s.cache
}

func TestGatewayUploadStaticErrors(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCode int
		wantBody string
	}{
		{"failed precondition", status.Error(codes.FailedPrecondition, "inactive"), http.StatusNotFound, "404 page not found"},
		{"not found", status.Error(codes.NotFound, "missing"), http.StatusNotFound, "404 page not found"},
		{"invalid argument", status.Error(codes.InvalidArgument, "bad"), http.StatusNotFound, "404 page not found"},
		{"internal", status.Error(codes.Internal, "boom"), http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			coreClient := &fakeCore{openUpload: func(context.Context, serviceclient.OpenUploadRequest) (*serviceclient.UploadReader, error) {
				return nil, tc.err
			}}
			s := newFakeGateway(nil, coreClient, nil)
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/file.txt?static", nil))
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantCode, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Errorf("body = %q, want contains %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}

func TestGatewayUploadSeeker(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	ctx := context.Background()
	initial, err := stack.client.OpenUpload(ctx, serviceclient.OpenUploadRequest{Path: "plain.txt"})
	if err != nil {
		t.Fatalf("OpenUpload: %v", err)
	}
	req := serviceclient.OpenUploadRequest{Path: "plain.txt"}
	seeker := newUploadSeeker(ctx, stack.client, req, initial)

	// SeekEnd then SeekStart keeps the initial stream reader.
	if _, err := seeker.Seek(0, io.SeekEnd); err != nil {
		t.Fatalf("SeekEnd: %v", err)
	}
	if _, err := seeker.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("SeekStart: %v", err)
	}
	buf := make([]byte, 2)
	n, err := seeker.Read(buf)
	if err != nil || string(buf[:n]) != "pl" {
		t.Fatalf("Read after reuse = %d %q err=%v", n, buf[:n], err)
	}

	// Seek forward reopens the stream at the new offset.
	if pos, err := seeker.Seek(2, io.SeekStart); err != nil || pos != 2 {
		t.Fatalf("SeekStart(2) = %d %v", pos, err)
	}
	n, err = seeker.Read(buf)
	if err != nil || string(buf[:n]) != "ai" {
		t.Fatalf("Read after seek = %d %q err=%v", n, buf[:n], err)
	}
	if pos, err := seeker.Seek(1, io.SeekCurrent); err != nil || pos != 5 {
		t.Fatalf("SeekCurrent = %d %v", pos, err)
	}
	if _, err := seeker.Read(buf); !errors.Is(err, io.EOF) {
		t.Fatalf("Read at end err = %v, want EOF", err)
	}
	if pos, err := seeker.Seek(-1, io.SeekEnd); err != nil || pos != 4 {
		t.Fatalf("SeekEnd(-1) = %d %v", pos, err)
	}
	if _, err := seeker.Seek(0, 42); err == nil {
		t.Fatal("invalid whence expected error")
	}
	if _, err := seeker.Seek(-1, io.SeekStart); err == nil {
		t.Fatal("negative seek expected error")
	}
	if err := seeker.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Reopen failure on read after seek.
	initial2, err := stack.client.OpenUpload(ctx, req)
	if err != nil {
		t.Fatalf("OpenUpload 2: %v", err)
	}
	failingCore := &fakeCore{openUpload: func(context.Context, serviceclient.OpenUploadRequest) (*serviceclient.UploadReader, error) {
		return nil, status.Error(codes.Internal, "reopen failed")
	}}
	seeker2 := newUploadSeeker(ctx, failingCore, req, initial2)
	if _, err := seeker2.Seek(1, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if _, err := seeker2.Read(buf); err == nil {
		t.Fatal("Read reopen expected error")
	}
	if err := seeker2.Close(); err != nil {
		t.Fatalf("Close after failed read: %v", err)
	}
}

func TestGatewayStaticPathHelpers(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file.txt")
	writeTestFile(t, file, "x")

	if _, err := safeJoin("base", ".."); err == nil {
		t.Fatal("safeJoin .. expected error")
	}
	if _, err := safeJoin("base", "a/b"); err != nil {
		t.Fatalf("safeJoin nested: %v", err)
	}
	if _, err := resolveWithinRoot(filepath.Join(root, "missing"), file); err == nil {
		t.Fatal("resolve missing root expected error")
	}
	if _, err := resolveWithinRoot(root, filepath.Join(root, "missing")); err == nil {
		t.Fatal("resolve missing path expected error")
	}
	if _, err := resolveWithinRoot(".", file); err == nil {
		t.Fatal("resolve relative root expected error")
	}
	if _, err := resolveWithinRoot(root, root); err != nil {
		t.Fatalf("resolve root: %v", err)
	}

	// Symlink escaping root and symlink pointing to ancestor directory.
	outside := filepath.Join(t.TempDir(), "secret.txt")
	writeTestFile(t, outside, "secret")
	if err := os.Symlink(outside, filepath.Join(root, "escape.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveWithinRoot(root, filepath.Join(root, "escape.txt")); err == nil {
		t.Fatal("escape symlink expected error")
	}
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".", filepath.Join(sub, "self")); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveWithinRoot(root, filepath.Join(sub, "self")); err == nil {
		t.Fatal("ancestor symlink expected error")
	}
}

func TestGatewayStaticSymlinkRejected(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	outside := filepath.Join(t.TempDir(), "secret.css")
	writeTestFile(t, outside, "secret")
	if err := os.Symlink(outside, filepath.Join(stack.static, "escape.css")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(stack.static, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".", filepath.Join(stack.static, "sub", "self")); err != nil {
		t.Fatal(err)
	}
	process := stack.server.Handler()
	for _, path := range []string{"/assets/escape.css", "/assets/sub/self"} {
		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", path, rec.Code)
		}
	}
}

func TestParseDimension(t *testing.T) {
	if got := parseDimension("10"); got != 10 {
		t.Errorf("parseDimension(10) = %d", got)
	}
	if got := parseDimension("bad"); got != 0 {
		t.Errorf("parseDimension(bad) = %d", got)
	}
}
