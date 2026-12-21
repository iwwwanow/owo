package server

import (
	"crypto/tls"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageHeadMetadataHTTP(t *testing.T) {
	s, uploads, _, _ := setupServerTest(t)
	writeTestFile(t, filepath.Join(uploads, "clip.mp4"), "video")
	writeTestFile(t, filepath.Join(uploads, "vidcover", ".meta", "cover.mp4"), "video")
	process := s.Handler()

	t.Run("directory page with forwarded proto", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/page", nil)
		req.Host = "iwwwanow.ru"
		req.Header.Set("X-Forwarded-Proto", "https")
		process.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
		body := rec.Body.String()
		for _, want := range []string{
			"<title>page</title>",
			`<meta name="description" content="Page" />`,
			`<link rel="canonical" href="https://iwwwanow.ru/page" />`,
			`<meta property="og:title" content="page" />`,
			`<meta property="og:description" content="Page" />`,
			`<meta property="og:type" content="website" />`,
			`<meta property="og:url" content="https://iwwwanow.ru/page" />`,
			`<meta property="og:site_name" content="iwwwanow.ru" />`,
			`<meta property="og:locale" content="ru_RU" />`,
			`<meta name="twitter:card" content="summary" />`,
			`<meta name="twitter:title" content="page" />`,
			`<script type="application/ld+json">`,
			`"@type":"CreativeWork"`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("body missing %q\n%s", want, body)
			}
		}
		if strings.Contains(body, `og:image`) || strings.Contains(body, `og:video`) {
			t.Errorf("page should not have image/video tags\n%s", body)
		}
	})

	t.Run("image resource gets resized og:image", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/photo.png", nil)
		req.Host = "my.host"
		process.ServeHTTP(rec, req)
		body := rec.Body.String()
		for _, want := range []string{
			"<title>photo.png</title>",
			`<meta property="og:image" content="http://my.host/photo.png?static&amp;width=1200&amp;height=630" />`,
			`<meta property="og:image:alt" content="photo.png" />`,
			`<meta name="twitter:card" content="summary_large_image" />`,
			`<meta name="twitter:image" content="http://my.host/photo.png?static&amp;width=1200&amp;height=630" />`,
			`"@type":"VisualArtwork"`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("body missing %q\n%s", want, body)
			}
		}
	})

	t.Run("gif image does not claim resize dimensions", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/anim.gif", nil)
		req.Host = "my.host"
		process.ServeHTTP(rec, req)
		body := rec.Body.String()
		if !strings.Contains(body, `og:image" content="http://my.host/anim.gif?static"`) {
			t.Errorf("gif og:image missing\n%s", body)
		}
		if strings.Contains(body, `og:image:width`) || strings.Contains(body, `width=1200`) {
			t.Errorf("gif should not have resize metadata\n%s", body)
		}
	})

	t.Run("video resource and video cover emit og:video", func(t *testing.T) {
		for _, target := range []string{"/clip.mp4", "/vidcover"} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.Host = "my.host"
			process.ServeHTTP(rec, req)
			body := rec.Body.String()
			for _, want := range []string{
				`<meta property="og:video:url" content="http://my.host/`,
				`<meta property="og:video:type" content="video/mp4" />`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("%s body missing %q\n%s", target, want, body)
				}
			}
			if strings.Contains(body, `og:image"`) {
				t.Errorf("%s should not emit og:image for video cover\n%s", target, body)
			}
			if strings.Contains(body, `og:video:secure_url`) {
				t.Errorf("%s should not emit secure_url for http\n%s", target, body)
			}
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/clip.mp4", nil)
		req.Host = "my.host"
		req.Header.Set("X-Forwarded-Proto", "https, http")
		process.ServeHTTP(rec, req)
		if !strings.Contains(rec.Body.String(), `<meta property="og:video:secure_url" content="https://my.host/clip.mp4?static" />`) {
			t.Errorf("secure_url missing for https request\n%s", rec.Body.String())
		}
	})

	t.Run("transliterated request path is canonical", func(t *testing.T) {
		for _, target := range []string{"/fail.txt", "/файл.txt"} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.Host = "my.host"
			process.ServeHTTP(rec, req)
			body := rec.Body.String()
			if !strings.Contains(body, `<link rel="canonical" href="http://my.host/fail.txt" />`) {
				t.Errorf("%s canonical missing\n%s", target, body)
			}
			if !strings.Contains(body, "<title>файл.txt</title>") {
				t.Errorf("%s cyrillic title missing\n%s", target, body)
			}
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/page/", nil)
		req.Host = "my.host"
		process.ServeHTTP(rec, req)
		if !strings.Contains(rec.Body.String(), `<link rel="canonical" href="http://my.host/page" />`) {
			t.Errorf("trailing slash canonical not normalized\n%s", rec.Body.String())
		}
	})

	t.Run("PUBLIC_URL overrides request host", func(t *testing.T) {
		s.publicURL = "https://example.org///"
		defer func() { s.publicURL = "" }()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/page", nil)
		req.Host = "ignored.host"
		process.ServeHTTP(rec, req)
		body := rec.Body.String()
		if !strings.Contains(body, `<link rel="canonical" href="https://example.org/page" />`) {
			t.Errorf("PUBLIC_URL canonical missing\n%s", body)
		}
	})

	t.Run("API contract unchanged by SEO fields", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/page?api", nil)
		req.Host = "my.host"
		process.ServeHTTP(rec, req)
		body := rec.Body.String()
		if !strings.Contains(body, `"page":{"title":"","description":"","cover":""}`) {
			t.Errorf("API page fields changed: %s", body)
		}
	})
}

func TestRobotsAndSitemap(t *testing.T) {
	s, uploads, _, _ := setupServerTest(t)
	writeTestFile(t, filepath.Join(uploads, "with space", "child.txt"), "child")
	writeTestFile(t, filepath.Join(uploads, "config.json"), `{"hide-items": false}`)
	if err := os.Symlink("missing-target", filepath.Join(uploads, "broken.txt")); err != nil {
		t.Fatalf("broken symlink: %v", err)
	}
	process := s.Handler()

	t.Run("robots.txt", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/robots.txt", nil)
		req.Host = "owo.test"
		req.Header.Set("X-Forwarded-Proto", "https")
		process.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
			t.Errorf("Content-Type = %q", ct)
		}
		want := "User-agent: *\nAllow: /\nSitemap: https://owo.test/sitemap.xml\n"
		if rec.Body.String() != want {
			t.Errorf("robots = %q, want %q", rec.Body.String(), want)
		}
	})

	t.Run("sitemap.xml", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
		req.Host = "owo.test"
		process.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/xml; charset=utf-8" {
			t.Errorf("Content-Type = %q", ct)
		}
		var doc struct {
			XMLName xml.Name `xml:"urlset"`
			URLs    []struct {
				Loc string `xml:"loc"`
			} `xml:"url"`
		}
		if err := xml.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("sitemap XML invalid: %v\n%s", err, rec.Body.String())
		}
		locs := make(map[string]bool)
		for _, u := range doc.URLs {
			locs[u.Loc] = true
		}
		for _, want := range []string{
			"http://owo.test/",
			"http://owo.test/page",
			"http://owo.test/fail.txt",
			"http://owo.test/with%20space",
			"http://owo.test/with%20space/child.txt",
			"http://owo.test/alias-dir",
		} {
			if !locs[want] {
				t.Errorf("sitemap missing %q\n%s", want, rec.Body.String())
			}
		}
		for loc := range locs {
			if strings.Contains(loc, ".meta") || strings.Contains(loc, "/.") {
				t.Errorf("sitemap includes hidden resource: %s", loc)
			}
			if strings.Contains(loc, "config.json") || strings.Contains(loc, "broken.txt") {
				t.Errorf("sitemap includes skipped resource: %s", loc)
			}
		}
		if !strings.Contains(rec.Body.String(), "<lastmod>") {
			t.Errorf("sitemap missing lastmod\n%s", rec.Body.String())
		}
	})

	t.Run("sitemap limit", func(t *testing.T) {
		old := sitemapMaxURLs
		sitemapMaxURLs = 2
		defer func() { sitemapMaxURLs = old }()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
		req.Host = "owo.test"
		process.ServeHTTP(rec, req)
		if got := strings.Count(rec.Body.String(), "<url>"); got != 2 {
			t.Errorf("sitemap urls = %d, want 2\n%s", got, rec.Body.String())
		}
	})

	t.Run("non-GET methods rejected", func(t *testing.T) {
		for _, target := range []string{"/robots.txt", "/sitemap.xml"} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, target, nil)
			process.ServeHTTP(rec, req)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("POST %s status = %d, want 405", target, rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != "GET, HEAD" {
				t.Errorf("POST %s Allow = %q", target, got)
			}
			rec = httptest.NewRecorder()
			req = httptest.NewRequest(http.MethodHead, target, nil)
			req.Host = "owo.test"
			process.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("HEAD %s status = %d, want 200", target, rec.Code)
			}
		}
	})
}

func TestBaseURL(t *testing.T) {
	s, _, _, _ := setupServerTest(t)
	t.Run("public URL wins", func(t *testing.T) {
		s.publicURL = "https://public.example/"
		defer func() { s.publicURL = "" }()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Forwarded-Proto", "http")
		if got := s.baseURL(req); got != "https://public.example" {
			t.Errorf("baseURL = %q", got)
		}
	})
	t.Run("request host and proto", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = "host.test"
		if got := s.baseURL(req); got != "http://host.test" {
			t.Errorf("plain http = %q", got)
		}
		req.Header.Set("X-Forwarded-Proto", "https")
		if got := s.baseURL(req); got != "https://host.test" {
			t.Errorf("forwarded https = %q", got)
		}
		req.Header.Set("X-Forwarded-Proto", "ftp")
		if got := s.baseURL(req); got != "http://host.test" {
			t.Errorf("invalid proto = %q", got)
		}
		req.TLS = &tls.ConnectionState{}
		if got := s.baseURL(req); got != "https://host.test" {
			t.Errorf("tls = %q", got)
		}
	})
}

func TestHandleResourceEmptyEscapedPath(t *testing.T) {
	s, _, _, _ := setupServerTest(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = ""
	req.Host = "empty.path"
	rec := httptest.NewRecorder()
	s.handleResource(rec, req, "", req.Host)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `<link rel="canonical" href="http://empty.path/" />`) {
		t.Errorf("canonical missing for empty escaped path\n%s", rec.Body.String())
	}
}

func TestErrorPageNoindexAndNoHeadSEO(t *testing.T) {
	s, _, _, _ := setupServerTest(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/missing", nil)
	req.Host = "my.host"
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<title>404 Not Found</title>",
		`<meta name="description" content="Page not found." />`,
		`<meta name="robots" content="noindex" />`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("error body missing %q\n%s", want, body)
		}
	}
	if strings.Contains(body, "og:title") || strings.Contains(body, "og:image") || strings.Contains(body, "application/ld+json") {
		t.Errorf("error page should not emit OG/JSONLD\n%s", body)
	}
}

func TestSitemapWithSymlinkedPublicDir(t *testing.T) {
	root := t.TempDir()
	realUploads := filepath.Join(root, "real-uploads")
	writeTestFile(t, filepath.Join(realUploads, "item.txt"), "item")
	uploadsLink := filepath.Join(root, "uploads")
	if err := os.Symlink(realUploads, uploadsLink); err != nil {
		t.Fatalf("symlink uploads root: %v", err)
	}
	static := filepath.Join(root, "static")
	cache := filepath.Join(root, "cache")
	for _, dir := range []string{static, cache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s := newTestServer(t, uploadsLink, static, cache, "")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
	req.Host = "symlink.test"
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	for _, want := range []string{
		"<loc>http://symlink.test/</loc>",
		"<loc>http://symlink.test/item.txt</loc>",
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("sitemap missing %q\n%s", want, rec.Body.String())
		}
	}
}
