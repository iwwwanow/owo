package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/content"
)

func TestNamingMarkersPageRendering(t *testing.T) {
	root := t.TempDir()
	uploads := filepath.Join(root, "uploads")
	static := filepath.Join(root, "static")
	cache := filepath.Join(root, "cache")
	for _, dir := range []string{uploads, static, cache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(uploads, "!top.txt"), "top")
	writeTestFile(t, filepath.Join(uploads, "#bottom.txt"), "bottom")
	writeTestFile(t, filepath.Join(uploads, ".hidden.txt"), "hidden")
	writeTestFile(t, filepath.Join(uploads, "plain.txt"), "plain")
	if err := os.Mkdir(filepath.Join(uploads, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(uploads, "folder", "child.txt"), "child")

	s := newTestServer(t, uploads, static, cache, "")
	handler := s.Handler()

	get := func(target string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, body = %s", target, rec.Code, rec.Body.String())
		}
		return rec
	}

	body := get("/").Body.String()
	for _, want := range []string{
		`<a id="card-%21top.txt" class="card__wrapper border_light card--span-2" href="/%21top.txt">`,
		`<h4 class="card__text-header">top.txt</h4>`,
		`<a id="card-folder" class="card__wrapper border_light" href="/folder">`,
		`<a id="card-plain.txt" class="card__wrapper border_light" href="/plain.txt">`,
		`id="grid-demoted" class="grid grid--hidden"`,
		`<a id="card-%23bottom.txt" class="card__wrapper border_light" href="/%23bottom.txt">`,
		`<h4 class="card__text-header">bottom.txt</h4>`,
		`id="grid-hidden" class="grid grid--hidden"`,
		`<a id="card-.hidden.txt" class="card__wrapper border_light" href="/.hidden.txt">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("root page missing %q\n%s", want, body)
		}
	}

	order := []string{"card-%21top.txt", "card-folder", "card-plain.txt", "grid-demoted", "card-%23bottom.txt", "grid-hidden", "card-.hidden.txt"}
	last := -1
	for _, token := range order {
		index := strings.Index(body, token)
		if index < 0 {
			t.Fatalf("root page missing %q", token)
		}
		if index <= last {
			t.Errorf("root page order wrong at %q: index %d <= %d\n%s", token, index, last, body)
		}
		last = index
	}
	dirIndex := strings.Index(body, `id="card-folder"`)
	fileIndex := strings.Index(body, `id="card-plain.txt"`)
	if dirIndex < 0 || fileIndex < 0 || !strings.Contains(body[dirIndex:fileIndex], `<hr text="footer" />`) {
		t.Errorf("root page missing divider between folder and plain.txt\n%s", body)
	}

	// Direct URLs with percent-encoded markers resolve to the actual files.
	for _, tc := range []struct {
		target string
		body   string
	}{
		{"/%21top.txt?static", "top"},
		{"/%23bottom.txt?static", "bottom"},
		{"/%21top.txt", "top"},
		{"/%23bottom.txt", "bottom"},
	} {
		rec := get(tc.target)
		if !strings.Contains(rec.Body.String(), tc.body) {
			t.Errorf("GET %s body missing %q\n%s", tc.target, tc.body, rec.Body.String())
		}
	}

	// hide-items hides only dot resources and keeps markers/order intact.
	writeTestFile(t, filepath.Join(uploads, content.ConfigFileJSON), `{"hide-items": true}`)
	body = get("/").Body.String()
	if strings.Contains(body, "card-.hidden.txt") || strings.Contains(body, `id="grid-hidden"`) {
		t.Errorf("root page with hide-items true still shows hidden resources\n%s", body)
	}
	for _, want := range []string{"card-%21top.txt", "card-folder", "card-plain.txt", "grid-demoted", "card-%23bottom.txt"} {
		if !strings.Contains(body, want) {
			t.Errorf("root page with hide-items true missing %q\n%s", want, body)
		}
	}
}
