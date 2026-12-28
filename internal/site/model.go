// Package site is a compatibility wrapper over internal/core/site and
// internal/renderer kept until old internal/server is removed.
package site

import (
	"github.com/iwwwanow/owo/internal/domain"
	"github.com/iwwwanow/owo/internal/renderer"
)

type Extension = domain.PageExtension

type Header = domain.Header

type Page = domain.Page

type Resource = domain.PageResource

type ChildResource = domain.ChildResource

type Section = domain.Section

type Config struct {
	HideItems           bool
	HeaderExtendContent bool
	FooterExtendContent bool
	BaseURL             string
}

type SEO = renderer.SEO

type ErrorPageData = renderer.ErrorPageData

type PageData struct {
	Header           Header
	Page             Page
	SEO              SEO
	Config           Config
	Footer           Extension
	Resource         Resource
	Resources        []ChildResource
	DemotedResources []ChildResource
	HiddenResources  []ChildResource
	Sections         []Section
}
