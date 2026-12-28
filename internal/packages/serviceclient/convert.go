package serviceclient

import (
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
)

// PageDataToProto converts page data to its protobuf representation.
func PageDataToProto(page domain.PageData) *contracts.PageData {
	return &contracts.PageData{
		Header: &contracts.Header{
			Title:     page.Header.Title,
			Extension: pageExtensionToProto(page.Header.Extension),
		},
		Page: &contracts.Page{
			Title:       page.Page.Title,
			Description: page.Page.Description,
			Html:        page.Page.Html,
			Css:         page.Page.Css,
			Js:          page.Page.Js,
			Cover:       page.Page.Cover,
		},
		Config: &contracts.PageConfig{
			HideItems:           page.Config.HideItems,
			HeaderExtendContent: page.Config.HeaderExtendContent,
			FooterExtendContent: page.Config.FooterExtendContent,
		},
		Footer: pageExtensionToProto(page.Footer),
		Resource: &contracts.PageResource{
			Type:           page.Resource.Type,
			ContentPath:    page.Resource.ContentPath,
			Content:        page.Resource.Content,
			Markdown:       page.Resource.Markdown,
			Path:           page.Resource.Path,
			Name:           page.Resource.Name,
			Kind:           page.Resource.Kind,
			CoverPath:      page.Resource.CoverPath,
			MarkdownLoaded: page.Resource.MarkdownLoaded,
			IsGit:          page.Resource.IsGit,
			GitFailed:      page.Resource.GitFailed,
		},
		Resources:        childResourcesToProto(page.Resources),
		DemotedResources: childResourcesToProto(page.DemotedResources),
		HiddenResources:  childResourcesToProto(page.HiddenResources),
		Sections:         sectionsToProto(page.Sections),
	}
}

// PageDataFromProto converts protobuf page data to its domain representation.
func PageDataFromProto(page *contracts.PageData) domain.PageData {
	if page == nil {
		return domain.PageData{}
	}
	return domain.PageData{
		Header: domain.Header{
			Title:     page.GetHeader().GetTitle(),
			Extension: pageExtensionFromProto(page.GetHeader().GetExtension()),
		},
		Page: domain.Page{
			Title:       page.GetPage().GetTitle(),
			Description: page.GetPage().GetDescription(),
			Html:        page.GetPage().GetHtml(),
			Css:         page.GetPage().GetCss(),
			Js:          page.GetPage().GetJs(),
			Cover:       page.GetPage().GetCover(),
		},
		Config: domain.PageConfig{
			HideItems:           page.GetConfig().GetHideItems(),
			HeaderExtendContent: page.GetConfig().GetHeaderExtendContent(),
			FooterExtendContent: page.GetConfig().GetFooterExtendContent(),
		},
		Footer: pageExtensionFromProto(page.GetFooter()),
		Resource: domain.PageResource{
			Type:           page.GetResource().GetType(),
			ContentPath:    page.GetResource().GetContentPath(),
			Content:        page.GetResource().GetContent(),
			Markdown:       page.GetResource().GetMarkdown(),
			Path:           page.GetResource().GetPath(),
			Name:           page.GetResource().GetName(),
			Kind:           page.GetResource().GetKind(),
			CoverPath:      page.GetResource().GetCoverPath(),
			MarkdownLoaded: page.GetResource().GetMarkdownLoaded(),
			IsGit:          page.GetResource().GetIsGit(),
			GitFailed:      page.GetResource().GetGitFailed(),
		},
		Resources:        childResourcesFromProto(page.GetResources()),
		DemotedResources: childResourcesFromProto(page.GetDemotedResources()),
		HiddenResources:  childResourcesFromProto(page.GetHiddenResources()),
		Sections:         sectionsFromProto(page.GetSections()),
	}
}

func pageExtensionToProto(ext domain.PageExtension) *contracts.LoadedExtension {
	return &contracts.LoadedExtension{
		Markdown: ext.Markdown,
		Html:     ext.HTML,
	}
}

func pageExtensionFromProto(ext *contracts.LoadedExtension) domain.PageExtension {
	if ext == nil {
		return domain.PageExtension{}
	}
	return domain.PageExtension{
		Markdown: ext.GetMarkdown(),
		HTML:     ext.GetHtml(),
	}
}

func childResourcesToProto(items []domain.ChildResource) []*contracts.ChildResource {
	out := make([]*contracts.ChildResource, len(items))
	for i, item := range items {
		out[i] = &contracts.ChildResource{
			Id:            item.ID,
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
		}
	}
	return out
}

func childResourcesFromProto(items []*contracts.ChildResource) []domain.ChildResource {
	out := make([]domain.ChildResource, len(items))
	for i, item := range items {
		out[i] = domain.ChildResource{
			ID:            item.GetId(),
			Path:          item.GetPath(),
			Title:         item.GetTitle(),
			Description:   item.GetDescription(),
			Cover:         item.GetCover(),
			CoverIsVideo:  item.GetCoverIsVideo(),
			IsDir:         item.GetIsDir(),
			Badge:         item.GetBadge(),
			Expanded:      item.GetExpanded(),
			DividerBefore: item.GetDividerBefore(),
			IsGit:         item.GetIsGit(),
			GitFailed:     item.GetGitFailed(),
		}
	}
	return out
}

func sectionsToProto(sections []domain.Section) []*contracts.Section {
	out := make([]*contracts.Section, len(sections))
	for i, section := range sections {
		out[i] = &contracts.Section{
			Label:     section.Label,
			Slug:      section.Slug,
			Resources: childResourcesToProto(section.Resources),
			Demoted:   childResourcesToProto(section.Demoted),
		}
	}
	return out
}

func sectionsFromProto(sections []*contracts.Section) []domain.Section {
	out := make([]domain.Section, len(sections))
	for i, section := range sections {
		out[i] = domain.Section{
			Label:     section.GetLabel(),
			Slug:      section.GetSlug(),
			Resources: childResourcesFromProto(section.GetResources()),
			Demoted:   childResourcesFromProto(section.GetDemoted()),
		}
	}
	return out
}

// FeaturesToProto converts feature declarations to protobuf messages.
func FeaturesToProto(features []domain.Feature) []*contracts.Feature {
	out := make([]*contracts.Feature, len(features))
	for i, feature := range features {
		out[i] = &contracts.Feature{
			Id:              feature.ID,
			ContractVersion: feature.ContractVersion,
			Requires:        requirementsToProto(feature.Requires),
			Enabled:         feature.Enabled,
		}
	}
	return out
}

func requirementsToProto(requires []domain.FeatureRequirement) []*contracts.FeatureRequirement {
	out := make([]*contracts.FeatureRequirement, len(requires))
	for i, req := range requires {
		out[i] = &contracts.FeatureRequirement{
			Id:              req.ID,
			ContractVersion: req.ContractVersion,
		}
	}
	return out
}

func requirementsFromProto(requires []*contracts.FeatureRequirement) []domain.FeatureRequirement {
	out := make([]domain.FeatureRequirement, len(requires))
	for i, req := range requires {
		out[i] = domain.FeatureRequirement{
			ID:              req.GetId(),
			ContractVersion: req.GetContractVersion(),
		}
	}
	return out
}

// FeatureStatusesFromProto converts registry statuses to domain statuses.
func FeatureStatusesFromProto(statuses []*contracts.FeatureStatus) []domain.FeatureStatus {
	out := make([]domain.FeatureStatus, len(statuses))
	for i, status := range statuses {
		out[i] = FeatureStatusFromProto(status)
	}
	return out
}

// FeatureStatusFromProto converts one registry status to domain.
func FeatureStatusFromProto(status *contracts.FeatureStatus) domain.FeatureStatus {
	return domain.FeatureStatus{
		ID:              status.GetId(),
		ContractVersion: status.GetContractVersion(),
		Requires:        requirementsFromProto(status.GetRequires()),
		Enabled:         status.GetEnabled(),
		State:           featureStateFromProto(status.GetState()),
		Reason:          status.GetReason(),
		Service:         status.GetService(),
	}
}

func featureStateFromProto(state contracts.FeatureState) domain.FeatureState {
	if state == contracts.FeatureState_FEATURE_STATE_ACTIVE {
		return domain.FeatureStateActive
	}
	return domain.FeatureStateInactive
}
