package domain

import "time"

// Header is the page header extension input.
type Header struct {
	Title     string
	Extension PageExtension
}

// Page is the main page content model.
type Page struct {
	Title       string
	Description string
	Html        string
	Css         string
	Js          string
	Cover       string
}

// PageResource describes the rendered resource itself.
type PageResource struct {
	Type        string
	ContentPath string
	Content     string
	Markdown    []byte
	Path        string
	Name        string
	Kind        string
	CoverPath   string
	// MarkdownLoaded reports whether .meta/index.md existed and was read
	// successfully, even when its content is empty.
	MarkdownLoaded bool
	IsGit          bool
	GitFailed      bool
}

// ChildResource is an item in a page resource list or section.
type ChildResource struct {
	ID            string
	Path          string
	Title         string
	Description   string
	Cover         string
	CoverIsVideo  bool
	IsDir         bool
	Badge         string
	Expanded      bool
	DividerBefore bool
	IsGit         bool
	GitFailed     bool
}

// Section groups child resources under an underscore-prefixed directory.
type Section struct {
	Label     string
	Slug      string
	Resources []ChildResource
	Demoted   []ChildResource
}

// PageConfig carries uploads root page configuration without SEO or the base
// URL.
type PageConfig struct {
	HideItems           bool
	HeaderExtendContent bool
	FooterExtendContent bool
}

// PageData is the renderer input: page content and presentation input without
// SEO data.
type PageData struct {
	Header           Header
	Page             Page
	Config           PageConfig
	Footer           PageExtension
	Resource         PageResource
	Resources        []ChildResource
	DemotedResources []ChildResource
	HiddenResources  []ChildResource
	Sections         []Section
}

// SitemapEntry is one visible uploads path for sitemap rendering.
type SitemapEntry struct {
	Path    string
	LastMod time.Time
}
