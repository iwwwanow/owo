package renderer

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/text"
)

const (
	defaultLocale        = "ru_RU"
	seoDescriptionMaxLen = 200
)

var (
	markdownHeading = regexp.MustCompile(`^\s{0,3}#{1,6}\s*`)
	markdownList    = regexp.MustCompile(`^\s*(?:[-*+]|\d+\.)\s+`)
	markdownLink    = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	markdownImage   = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	markdownInline  = regexp.MustCompile("[*_`~]+")
)

// SEO is the computed head metadata for a page.
type SEO struct {
	Title        string
	Description  string
	CanonicalURL string
	SiteName     string
	Locale       string
	ImageURL     string
	ImageAlt     string
	VideoURL     string
	VideoType    string
	Noindex      bool
	JSONLD       string
}

// BuildSEO builds head metadata from page data without filesystem access.
func BuildSEO(page domain.PageData, hostName, baseURL string) SEO {
	resource := domain.Resource{
		Path: page.Resource.Path,
		Name: page.Resource.Name,
		Kind: domain.Kind(page.Resource.Kind),
		Meta: domain.Meta{
			Title:       page.Page.Title,
			Description: page.Page.Description,
		},
		Static: domain.Static{CoverPath: page.Resource.CoverPath},
	}
	base := strings.TrimRight(baseURL, "/")
	if base == "" {
		base = "http://" + hostName
	}
	canonicalPath := "/"
	if resource.Path != "" {
		canonicalPath = "/" + text.TransliteratePathSegments(resource.Path)
	}

	title := seoTitle(resource, hostName)
	seo := SEO{
		Title:        title,
		Description:  seoDescription(resource, page.Resource),
		CanonicalURL: base + canonicalPath,
		SiteName:     hostName,
		Locale:       defaultLocale,
		ImageURL:     coverImageURL(base, resource.Static.CoverPath),
		ImageAlt:     title,
	}
	seo.VideoURL, seo.VideoType = seoVideoURL(base, resource)
	seo.JSONLD = buildJSONLD(seo, resource, base)
	return seo
}

func seoTitle(resource domain.Resource, hostName string) string {
	if title := strings.TrimSpace(resource.Meta.Title); title != "" {
		return title
	}
	if resource.Path == "" {
		return hostName
	}
	title := strings.TrimSpace(resource.Name)
	if title != "" {
		first, size := utf8.DecodeRuneInString(title)
		if strings.ContainsRune("!#_.", first) {
			title = title[size:]
		}
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return hostName
	}
	return title
}

func seoDescription(resource domain.Resource, pageResource domain.PageResource) string {
	if resource.Kind == domain.KindDir {
		if !pageResource.MarkdownLoaded {
			return normalizeDescription(resource.Meta.Description)
		}
		return normalizeDescription(markdownPlainText(pageResource.Markdown))
	}
	return normalizeDescription(resource.Meta.Description)
}

func markdownPlainText(data []byte) string {
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	parts := make([]string, 0, len(lines))
	inFence := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") {
			inFence = !inFence
			continue
		}
		if line == "" || inFence {
			continue
		}
		line = markdownHeading.ReplaceAllString(line, "")
		line = markdownList.ReplaceAllString(line, "")
		line = markdownImage.ReplaceAllString(line, "$1")
		line = markdownLink.ReplaceAllString(line, "$1")
		line = markdownInline.ReplaceAllString(line, "")
		line = strings.TrimSpace(line)
		if line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, " ")
}

func normalizeDescription(raw string) string {
	text := strings.Join(strings.Fields(raw), " ")
	runes := []rune(text)
	if len(runes) <= seoDescriptionMaxLen {
		return text
	}
	return strings.TrimSpace(string(runes[:seoDescriptionMaxLen])) + "…"
}

func coverImageURL(base, cover string) string {
	if cover == "" || domain.IsVideoExt(cover) {
		return ""
	}
	translated := text.TransliteratePathSegments(cover)
	switch strings.ToLower(filepath.Ext(cover)) {
	case ".jpg", ".jpeg", ".png", ".bmp":
		return base + "/" + translated + "?static&width=1200&height=630"
	default:
		return base + "/" + translated + "?static"
	}
}

func seoVideoURL(base string, resource domain.Resource) (string, string) {
	videoPath := ""
	if resource.Kind == domain.KindVideo {
		videoPath = resource.Path
	} else if domain.IsVideoExt(resource.Static.CoverPath) {
		videoPath = resource.Static.CoverPath
	}
	if videoPath == "" {
		return "", ""
	}
	return base + "/" + text.TransliteratePathSegments(videoPath) + "?static", videoMIME(videoPath)
}

func videoMIME(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mov":
		return "video/quicktime"
	default:
		return ""
	}
}

type jsonLDWebSite struct {
	Type string `json:"@type"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

type jsonLDCreativeWork struct {
	Type        string `json:"@type"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"`
}

func buildJSONLD(seo SEO, resource domain.Resource, base string) string {
	graph := make([]any, 0, 2)
	graph = append(graph, jsonLDWebSite{
		Type: "WebSite",
		Name: seo.SiteName,
		URL:  base + "/",
	})
	if resource.Path != "" {
		workType := "CreativeWork"
		if resource.Kind == domain.KindImage {
			workType = "VisualArtwork"
		}
		graph = append(graph, jsonLDCreativeWork{
			Type:        workType,
			Name:        seo.Title,
			URL:         seo.CanonicalURL,
			Description: seo.Description,
			Image:       seo.ImageURL,
		})
	}
	data, _ := json.Marshal(struct {
		Context string `json:"@context"`
		Graph   []any  `json:"@graph"`
	}{
		Context: "https://schema.org",
		Graph:   graph,
	})
	return string(data)
}
