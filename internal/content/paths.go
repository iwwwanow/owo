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
