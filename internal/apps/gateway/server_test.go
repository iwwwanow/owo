package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestNewDefaultsLogger(t *testing.T) {
	s := New(Options{})
	if s.logger == nil {
		t.Fatal("New with nil logger should use default logger")
	}
}

func TestHandler(t *testing.T) {
	s := New(Options{Logger: discardLogger()})
	handler := s.Handler()
	mux, ok := handler.(*http.ServeMux)
	if !ok {
		t.Fatalf("Handler() = %T, want *http.ServeMux", handler)
	}
	_, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, "/", nil))
	if pattern != "/" {
		t.Fatalf("root handler pattern = %q, want /", pattern)
	}
}

func TestGatewayResourceRoutes(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	process := stack.server.Handler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/page", nil)
	req.Host = "my.host:8080"
	process.ServeHTTP(rec, req)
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
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "card-plain.txt") {
		t.Errorf("GET / body missing card-plain.txt\n%s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/missing", nil)
	req.Host = "my.host:8080"
	process.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing resource status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("missing resource Content-Type = %q", ct)
	}
	body = rec.Body.String()
	for _, want := range []string{
		`<h1 id="error-404">404 Not Found</h1>`,
		`<h5>my.host:8080</h5>`,
		`<header class="grid header">`,
		`<footer class="grid footer">`,
		`<code>/missing</code>`,
		`href="/"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing resource body missing %q\n%s", want, body)
		}
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = `/<script>alert(1)</script>`
	process.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("escaped path status = %d, want 404", rec.Code)
	}
	body = rec.Body.String()
	if !strings.Contains(body, `&lt;script&gt;alert(1)&lt;/script&gt;`) {
		t.Errorf("escaped path missing from body\n%s", body)
	}
	if strings.Contains(body, `<script>alert(1)</script>`) {
		t.Errorf("unescaped path in body\n%s", body)
	}

	rec = httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing.link", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing link status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("missing link Content-Type = %q", ct)
	}

	rec = httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing?api", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing api status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("missing api Content-Type = %q", ct)
	}
	if strings.TrimSpace(rec.Body.String()) != `{"error":"not found"}` {
		t.Errorf("missing api body = %q", rec.Body.String())
	}

	// ?static traversal stays plain 404.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = "/../outside"
	req.URL.RawQuery = "static"
	stack.server.processRequest(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("static traversal status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("static traversal Content-Type = %q", ct)
	}
}

func TestGatewayAliases(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	process := stack.server.Handler()
	if err := os.Symlink("photo.png", filepath.Join(stack.uploads, "linked-photo.png")); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/alias.txt", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "target text") {
		t.Fatalf("GET /alias.txt = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/alias.txt?static", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "target text" {
		t.Fatalf("GET /alias.txt?static = %d %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/linked-photo.png?static&width=10&height=10", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("resize alias = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	rec = httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/alias.txt?api", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"description":"target text"`) {
		t.Fatalf("GET /alias.txt?api = %d %s", rec.Code, rec.Body.String())
	}
}

func TestGatewayTraversalPathsRejected(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	cases := []struct {
		name  string
		path  string
		query string
	}{
		{"resource path", "/../outside", ""},
		{"static upload path", "/../outside", "static"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.URL.Path = tc.path
			req.URL.RawQuery = tc.query
			rec := httptest.NewRecorder()
			stack.server.processRequest(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", rec.Code)
			}
			wantType := "text/plain; charset=utf-8"
			if tc.query == "" {
				wantType = "text/html; charset=utf-8"
			}
			if ct := rec.Header().Get("Content-Type"); ct != wantType {
				t.Errorf("Content-Type = %q, want %q", ct, wantType)
			}
		})
	}
}

func TestGatewayPageItemsJSON(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	process := stack.server.Handler()
	for _, url := range []string{"/?api", "/page?api"} {
		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, body = %s", url, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q", url, ct)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("GET %s JSON: %v", url, err)
		}
		for _, key := range []string{"page", "resources", "sections", "demotedResources", "hiddenResources"} {
			if _, ok := body[key]; !ok {
				t.Errorf("GET %s JSON missing key %q", url, key)
			}
		}
	}
}

func TestGatewayPageItemsRichConversion(t *testing.T) {
	page := domain.PageData{
		Page:     domain.Page{Title: "T", Description: "D", Cover: "C"},
		Resource: domain.PageResource{Type: "html", IsGit: true, GitFailed: true},
		Resources: []domain.ChildResource{{
			ID: "id1", Path: "p1", Title: "T1", Description: "D1", Cover: "C1",
			CoverIsVideo: true, IsDir: true, Badge: "B", Expanded: true, DividerBefore: true,
			IsGit: true, GitFailed: true,
		}},
		DemotedResources: []domain.ChildResource{{ID: "d1"}},
		HiddenResources:  []domain.ChildResource{{ID: "h1"}},
		Sections: []domain.Section{{
			Label:     "Sec",
			Slug:      "sec",
			Resources: []domain.ChildResource{{ID: "s1"}},
			Demoted:   []domain.ChildResource{{ID: "sd1"}},
		}},
	}
	coreClient := &fakeCore{getPageData: func(context.Context, string, string) (domain.PageData, error) {
		return page, nil
	}}
	s := newFakeGateway(nil, coreClient, nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/rich?api", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var got apiPageItems
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Page.Title != "T" || got.Page.Description != "D" || got.Page.Cover != "C" ||
		!got.Page.IsGit || !got.Page.GitFailed {
		t.Errorf("page = %+v", got.Page)
	}
	if len(got.Resources) != 1 || got.Resources[0].ID != "id1" || !got.Resources[0].CoverIsVideo ||
		!got.Resources[0].IsDir || got.Resources[0].Badge != "B" || !got.Resources[0].Expanded ||
		!got.Resources[0].DividerBefore || !got.Resources[0].IsGit || !got.Resources[0].GitFailed {
		t.Errorf("resources = %+v", got.Resources)
	}
	if len(got.DemotedResources) != 1 || got.DemotedResources[0].ID != "d1" {
		t.Errorf("demoted = %+v", got.DemotedResources)
	}
	if len(got.HiddenResources) != 1 || got.HiddenResources[0].ID != "h1" {
		t.Errorf("hidden = %+v", got.HiddenResources)
	}
	if len(got.Sections) != 1 || got.Sections[0].Label != "Sec" || got.Sections[0].Slug != "sec" ||
		len(got.Sections[0].Resources) != 1 || got.Sections[0].Resources[0].ID != "s1" ||
		len(got.Sections[0].Demoted) != 1 || got.Sections[0].Demoted[0].ID != "sd1" {
		t.Errorf("sections = %+v", got.Sections)
	}
}

func TestGatewayPageItemsGitJSON(t *testing.T) {
	page := domain.PageData{
		Page:     domain.Page{Title: "T"},
		Resource: domain.PageResource{Type: "html", IsGit: true, GitFailed: true},
		Resources: []domain.ChildResource{
			{ID: "git-ok", Path: "git-ok", Title: "git-ok", IsDir: true, IsGit: true},
			{ID: "git-fail", Path: "git-fail", Title: "git-fail", IsDir: true, IsGit: true, GitFailed: true},
			{ID: "plain-dir", Path: "plain-dir", Title: "plain-dir", IsDir: true},
		},
		DemotedResources: []domain.ChildResource{{ID: "d1", IsGit: true, GitFailed: true}},
		HiddenResources:  []domain.ChildResource{{ID: "h1", IsGit: true}},
		Sections: []domain.Section{{
			Label:     "Sec",
			Slug:      "sec",
			Resources: []domain.ChildResource{{ID: "s1", IsGit: true}},
			Demoted:   []domain.ChildResource{{ID: "sd1", GitFailed: true}},
		}},
	}
	coreClient := &fakeCore{getPageData: func(context.Context, string, string) (domain.PageData, error) {
		return page, nil
	}}
	s := newFakeGateway(nil, coreClient, nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/git?api", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	pageObj, ok := raw["page"].(map[string]any)
	if !ok {
		t.Fatalf("page = %#v", raw["page"])
	}
	if pageObj["isGit"] != true || pageObj["gitFailed"] != true {
		t.Errorf("page git keys = %#v", pageObj)
	}
	resources, ok := raw["resources"].([]any)
	if !ok || len(resources) != 3 {
		t.Fatalf("resources = %#v", raw["resources"])
	}
	checkItemGit := func(label string, value any, wantGit, wantFailed bool) {
		t.Helper()
		item, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("%s item = %#v", label, value)
		}
		gotGit, ok := item["isGit"]
		if !ok {
			t.Errorf("%s missing isGit key: %#v", label, item)
		} else if gotGit != wantGit {
			t.Errorf("%s isGit = %#v, want %v", label, gotGit, wantGit)
		}
		gotFailed, ok := item["gitFailed"]
		if !ok {
			t.Errorf("%s missing gitFailed key: %#v", label, item)
		} else if gotFailed != wantFailed {
			t.Errorf("%s gitFailed = %#v, want %v", label, gotFailed, wantFailed)
		}
	}
	checkItemGit("git-ok", resources[0], true, false)
	checkItemGit("git-fail", resources[1], true, true)
	checkItemGit("plain-dir", resources[2], false, false)

	demoted, ok := raw["demotedResources"].([]any)
	if !ok || len(demoted) != 1 {
		t.Fatalf("demotedResources = %#v", raw["demotedResources"])
	}
	checkItemGit("demoted", demoted[0], true, true)

	hidden, ok := raw["hiddenResources"].([]any)
	if !ok || len(hidden) != 1 {
		t.Fatalf("hiddenResources = %#v", raw["hiddenResources"])
	}
	checkItemGit("hidden", hidden[0], true, false)

	sections, ok := raw["sections"].([]any)
	if !ok || len(sections) != 1 {
		t.Fatalf("sections = %#v", raw["sections"])
	}
	section, ok := sections[0].(map[string]any)
	if !ok {
		t.Fatalf("section = %#v", sections[0])
	}
	sectionResources, ok := section["resources"].([]any)
	if !ok || len(sectionResources) != 1 {
		t.Fatalf("section resources = %#v", section["resources"])
	}
	checkItemGit("section resource", sectionResources[0], true, false)
	sectionDemoted, ok := section["demoted"].([]any)
	if !ok || len(sectionDemoted) != 1 {
		t.Fatalf("section demoted = %#v", section["demoted"])
	}
	checkItemGit("section demoted", sectionDemoted[0], false, true)
}

func TestGatewayEmptyResourceType(t *testing.T) {
	coreClient := &fakeCore{getPageData: func(context.Context, string, string) (domain.PageData, error) {
		return domain.PageData{}, nil
	}}
	s := newFakeGateway(nil, coreClient, nil)
	process := s.Handler()

	rec := httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/empty?api", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("api empty type status = %d", rec.Code)
	}
	if strings.TrimSpace(rec.Body.String()) != `{"error":"not found"}` {
		t.Errorf("api empty type body = %q", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/empty", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("html empty type status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("html empty type Content-Type = %q", ct)
	}
}

func TestGatewayResourceErrors(t *testing.T) {
	t.Run("get page errors", func(t *testing.T) {
		cases := []struct {
			name     string
			err      error
			query    string
			wantCode int
			wantType string
			wantBody string
		}{
			{"failed precondition", status.Error(codes.FailedPrecondition, "inactive"), "", http.StatusNotFound, "text/plain; charset=utf-8", "404 page not found"},
			{"not found html", status.Error(codes.NotFound, "missing"), "", http.StatusNotFound, "text/html; charset=utf-8", "404 Not Found"},
			{"invalid argument api", status.Error(codes.InvalidArgument, "bad"), "api", http.StatusNotFound, "application/json; charset=utf-8", `"error":"not found"`},
			{"internal html", status.Error(codes.Internal, "boom"), "", http.StatusInternalServerError, "text/html; charset=utf-8", "500 Internal Server Error"},
			{"internal api", status.Error(codes.Internal, "boom"), "api", http.StatusInternalServerError, "application/json; charset=utf-8", `"error":"internal server error"`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				coreClient := &fakeCore{getPageData: func(context.Context, string, string) (domain.PageData, error) {
					return domain.PageData{}, tc.err
				}}
				s := newFakeGateway(nil, coreClient, nil)
				target := "/x"
				if tc.query != "" {
					target += "?" + tc.query
				}
				rec := httptest.NewRecorder()
				s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
				if rec.Code != tc.wantCode {
					t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantCode, rec.Body.String())
				}
				if ct := rec.Header().Get("Content-Type"); ct != tc.wantType {
					t.Errorf("Content-Type = %q, want %q", ct, tc.wantType)
				}
				if !strings.Contains(rec.Body.String(), tc.wantBody) {
					t.Errorf("body = %q, want contains %q", rec.Body.String(), tc.wantBody)
				}
			})
		}
	})

	t.Run("render page errors", func(t *testing.T) {
		page := domain.PageData{Resource: domain.PageResource{Type: "html"}}
		coreClient := &fakeCore{getPageData: func(context.Context, string, string) (domain.PageData, error) {
			return page, nil
		}}
		cases := []struct {
			name      string
			renderErr error
			errorErr  error
			wantCode  int
			wantBody  string
		}{
			{"failed precondition", status.Error(codes.FailedPrecondition, "inactive"), nil, http.StatusNotFound, "404 page not found"},
			{"internal render falls back to error page", status.Error(codes.Internal, "boom"), nil, http.StatusInternalServerError, "500 Internal Server Error"},
			{"error page failure falls back plain", status.Error(codes.Internal, "boom"), status.Error(codes.Internal, "down"), http.StatusInternalServerError, "internal server error"},
			{"error page failed precondition", status.Error(codes.Internal, "boom"), status.Error(codes.FailedPrecondition, "inactive"), http.StatusNotFound, "404 page not found"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				rendererClient := &fakeRenderer{
					renderResourcePage: func(context.Context, domain.PageData, string, string) (string, error) {
						return "", tc.renderErr
					},
					renderErrorPage: func(context.Context, int, string, string, string, string, string) (string, error) {
						if tc.errorErr != nil {
							return "", tc.errorErr
						}
						return "<html>500 Internal Server Error</html>", nil
					},
				}
				s := newFakeGateway(nil, coreClient, rendererClient)
				rec := httptest.NewRecorder()
				s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/page", nil))
				if rec.Code != tc.wantCode {
					t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantCode, rec.Body.String())
				}
				if !strings.Contains(rec.Body.String(), tc.wantBody) {
					t.Errorf("body = %q, want contains %q", rec.Body.String(), tc.wantBody)
				}
			})
		}
	})
}
