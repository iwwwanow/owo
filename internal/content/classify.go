package content

import (
	"os"
	"path/filepath"
	"strings"
)

func Classify(filename string, info os.FileInfo) Kind {
	if info.IsDir() {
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
	case ".link":
		return KindLink
	default:
		return KindOther
	}
}

func IsVideoExt(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".mp4" || ext == ".webm" || ext == ".mov"
}
