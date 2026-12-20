package content

// Kind classifies a filesystem entry exposed to the site.
type Kind string

const (
	KindImage Kind = "image"
	KindVideo Kind = "video"
	KindText  Kind = "text"
	KindDir   Kind = "directory"
	KindLink  Kind = "link"
	KindOther Kind = "other"
)

type Meta struct {
	Title       string
	Description string
}

type Extension struct {
	MdPath   string
	HtmlPath string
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
	Kind       Kind
	LinkTarget string
}
