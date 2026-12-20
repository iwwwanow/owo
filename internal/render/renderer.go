package render

import (
	"bytes"
	"html/template"
	"path/filepath"

	"github.com/iwwwanow/owo/internal/site"
)

var templateFiles = []string{
	"index.html.tmpl",
	"pages/resource.page.html.tmpl",
	"pages/error.page.html.tmpl",

	"fragments/head.fragment.html.tmpl",
	"fragments/header.fragment.html.tmpl",
	"fragments/content.fragment.html.tmpl",
	"fragments/footer.fragment.html.tmpl",

	"components/card.component.html.tmpl",
	"components/iframe.component.html.tmpl",
	"components/html.component.html.tmpl",
	"components/image.component.html.tmpl",
	"components/code.component.html.tmpl",
	"components/hr.component.html.tmpl",
	"components/video.component.html.tmpl",
}

type Renderer struct {
	tmpl *template.Template
}

type resourceProps struct {
	Type        string
	ContentPath string
	HtmlContent template.HTML
	Content     string
}

type extensionProps struct {
	Markdown template.HTML
	HTML     template.HTML
}

type headerProps struct {
	Title     string
	Extension extensionProps
}

type pageProps struct {
	Header           headerProps
	Page             site.Page
	Config           site.Config
	Footer           extensionProps
	Resource         resourceProps
	Resources        []site.ChildResource
	DemotedResources []site.ChildResource
	HiddenResources  []site.ChildResource
	Sections         []site.Section
}

type errorPageProps struct {
	Header     headerProps
	Page       site.Page
	Footer     extensionProps
	StatusCode int
	StatusText string
	Message    string
	Path       string
}

func New(templatesDir string) (*Renderer, error) {
	files := make([]string, 0, len(templateFiles))
	for _, name := range templateFiles {
		files = append(files, filepath.Join(templatesDir, name))
	}

	tmpl, err := template.ParseFiles(files...)
	if err != nil {
		return nil, err
	}

	return &Renderer{tmpl: tmpl}, nil
}

func (r *Renderer) RenderResourcePage(page site.PageData) (template.HTML, error) {
	props := pageProps{
		Header: headerProps{
			Title:     page.Header.Title,
			Extension: extensionToProps(page.Header.Extension),
		},
		Page:   page.Page,
		Config: page.Config,
		Footer: extensionToProps(page.Footer),
		Resource: resourceProps{
			Type:        page.Resource.Type,
			ContentPath: page.Resource.ContentPath,
			HtmlContent: MarkdownToHTML(page.Resource.Markdown),
			Content:     page.Resource.Content,
		},
		Resources:        page.Resources,
		DemotedResources: page.DemotedResources,
		HiddenResources:  page.HiddenResources,
		Sections:         page.Sections,
	}

	var buf bytes.Buffer
	if err := r.tmpl.Execute(&buf, props); err != nil {
		return "", err
	}
	return template.HTML(buf.String()), nil
}

func extensionToProps(ext site.Extension) extensionProps {
	return extensionProps{
		Markdown: MarkdownToHTML(ext.Markdown),
		HTML:     template.HTML(ext.HTML),
	}
}

func (r *Renderer) RenderErrorPage(page site.ErrorPageData) (template.HTML, error) {
	props := errorPageProps{
		Header:     headerProps{Title: page.Header.Title},
		Page:       page.Page,
		StatusCode: page.StatusCode,
		StatusText: page.StatusText,
		Message:    page.Message,
		Path:       page.Path,
	}

	var buf bytes.Buffer
	if err := r.tmpl.ExecuteTemplate(&buf, "error_page", props); err != nil {
		return "", err
	}
	return template.HTML(buf.String()), nil
}
