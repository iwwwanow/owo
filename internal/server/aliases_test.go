package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/content"
)

func symlinkTest(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink %s -> %s: %v", link, target, err)
	}
}

func TestSymlinkAliasFileAccess(t *testing.T) {
	s, uploads, _, _ := setupServerTest(t)
	handler := s.Handler()

	// Alias with an image target keeps target kind/content while using alias identity.
	symlinkTest(t, "photo.png", filepath.Join(uploads, "linked-photo.png"))

	t.Run("html page", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/alias.txt", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /alias.txt status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Errorf("GET /alias.txt Location = %q, want empty", loc)
		}
		if !strings.Contains(rec.Body.String(), "target text") {
			t.Errorf("GET /alias.txt missing target content:\n%s", rec.Body.String())
		}

		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/linked-photo.png", nil))
		if rec.Code != http.StatusOK || rec.Header().Get("Location") != "" {
			t.Fatalf("GET /linked-photo.png = %d %q", rec.Code, rec.Header().Get("Location"))
		}
		if !strings.Contains(rec.Body.String(), `src="/linked-photo.png?static"`) {
			t.Errorf("image alias page missing image component:\n%s", rec.Body.String())
		}
	})

	t.Run("static and resize", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/alias.txt?static", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "target text" {
			t.Fatalf("GET /alias.txt?static = %d %q", rec.Code, rec.Body.String())
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Errorf("alias static Location = %q, want empty", loc)
		}

		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/linked-photo.png?static", nil))
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("GET /linked-photo.png?static = %d type %q", rec.Code, rec.Header().Get("Content-Type"))
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Errorf("alias image static Location = %q, want empty", loc)
		}

		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/linked-photo.png?static&width=10&height=10", nil))
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("resize alias = %d type %q", rec.Code, rec.Header().Get("Content-Type"))
		}
	})

	t.Run("api", func(t *testing.T) {
		_, page := getAPIPage(t, handler, "/?api")
		byPath := make(map[string]apiItem, len(page.Resources))
		for _, item := range page.Resources {
			byPath[item.Path] = item
		}

		alias, ok := byPath["alias.txt"]
		if !ok {
			t.Fatalf("root API missing alias.txt: %#v", page.Resources)
		}
		if alias.ID != "card-alias.txt" || alias.Title != "alias.txt" || alias.Badge != "txt" ||
			alias.Description != "target text" || alias.IsDir {
			t.Errorf("alias API item = %+v", alias)
		}

		imageAlias, ok := byPath["linked-photo.png"]
		if !ok {
			t.Fatalf("root API missing linked-photo.png: %#v", page.Resources)
		}
		if imageAlias.Title != "linked-photo.png" || imageAlias.Badge != "" || imageAlias.IsDir {
			t.Errorf("image alias API item = %+v", imageAlias)
		}
		if imageAlias.Cover != "photo.png" {
			t.Errorf("image alias cover = %q, want photo.png", imageAlias.Cover)
		}

		dirAlias, ok := byPath["alias-dir"]
		if !ok {
			t.Fatalf("root API missing alias-dir: %#v", page.Resources)
		}
		if dirAlias.Title != "alias-dir" || !dirAlias.IsDir || dirAlias.Cover != "target-dir/.meta/cover.png" {
			t.Errorf("dir alias API item = %+v", dirAlias)
		}

		rec, aliasPage := getAPIPage(t, handler, "/alias.txt?api")
		if rec.Code != http.StatusOK || aliasPage.Page.Description != "target text" {
			t.Errorf("GET /alias.txt?api = %d %+v", rec.Code, aliasPage)
		}
	})
}

func TestSymlinkAliasDirectoryPage(t *testing.T) {
	s, _, _, _ := setupServerTest(t)
	handler := s.Handler()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/alias-dir", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /alias-dir status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Errorf("GET /alias-dir Location = %q, want empty", loc)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<h1 id="target">Target</h1>`,
		`/target-dir/.meta/index.css?static`,
		`href="/alias-dir/child.txt"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /alias-dir missing %q\n%s", want, body)
		}
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/alias-dir?api", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /alias-dir?api status = %d", rec.Code)
	}
	var page apiPageItems
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode alias-dir api: %v\n%s", err, rec.Body.String())
	}
	if len(page.Resources) != 1 {
		t.Fatalf("alias-dir API resources = %#v", page.Resources)
	}
	child := page.Resources[0]
	if child.Path != "alias-dir/child.txt" || child.Title != "child.txt" ||
		child.Description != "target child" || child.Badge != "txt" {
		t.Errorf("alias-dir child item = %+v", child)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/alias-dir/child.txt?static", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "target child" {
		t.Fatalf("GET /alias-dir/child.txt?static = %d %q", rec.Code, rec.Body.String())
	}
}

func TestSymlinkAliasMarkersAndHideItems(t *testing.T) {
	s, uploads, _, _ := setupServerTest(t)
	handler := s.Handler()

	symlinkTest(t, "target.txt", filepath.Join(uploads, ".hidden-alias.txt"))
	symlinkTest(t, "target.txt", filepath.Join(uploads, "!pinned-alias.txt"))
	symlinkTest(t, "target.txt", filepath.Join(uploads, "#demoted-alias.txt"))
	symlinkTest(t, "target-dir", filepath.Join(uploads, "_docs-alias"))

	_, page := getAPIPage(t, handler, "/?api")
	if len(page.HiddenResources) != 1 || page.HiddenResources[0].Path != ".hidden-alias.txt" {
		t.Fatalf("hidden resources = %#v", page.HiddenResources)
	}
	if len(page.Resources) == 0 || page.Resources[0].Path != "%21pinned-alias.txt" ||
		page.Resources[0].Title != "pinned-alias.txt" || !page.Resources[0].Expanded {
		t.Fatalf("pinned alias resource = %#v", page.Resources)
	}
	if len(page.DemotedResources) != 1 || page.DemotedResources[0].Path != "%23demoted-alias.txt" ||
		page.DemotedResources[0].Title != "demoted-alias.txt" {
		t.Fatalf("demoted alias resource = %#v", page.DemotedResources)
	}
	if len(page.Sections) != 1 || page.Sections[0].Label != "docs-alias" ||
		page.Sections[0].Slug != "docs-alias" || len(page.Sections[0].Resources) != 1 {
		t.Fatalf("alias section = %#v", page.Sections)
	}
	sectionItem := page.Sections[0].Resources[0]
	if sectionItem.Path != "_docs-alias/child.txt" || sectionItem.Title != "child.txt" || sectionItem.Description != "target child" {
		t.Errorf("alias section child = %+v", sectionItem)
	}

	writeTestFile(t, filepath.Join(uploads, content.ConfigFileJSON), `{"hide-items": true}`)
	_, hiddenPage := getAPIPage(t, handler, "/?api")
	if len(hiddenPage.HiddenResources) != 0 {
		t.Errorf("hidden resources with hide-items true = %#v", hiddenPage.HiddenResources)
	}
}

func TestInvalidSymlinkAccess(t *testing.T) {
	s, uploads, _, _ := setupServerTest(t)
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	s.logger = logger
	s.store.SetLogger(logger)
	handler := s.Handler()

	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	writeTestFile(t, outsideFile, "outside secret")
	writeTestFile(t, filepath.Join(outsideDir, "nested.txt"), "outside nested")
	symlinkTest(t, outsideFile, filepath.Join(uploads, "external.txt"))
	symlinkTest(t, "missing-target", filepath.Join(uploads, "broken.txt"))
	symlinkTest(t, "cycle-b", filepath.Join(uploads, "cycle-a"))
	symlinkTest(t, "cycle-a", filepath.Join(uploads, "cycle-b"))
	symlinkTest(t, outsideDir, filepath.Join(uploads, "external-dir"))
	symlinkTest(t, ".", filepath.Join(uploads, "self-loop"))

	for _, path := range []string{"/external.txt", "/broken.txt", "/cycle-a", "/external-dir", "/external-dir/nested.txt", "/self-loop"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q", path, ct)
		}
	}

	for _, path := range []string{"/external.txt?api", "/broken.txt?api", "/external-dir/nested.txt?api"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"error":"not found"`) {
			t.Errorf("GET %s = %d %q", path, rec.Code, rec.Body.String())
		}
	}

	for _, path := range []string{
		"/external.txt?static",
		"/broken.txt?static",
		"/external-dir/nested.txt?static",
		"/external.txt?static&width=10&height=10",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "outside") {
			t.Errorf("GET %s leaked outside content: %q", path, rec.Body.String())
		}
	}

	_, page := getAPIPage(t, handler, "/?api")
	for _, item := range append(append([]apiItem{}, page.Resources...), page.HiddenResources...) {
		for _, bad := range []string{"external.txt", "broken.txt", "cycle-a", "cycle-b", "external-dir", "self-loop"} {
			if item.Path == bad {
				t.Errorf("invalid symlink %q listed in API: %+v", bad, item)
			}
		}
	}

	logged := logs.String()
	for _, want := range []string{
		"uploads path rejected",
		"invalid symlink in uploads",
		"static path rejected",
	} {
		if !strings.Contains(logged, want) {
			t.Errorf("logs missing %q:\n%s", want, logged)
		}
	}
}

func TestLinkExtensionIsOrdinaryFile(t *testing.T) {
	s, uploads, _, _ := setupServerTest(t)
	handler := s.Handler()

	writeTestFile(t, filepath.Join(uploads, "old.link"), "https://example.com/old")
	writeTestFile(t, filepath.Join(uploads, "olddir", content.MetaDirName, "index.link"), "target.txt")
	writeTestFile(t, filepath.Join(uploads, "olddir", "note.txt"), "note")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/old.link", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /old.link status = %d, want 200", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Errorf("GET /old.link Location = %q, want empty", loc)
	}
	if !strings.Contains(rec.Body.String(), "https://example.com/old") {
		t.Errorf("GET /old.link body missing file content:\n%s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/old.link?static", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "https://example.com/old" {
		t.Fatalf("GET /old.link?static = %d %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/olddir", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Location") != "" {
		t.Fatalf("GET /olddir = %d Location %q", rec.Code, rec.Header().Get("Location"))
	}

	_, page := getAPIPage(t, handler, "/old.link?api")
	if page.Page.Description != "https://example.com/old" {
		t.Errorf("old.link API page description = %q", page.Page.Description)
	}
	_, oldDir := getAPIPage(t, handler, "/olddir?api")
	if len(oldDir.Resources) != 1 || oldDir.Resources[0].Path != "olddir/note.txt" {
		t.Errorf("olddir API resources = %#v", oldDir.Resources)
	}
}

func TestBackupSymlinks(t *testing.T) {
	s, uploads, _, _ := setupServerTest(t)
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	s.logger = logger
	s.store.SetLogger(logger)

	outside := filepath.Join(t.TempDir(), "outside-secret.txt")
	writeTestFile(t, outside, "outside secret")
	symlinkTest(t, outside, filepath.Join(uploads, "external-backup.txt"))
	symlinkTest(t, "missing-target", filepath.Join(uploads, "broken-backup.txt"))
	symlinkTest(t, ".", filepath.Join(uploads, "loop-backup"))

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup"))
	if rec.Code != http.StatusOK {
		t.Fatalf("backup status = %d, want 200", rec.Code)
	}

	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	files := make(map[string]string)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(data)
		if strings.Contains(string(data), "outside secret") {
			t.Errorf("backup leaked outside content in %q", f.Name)
		}
	}
	if files["alias.txt"] != "target text" {
		t.Errorf("backup alias.txt = %q, want target text", files["alias.txt"])
	}
	for _, name := range []string{"external-backup.txt", "broken-backup.txt", "loop-backup"} {
		if _, ok := files[name]; ok {
			t.Errorf("backup should skip %s", name)
		}
	}
	for name := range files {
		if strings.HasPrefix(name, "alias-dir") {
			t.Errorf("backup should not recurse into directory symlink: %s", name)
		}
	}

	logged := logs.String()
	for _, want := range []string{"skipping invalid symlink in backup", "skipping symlink outside uploads in backup"} {
		if !strings.Contains(logged, want) {
			t.Errorf("backup logs missing %q:\n%s", want, logged)
		}
	}
}
