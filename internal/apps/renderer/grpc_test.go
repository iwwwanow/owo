package renderer

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type fakeFeatureSource struct {
	statuses map[string]domain.FeatureStatus
	err      error
}

func (f *fakeFeatureSource) FeatureStatus(_ context.Context, featureID string) (domain.FeatureStatus, bool, error) {
	if f.err != nil {
		return domain.FeatureStatus{}, false, f.err
	}
	st, ok := f.statuses[featureID]
	return st, ok, nil
}

func activeFeatures() *fakeFeatureSource {
	return &fakeFeatureSource{statuses: map[string]domain.FeatureStatus{
		domain.FeatureRendererPages:   {ID: domain.FeatureRendererPages, State: domain.FeatureStateActive},
		domain.FeatureRendererSitemap: {ID: domain.FeatureRendererSitemap, State: domain.FeatureStateActive},
		domain.FeatureRendererRobots:  {ID: domain.FeatureRendererRobots, State: domain.FeatureStateActive},
	}}
}

func featureDetail(t *testing.T, err error) *contracts.FeatureUnavailable {
	t.Helper()
	st := status.Convert(err)
	if st.Code() != codes.FailedPrecondition {
		t.Fatalf("code = %v, want FailedPrecondition (err %v)", st.Code(), err)
	}
	for _, detail := range st.Details() {
		if unavailable, ok := detail.(*contracts.FeatureUnavailable); ok {
			return unavailable
		}
	}
	t.Fatalf("missing FeatureUnavailable detail in %v", err)
	return nil
}

func TestGRPCServerSuccess(t *testing.T) {
	r, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}
	server := NewGRPCServer(r, activeFeatures())
	ctx := context.Background()

	page := domain.PageData{
		Header: domain.Header{Title: "example.test"},
		Page:   domain.Page{Title: "Page title", Description: "Page description"},
		Resource: domain.PageResource{
			Type: "text", Content: "hello", Path: "hello.txt", Name: "hello.txt",
			Kind: string(domain.KindText),
		},
	}
	htmlResp, err := server.RenderResourcePage(ctx, &contracts.RenderResourcePageRequest{
		Page:    nil,
		Host:    "example.test",
		BaseUrl: "https://example.test",
	})
	if err != nil {
		t.Fatalf("RenderResourcePage nil page error: %v", err)
	}
	if !strings.Contains(htmlResp.GetHtml(), "<h5></h5>") {
		t.Errorf("nil page html = %q", htmlResp.GetHtml())
	}

	htmlResp, err = server.RenderResourcePage(ctx, &contracts.RenderResourcePageRequest{
		Page: &contracts.PageData{
			Header: &contracts.Header{Title: "example.test"},
			Page: &contracts.Page{
				Title: "Page title", Description: "Page description",
				Html: "embed.html", Css: "style.css", Js: "app.js", Cover: "cover.png",
			},
			Config: &contracts.PageConfig{HideItems: true, HeaderExtendContent: false, FooterExtendContent: false},
			Footer: &contracts.LoadedExtension{Markdown: []byte("Footer md"), Html: "<b>footer</b>"},
			Resource: &contracts.PageResource{
				Type: "html", ContentPath: "hello.txt", Content: "hello",
				Markdown: []byte("# heading"), Path: "hello.txt", Name: "hello.txt",
				Kind: string(domain.KindText), CoverPath: "hello.txt", MarkdownLoaded: true,
			},
			Resources: []*contracts.ChildResource{{
				Id: "card-a", Path: "a", Title: "A", Description: "desc", Cover: "a.png",
				CoverIsVideo: false, IsDir: false, Badge: "txt", Expanded: true, DividerBefore: true,
			}},
			DemotedResources: []*contracts.ChildResource{{Id: "card-d", Path: "d", Title: "D"}},
			HiddenResources:  []*contracts.ChildResource{{Id: "card-h", Path: ".h", Title: ".h"}},
			Sections: []*contracts.Section{{
				Label: "Docs", Slug: "docs",
				Resources: []*contracts.ChildResource{{Id: "card-s", Path: "s", Title: "S"}},
				Demoted:   []*contracts.ChildResource{{Id: "card-sd", Path: "sd", Title: "SD"}},
			}},
		},
		Host:    "example.test",
		BaseUrl: "https://example.test",
	})
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	for _, want := range []string{
		"<title>Page title</title>",
		`<meta name="description" content="Page description" />`,
		`href="/style.css?static"`,
		`src="/app.js?static"`,
		`<h1 id="heading">heading</h1>`,
		`id="card-a"`,
		`id="grid-docs"`,
	} {
		if !strings.Contains(htmlResp.GetHtml(), want) {
			t.Errorf("rendered page missing %q\n%s", want, htmlResp.GetHtml())
		}
	}

	errResp, err := server.RenderErrorPage(ctx, &contracts.RenderErrorPageRequest{
		StatusCode: 404,
		StatusText: "404 Not Found",
		Message:    "Page not found.",
		Path:       "/missing",
		Host:       "example.test",
		BaseUrl:    "https://example.test",
	})
	if err != nil {
		t.Fatalf("RenderErrorPage error: %v", err)
	}
	for _, want := range []string{
		"<title>404 Not Found</title>",
		`<meta name="description" content="Page not found." />`,
		`<meta name="robots" content="noindex" />`,
		`<h1 id="error-404">404 Not Found</h1>`,
		`<code>/missing</code>`,
	} {
		if !strings.Contains(errResp.GetHtml(), want) {
			t.Errorf("rendered error page missing %q\n%s", want, errResp.GetHtml())
		}
	}

	sitemapResp, err := server.RenderSitemap(ctx, &contracts.RenderSitemapRequest{
		Entries: []*contracts.SitemapEntry{
			{Path: "", LastMod: timestamppb.Now()},
			{Path: "item.txt"},
		},
		BaseUrl: "https://example.test",
	})
	if err != nil {
		t.Fatalf("RenderSitemap error: %v", err)
	}
	if !strings.Contains(sitemapResp.GetBody(), "<loc>https://example.test/</loc>") ||
		!strings.Contains(sitemapResp.GetBody(), "<loc>https://example.test/item.txt</loc>") {
		t.Errorf("sitemap body = %q", sitemapResp.GetBody())
	}

	robotsResp, err := server.RenderRobots(ctx, &contracts.RenderRobotsRequest{BaseUrl: "https://example.test"})
	if err != nil {
		t.Fatalf("RenderRobots error: %v", err)
	}
	if robotsResp.GetBody() != "User-agent: *\nAllow: /\nSitemap: https://example.test/sitemap.xml\n" {
		t.Errorf("robots body = %q", robotsResp.GetBody())
	}

	if _, err := server.RenderResourcePage(ctx, &contracts.RenderResourcePageRequest{Page: serviceclientPage(page)}); err != nil {
		t.Fatalf("RenderResourcePage with converted page error: %v", err)
	}
}

func serviceclientPage(page domain.PageData) *contracts.PageData {
	return &contracts.PageData{
		Header:   &contracts.Header{Title: page.Header.Title},
		Page:     &contracts.Page{Title: page.Page.Title},
		Resource: &contracts.PageResource{Type: page.Resource.Type, Path: page.Resource.Path},
	}
}

func TestGRPCServerFeatureGates(t *testing.T) {
	r, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}
	ctx := context.Background()

	for _, tc := range []struct {
		name   string
		source *fakeFeatureSource
		call   func(s *GRPCServer) error
		reason string
	}{
		{
			name:   "core unavailable",
			source: &fakeFeatureSource{err: errors.New("core down")},
			call: func(s *GRPCServer) error {
				_, err := s.RenderResourcePage(ctx, &contracts.RenderResourcePageRequest{})
				return err
			},
			reason: "feature status unavailable",
		},
		{
			name: "pages disabled",
			source: &fakeFeatureSource{statuses: map[string]domain.FeatureStatus{
				domain.FeatureRendererPages: {ID: domain.FeatureRendererPages, State: domain.FeatureStateInactive, Reason: domain.FeatureReasonDisabled},
			}},
			call: func(s *GRPCServer) error {
				_, err := s.RenderResourcePage(ctx, &contracts.RenderResourcePageRequest{})
				return err
			},
			reason: domain.FeatureReasonDisabled,
		},
		{
			name:   "pages missing",
			source: &fakeFeatureSource{statuses: map[string]domain.FeatureStatus{}},
			call: func(s *GRPCServer) error {
				_, err := s.RenderErrorPage(ctx, &contracts.RenderErrorPageRequest{})
				return err
			},
			reason: "feature inactive",
		},
		{
			name: "inactive without reason",
			source: &fakeFeatureSource{statuses: map[string]domain.FeatureStatus{
				domain.FeatureRendererPages: {ID: domain.FeatureRendererPages, State: domain.FeatureStateInactive},
			}},
			call: func(s *GRPCServer) error {
				_, err := s.RenderResourcePage(ctx, &contracts.RenderResourcePageRequest{})
				return err
			},
			reason: "feature inactive",
		},
		{
			name: "sitemap disabled",
			source: &fakeFeatureSource{statuses: map[string]domain.FeatureStatus{
				domain.FeatureRendererSitemap: {ID: domain.FeatureRendererSitemap, State: domain.FeatureStateInactive, Reason: domain.FeatureReasonDependencyInactive},
			}},
			call: func(s *GRPCServer) error {
				_, err := s.RenderSitemap(ctx, &contracts.RenderSitemapRequest{})
				return err
			},
			reason: domain.FeatureReasonDependencyInactive,
		},
		{
			name: "robots disabled",
			source: &fakeFeatureSource{statuses: map[string]domain.FeatureStatus{
				domain.FeatureRendererRobots: {ID: domain.FeatureRendererRobots, State: domain.FeatureStateInactive, Reason: domain.FeatureReasonDisabled},
			}},
			call: func(s *GRPCServer) error {
				_, err := s.RenderRobots(ctx, &contracts.RenderRobotsRequest{})
				return err
			},
			reason: domain.FeatureReasonDisabled,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := NewGRPCServer(r, tc.source)
			err := tc.call(server)
			detail := featureDetail(t, err)
			if detail.GetReason() != tc.reason {
				t.Errorf("reason = %q, want %q", detail.GetReason(), tc.reason)
			}
			if detail.GetFeatureId() == "" {
				t.Error("feature id is empty")
			}
		})
	}
}

func TestGRPCServerRenderErrors(t *testing.T) {
	dir := t.TempDir()
	writeTemplateSet(t, dir, map[string]string{
		"index.html.tmpl":            "{{ .MissingField }}",
		"pages/error.page.html.tmpl": `{{ define "error_page" }}{{ .MissingField }}{{ end }}`,
	})
	r, err := New(dir)
	if err != nil {
		t.Fatalf("New error: %v", err)
	}
	server := NewGRPCServer(r, activeFeatures())
	ctx := context.Background()

	if _, err := server.RenderResourcePage(ctx, &contracts.RenderResourcePageRequest{}); status.Code(err) != codes.Internal {
		t.Errorf("resource render error code = %v, want Internal", status.Code(err))
	}
	if _, err := server.RenderErrorPage(ctx, &contracts.RenderErrorPageRequest{}); status.Code(err) != codes.Internal {
		t.Errorf("error render error code = %v, want Internal", status.Code(err))
	}
}
