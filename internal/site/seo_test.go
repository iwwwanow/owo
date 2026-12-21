package site

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/content"
)

func TestSEOTitleDescriptionAndURLs(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]content.Resource{
			"": {
				Name: "uploads",
				Path: "",
				Kind: content.KindDir,
				Meta: content.Meta{Title: "Explicit title"},
				Static: content.Static{
					CoverPath: "cover.png",
					MdPath:    "root/.meta/index.md",
				},
			},
			"folder": {
				Name:   "!folder",
				Path:   "folder",
				Kind:   content.KindDir,
				Static: content.Static{CoverPath: "folder/cover.png"},
			},
			"gif": {
				Name:   "gif",
				Path:   "gif",
				Kind:   content.KindDir,
				Static: content.Static{CoverPath: "gif/cover.gif"},
			},
			"webp": {
				Name:   "webp",
				Path:   "webp",
				Kind:   content.KindDir,
				Static: content.Static{CoverPath: "webp/cover.webp"},
			},
			"video-cover": {
				Name:   "video-cover",
				Path:   "video-cover",
				Kind:   content.KindDir,
				Static: content.Static{CoverPath: "video-cover/.meta/cover.mp4"},
			},
			"clip.webm": {
				Name: "clip.webm",
				Path: "clip.webm",
				Kind: content.KindVideo,
			},
			"movie.mov": {
				Name: "movie.mov",
				Path: "movie.mov",
				Kind: content.KindVideo,
			},
			"marker": {
				Name: ".",
				Path: "marker",
				Kind: content.KindDir,
			},
			"empty-name": {
				Name: "",
				Path: "empty-name",
				Kind: content.KindDir,
			},
			"dir-meta": {
				Name: "dir-meta",
				Path: "dir-meta",
				Kind: content.KindDir,
				Meta: content.Meta{Description: "  fallback   meta  desc "},
			},
			"dir-read-error": {
				Name:   "dir-read-error",
				Path:   "dir-read-error",
				Kind:   content.KindDir,
				Static: content.Static{MdPath: "broken.md"},
				Meta:   content.Meta{Description: "fallback on error"},
			},
			"long.txt": {
				Name: "long.txt",
				Path: "long.txt",
				Kind: content.KindText,
				Meta: content.Meta{Description: strings.Repeat("а", 201)},
			},
		},
		files: map[string][]byte{
			"root/.meta/index.md": []byte("# Title\r\n\r\n- item [link](https://example.com) **bold** `code` ![alt](img.png)\r\n```\ncode fence\n```\n"),
		},
		readErrors: map[string]error{
			"broken.md": errors.New("read failed"),
		},
	}
	service := NewService(reader)

	t.Run("explicit title, markdown description and base URL trimming", func(t *testing.T) {
		seo := service.ResourcePage("", "iwwwanow.ru", Config{BaseURL: "https://iwwwanow.ru/"}).SEO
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
		seo := service.ResourcePage("folder", "host.test:8080", Config{}).SEO
		if seo.Title != "folder" {
			t.Errorf("Title = %q, want folder", seo.Title)
		}
		if seo.CanonicalURL != "http://host.test:8080/folder" {
			t.Errorf("CanonicalURL = %q", seo.CanonicalURL)
		}
		if seo.ImageURL != "http://host.test:8080/folder/cover.png?static&width=1200&height=630" {
			t.Errorf("ImageURL = %q", seo.ImageURL)
		}
	})

	t.Run("fallback title on empty marker and empty name", func(t *testing.T) {
		if got := service.ResourcePage("marker", "host", Config{}).SEO.Title; got != "host" {
			t.Errorf("marker Title = %q, want host", got)
		}
		if got := service.ResourcePage("empty-name", "host", Config{}).SEO.Title; got != "host" {
			t.Errorf("empty-name Title = %q, want host", got)
		}
		noTitleReader := &fakeReader{resources: map[string]content.Resource{
			"": {Name: "root", Path: "", Kind: content.KindDir},
		}}
		if got := NewService(noTitleReader).ResourcePage("", "host", Config{}).SEO.Title; got != "host" {
			t.Errorf("root Title = %q, want host", got)
		}
	})

	t.Run("gif and webp covers keep original URL without dimensions", func(t *testing.T) {
		for _, path := range []string{"gif", "webp"} {
			seo := service.ResourcePage(path, "host", Config{}).SEO
			if seo.ImageURL != "http://host/"+path+"/cover."+map[string]string{"gif": "gif", "webp": "webp"}[path]+"?static" {
				t.Errorf("%s ImageURL = %q", path, seo.ImageURL)
			}
		}
	})

	t.Run("video cover and video resources", func(t *testing.T) {
		seo := service.ResourcePage("video-cover", "host", Config{}).SEO
		if seo.ImageURL != "" {
			t.Errorf("video cover image = %+v", seo)
		}
		if seo.VideoURL != "http://host/video-cover/.meta/cover.mp4?static" || seo.VideoType != "video/mp4" {
			t.Errorf("video cover = %q %q", seo.VideoURL, seo.VideoType)
		}
		webm := service.ResourcePage("clip.webm", "host", Config{}).SEO
		if webm.VideoURL != "http://host/clip.webm?static" || webm.VideoType != "video/webm" {
			t.Errorf("webm = %q %q", webm.VideoURL, webm.VideoType)
		}
		mov := service.ResourcePage("movie.mov", "host", Config{}).SEO
		if mov.VideoURL != "http://host/movie.mov?static" || mov.VideoType != "video/quicktime" {
			t.Errorf("mov = %q %q", mov.VideoURL, mov.VideoType)
		}
	})

	t.Run("directory description fallbacks and truncation", func(t *testing.T) {
		if got := service.ResourcePage("dir-meta", "host", Config{}).SEO.Description; got != "fallback meta desc" {
			t.Errorf("dir-meta Description = %q", got)
		}
		if got := service.ResourcePage("dir-read-error", "host", Config{}).SEO.Description; got != "fallback on error" {
			t.Errorf("dir-read-error Description = %q", got)
		}
		long := service.ResourcePage("long.txt", "host", Config{}).SEO.Description
		if !strings.HasSuffix(long, "…") || len([]rune(long)) != seoDescriptionMaxLen+1 {
			t.Errorf("long Description length = %d, %q", len([]rune(long)), long)
		}
	})

	t.Run("videoMIME unknown extension", func(t *testing.T) {
		if got := videoMIME("file.txt"); got != "" {
			t.Errorf("videoMIME = %q, want empty", got)
		}
	})
}

func TestSEOJSONLD(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]content.Resource{
			"": {Name: "root", Path: "", Kind: content.KindDir},
			"pic.png": {
				Name:   "pic.png",
				Path:   "pic.png",
				Kind:   content.KindImage,
				Static: content.Static{CoverPath: "pic.png"},
				Meta:   content.Meta{Title: "Pic <script>"},
			},
			"dir": {
				Name: "dir",
				Path: "dir",
				Kind: content.KindDir,
				Meta: content.Meta{Description: "Desc"},
				Static: content.Static{
					MdPath: "dir/.meta/index.md",
				},
			},
		},
		files: map[string][]byte{
			"dir/.meta/index.md": []byte("Dir text"),
		},
	}
	service := NewService(reader)

	var root struct {
		Context string `json:"@context"`
		Graph   []struct {
			Type string `json:"@type"`
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"@graph"`
	}
	rootSEO := service.ResourcePage("", "host", Config{}).SEO
	if err := json.Unmarshal([]byte(rootSEO.JSONLD), &root); err != nil {
		t.Fatalf("root JSON-LD: %v (%s)", err, rootSEO.JSONLD)
	}
	if root.Context != "https://schema.org" || len(root.Graph) != 1 || root.Graph[0].Type != "WebSite" || root.Graph[0].URL != "http://host/" {
		t.Errorf("root JSON-LD = %s", rootSEO.JSONLD)
	}

	var work struct {
		Graph []map[string]any `json:"@graph"`
	}
	picSEO := service.ResourcePage("pic.png", "host", Config{}).SEO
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
	dirSEO := service.ResourcePage("dir", "host", Config{}).SEO
	if err := json.Unmarshal([]byte(dirSEO.JSONLD), &dirWork); err != nil {
		t.Fatalf("dir JSON-LD: %v", err)
	}
	if len(dirWork.Graph) != 2 || dirWork.Graph[1]["@type"] != "CreativeWork" ||
		dirWork.Graph[1]["description"] != "Dir text" {
		t.Errorf("dir graph = %+v", dirWork.Graph)
	}
}
