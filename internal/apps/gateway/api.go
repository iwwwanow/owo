package gateway

import (
	"encoding/json"
	"net/http"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

type apiPage struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Cover       string `json:"cover"`
	IsGit       bool   `json:"isGit"`
	GitFailed   bool   `json:"gitFailed"`
}

type apiItem struct {
	ID            string `json:"id"`
	Path          string `json:"path"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Cover         string `json:"cover"`
	CoverIsVideo  bool   `json:"coverIsVideo"`
	IsDir         bool   `json:"isDir"`
	Badge         string `json:"badge"`
	Expanded      bool   `json:"expanded"`
	DividerBefore bool   `json:"dividerBefore"`
	IsGit         bool   `json:"isGit"`
	GitFailed     bool   `json:"gitFailed"`
}

type apiSection struct {
	Label     string    `json:"label"`
	Slug      string    `json:"slug"`
	Resources []apiItem `json:"resources"`
	Demoted   []apiItem `json:"demoted"`
}

type apiPageItems struct {
	Page             apiPage      `json:"page"`
	Resources        []apiItem    `json:"resources"`
	Sections         []apiSection `json:"sections"`
	DemotedResources []apiItem    `json:"demotedResources"`
	HiddenResources  []apiItem    `json:"hiddenResources"`
}

type apiError struct {
	Error string `json:"error"`
}

func newPageItemsResponse(page domain.PageData) apiPageItems {
	sections := make([]apiSection, 0, len(page.Sections))
	for _, section := range page.Sections {
		sections = append(sections, apiSection{
			Label:     section.Label,
			Slug:      section.Slug,
			Resources: toAPIItems(section.Resources),
			Demoted:   toAPIItems(section.Demoted),
		})
	}
	return apiPageItems{
		Page: apiPage{
			Title:       page.Page.Title,
			Description: page.Page.Description,
			Cover:       page.Page.Cover,
			IsGit:       page.Resource.IsGit,
			GitFailed:   page.Resource.GitFailed,
		},
		Resources:        toAPIItems(page.Resources),
		Sections:         sections,
		DemotedResources: toAPIItems(page.DemotedResources),
		HiddenResources:  toAPIItems(page.HiddenResources),
	}
}

func toAPIItems(items []domain.ChildResource) []apiItem {
	out := make([]apiItem, 0, len(items))
	for _, item := range items {
		out = append(out, apiItem{
			ID:            item.ID,
			Path:          item.Path,
			Title:         item.Title,
			Description:   item.Description,
			Cover:         item.Cover,
			CoverIsVideo:  item.CoverIsVideo,
			IsDir:         item.IsDir,
			Badge:         item.Badge,
			Expanded:      item.Expanded,
			DividerBefore: item.DividerBefore,
			IsGit:         item.IsGit,
			GitFailed:     item.GitFailed,
		})
	}
	return out
}

func writeJSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

func writeAPINotFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, apiError{Error: "not found"})
}
