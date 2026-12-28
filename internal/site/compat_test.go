package site

import (
	"testing"

	"github.com/iwwwanow/owo/internal/domain"
)

type compatReader struct{}

func (compatReader) Resource(string) domain.Resource {
	return domain.Resource{
		Name: "root",
		Path: "",
		Kind: domain.KindDir,
		Meta: domain.Meta{Title: "Root title"},
		Static: domain.Static{
			MdPath:    "index.md",
			CoverPath: "cover.png",
		},
	}
}

func (compatReader) Children(domain.Resource) []domain.Resource { return nil }

func (compatReader) ReadFile(string) ([]byte, error) {
	return []byte("# Markdown"), nil
}

func TestCompatibilityWrapper(t *testing.T) {
	service := NewService(compatReader{})
	page := service.ResourcePage("", "example.test", Config{
		HideItems:           true,
		HeaderExtendContent: true,
		FooterExtendContent: true,
		BaseURL:             "https://example.test/",
	})
	if page.Header.Title != "example.test" || !page.Config.HideItems ||
		!page.Config.HeaderExtendContent || !page.Config.FooterExtendContent {
		t.Errorf("page metadata = %+v", page)
	}
	if page.SEO.Title != "Root title" || page.SEO.Description != "Markdown" ||
		page.SEO.CanonicalURL != "https://example.test/" {
		t.Errorf("page SEO = %+v", page.SEO)
	}
	if page.Resource.MarkdownLoaded != true {
		t.Errorf("resource = %+v", page.Resource)
	}
}
