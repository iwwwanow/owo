package content

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	MetaDirName      = ".meta"
	PreviewMaxLength = 50
)

const (
	StaticHtmlName  = "index.html"
	StaticMdName    = "index.md"
	StaticCssName   = "index.css"
	StaticJsName    = "index.js"
	StaticCoverName = "cover"
	StaticLinkName  = "index.link"

	StaticHeaderMdName   = "header.md"
	StaticHeaderHtmlName = "header.html"
	StaticFooterMdName   = "footer.md"
	StaticFooterHtmlName = "footer.html"
)

func applyStatic(resource *Resource) {
	switch resource.Kind {
	case KindImage, KindVideo:
		resource.Static.CoverPath = resource.Path
	case KindDir:
		setDirectoryStatic(resource)
	default:
		content, err := os.ReadFile(resource.FullPath)
		if err != nil {
			resource.Static.Content = ""
			return
		}
		resource.Static.Content = string(content)
	}
}

func applyMeta(resource *Resource) {
	switch resource.Kind {
	case KindText, KindOther:
		content, err := os.ReadFile(resource.FullPath)
		if err == nil {
			resource.Meta.Description = string(content)
		}
	}
}

func setDirectoryStatic(resource *Resource) {
	metaDirPath := filepath.Join(resource.Path, MetaDirName)
	metaDirFullPath := filepath.Join(resource.FullPath, MetaDirName)

	if _, err := os.Stat(metaDirFullPath); err == nil {
		htmlPath := filepath.Join(metaDirFullPath, StaticHtmlName)
		if _, err := os.Stat(htmlPath); err == nil {
			resource.Static.HtmlPath = filepath.Join(metaDirPath, StaticHtmlName)
		}

		cssPath := filepath.Join(metaDirFullPath, StaticCssName)
		if _, err := os.Stat(cssPath); err == nil {
			resource.Static.CssPath = filepath.Join(metaDirPath, StaticCssName)
		}

		jsPath := filepath.Join(metaDirFullPath, StaticJsName)
		if _, err := os.Stat(jsPath); err == nil {
			resource.Static.JsPath = filepath.Join(metaDirPath, StaticJsName)
		}

		mdPath := filepath.Join(metaDirFullPath, StaticMdName)
		if _, err := os.Stat(mdPath); err == nil {
			resource.Static.MdPath = filepath.Join(metaDirPath, StaticMdName)
		}

		headerMdPath := filepath.Join(metaDirFullPath, StaticHeaderMdName)
		if _, err := os.Stat(headerMdPath); err == nil {
			resource.Static.Header.MdPath = filepath.Join(metaDirPath, StaticHeaderMdName)
		}

		headerHtmlPath := filepath.Join(metaDirFullPath, StaticHeaderHtmlName)
		if _, err := os.Stat(headerHtmlPath); err == nil {
			resource.Static.Header.HtmlPath = filepath.Join(metaDirPath, StaticHeaderHtmlName)
		}

		footerMdPath := filepath.Join(metaDirFullPath, StaticFooterMdName)
		if _, err := os.Stat(footerMdPath); err == nil {
			resource.Static.Footer.MdPath = filepath.Join(metaDirPath, StaticFooterMdName)
		}

		footerHtmlPath := filepath.Join(metaDirFullPath, StaticFooterHtmlName)
		if _, err := os.Stat(footerHtmlPath); err == nil {
			resource.Static.Footer.HtmlPath = filepath.Join(metaDirPath, StaticFooterHtmlName)
		}
	}

	if coverPath := findDirectoryCover(resource.Path, resource.FullPath); coverPath != "" {
		resource.Static.CoverPath = coverPath
		return
	}

	if coverPath := findFirstDirectoryImage(resource.Path, resource.FullPath); coverPath != "" {
		resource.Static.CoverPath = coverPath
	}
}

func findFirstDirectoryImage(resourcePath, resourceFullPath string) string {
	files, err := os.ReadDir(resourceFullPath)
	if err != nil {
		return ""
	}

	for _, file := range files {
		if file.IsDir() || strings.HasPrefix(file.Name(), ".") {
			continue
		}

		ext := strings.ToLower(filepath.Ext(file.Name()))
		validExts := []string{".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp"}

		if slices.Contains(validExts, ext) {
			return filepath.Join(resourcePath, file.Name())
		}
	}

	return ""
}

func findDirectoryCover(resourcePath, resourceFullPath string) string {
	metaDirPath := filepath.Join(resourceFullPath, MetaDirName)

	if _, err := os.Stat(metaDirPath); err != nil {
		return ""
	}

	files, err := os.ReadDir(metaDirPath)
	if err != nil {
		return ""
	}

	for _, file := range files {
		if file.IsDir() {
			continue
		}

		fileName := strings.ToLower(file.Name())

		if !strings.HasPrefix(fileName, strings.ToLower(StaticCoverName)) {
			continue
		}

		ext := filepath.Ext(fileName)
		validExts := []string{".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp", ".mp4", ".webm", ".mov"}

		if slices.Contains(validExts, ext) {
			return filepath.Join(resourcePath, MetaDirName, file.Name())
		}
	}

	return ""
}
