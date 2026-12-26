package site

import "github.com/iwwwanow/owo/internal/domain"

type Extension = domain.PageExtension

type Header struct {
	Title     string
	Extension Extension
}

type Page struct {
	Title       string
	Description string
	Html        string
	Css         string
	Js          string
	Cover       string
}

type Resource struct {
	Type        string
	ContentPath string
	Content     string
	Markdown    []byte
}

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
}

type Section struct {
	Label     string
	Slug      string
	Resources []ChildResource
	Demoted   []ChildResource
}

type Config struct {
	HideItems           bool
	HeaderExtendContent bool
	FooterExtendContent bool
	BaseURL             string
}

type SEO struct {
	Title        string
	Description  string
	CanonicalURL string
	SiteName     string
	Locale       string
	ImageURL     string
	ImageAlt     string
	VideoURL     string
	VideoType    string
	Noindex      bool
	JSONLD       string
}

type PageData struct {
	Header           Header
	Page             Page
	SEO              SEO
	Config           Config
	Footer           Extension
	Resource         Resource
	Resources        []ChildResource
	DemotedResources []ChildResource
	HiddenResources  []ChildResource
	Sections         []Section
}

type ErrorPageData struct {
	Header     Header
	Page       Page
	SEO        SEO
	StatusCode int
	StatusText string
	Message    string
	Path       string
}
