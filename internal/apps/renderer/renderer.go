package renderer

import (
	"bytes"
	"html/template"
	"path/filepath"
	"strings"

	"github.com/iwwwanow/owo/internal/packages/domain"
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

// ErrorPageData is the error page template input including SEO metadata.
type ErrorPageData struct {
	Header     domain.Header
	Page       domain.Page
	SEO        SEO
	StatusCode int
	StatusText string
	Message    string
	Path       string
}

type resourceProps struct {
	Type        string
	ContentPath string
	HtmlContent template.HTML
	Content     string
	IsGit       bool
	GitFailed   bool
}

type extensionProps struct {
	Markdown template.HTML
	HTML     template.HTML
}

type headerProps struct {
	Title     string
	Extension extensionProps
}

type headProps struct {
	Title          string
	Description    string
	Css            string
	CanonicalURL   string
	SiteName       string
	Locale         string
	ImageURL       string
	ImageAlt       string
	VideoURL       string
	VideoSecureURL string
	VideoType      string
	Noindex        bool
	JSONLD         template.JS
}

type pageProps struct {
	Header           headerProps
	Head             headProps
	Page             domain.Page
	Config           domain.PageConfig
	Footer           extensionProps
	Resource         resourceProps
	Resources        []domain.ChildResource
	DemotedResources []domain.ChildResource
	HiddenResources  []domain.ChildResource
	Sections         []domain.Section
}

type errorPageProps struct {
	Header     headerProps
	Head       headProps
	Page       domain.Page
	Footer     extensionProps
	StatusCode int
	StatusText string
	Message    string
	Path       string
}

func newHeadProps(seo SEO, page domain.Page) headProps {
	title := seo.Title
	if title == "" {
		title = page.Title
	}
	description := seo.Description
	if description == "" {
		description = page.Description
	}
	return headProps{
		Title:          title,
		Description:    description,
		Css:            page.Css,
		CanonicalURL:   seo.CanonicalURL,
		SiteName:       seo.SiteName,
		Locale:         seo.Locale,
		ImageURL:       seo.ImageURL,
		ImageAlt:       seo.ImageAlt,
		VideoURL:       seo.VideoURL,
		VideoSecureURL: videoSecureURL(seo.VideoURL),
		VideoType:      seo.VideoType,
		Noindex:        seo.Noindex,
		JSONLD:         template.JS(seo.JSONLD),
	}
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

// RenderResourcePage builds SEO from page data and renders the page HTML.
func (r *Renderer) RenderResourcePage(page domain.PageData, hostName, baseURL string) (template.HTML, error) {
	return r.RenderResourcePageWithSEO(page, BuildSEO(page, hostName, baseURL))
}

// RenderResourcePageWithSEO renders a page using precomputed SEO metadata.
func (r *Renderer) RenderResourcePageWithSEO(page domain.PageData, seo SEO) (template.HTML, error) {
	props := pageProps{
		Header: headerProps{
			Title:     page.Header.Title,
			Extension: extensionToProps(page.Header.Extension),
		},
		Head:   newHeadProps(seo, page.Page),
		Page:   page.Page,
		Config: page.Config,
		Footer: extensionToProps(page.Footer),
		Resource: resourceProps{
			Type:        page.Resource.Type,
			ContentPath: page.Resource.ContentPath,
			HtmlContent: MarkdownToHTML(page.Resource.Markdown),
			Content:     page.Resource.Content,
			IsGit:       page.Resource.IsGit,
			GitFailed:   page.Resource.GitFailed,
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

func videoSecureURL(videoURL string) string {
	if strings.HasPrefix(videoURL, "https://") {
		return videoURL
	}
	return ""
}

func extensionToProps(ext domain.PageExtension) extensionProps {
	return extensionProps{
		Markdown: MarkdownToHTML(ext.Markdown),
		HTML:     template.HTML(ext.HTML),
	}
}

// RenderErrorPage renders an error page with the shared layout.
func (r *Renderer) RenderErrorPage(page ErrorPageData) (template.HTML, error) {
	props := errorPageProps{
		Header:     headerProps{Title: page.Header.Title},
		Head:       newHeadProps(page.SEO, page.Page),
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
