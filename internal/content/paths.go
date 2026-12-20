package content

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/mozillazg/go-unidecode"
)

func TransliterateToLatin(s string) string {
	return strings.ReplaceAll(unidecode.Unidecode(s), "'", "")
}

func TransliteratePathSegments(path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(TransliterateToLatin(p))
	}
	return strings.Join(parts, "/")
}

func resolveTransliteratedSegment(dirFullPath, segment string) string {
	entries, err := os.ReadDir(dirFullPath)
	if err != nil {
		return segment
	}
	for _, entry := range entries {
		if TransliterateToLatin(entry.Name()) == segment {
			return entry.Name()
		}
	}
	return segment
}

// ResolveTransliteratedPath maps URL path segments back to real entry names
// under baseDir. Dot segments and paths escaping the root are rejected.
func ResolveTransliteratedPath(baseDir, transliteratedPath string) string {
	segments := strings.Split(transliteratedPath, "/")
	resolved := make([]string, 0, len(segments))
	currentDir := baseDir

	for _, seg := range segments {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return ""
		}
		actual := resolveTransliteratedSegment(currentDir, seg)
		resolved = append(resolved, actual)
		currentDir = filepath.Join(currentDir, actual)
	}

	return strings.Join(resolved, "/")
}

// ResolveWithinRoot follows symlinks in fullPath and verifies that the real
// target stays under root. It returns the target path relative to root (slash
// separated, empty for root itself) and the canonical target path.
func ResolveWithinRoot(root, fullPath string) (string, string, error) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", fmt.Errorf("resolve root %q: %w", root, err)
	}
	realPath, err := filepath.EvalSymlinks(fullPath)
	if err != nil {
		return "", "", fmt.Errorf("resolve %q: %w", fullPath, err)
	}
	rel, err := filepath.Rel(realRoot, realPath)
	if err != nil {
		return "", "", fmt.Errorf("relative path for %q: %w", realPath, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("path %q escapes root %q", fullPath, root)
	}
	if fullPath != root {
		realParent, _ := filepath.EvalSymlinks(filepath.Dir(fullPath))
		relParent, _ := filepath.Rel(realPath, realParent)
		if relParent != ".." && !strings.HasPrefix(relParent, ".."+string(filepath.Separator)) {
			return "", "", fmt.Errorf("path %q points to ancestor %q", fullPath, realPath)
		}
	}
	if rel == "." {
		rel = ""
	}
	return filepath.ToSlash(rel), realPath, nil
}

// SafeJoin joins rel to baseDir and rejects relative paths that escape baseDir
// or are absolute.
func SafeJoin(baseDir, rel string) (string, error) {
	cleanRel := filepath.Clean(filepath.FromSlash(rel))
	if filepath.IsAbs(cleanRel) || cleanRel == ".." ||
		strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes base directory %q", rel, baseDir)
	}
	return filepath.Join(baseDir, cleanRel), nil
}
