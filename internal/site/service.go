package site

import (
	"strings"

	"github.com/iwwwanow/owo/internal/content"
)

// Reader is the content port used by the site service. It is declared here,
// where it is consumed, and implemented by content.Store.
type Reader interface {
	Resource(path string) content.Resource
	Children(resource content.Resource) []content.Resource
	ReadFile(path string) ([]byte, error)
}

var _ Reader = (*content.Store)(nil)

type Service struct {
	reader Reader
}

func NewService(reader Reader) *Service {
	return &Service{reader: reader}
}

func (s *Service) ResourcePage(resourcePath, hostName string, config Config) PageData {
	resource := s.reader.Resource(resourcePath)
	children := s.reader.Children(resource)

	props := PageData{Config: config}
	props.Header.Title = hostName
	s.mapData(&props, resource, children)
	return props
}

func (s *Service) mapData(props *PageData, resource content.Resource, children []content.Resource) {
	props.Page.Title = resource.Meta.Title
	props.Page.Description = resource.Meta.Description
	props.Page.Html = resource.Static.HtmlPath
	props.Page.Css = content.TransliteratePathSegments(resource.Static.CssPath)
	props.Page.Js = content.TransliteratePathSegments(resource.Static.JsPath)
	props.Page.Cover = content.TransliteratePathSegments(resource.Static.CoverPath)

	props.Resource.Type = string(resource.Kind)
	props.Resource.Content = resource.Static.Content
	if resource.Kind == content.KindImage || resource.Kind == content.KindVideo {
		props.Resource.ContentPath = content.TransliteratePathSegments(resource.Path)
	}
	if resource.Static.MdPath != "" {
		props.Resource.Type = "html"
		if markdown, err := s.reader.ReadFile(resource.Static.MdPath); err == nil {
			props.Resource.Markdown = markdown
		}
	}

	props.Resources = []ChildResource{}
	props.HiddenResources = []ChildResource{}
	props.Sections = []Section{}

	for _, child := range children {
		childProps := toChildResource(child)

		switch {
		case strings.HasPrefix(child.Name, "."):
			if !props.Config.HideItems {
				props.HiddenResources = append(props.HiddenResources, childProps)
			}

		case strings.HasPrefix(child.Name, "_") && child.Kind == content.KindDir:
			grandchildren := s.reader.Children(child)
			label := strings.TrimPrefix(child.Name, "_")
			section := Section{
				Label:     label,
				Slug:      sectionSlug(label),
				Resources: []ChildResource{},
			}
			for _, gc := range grandchildren {
				if strings.HasPrefix(gc.Name, ".") {
					continue
				}
				section.Resources = append(section.Resources, toChildResource(gc))
			}
			props.Sections = append(props.Sections, section)

		default:
			props.Resources = append(props.Resources, childProps)
		}
	}

	if strings.HasPrefix(resource.Name, "_") {
		props.HiddenResources = append(props.HiddenResources, props.Resources...)
		props.Resources = []ChildResource{}
	}
}

func toChildResource(resource content.Resource) ChildResource {
	path := content.TransliteratePathSegments(resource.Path)
	child := ChildResource{
		ID:           "card-" + strings.NewReplacer("/", "-", " ", "-").Replace(path),
		Path:         path,
		Description:  resource.Meta.Description,
		Cover:        content.TransliteratePathSegments(resource.Static.CoverPath),
		CoverIsVideo: content.IsVideoExt(resource.Static.CoverPath),
		IsDir:        resource.Kind == content.KindDir,
	}
	if resource.Kind == content.KindLink {
		child.Title = strings.TrimSuffix(resource.Name, ".link")
	} else {
		child.Title = resource.Name
	}
	return child
}

func sectionSlug(label string) string {
	return strings.ToLower(strings.NewReplacer(" ", "-").Replace(content.TransliterateToLatin(label)))
}
