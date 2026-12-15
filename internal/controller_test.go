package internal

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type failWriter struct {
	header http.Header
}

func (f failWriter) Header() http.Header {
	if f.header == nil {
		return http.Header{}
	}
	return f.header
}

func (f failWriter) WriteHeader(int) {}

func (f failWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func setupControllerTest(t *testing.T) (*Controller, http.HandlerFunc, string, string, string) {
	t.Helper()

	uploads, static, cache := setupTestDirs(t)
	useTemplates(t)

	writeTestFile(t, filepath.Join(uploads, "plain.txt"), "plain")
	writeTestFile(t, filepath.Join(uploads, "файл.txt"), "cyrillic")
	writeTestFile(t, filepath.Join(uploads, "page", MetaDirName, StaticMdName), "# Page\n")
	writeTestFile(t, filepath.Join(uploads, "page", MetaDirName, StaticCssName), "body{}")
	writeTestFile(t, filepath.Join(uploads, "page", MetaDirName, StaticJsName), "console.log(1)")
	writeTestFile(t, filepath.Join(uploads, "page", "child.txt"), "child")
	makeTestPNG(t, filepath.Join(uploads, "photo.png"), 20, 20)
	writeTestFile(t, filepath.Join(uploads, "bad.jpg"), "not an image")
	writeTestFile(t, filepath.Join(uploads, "bad.jpeg"), "not an image")
	writeTestFile(t, filepath.Join(uploads, "bad.webp"), "not an image")
	writeTestFile(t, filepath.Join(uploads, "anim.gif"), "not an image")

	writeTestFile(t, filepath.Join(uploads, "linked", MetaDirName, StaticLinkName), "Tsel/fail%20one.jpg")
	writeTestFile(t, filepath.Join(uploads, "internal.link"), "Tsel/fail%20one.jpg")
	writeTestFile(t, filepath.Join(uploads, "external-https.link"), "https://example.com/path?x=1")
	writeTestFile(t, filepath.Join(uploads, "external-http.link"), "http://example.com/x")
	writeTestFile(t, filepath.Join(uploads, "empty.link"), "")

	writeTestFile(t, filepath.Join(static, "style.css"), "css")
	writeTestFile(t, filepath.Join(static, "app.js"), "js")
	writeTestFile(t, filepath.Join(static, "img.png"), "png")
	writeTestFile(t, filepath.Join(static, "img.jpg"), "jpg")
	writeTestFile(t, filepath.Join(static, "img.jpeg"), "jpeg")
	writeTestFile(t, filepath.Join(static, "icon.svg"), "<svg></svg>")
	writeTestFile(t, filepath.Join(static, "video.mp4"), "mp4")
	writeTestFile(t, filepath.Join(static, "clip.webm"), "webm")
	writeTestFile(t, filepath.Join(static, "movie.mov"), "mov")
	writeTestFile(t, filepath.Join(static, "data.bin"), "bin")

	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(*renderer, *NewRepository())
	controller := NewController(*handler)
	return controller, controller.ProcessRequest(), uploads, static, cache
}

func TestControllerResourceRoutes(t *testing.T) {
	_, process, _, _, _ := setupControllerTest(t)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/page", nil)
	req.Host = "my.host:8080"
	process(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /page status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("GET /page Content-Type = %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<h5>my.host:8080</h5>",
		`<h1 id="page">Page</h1>`,
		"/page/.meta/index.css?static",
		"/page/.meta/index.js?static",
		"card-page-child.txt",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /page body missing %q\n%s", want, body)
		}
	}

	rec = httptest.NewRecorder()
	process(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "card-plain.txt") {
		t.Errorf("GET / body missing card-plain.txt\n%s", rec.Body.String())
	}

	// Handler render error maps to 500.
	bad := filepath.Join(t.TempDir(), "bad.html.tmpl")
	writeTestFile(t, bad, "{{ .MissingField }}")
	useTemplates(t, bad)
	rec = httptest.NewRecorder()
	process(rec, httptest.NewRequest(http.MethodGet, "/page", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("render error status = %d, want 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "MissingField") {
		t.Errorf("render error body = %q", rec.Body.String())
	}
}

func TestControllerStaticAndUploadRoutes(t *testing.T) {
	_, process, _, _, cache := setupControllerTest(t)

	t.Run("upload static", func(t *testing.T) {
		rec := httptest.NewRecorder()
		process(rec, httptest.NewRequest(http.MethodGet, "/plain.txt?static", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "plain" {
			t.Fatalf("plain static = %d %q", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		process(rec, httptest.NewRequest(http.MethodGet, "/fail.txt?static", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "cyrillic" {
			t.Fatalf("transliterated static = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("image resize", func(t *testing.T) {
		rec := httptest.NewRecorder()
		process(rec, httptest.NewRequest(http.MethodGet, "/photo.png?static&width=10&height=10", nil))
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
		process(rec, httptest.NewRequest(http.MethodGet, "/photo.png?static&width=10&height=10", nil))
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
			process(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s status = %d", tc.path, rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != tc.want {
				t.Errorf("%s Content-Type = %q, want %q", tc.path, ct, tc.want)
			}
		}

		rec = httptest.NewRecorder()
		process(rec, httptest.NewRequest(http.MethodGet, "/anim.gif?static&width=10&height=10", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("gif resize status = %d", rec.Code)
		}

		rec = httptest.NewRecorder()
		process(rec, httptest.NewRequest(http.MethodGet, "/anim.gif?static&width=10", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("gif width-only status = %d", rec.Code)
		}

		rec = httptest.NewRecorder()
		process(rec, httptest.NewRequest(http.MethodGet, "/missing.png?static&width=10&height=10", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing resize status = %d, want 404", rec.Code)
		}
	})

	t.Run("static route", func(t *testing.T) {
		cases := []struct {
			path string
			want string
		}{
			{"/static/style.css", "text/css"},
			{"/static/app.js", "application/javascript"},
			{"/static/img.png", "image/png"},
			{"/static/img.jpg", "image/jpeg"},
			{"/static/img.jpeg", "image/jpeg"},
			{"/static/icon.svg", "image/svg+xml"},
			{"/static/video.mp4", "video/mp4"},
			{"/static/clip.webm", "video/webm"},
			{"/static/movie.mov", "video/quicktime"},
		}
		for _, tc := range cases {
			rec := httptest.NewRecorder()
			process(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s status = %d", tc.path, rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != tc.want {
				t.Errorf("%s Content-Type = %q, want %q", tc.path, ct, tc.want)
			}
		}

		rec := httptest.NewRecorder()
		process(rec, httptest.NewRequest(http.MethodGet, "/static/data.bin", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "bin" {
			t.Fatalf("default static = %d %q", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		process(rec, httptest.NewRequest(http.MethodGet, "/static/nope.css", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing static status = %d, want 404", rec.Code)
		}
	})
}

func TestControllerRedirects(t *testing.T) {
	_, process, _, _, _ := setupControllerTest(t)

	cases := []struct {
		path     string
		location string
	}{
		{"/linked", "/Tsel/fail%20one.jpg"},
		{"/internal.link", "/Tsel/fail%20one.jpg"},
		{"/external-https.link", "https://example.com/path?x=1"},
		{"/external-http.link", "http://example.com/x"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		process(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusFound {
			t.Errorf("%s status = %d, want 302", tc.path, rec.Code)
			continue
		}
		if loc := rec.Header().Get("Location"); loc != tc.location {
			t.Errorf("%s Location = %q, want %q", tc.path, loc, tc.location)
		}
	}

	rec := httptest.NewRecorder()
	process(rec, httptest.NewRequest(http.MethodGet, "/empty.link", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("empty link status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<h5>example.com</h5>") {
		t.Errorf("empty link body = %s", rec.Body.String())
	}
}

func TestControllerBackup(t *testing.T) {
	controller, process, uploads, _, _ := setupControllerTest(t)

	rec := httptest.NewRecorder()
	process(rec, httptest.NewRequest(http.MethodGet, "/backup", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("backup status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
		t.Errorf("backup Content-Type = %q", ct)
	}
	disposition := rec.Header().Get("Content-Disposition")
	if !strings.HasPrefix(disposition, `attachment; filename="owo-backup-`) || !strings.HasSuffix(disposition, `.zip"`) {
		t.Errorf("backup Content-Disposition = %q", disposition)
	}

	data := rec.Body.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	files := make(map[string]string)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(content)
	}
	if files["plain.txt"] != "plain" {
		t.Errorf("backup plain.txt = %q, want plain", files["plain.txt"])
	}
	if files["page/child.txt"] != "child" {
		t.Errorf("backup page/child.txt = %q, want child", files["page/child.txt"])
	}

	t.Run("open error", func(t *testing.T) {
		link := filepath.Join(uploads, "dangling")
		if err := os.Symlink(filepath.Join(uploads, "missing-target"), link); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(link)

		rec := httptest.NewRecorder()
		process(rec, httptest.NewRequest(http.MethodGet, "/backup", nil))
		if rec.Code != http.StatusOK {
			t.Errorf("backup with dangling symlink status = %d", rec.Code)
		}
	})

	t.Run("walk error", func(t *testing.T) {
		oldUploads := UploadsDir
		UploadsDir = filepath.Join(t.TempDir(), "missing")
		defer func() { UploadsDir = oldUploads }()

		rec := httptest.NewRecorder()
		process(rec, httptest.NewRequest(http.MethodGet, "/backup", nil))
		if rec.Code != http.StatusOK {
			t.Errorf("backup with missing uploads status = %d", rec.Code)
		}
	})

	t.Run("rel error", func(t *testing.T) {
		oldRel := filepathRel
		filepathRel = func(base, target string) (string, error) {
			return "", errors.New("rel failed")
		}
		defer func() { filepathRel = oldRel }()

		req := httptest.NewRequest(http.MethodGet, "/backup", nil)
		controller.handleBackupRoute(httptest.NewRecorder(), req)
	})

	t.Run("zip create error", func(t *testing.T) {
		many := filepath.Join(uploads, "many")
		for i := 0; i < 300; i++ {
			writeTestFile(t, filepath.Join(many, fmt.Sprintf("%03d.txt", i)), "x")
		}
		req := httptest.NewRequest(http.MethodGet, "/backup", nil)
		controller.handleBackupRoute(failWriter{header: http.Header{}}, req)
	})
}

func TestControllerCacheClear(t *testing.T) {
	_, process, _, _, cache := setupControllerTest(t)
	writeTestFile(t, filepath.Join(cache, "10x10", "photo.png"), "cached")

	rec := httptest.NewRecorder()
	process(rec, httptest.NewRequest(http.MethodPost, "/cache/clear", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("cache clear status = %d, want 204", rec.Code)
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Errorf("cache dir still exists after clear: %v", err)
	}

	t.Run("error", func(t *testing.T) {
		blocker := filepath.Join(t.TempDir(), "blocker")
		writeTestFile(t, blocker, "x")
		oldCache := CacheDir
		CacheDir = filepath.Join(blocker, "cache")
		defer func() { CacheDir = oldCache }()

		rec := httptest.NewRecorder()
		process(rec, httptest.NewRequest(http.MethodPost, "/cache/clear", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("cache clear error status = %d, want 500, body = %s", rec.Code, rec.Body.String())
		}
	})
}
