package content

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

type Store struct {
	root   string
	logger *slog.Logger
}

type resolvedPath struct {
	fullPath   string
	targetPath string
	info       os.FileInfo
}

func NewStore(root string) *Store {
	return &Store{root: root, logger: slog.Default()}
}

func (s *Store) Root() string {
	return s.root
}

func (s *Store) SetLogger(logger *slog.Logger) {
	if logger == nil {
		logger = slog.Default()
	}
	s.logger = logger
}

func (s *Store) resolvePath(resourcePath string) (resolvedPath, bool) {
	fullPath := filepath.Join(s.root, resourcePath)
	if domain.IsServiceTmpPath(resourcePath) || domain.IsSensitiveUploadPath(resourcePath) {
		return resolvedPath{fullPath: fullPath}, false
	}
	if _, err := os.Lstat(fullPath); err != nil {
		return resolvedPath{fullPath: fullPath}, false
	}
	info, err := os.Stat(fullPath)
	if err != nil {
		s.logger.Warn("invalid symlink in uploads", "path", resourcePath, "error", err)
		return resolvedPath{fullPath: fullPath}, false
	}
	relTarget, _, err := ResolveWithinRoot(s.root, fullPath)
	if err != nil {
		s.logger.Warn("uploads path rejected", "path", resourcePath, "error", err)
		return resolvedPath{fullPath: fullPath}, false
	}
	if domain.IsSensitiveUploadPath(relTarget) {
		return resolvedPath{fullPath: fullPath}, false
	}
	return resolvedPath{fullPath: fullPath, targetPath: relTarget, info: info}, true
}

// Resource loads a single resource from the store. A missing path keeps
// FullPath populated and leaves the remaining fields empty, matching the
// historical handler behaviour. Symlink aliases use the alias name/path for
// identity while metadata, static assets, and kind come from the target.
func (s *Store) Resource(resourcePath string) Resource {
	fullPath := filepath.Join(s.root, resourcePath)
	resolved, ok := s.resolvePath(resourcePath)
	if !ok {
		return Resource{FullPath: fullPath}
	}

	if resolved.targetPath != resourcePath {
		target := s.Resource(resolved.targetPath)
		targetName := target.Name
		target.Path = resourcePath
		target.FullPath = fullPath
		target.Name = filepath.Base(fullPath)
		target.TargetName = targetName
		return target
	}

	resource := Resource{
		Path:       resourcePath,
		FullPath:   fullPath,
		Name:       filepath.Base(fullPath),
		TargetName: filepath.Base(fullPath),
		Kind:       domain.Classify(filepath.Base(fullPath), resolved.info.IsDir()),
	}
	applyStatic(&resource)
	applyMeta(&resource)

	return resource
}

// Children lists the immediate entries of a resource directory. Invalid or
// broken symlink entries are skipped with a warning.
func (s *Store) Children(resource Resource) []Resource {
	entries, err := os.ReadDir(resource.FullPath)
	if err != nil {
		return nil
	}

	var children []Resource
	for _, entry := range entries {
		if entry.Name() == ".git" || entry.Name() == domain.ServiceTmpDir || domain.IsSensitiveUploadName(entry.Name()) {
			continue
		}
		if resource.Path == "" && domain.IsConfigFile(entry.Name()) {
			continue
		}
		childResourcePath := filepath.Join(resource.Path, entry.Name())
		child := s.Resource(childResourcePath)
		if child.Path == "" {
			continue
		}
		children = append(children, child)
	}

	return children
}

func (s *Store) ReadFile(resourcePath string) ([]byte, error) {
	if domain.IsSensitiveUploadPath(resourcePath) {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(s.root, resourcePath))
}
