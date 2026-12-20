package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/content"
)

func TestFileTypeBadgesHTTP(t *testing.T) {
	s, uploads, _, _ := setupServerTest(t)

	writeTestFile(t, filepath.Join(uploads, "note.md"), "# Note")
	writeTestFile(t, filepath.Join(uploads, "style.css"), "body{}")
	writeTestFile(t, filepath.Join(uploads, "app.js"), "console.log(1)")
	writeTestFile(t, filepath.Join(uploads, "folder", content.MetaDirName, content.StaticMdName), "# Folder")
	makeTestPNG(t, filepath.Join(uploads, "photo.png"), 20, 20)

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	body := rec.Body.String()

	for _, want := range []string{
		`<a id="card-note.md" class="card__wrapper border_light" href="/note.md">`,
		`<h6 class="card__dir-badge border_dashed">md</h6>`,
		`<a id="card-style.css" class="card__wrapper border_light" href="/style.css">`,
		`<h6 class="card__dir-badge border_dashed">css</h6>`,
		`<a id="card-app.js" class="card__wrapper border_light" href="/app.js">`,
		`<h6 class="card__dir-badge border_dashed">js</h6>`,
		`<a id="card-folder" class="card__wrapper border_light" href="/folder">`,
		`<h6 class="card__dir-badge border_dashed">directory</h6>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / body missing %q\n%s", want, body)
		}
	}

	cardStart := strings.Index(body, `id="card-photo.png"`)
	if cardStart < 0 {
		t.Fatalf("GET / missing photo card\n%s", body)
	}
	cardEnd := strings.Index(body[cardStart:], `</a>`)
	if cardEnd < 0 {
		t.Fatalf("missing closing photo card tag\n%s", body)
	}
	if strings.Contains(body[cardStart:cardStart+cardEnd], "card__dir-badge") {
		t.Errorf("image card unexpectedly has a badge\n%s", body[cardStart:cardStart+cardEnd])
	}
}
