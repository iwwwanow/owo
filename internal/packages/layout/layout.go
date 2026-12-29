// Package layout resolves the flat owo instance directory layout shared by all
// services.
package layout

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var mkdir = os.Mkdir

const (
	EnvRoot       = "OWO_ROOT"
	EnvUploads    = "PUBLIC_DIR"
	EnvData       = "DATA_DIR"
	EnvKeys       = "KEYS_DIR"
	EnvExtensions = "EXTENSIONS_DIR"
	EnvLogs       = "LOGS_DIR"
	EnvCache      = "CACHE_DIR"
	EnvPrivate    = "PRIVATE_DIR"

	DefaultRoot = "/var/www/owo"

	ServiceTmpDir = ".owo.tmp"
)

const (
	DirUploads    = "uploads"
	DirData       = "data"
	DirKeys       = "keys"
	DirExtensions = "extensions"
	DirLogs       = "logs"
	DirCache      = "cache"
	DirPrivate    = "private"
)

// Paths are the resolved directories of one owo instance.
type Paths struct {
	Root       string
	Uploads    string
	Data       string
	Keys       string
	Extensions string
	Logs       string
	Cache      string
	Private    string
}

// FromEnv resolves the instance layout from OWO_ROOT and per-group overrides.
func FromEnv(getenv func(string) string) Paths {
	root := getenv(EnvRoot)
	if root == "" {
		root = DefaultRoot
	}
	group := func(env, name string) string {
		if value := getenv(env); value != "" {
			return value
		}
		return filepath.Join(root, name)
	}
	return Paths{
		Root:       root,
		Uploads:    group(EnvUploads, DirUploads),
		Data:       group(EnvData, DirData),
		Keys:       group(EnvKeys, DirKeys),
		Extensions: group(EnvExtensions, DirExtensions),
		Logs:       group(EnvLogs, DirLogs),
		Cache:      group(EnvCache, DirCache),
		Private:    group(EnvPrivate, DirPrivate),
	}
}

// Ensure creates the root and the flat target directories. Existing entries
// must be real directories, not symlinks.
func (p Paths) Ensure() error {
	dirs := []struct {
		path string
		perm os.FileMode
	}{
		{p.Root, 0o755},
		{p.Uploads, 0o755},
		{p.Data, 0o755},
		{p.Keys, 0o700},
		{p.Extensions, 0o755},
		{p.Logs, 0o755},
		{p.Cache, 0o755},
		{p.Private, 0o700},
	}
	for _, dir := range dirs {
		if dir.path == "" {
			return errors.New("layout: empty directory path")
		}
		info, err := os.Lstat(dir.path)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("layout: %q must not be a symlink", dir.path)
			}
			if !info.IsDir() {
				return fmt.Errorf("layout: %q is not a directory", dir.path)
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("layout: stat %q: %w", dir.path, err)
		}
		if err := mkdir(dir.path, dir.perm); err != nil {
			return fmt.Errorf("layout: create %q: %w", dir.path, err)
		}
	}
	return nil
}

// ModuleData resolves the private data directory for an uploads-relative
// module path.
func (p Paths) ModuleData(modulePath string) (string, error) {
	if err := ValidateUploadsPath(modulePath); err != nil {
		return "", err
	}
	return filepath.Join(p.Data, filepath.FromSlash(modulePath)), nil
}

// ValidateInstanceName validates an instance name used in host/root mapping.
func ValidateInstanceName(name string) error {
	if name == "" {
		return errors.New("invalid instance name: empty")
	}
	if len(name) > 63 {
		return fmt.Errorf("invalid instance name %q: too long", name)
	}
	if name[0] < 'a' || name[0] > 'z' {
		return fmt.Errorf("invalid instance name %q: must start with a lowercase letter", name)
	}
	last := name[len(name)-1]
	if last == '-' {
		return fmt.Errorf("invalid instance name %q: must not end with a hyphen", name)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			continue
		}
		return fmt.Errorf("invalid instance name %q: only lowercase letters, digits and hyphens are allowed", name)
	}
	return nil
}

// ValidateRelativePath validates a non-empty slash-separated relative path.
func ValidateRelativePath(path string) error {
	if path == "" {
		return errors.New("invalid relative path: empty")
	}
	if strings.HasPrefix(path, "/") {
		return fmt.Errorf("invalid relative path %q: absolute paths are not allowed", path)
	}
	if strings.ContainsRune(path, 0) {
		return fmt.Errorf("invalid relative path %q: NUL is not allowed", path)
	}
	if strings.Contains(path, "\\") {
		return fmt.Errorf("invalid relative path %q: backslashes are not allowed", path)
	}
	if strings.HasSuffix(path, "/") {
		return fmt.Errorf("invalid relative path %q: trailing slash", path)
	}
	if filepath.Clean(filepath.FromSlash(path)) != path {
		return fmt.Errorf("invalid relative path %q: not clean", path)
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return fmt.Errorf("invalid relative path %q: dot segments are not allowed", path)
		}
	}
	return nil
}

// ValidateUploadsPath validates a uploads-relative path reserved for user
// content; the service staging directory is rejected.
func ValidateUploadsPath(path string) error {
	if err := ValidateRelativePath(path); err != nil {
		return err
	}
	if path == ServiceTmpDir || strings.HasPrefix(path, ServiceTmpDir+"/") {
		return fmt.Errorf("invalid uploads path %q: %s is reserved", path, ServiceTmpDir)
	}
	return nil
}

// ResolveWithin resolves a relative path under root and rejects absolute
// paths, dot segments and symlink escapes. Missing trailing components are
// allowed when all existing ancestors stay inside root.
func ResolveWithin(root, rel string) (string, error) {
	if err := ValidateRelativePath(rel); err != nil {
		return "", err
	}
	if root == "" {
		return "", errors.New("invalid root: empty")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve root %q: %w", root, err)
	}
	info, err := os.Stat(realRoot)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("root %q is not a directory", root)
	}
	segments := strings.Split(rel, "/")
	current := realRoot
	for i, segment := range segments {
		next := filepath.Join(current, segment)
		nextInfo, lstatErr := os.Lstat(next)
		if errors.Is(lstatErr, os.ErrNotExist) {
			rest := append([]string{next}, segments[i+1:]...)
			return filepath.Join(rest...), nil
		}
		if lstatErr != nil {
			return "", fmt.Errorf("stat %q: %w", next, lstatErr)
		}
		if nextInfo.Mode()&os.ModeSymlink != 0 {
			resolved, evalErr := filepath.EvalSymlinks(next)
			if evalErr != nil {
				return "", fmt.Errorf("resolve symlink %q: %w", next, evalErr)
			}
			if !withinRoot(realRoot, resolved) {
				return "", fmt.Errorf("path %q escapes root %q", rel, root)
			}
			current = resolved
			continue
		}
		current = next
	}
	return current, nil
}

func withinRoot(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = ".."
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
