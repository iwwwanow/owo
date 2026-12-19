package site

type Header struct {
	Title string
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
	ID           string
	Path         string
	Title        string
	Description  string
	Cover        string
	CoverIsVideo bool
	IsDir        bool
}

type Section struct {
	Label     string
	Slug      string
	Resources []ChildResource
}

type Config struct {
	HideItems bool
}

type PageData struct {
	Header          Header
	Page            Page
	Config          Config
	Resource        Resource
	Resources       []ChildResource
	HiddenResources []ChildResource
	Sections        []Section
}
