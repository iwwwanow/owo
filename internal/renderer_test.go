package internal

import (
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewRenderer(t *testing.T) {
	oldDir := templatesDir
	t.Cleanup(func() { templatesDir = oldDir })

	t.Run("success", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "index.html"), `{{ define "x" }}x{{ end }}`)
		templatesDir = dir
		renderer, err := NewRenderer()
		if err != nil {
			t.Fatalf("NewRenderer error: %v", err)
		}
		if len(renderer.templates) != 1 {
			t.Errorf("templates len = %d, want 1", len(renderer.templates))
		}
		if _, ok := renderer.templates["index.html"]; !ok {
			t.Errorf("templates keys = %v", renderer.templates)
		}
	})

	t.Run("glob error", func(t *testing.T) {
		templatesDir = "["
		if _, err := NewRenderer(); err == nil {
			t.Error("expected glob error")
		}
	})

	t.Run("parse error", func(t *testing.T) {
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "bad.html"), "{{")
		templatesDir = dir
		if _, err := NewRenderer(); err == nil {
			t.Error("expected parse error")
		}
	})
}

func TestRenderResourcePage(t *testing.T) {
	useTemplates(t)
	renderer := &Renderer{templates: map[string]*template.Template{}}
	props := &ResourcePageProps{
		Header: HeaderProps{Title: "example.test"},
		Page: PageProps{
			Title:       "Page title",
			Description: "Page description",
			Html:        "embed.html",
			Css:         "style.css",
			Js:          "app.js",
		},
		Resource: ResourceProps{
			Type:        "html",
			HtmlContent: template.HTML("<p>hello</p>"),
		},
		Resources: []ChildResourceProps{
			{ID: "card-a", Path: "a", Title: "A", Cover: "a.png", IsDir: true},
		},
		HiddenResources: []ChildResourceProps{
			{ID: "card-hidden", Path: ".hidden", Title: ".hidden"},
		},
		Sections: []SectionProps{
			{Label: "Section", Slug: "section", Resources: []ChildResourceProps{{ID: "card-b", Path: "b", Title: "B"}}},
		},
	}

	out, err := renderer.RenderResourcePage(props)
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	page := string(out)
	for _, want := range []string{
		"<title>Page title</title>",
		`<meta name="description" content="Page description" />`,
		"<h5>example.test</h5>",
		`href="/style.css?static"`,
		`src="/app.js?static"`,
		`<iframe src="embed.html?static"`,
		"<p>hello</p>",
		`id="card-a"`,
		"card__dir-badge",
		`id="grid-hidden"`,
		`id="grid-section"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered page missing %q\n%s", want, page)
		}
	}

	// Template execution failure.
	bad := filepath.Join(t.TempDir(), "bad.html.tmpl")
	writeTestFile(t, bad, "{{ .MissingField }}")
	useTemplates(t, bad)
	if out, err := renderer.RenderResourcePage(props); err == nil {
		t.Fatalf("expected execute error, got output %q", out)
	} else if out != "" {
		t.Errorf("error output = %q, want empty", out)
	}
}

func TestGetTemplateInstance(t *testing.T) {
	useTemplates(t)
	tmpl := GetTemplateInstance()
	if tmpl == nil {
		t.Fatal("GetTemplateInstance returned nil")
	}
	if tmpl.Lookup("resource_page") == nil {
		t.Error("resource_page template not found")
	}
}

func TestLaunchServerError(t *testing.T) {
	// Invalid port makes ListenAndServe return immediately.
	LaunchServer(-1)
}

func TestGetServerPort(t *testing.T) {
	t.Run("from env", func(t *testing.T) {
		t.Setenv("PORT", "8080")
		if got := GetServerPort(); got != 8080 {
			t.Errorf("GetServerPort = %d, want 8080", got)
		}
	})

	t.Run("default", func(t *testing.T) {
		old, had := os.LookupEnv("PORT")
		if err := os.Unsetenv("PORT"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if had {
				os.Setenv("PORT", old)
			}
		})
		if got := GetServerPort(); got != 3000 {
			t.Errorf("GetServerPort default = %d, want 3000", got)
		}
	})

	t.Run("invalid", func(t *testing.T) {
		t.Setenv("PORT", "not-a-port")
		if got := GetServerPort(); got != 0 {
			t.Errorf("GetServerPort invalid = %d, want 0", got)
		}
	})
}
