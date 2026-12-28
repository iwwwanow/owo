package renderer

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

func pageForSEO(title, name, path, kind, coverPath string, markdown []byte, loaded bool) domain.PageData {
	return domain.PageData{
		Page: domain.Page{Title: title, Description: "meta description"},
		Resource: domain.PageResource{
			Path:           path,
			Name:           name,
			Kind:           kind,
			CoverPath:      coverPath,
			Markdown:       markdown,
			MarkdownLoaded: loaded,
		},
	}
}

func TestSEOTitleDescriptionAndURLs(t *testing.T) {
	t.Run("explicit title, markdown description and base URL trimming", func(t *testing.T) {
		page := pageForSEO("Explicit title", "uploads", "", string(domain.KindDir), "cover.png",
			[]byte("# Title\r\n\r\n- item [link](https://example.com) **bold** `code` ![alt](img.png)\r\n```\ncode fence\n```\n"), true)
		page.Page.Description = "ignored when markdown loaded"
		seo := BuildSEO(page, "iwwwanow.ru", "https://iwwwanow.ru/")
		if seo.Title != "Explicit title" {
			t.Errorf("Title = %q", seo.Title)
		}
		if seo.Description != "Title item link bold code alt" {
			t.Errorf("Description = %q", seo.Description)
		}
		if seo.CanonicalURL != "https://iwwwanow.ru/" {
			t.Errorf("CanonicalURL = %q", seo.CanonicalURL)
		}
		if seo.SiteName != "iwwwanow.ru" || seo.Locale != "ru_RU" {
			t.Errorf("SiteName/Locale = %q/%q", seo.SiteName, seo.Locale)
		}
		if seo.ImageURL != "https://iwwwanow.ru/cover.png?static&width=1200&height=630" ||
			seo.ImageAlt != "Explicit title" {
			t.Errorf("image SEO = %+v", seo)
		}
		if seo.VideoURL != "" || seo.VideoType != "" {
			t.Errorf("video SEO = %+v", seo)
		}
	})

	t.Run("marker name, fallback base and transliterated path", func(t *testing.T) {
		page := pageForSEO("", "!folder", "folder", string(domain.KindDir), "folder/cover.png", nil, false)
		seo := BuildSEO(page, "host.test:8080", "")
		if seo.Title != "folder" {
			t.Errorf("Title = %q, want folder", seo.Title)
		}
		if seo.CanonicalURL != "http://host.test:8080/folder" {
			t.Errorf("CanonicalURL = %q", seo.CanonicalURL)
		}
		if seo.ImageURL != "http://host.test:8080/folder/cover.png?static&width=1200&height=630" {
			t.Errorf("ImageURL = %q", seo.ImageURL)
		}
		if seo.Description != "meta description" {
			t.Errorf("Description = %q", seo.Description)
		}
	})

	t.Run("markdown listing and empty lines", func(t *testing.T) {
		md := []byte("#\n\n1. one\n+ two\n***\nplain line\n\n")
		page := pageForSEO("", "dir", "dir", string(domain.KindDir), "", md, true)
		seo := BuildSEO(page, "host", "")
		if seo.Description != "one two plain line" {
			t.Errorf("Description = %q", seo.Description)
		}
	})

	t.Run("fallback title on empty marker and empty name", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			path string
		}{
			{"marker", "marker"},
			{"empty-name", "empty-name"},
			{"root", ""},
			{"underscore", "underscore"},
		} {
			page := pageForSEO("", "", tc.path, string(domain.KindDir), "", nil, false)
			if tc.name == "marker" {
				page.Resource.Name = "."
			}
			if tc.name == "empty-name" {
				page.Resource.Name = ""
			}
			if tc.name == "underscore" {
				page.Resource.Name = "_"
			}
			if got := BuildSEO(page, "host", "").Title; got != "host" {
				t.Errorf("%s Title = %q, want host", tc.name, got)
			}
		}
	})

	t.Run("gif and webp covers keep original URL without dimensions", func(t *testing.T) {
		for _, ext := range []string{"gif", "webp"} {
			page := pageForSEO("", "gif", "gif", string(domain.KindDir), "gif/cover."+ext, nil, false)
			seo := BuildSEO(page, "host", "")
			if seo.ImageURL != "http://host/gif/cover."+ext+"?static" {
				t.Errorf("%s ImageURL = %q", ext, seo.ImageURL)
			}
		}
	})

	t.Run("video cover and video resources", func(t *testing.T) {
		page := pageForSEO("", "video-cover", "video-cover", string(domain.KindDir), "video-cover/.meta/cover.mp4", nil, false)
		seo := BuildSEO(page, "host", "")
		if seo.ImageURL != "" {
			t.Errorf("video cover image = %+v", seo)
		}
		if seo.VideoURL != "http://host/video-cover/.meta/cover.mp4?static" || seo.VideoType != "video/mp4" {
			t.Errorf("video cover = %q %q", seo.VideoURL, seo.VideoType)
		}
		for _, tc := range []struct {
			path string
			mime string
		}{
			{"clip.webm", "video/webm"},
			{"movie.mov", "video/quicktime"},
			{"clip.mp4", "video/mp4"},
		} {
			page := pageForSEO("", tc.path, tc.path, string(domain.KindVideo), "", nil, false)
			seo := BuildSEO(page, "host", "")
			if seo.VideoURL != "http://host/"+tc.path+"?static" || seo.VideoType != tc.mime {
				t.Errorf("%s video = %q %q", tc.path, seo.VideoURL, seo.VideoType)
			}
		}
	})

	t.Run("empty and video covers", func(t *testing.T) {
		if got := coverImageURL("http://host", ""); got != "" {
			t.Errorf("empty cover = %q", got)
		}
		if got := coverImageURL("http://host", "clip.mp4"); got != "" {
			t.Errorf("video cover = %q", got)
		}
		if got := coverImageURL("http://host", "pic.jpeg"); got != "http://host/pic.jpeg?static&width=1200&height=630" {
			t.Errorf("jpeg cover = %q", got)
		}
	})

	t.Run("directory description fallbacks and truncation", func(t *testing.T) {
		page := pageForSEO("", "dir-meta", "dir-meta", string(domain.KindDir), "", nil, false)
		page.Page.Description = "  fallback   meta  desc "
		if got := BuildSEO(page, "host", "").Description; got != "fallback meta desc" {
			t.Errorf("dir-meta Description = %q", got)
		}
		page = pageForSEO("", "dir-read-error", "dir-read-error", string(domain.KindDir), "", nil, false)
		page.Page.Description = "fallback on error"
		if got := BuildSEO(page, "host", "").Description; got != "fallback on error" {
			t.Errorf("dir-read-error Description = %q", got)
		}
		long := pageForSEO("", "long.txt", "long.txt", string(domain.KindText), "", nil, false)
		long.Page.Description = strings.Repeat("а", 201)
		got := BuildSEO(long, "host", "").Description
		if !strings.HasSuffix(got, "…") || len([]rune(got)) != seoDescriptionMaxLen+1 {
			t.Errorf("long Description length = %d, %q", len([]rune(got)), got)
		}
	})

	t.Run("videoMIME unknown extension", func(t *testing.T) {
		if got := videoMIME("file.txt"); got != "" {
			t.Errorf("videoMIME = %q, want empty", got)
		}
	})
}

func TestSEOJSONLD(t *testing.T) {
	var root struct {
		Context string `json:"@context"`
		Graph   []struct {
			Type string `json:"@type"`
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"@graph"`
	}
	rootSEO := BuildSEO(pageForSEO("", "root", "", string(domain.KindDir), "", nil, false), "host", "")
	if err := json.Unmarshal([]byte(rootSEO.JSONLD), &root); err != nil {
		t.Fatalf("root JSON-LD: %v (%s)", err, rootSEO.JSONLD)
	}
	if root.Context != "https://schema.org" || len(root.Graph) != 1 || root.Graph[0].Type != "WebSite" || root.Graph[0].URL != "http://host/" {
		t.Errorf("root JSON-LD = %s", rootSEO.JSONLD)
	}

	var work struct {
		Graph []map[string]any `json:"@graph"`
	}
	picSEO := BuildSEO(pageForSEO("Pic <script>", "pic.png", "pic.png", string(domain.KindImage), "pic.png", nil, false), "host", "")
	if strings.Contains(picSEO.JSONLD, "<script>") {
		t.Errorf("JSON-LD is not HTML-safe: %s", picSEO.JSONLD)
	}
	if err := json.Unmarshal([]byte(picSEO.JSONLD), &work); err != nil {
		t.Fatalf("pic JSON-LD: %v", err)
	}
	if len(work.Graph) != 2 || work.Graph[1]["@type"] != "VisualArtwork" ||
		work.Graph[1]["name"] != "Pic <script>" || work.Graph[1]["image"] != "http://host/pic.png?static&width=1200&height=630" {
		t.Errorf("pic graph = %+v", work.Graph)
	}

	var dirWork struct {
		Graph []map[string]any `json:"@graph"`
	}
	dirPage := pageForSEO("", "dir", "dir", string(domain.KindDir), "", []byte("Dir text"), true)
	dirSEO := BuildSEO(dirPage, "host", "")
	if err := json.Unmarshal([]byte(dirSEO.JSONLD), &dirWork); err != nil {
		t.Fatalf("dir JSON-LD: %v", err)
	}
	if len(dirWork.Graph) != 2 || dirWork.Graph[1]["@type"] != "CreativeWork" ||
		dirWork.Graph[1]["description"] != "Dir text" {
		t.Errorf("dir graph = %+v", dirWork.Graph)
	}
}
