// Package render is a compatibility wrapper over internal/renderer kept until
// old internal/server is removed.
package render

import (
	"html/template"

	"github.com/iwwwanow/owo/internal/domain"
	oldrenderer "github.com/iwwwanow/owo/internal/renderer"
	"github.com/iwwwanow/owo/internal/site"
)

type Renderer struct {
	inner *oldrenderer.Renderer
}

func New(templatesDir string) (*Renderer, error) {
	inner, err := oldrenderer.New(templatesDir)
	if err != nil {
		return nil, err
	}
	return &Renderer{inner: inner}, nil
}

func (r *Renderer) RenderResourcePage(page site.PageData) (template.HTML, error) {
	domainPage := domain.PageData{
		Header: page.Header,
		Page:   page.Page,
		Config: domain.PageConfig{
			HideItems:           page.Config.HideItems,
			HeaderExtendContent: page.Config.HeaderExtendContent,
			FooterExtendContent: page.Config.FooterExtendContent,
		},
		Footer:           page.Footer,
		Resource:         page.Resource,
		Resources:        page.Resources,
		DemotedResources: page.DemotedResources,
		HiddenResources:  page.HiddenResources,
		Sections:         page.Sections,
	}
	return r.inner.RenderResourcePageWithSEO(domainPage, page.SEO)
}

func (r *Renderer) RenderErrorPage(page site.ErrorPageData) (template.HTML, error) {
	return r.inner.RenderErrorPage(page)
}
