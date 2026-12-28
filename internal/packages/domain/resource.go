// Package domain contains shared entities, invariants and pure rules without
// I/O or service dependencies.
package domain

// Kind classifies a filesystem entry exposed to the site.
type Kind string

const (
	KindImage Kind = "image"
	KindVideo Kind = "video"
	KindText  Kind = "text"
	KindDir   Kind = "directory"
	KindOther Kind = "other"
)

type Meta struct {
	Title       string
	Description string
}

// Extension holds static extension file paths for a page.
type Extension struct {
	MdPath   string
	HtmlPath string
}

// PageExtension holds the loaded markdown and HTML extension content.
type PageExtension struct {
	Markdown []byte
	HTML     string
}

type Static struct {
	HtmlPath  string
	MdPath    string
	CssPath   string
	JsPath    string
	CoverPath string
	Content   string
	Header    Extension
	Footer    Extension
}

type Resource struct {
	Meta       Meta
	Static     Static
	Path       string
	FullPath   string
	Name       string
	TargetName string
	Kind       Kind
}
