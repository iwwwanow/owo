package site

import (
	coresite "github.com/iwwwanow/owo/internal/core/site"
	"github.com/iwwwanow/owo/internal/domain"
	"github.com/iwwwanow/owo/internal/renderer"
)

// Reader is the content port used by the site service.
type Reader = coresite.Reader

type Service struct {
	inner *coresite.Service
}

func NewService(reader Reader) *Service {
	return &Service{inner: coresite.NewService(reader)}
}

func (s *Service) ResourcePage(resourcePath, hostName string, config Config) PageData {
	page := s.inner.ResourcePage(resourcePath, hostName, domain.PageConfig{
		HideItems:           config.HideItems,
		HeaderExtendContent: config.HeaderExtendContent,
		FooterExtendContent: config.FooterExtendContent,
	})
	return PageData{
		Header:           page.Header,
		Page:             page.Page,
		SEO:              renderer.BuildSEO(page, hostName, config.BaseURL),
		Config:           config,
		Footer:           page.Footer,
		Resource:         page.Resource,
		Resources:        page.Resources,
		DemotedResources: page.DemotedResources,
		HiddenResources:  page.HiddenResources,
		Sections:         page.Sections,
	}
}
