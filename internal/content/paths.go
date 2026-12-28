package content

import (
	corecontent "github.com/iwwwanow/owo/internal/core/content"
)

func ResolveTransliteratedPath(baseDir, transliteratedPath string) string {
	return corecontent.ResolveTransliteratedPath(baseDir, transliteratedPath)
}

func ResolveWithinRoot(root, fullPath string) (string, string, error) {
	return corecontent.ResolveWithinRoot(root, fullPath)
}

func SafeJoin(baseDir, rel string) (string, error) {
	return corecontent.SafeJoin(baseDir, rel)
}

func TransliterateToLatin(s string) string {
	return corecontent.TransliterateToLatin(s)
}

func TransliteratePathSegments(path string) string {
	return corecontent.TransliteratePathSegments(path)
}
