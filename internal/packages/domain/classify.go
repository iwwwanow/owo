package domain

import (
	"path/filepath"
	"strings"
)

// Classify returns the resource kind for a file name and directory flag.
func Classify(filename string, isDir bool) Kind {
	if isDir {
		return KindDir
	}

	ext := strings.ToLower(filepath.Ext(filename))

	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp":
		return KindImage
	case ".mp4", ".webm", ".mov":
		return KindVideo
	case ".txt", ".md", ".csv", ".json", ".xml", ".html", ".css", ".js":
		return KindText
	default:
		return KindOther
	}
}

func IsVideoExt(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".mp4" || ext == ".webm" || ext == ".mov"
}
