// Package text contains pure text helpers without I/O.
package text

import (
	"net/url"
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
