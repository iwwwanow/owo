package site

import (
	"path/filepath"
	"strings"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/text"
)

// Reader is the content port used by the site service. It is declared here,
// where it is consumed, and implemented by content.Store.
type Reader interface {
	Resource(path string) domain.Resource
	Children(resource domain.Resource) []domain.Resource
	ReadFile(path string) ([]byte, error)
}

type Service struct {
	reader Reader
}

func NewService(reader Reader) *Service {
	return &Service{reader: reader}
}

// GitLookup reports git presentation flags for a raw uploads-relative path.
type GitLookup func(path string) (isGit, gitFailed bool)

// ResourcePage builds the renderer page data without SEO.
func (s *Service) ResourcePage(resourcePath, hostName string, config domain.PageConfig) domain.PageData {
	return s.ResourcePageWithGit(resourcePath, hostName, config, nil)
}

// ResourcePageWithGit builds renderer page data and marks git repositories
// using raw resource paths before transliteration.
func (s *Service) ResourcePageWithGit(resourcePath, hostName string, config domain.PageConfig, git GitLookup) domain.PageData {
	resource := s.reader.Resource(resourcePath)
	children := s.reader.Children(resource)

	props := domain.PageData{Config: config}
	props.Header.Title = hostName
	s.mapData(&props, resource, children, git)
	return props
}

func (s *Service) mapData(props *domain.PageData, resource domain.Resource, children []domain.Resource, git GitLookup) {
	props.Page.Title = resource.Meta.Title
	props.Page.Description = resource.Meta.Description
	props.Page.Html = resource.Static.HtmlPath
	props.Page.Css = text.TransliteratePathSegments(resource.Static.CssPath)
	props.Page.Js = text.TransliteratePathSegments(resource.Static.JsPath)
	props.Page.Cover = text.TransliteratePathSegments(resource.Static.CoverPath)

	if props.Config.HeaderExtendContent {
		props.Header.Extension = s.readExtension(resource.Static.Header)
	}
	if props.Config.FooterExtendContent {
		props.Footer = s.readExtension(resource.Static.Footer)
	}

	props.Resource.Type = string(resource.Kind)
	props.Resource.Content = resource.Static.Content
	props.Resource.Path = resource.Path
	props.Resource.Name = resource.Name
	props.Resource.Kind = string(resource.Kind)
	props.Resource.CoverPath = resource.Static.CoverPath
	if git != nil {
		props.Resource.IsGit, props.Resource.GitFailed = git(resource.Path)
	}
	if resource.Kind == domain.KindImage || resource.Kind == domain.KindVideo {
		props.Resource.ContentPath = text.TransliteratePathSegments(resource.Path)
	}
	if resource.Static.MdPath != "" {
		props.Resource.Type = "html"
		if markdown, err := s.reader.ReadFile(resource.Static.MdPath); err == nil {
			props.Resource.Markdown = markdown
			props.Resource.MarkdownLoaded = true
		}
	}

	props.Resources = []domain.ChildResource{}
	props.DemotedResources = []domain.ChildResource{}
	props.HiddenResources = []domain.ChildResource{}
	props.Sections = []domain.Section{}

	groups := newResourceGroups(git)
	for _, child := range children {
		if child.Name == ".git" {
			continue
		}
		switch {
		case strings.HasPrefix(child.Name, "."):
			if !props.Config.HideItems {
				props.HiddenResources = append(props.HiddenResources, toChildResource(child, git))
			}

		case strings.HasPrefix(child.Name, "_") && child.Kind == domain.KindDir:
			subgroups := newResourceGroups(git)
			for _, gc := range s.reader.Children(child) {
				if gc.Name == ".git" || strings.HasPrefix(gc.Name, ".") {
					continue
				}
				subgroups.add(gc)
			}
			label := strings.TrimPrefix(child.Name, "_")
			props.Sections = append(props.Sections, domain.Section{
				Label:     label,
				Slug:      sectionSlug(label),
				Resources: subgroups.visible(),
				Demoted:   subgroups.demoted,
			})

		default:
			groups.add(child)
		}
	}
	props.Resources = groups.visible()
	props.DemotedResources = groups.demoted

	if strings.HasPrefix(resource.Name, "_") {
		for _, item := range props.Resources {
			item.Expanded = false
			props.HiddenResources = append(props.HiddenResources, item)
		}
		props.HiddenResources = append(props.HiddenResources, props.DemotedResources...)
		props.Resources = []domain.ChildResource{}
		props.DemotedResources = []domain.ChildResource{}
	}
}

func (s *Service) readExtension(ext domain.Extension) domain.PageExtension {
	result := domain.PageExtension{}
	if ext.MdPath != "" {
		if markdown, err := s.reader.ReadFile(ext.MdPath); err == nil {
			result.Markdown = markdown
		}
	}
	if ext.HtmlPath != "" {
		if htmlContent, err := s.reader.ReadFile(ext.HtmlPath); err == nil {
			result.HTML = string(htmlContent)
		}
	}
	return result
}

type resourceGroups struct {
	git     GitLookup
	boosted []domain.ChildResource
	dirs    []domain.ChildResource
	files   []domain.ChildResource
	demoted []domain.ChildResource
}

func newResourceGroups(git GitLookup) *resourceGroups {
	return &resourceGroups{
		git:     git,
		boosted: []domain.ChildResource{},
		dirs:    []domain.ChildResource{},
		files:   []domain.ChildResource{},
		demoted: []domain.ChildResource{},
	}
}

func (g *resourceGroups) add(resource domain.Resource) {
	switch {
	case strings.HasPrefix(resource.Name, "!"):
		child := toChildResource(resource, g.git)
		child.Title = strings.TrimPrefix(child.Title, "!")
		child.Expanded = true
		g.boosted = append(g.boosted, child)
	case strings.HasPrefix(resource.Name, "#"):
		child := toChildResource(resource, g.git)
		child.Title = strings.TrimPrefix(child.Title, "#")
		g.demoted = append(g.demoted, child)
	default:
		child := toChildResource(resource, g.git)
		if child.IsDir {
			g.dirs = append(g.dirs, child)
		} else {
			g.files = append(g.files, child)
		}
	}
}

func (g *resourceGroups) visible() []domain.ChildResource {
	resources := make([]domain.ChildResource, 0, len(g.boosted)+len(g.dirs)+len(g.files))
	resources = append(resources, g.boosted...)
	resources = append(resources, g.dirs...)
	if len(g.files) == 0 {
		return resources
	}

	files := append([]domain.ChildResource(nil), g.files...)
	if len(g.dirs) > 0 {
		files[0].DividerBefore = true
	}
	resources = append(resources, files...)
	return resources
}

func toChildResource(resource domain.Resource, git GitLookup) domain.ChildResource {
	path := text.TransliteratePathSegments(resource.Path)
	child := domain.ChildResource{
		ID:           "card-" + strings.NewReplacer("/", "-", " ", "-").Replace(path),
		Path:         path,
		Description:  resource.Meta.Description,
		Cover:        text.TransliteratePathSegments(resource.Static.CoverPath),
		CoverIsVideo: domain.IsVideoExt(resource.Static.CoverPath),
		IsDir:        resource.Kind == domain.KindDir,
		Title:        resource.Name,
	}
	if git != nil {
		child.IsGit, child.GitFailed = git(resource.Path)
	}
	if resource.Kind == domain.KindText {
		name := resource.TargetName
		if name == "" {
			name = resource.Name
		}
		child.Badge = strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	}
	return child
}

func sectionSlug(label string) string {
	return strings.ToLower(strings.NewReplacer(" ", "-").Replace(text.TransliterateToLatin(label)))
}
