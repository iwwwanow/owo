package content

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type Store struct {
	root string
}

func NewStore(root string) *Store {
	return &Store{root: root}
}

func (s *Store) Root() string {
	return s.root
}

// Resource loads a single resource from the store. A missing path keeps
// FullPath populated and leaves the remaining fields empty, matching the
// historical handler behaviour.
func (s *Store) Resource(resourcePath string) Resource {
	resource := Resource{
		FullPath: filepath.Join(s.root, resourcePath),
	}

	info, err := os.Stat(resource.FullPath)
	if err != nil {
		return resource
	}

	resource.Path = resourcePath
	resource.Name = info.Name()
	resource.Kind = Classify(resource.Name, info)
	applyStatic(&resource)
	applyMeta(&resource)

	return resource
}

// Children lists the immediate entries of a resource directory and resolves
// links and inherited covers for them.
func (s *Store) Children(resource Resource) []Resource {
	entries, err := os.ReadDir(resource.FullPath)
	if err != nil {
		return nil
	}

	var children []Resource
	for _, entry := range entries {
		if resource.Path == "" && IsConfigFile(entry.Name()) {
			continue
		}
		childResourcePath := filepath.Join(resource.Path, entry.Name())
		child := s.Resource(childResourcePath)

		if link := s.ResourceLink(child.Path); link != "" {
			child.LinkTarget = link
			if child.Static.CoverPath == "" {
				decoded, _ := url.PathUnescape(link)
				actualPath := ResolveTransliteratedPath(s.root, decoded)
				target := s.Resource(actualPath)
				child.Static.CoverPath = target.Static.CoverPath
			}
		}

		if child.Kind == KindLink {
			content, err := os.ReadFile(child.FullPath)
			if err == nil {
				link := strings.TrimSpace(string(content))
				child.LinkTarget = link
				decoded, _ := url.PathUnescape(link)
				actualPath := ResolveTransliteratedPath(s.root, decoded)
				target := s.Resource(actualPath)
				child.Static.CoverPath = target.Static.CoverPath
			}
		}

		children = append(children, child)
	}

	return children
}

func (s *Store) ResourceLink(resourcePath string) string {
	linkFile := filepath.Join(s.root, resourcePath, MetaDirName, StaticLinkName)
	content, err := os.ReadFile(linkFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}

func (s *Store) FileLinkTarget(resourcePath string) string {
	content, err := os.ReadFile(filepath.Join(s.root, resourcePath))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}

func (s *Store) ReadFile(resourcePath string) ([]byte, error) {
	return os.ReadFile(filepath.Join(s.root, resourcePath))
}
