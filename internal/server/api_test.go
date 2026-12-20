package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/content"
	"github.com/iwwwanow/owo/internal/site"
)

func TestPageItemsAPIMapping(t *testing.T) {
	page := site.PageData{
		Page: site.Page{
			Title:       "Page title",
			Description: "Page description",
			Cover:       "cover.png",
			Html:        "secret.html",
			Css:         "secret.css",
			Js:          "secret.js",
		},
		Resources: []site.ChildResource{
			{
				ID:            "card-a.txt",
				Path:          "a.txt",
				Title:         "a.txt",
				Description:   "item description",
				Cover:         "cover.png",
				CoverIsVideo:  true,
				IsDir:         true,
				Badge:         "txt",
				Expanded:      true,
				DividerBefore: true,
			},
		},
		Sections: []site.Section{
			{
				Label:     "Docs",
				Slug:      "docs",
				Resources: []site.ChildResource{{ID: "card-b", Path: "b", Title: "b"}},
				Demoted:   []site.ChildResource{{ID: "card-d", Path: "d", Title: "d"}},
			},
		},
		DemotedResources: []site.ChildResource{{ID: "card-demoted", Path: "%23old.txt", Title: "old.txt"}},
		HiddenResources:  []site.ChildResource{{ID: "card-hidden", Path: ".hidden", Title: ".hidden"}},
	}

	body, err := json.Marshal(newPageItemsResponse(page))
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	for _, key := range []string{"page", "resources", "sections", "demotedResources", "hiddenResources"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("response missing key %q in %s", key, body)
		}
	}
	pageObj := decoded["page"].(map[string]any)
	if len(pageObj) != 3 {
		t.Errorf("page keys = %v, want exactly title/description/cover", pageObj)
	}
	for _, key := range []string{"title", "description", "cover"} {
		if _, ok := pageObj[key]; !ok {
			t.Errorf("page missing key %q in %s", key, body)
		}
	}
	for _, secret := range []string{"secret.html", "secret.css", "secret.js"} {
		if strings.Contains(string(body), secret) {
			t.Errorf("API response leaked internal field %q: %s", secret, body)
		}
	}

	item := decoded["resources"].([]any)[0].(map[string]any)
	itemKeys := []string{
		"id", "path", "title", "description", "cover",
		"coverIsVideo", "isDir", "badge", "expanded", "dividerBefore",
	}
	if len(item) != len(itemKeys) {
		t.Errorf("item keys = %v, want %v", item, itemKeys)
	}
	for _, key := range itemKeys {
		if _, ok := item[key]; !ok {
			t.Errorf("item missing key %q in %s", key, body)
		}
	}
	if item["coverIsVideo"] != true || item["isDir"] != true || item["expanded"] != true || item["dividerBefore"] != true {
		t.Errorf("item boolean fields = %v", item)
	}

	emptyBody, err := json.Marshal(newPageItemsResponse(site.PageData{}))
	if err != nil {
		t.Fatalf("json.Marshal empty: %v", err)
	}
	for _, want := range []string{
		`"resources":[]`,
		`"sections":[]`,
		`"demotedResources":[]`,
		`"hiddenResources":[]`,
	} {
		if !strings.Contains(string(emptyBody), want) {
			t.Errorf("empty response missing %q: %s", want, emptyBody)
		}
	}
}

func setupAPITestServer(t *testing.T) (*Server, string, string) {
	t.Helper()

	root := t.TempDir()
	uploads := filepath.Join(root, "uploads")
	static := filepath.Join(root, "static")
	cache := filepath.Join(root, "cache")
	for _, dir := range []string{uploads, static, cache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	writeTestFile(t, filepath.Join(uploads, "!top.txt"), "top")
	writeTestFile(t, filepath.Join(uploads, "#bottom.txt"), "bottom")
	writeTestFile(t, filepath.Join(uploads, ".hidden.txt"), "hidden")
	writeTestFile(t, filepath.Join(uploads, "cover.png"), "png")
	writeTestFile(t, filepath.Join(uploads, "plain.txt"), "plain")
	writeTestFile(t, filepath.Join(uploads, "файл.txt"), "cyrillic")
	writeTestFile(t, filepath.Join(uploads, "folder", "child.txt"), "child")
	writeTestFile(t, filepath.Join(uploads, "folder", content.MetaDirName, "cover.mp4"), "mp4")
	writeTestFile(t, filepath.Join(uploads, "_docs", "!pin.txt"), "pin")
	writeTestFile(t, filepath.Join(uploads, "_docs", "#old.txt"), "old")
	writeTestFile(t, filepath.Join(uploads, "_docs", "guide.md"), "# guide")
	writeTestFile(t, filepath.Join(uploads, "_docs", ".secret.txt"), "secret")
	writeTestFile(t, filepath.Join(static, "style.css"), "css")

	return newTestServer(t, uploads, static, cache, ""), uploads, static
}

func getAPIPage(t *testing.T, handler http.Handler, target string) (*httptest.ResponseRecorder, apiPageItems) {
	t.Helper()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, body = %s", target, rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("GET %s Content-Type = %q", target, ct)
	}
	var page apiPageItems
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("GET %s decode: %v\n%s", target, err, rec.Body.String())
	}
	return rec, page
}

func TestPageItemsAPIStructure(t *testing.T) {
	s, _, _ := setupAPITestServer(t)
	handler := s.Handler()

	_, root := getAPIPage(t, handler, "/?api")
	if root.Page.Cover != "cover.png" {
		t.Errorf("root page cover = %q, want cover.png", root.Page.Cover)
	}
	wantResources := []apiItem{
		{
			ID:          "card-%21top.txt",
			Path:        "%21top.txt",
			Title:       "top.txt",
			Description: "top",
			Badge:       "txt",
			Expanded:    true,
		},
		{
			ID:           "card-folder",
			Path:         "folder",
			Title:        "folder",
			Cover:        "folder/.meta/cover.mp4",
			CoverIsVideo: true,
			IsDir:        true,
		},
		{
			ID:            "card-cover.png",
			Path:          "cover.png",
			Title:         "cover.png",
			Cover:         "cover.png",
			DividerBefore: true,
		},
		{
			ID:          "card-plain.txt",
			Path:        "plain.txt",
			Title:       "plain.txt",
			Description: "plain",
			Badge:       "txt",
		},
		{
			ID:          "card-fail.txt",
			Path:        "fail.txt",
			Title:       "файл.txt",
			Description: "cyrillic",
			Badge:       "txt",
		},
	}
	if !reflect.DeepEqual(root.Resources, wantResources) {
		t.Errorf("root resources = %#v\nwant %#v", root.Resources, wantResources)
	}
	wantDemoted := []apiItem{
		{
			ID:          "card-%23bottom.txt",
			Path:        "%23bottom.txt",
			Title:       "bottom.txt",
			Description: "bottom",
			Badge:       "txt",
		},
	}
	if !reflect.DeepEqual(root.DemotedResources, wantDemoted) {
		t.Errorf("root demotedResources = %#v\nwant %#v", root.DemotedResources, wantDemoted)
	}
	wantHidden := []apiItem{
		{
			ID:          "card-.hidden.txt",
			Path:        ".hidden.txt",
			Title:       ".hidden.txt",
			Description: "hidden",
			Badge:       "txt",
		},
	}
	if !reflect.DeepEqual(root.HiddenResources, wantHidden) {
		t.Errorf("root hiddenResources = %#v\nwant %#v", root.HiddenResources, wantHidden)
	}
	wantSections := []apiSection{
		{
			Label: "docs",
			Slug:  "docs",
			Resources: []apiItem{
				{
					ID:          "card-_docs-%21pin.txt",
					Path:        "_docs/%21pin.txt",
					Title:       "pin.txt",
					Description: "pin",
					Badge:       "txt",
					Expanded:    true,
				},
				{
					ID:          "card-_docs-guide.md",
					Path:        "_docs/guide.md",
					Title:       "guide.md",
					Description: "# guide",
					Badge:       "md",
				},
			},
			Demoted: []apiItem{
				{
					ID:          "card-_docs-%23old.txt",
					Path:        "_docs/%23old.txt",
					Title:       "old.txt",
					Description: "old",
					Badge:       "txt",
				},
			},
		},
	}
	if !reflect.DeepEqual(root.Sections, wantSections) {
		t.Errorf("root sections = %#v\nwant %#v", root.Sections, wantSections)
	}

	_, folder := getAPIPage(t, handler, "/folder?api")
	if folder.Page.Cover != "folder/.meta/cover.mp4" {
		t.Errorf("folder page cover = %q", folder.Page.Cover)
	}
	wantFolder := []apiItem{
		{
			ID:          "card-folder-child.txt",
			Path:        "folder/child.txt",
			Title:       "child.txt",
			Description: "child",
			Badge:       "txt",
		},
	}
	if !reflect.DeepEqual(folder.Resources, wantFolder) {
		t.Errorf("folder resources = %#v\nwant %#v", folder.Resources, wantFolder)
	}

	fileRec, plain := getAPIPage(t, handler, "/plain.txt?api")
	body := fileRec.Body.String()
	for _, want := range []string{
		`"resources":[]`,
		`"sections":[]`,
		`"demotedResources":[]`,
		`"hiddenResources":[]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("file API response missing %q: %s", want, body)
		}
	}
	if len(plain.Resources) != 0 || len(plain.Sections) != 0 || plain.Page.Cover != "" {
		t.Errorf("file API response = %#v", plain)
	}

	for _, target := range []string{"/fail.txt?api", "/файл.txt?api"} {
		rec, page := getAPIPage(t, handler, target)
		body := rec.Body.String()
		for _, internal := range []string{`"markdown"`, `"html"`, `"css"`, `"js"`, `"contentPath"`, `"resource"`} {
			if strings.Contains(body, internal) {
				t.Errorf("GET %s leaked internal field %q: %s", target, internal, body)
			}
		}
		if page.Page.Description != "cyrillic" {
			t.Errorf("GET %s page description = %q, want cyrillic", target, page.Page.Description)
		}
		if len(page.Resources) != 0 {
			t.Errorf("GET %s resources = %#v, want empty", target, page.Resources)
		}
	}
}

func TestPageItemsAPIHideItems(t *testing.T) {
	s, uploads, _ := setupAPITestServer(t)
	handler := s.Handler()

	_, visible := getAPIPage(t, handler, "/?api")
	if len(visible.HiddenResources) != 1 || visible.HiddenResources[0].Path != ".hidden.txt" {
		t.Fatalf("hidden resources without config = %#v", visible.HiddenResources)
	}

	writeTestFile(t, filepath.Join(uploads, content.ConfigFileJSON), `{"hide-items": true}`)
	_, hidden := getAPIPage(t, handler, "/?api")
	if len(hidden.HiddenResources) != 0 {
		t.Errorf("hidden resources with hide-items true = %#v, want empty", hidden.HiddenResources)
	}
	for _, item := range hidden.Resources {
		if item.Path == content.ConfigFileJSON {
			t.Errorf("config file listed as resource: %#v", item)
		}
	}

	writeTestFile(t, filepath.Join(uploads, content.ConfigFileJSON), `{"hide-items": "yes"}`)
	_, invalid := getAPIPage(t, handler, "/?api")
	if len(invalid.HiddenResources) != 1 || invalid.HiddenResources[0].Path != ".hidden.txt" {
		t.Errorf("hidden resources with invalid config = %#v", invalid.HiddenResources)
	}
}

func TestPageItemsAPIErrorsAndPriority(t *testing.T) {
	s, _, _ := setupAPITestServer(t)
	handler := s.Handler()

	missingCases := []string{"/missing?api", "/missing.link?api"}
	for _, target := range missingCases {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s status = %d, want 404", target, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q", target, ct)
		}
		var apiErr apiError
		if err := json.Unmarshal(rec.Body.Bytes(), &apiErr); err != nil {
			t.Fatalf("GET %s decode error: %v\n%s", target, err, rec.Body.String())
		}
		if apiErr.Error != "not found" {
			t.Errorf("GET %s error = %q, want not found", target, apiErr.Error)
		}
		if strings.Contains(rec.Body.String(), "<html") {
			t.Errorf("GET %s returned HTML: %s", target, rec.Body.String())
		}
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = "/../outside"
	req.URL.RawQuery = "api"
	s.processRequest(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("traversal API status = %d, want 404", rec.Code)
	}
	var traversalErr apiError
	if err := json.Unmarshal(rec.Body.Bytes(), &traversalErr); err != nil {
		t.Fatalf("traversal API decode: %v\n%s", err, rec.Body.String())
	}
	if traversalErr.Error != "not found" {
		t.Errorf("traversal API error = %q, want not found", traversalErr.Error)
	}

	for _, target := range []string{"/plain.txt?static&api", "/plain.txt?api&static"} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", target, rec.Code)
		}
		if rec.Body.String() != "plain" {
			t.Errorf("GET %s body = %q, want raw file plain", target, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); strings.HasPrefix(ct, "application/json") {
			t.Errorf("GET %s Content-Type = %q, want static content type", target, ct)
		}
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/style.css?api", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "css" {
		t.Errorf("GET /static/style.css?api = %d %q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/css" {
		t.Errorf("GET /static/style.css?api Content-Type = %q", ct)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/backup?api", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /backup?api status = %d, want 401", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/cache/clear?api", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("POST /cache/clear?api status = %d, want 401", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/plain.txt", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /plain.txt status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("GET /plain.txt Content-Type = %q, want HTML", ct)
	}
	if !strings.Contains(rec.Body.String(), "plain") {
		t.Errorf("GET /plain.txt body missing content")
	}
}

func TestPageItemsAPILinkRedirect(t *testing.T) {
	s, _, _, _ := setupServerTest(t)
	handler := s.Handler()

	for _, tc := range []struct {
		target   string
		location string
	}{
		{"/linked?api", "/Tsel/fail%20one.jpg"},
		{"/internal.link?api", "/Tsel/fail%20one.jpg"},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))
		if rec.Code != http.StatusFound {
			t.Errorf("GET %s status = %d, want 302", tc.target, rec.Code)
			continue
		}
		if loc := rec.Header().Get("Location"); loc != tc.location {
			t.Errorf("GET %s Location = %q, want %q", tc.target, loc, tc.location)
		}
	}
}
