package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectoryCoverFallbackHTTP(t *testing.T) {
	s, uploads, _, _ := setupServerTest(t)

	makeTestPNG(t, filepath.Join(uploads, "fallback", "a.png"), 20, 20)
	writeTestFile(t, filepath.Join(uploads, "fallback", "z.jpg"), "later image")

	makeTestPNG(t, filepath.Join(uploads, "explicit", ".meta", "cover.png"), 20, 20)
	makeTestPNG(t, filepath.Join(uploads, "explicit", "a.png"), 20, 20)

	makeTestPNG(t, filepath.Join(uploads, "hidden-image", ".hidden.png"), 20, 20)
	makeTestPNG(t, filepath.Join(uploads, "hidden-image", "photo.png"), 20, 20)

	makeTestPNG(t, filepath.Join(uploads, "only-hidden", ".hidden.png"), 20, 20)

	process := s.Handler()

	rec := httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	body := rec.Body.String()

	for _, want := range []string{
		`href="/fallback"`,
		`/fallback/a.png?static&width=190&height=288`,
		`/fallback/a.png?static&width=380&height=576`,
		`/fallback/a.png?static&width=360&height=214`,
		`/fallback/a.png?static&width=720&height=428`,
		`/explicit/.meta/cover.png?static&width=190&height=288`,
		`/hidden-image/photo.png?static&width=190&height=288`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / body missing %q\n%s", want, body)
		}
	}
	for _, unwanted := range []string{
		`/fallback/z.jpg?static`,
		`/explicit/a.png?static`,
		`/hidden-image/.hidden.png?static`,
		`/only-hidden/.hidden.png?static`,
	} {
		if strings.Contains(body, unwanted) {
			t.Errorf("GET / body unexpectedly contains %q\n%s", unwanted, body)
		}
	}

	for _, path := range []string{"/fallback", "/explicit", "/hidden-image", "/only-hidden"} {
		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want 200", path, rec.Code)
		}
	}
}
