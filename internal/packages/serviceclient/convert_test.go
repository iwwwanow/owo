package serviceclient

import (
	"reflect"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
)

func TestPageDataConversionRoundTrip(t *testing.T) {
	page := domain.PageData{
		Header: domain.Header{
			Title: "example.test",
			Extension: domain.PageExtension{
				Markdown: []byte("# Header"),
				HTML:     "<b>header</b>",
			},
		},
		Page: domain.Page{
			Title: "Title", Description: "Desc", Html: "embed.html",
			Css: "style.css", Js: "app.js", Cover: "cover.png",
		},
		Config: domain.PageConfig{
			HideItems: true, HeaderExtendContent: true, FooterExtendContent: true,
		},
		Footer: domain.PageExtension{
			Markdown: []byte("Footer md"),
			HTML:     "<i>footer</i>",
		},
		Resource: domain.PageResource{
			Type: "html", ContentPath: "path/file.txt", Content: "content",
			Markdown: []byte("# Page"), Path: "page", Name: "page",
			Kind: string(domain.KindDir), CoverPath: "page/cover.png", MarkdownLoaded: true,
		},
		Resources: []domain.ChildResource{{
			ID: "card-a", Path: "a", Title: "A", Description: "desc",
			Cover: "a.png", CoverIsVideo: true, IsDir: true, Badge: "txt",
			Expanded: true, DividerBefore: true,
		}},
		DemotedResources: []domain.ChildResource{{ID: "card-d", Path: "d", Title: "D"}},
		HiddenResources:  []domain.ChildResource{{ID: "card-h", Path: ".h", Title: ".h"}},
		Sections: []domain.Section{{
			Label: "Docs", Slug: "docs",
			Resources: []domain.ChildResource{{ID: "card-s", Path: "s", Title: "S"}},
			Demoted:   []domain.ChildResource{{ID: "card-sd", Path: "sd", Title: "SD"}},
		}},
	}

	proto := PageDataToProto(page)
	if proto.GetHeader().GetTitle() != "example.test" ||
		string(proto.GetHeader().GetExtension().GetMarkdown()) != "# Header" ||
		proto.GetHeader().GetExtension().GetHtml() != "<b>header</b>" {
		t.Errorf("proto header = %+v", proto.GetHeader())
	}
	if proto.GetPage().GetTitle() != "Title" || proto.GetPage().GetCover() != "cover.png" {
		t.Errorf("proto page = %+v", proto.GetPage())
	}
	if !proto.GetConfig().GetHideItems() || !proto.GetConfig().GetHeaderExtendContent() ||
		!proto.GetConfig().GetFooterExtendContent() {
		t.Errorf("proto config = %+v", proto.GetConfig())
	}
	if string(proto.GetFooter().GetMarkdown()) != "Footer md" || proto.GetFooter().GetHtml() != "<i>footer</i>" {
		t.Errorf("proto footer = %+v", proto.GetFooter())
	}
	res := proto.GetResource()
	if res.GetType() != "html" || res.GetContentPath() != "path/file.txt" ||
		res.GetContent() != "content" || string(res.GetMarkdown()) != "# Page" ||
		res.GetPath() != "page" || res.GetName() != "page" ||
		res.GetKind() != string(domain.KindDir) || res.GetCoverPath() != "page/cover.png" ||
		!res.GetMarkdownLoaded() {
		t.Errorf("proto resource = %+v", res)
	}
	if len(proto.GetResources()) != 1 || proto.GetResources()[0].GetCoverIsVideo() != true ||
		proto.GetResources()[0].GetDividerBefore() != true {
		t.Errorf("proto resources = %+v", proto.GetResources())
	}
	if len(proto.GetSections()) != 1 || len(proto.GetSections()[0].GetDemoted()) != 1 {
		t.Errorf("proto sections = %+v", proto.GetSections())
	}

	got := PageDataFromProto(proto)
	if !reflect.DeepEqual(got, page) {
		t.Errorf("roundtrip page = %#v\nwant %#v", got, page)
	}

	if zero := PageDataFromProto(nil); !reflect.DeepEqual(zero, domain.PageData{}) {
		t.Errorf("nil page = %#v, want zero", zero)
	}
	emptyProto := &contracts.PageData{}
	if got := PageDataFromProto(emptyProto); got.Header.Extension.Markdown != nil ||
		got.Footer.HTML != "" || len(got.Resources) != 0 || got.Resource.Type != "" {
		t.Errorf("empty proto page = %#v", got)
	}
}

func TestFeatureConversions(t *testing.T) {
	features := []domain.Feature{{
		ID: domain.FeatureRendererPages, ContractVersion: 1,
		Requires: []domain.FeatureRequirement{{ID: domain.FeatureCorePages, ContractVersion: 1}},
		Enabled:  true,
	}}
	proto := FeaturesToProto(features)
	if len(proto) != 1 || proto[0].GetRequires()[0].GetId() != domain.FeatureCorePages ||
		!proto[0].GetEnabled() {
		t.Errorf("proto features = %+v", proto)
	}

	active := []*contracts.FeatureStatus{{
		Id: domain.FeatureRendererPages, ContractVersion: 1,
		Requires: []*contracts.FeatureRequirement{{Id: domain.FeatureCorePages, ContractVersion: 1}},
		Enabled:  true, State: contracts.FeatureState_FEATURE_STATE_ACTIVE,
		Reason: "", Service: domain.ServiceRenderer,
	}}
	statuses := FeatureStatusesFromProto(active)
	if len(statuses) != 1 || statuses[0].ID != domain.FeatureRendererPages ||
		statuses[0].State != domain.FeatureStateActive ||
		len(statuses[0].Requires) != 1 || statuses[0].Service != domain.ServiceRenderer {
		t.Errorf("active statuses = %+v", statuses)
	}
	inactive := FeatureStatusFromProto(&contracts.FeatureStatus{
		Id: domain.FeatureRendererRobots, State: contracts.FeatureState_FEATURE_STATE_INACTIVE,
		Reason: domain.FeatureReasonDisabled,
	})
	if inactive.State != domain.FeatureStateInactive || inactive.Reason != domain.FeatureReasonDisabled {
		t.Errorf("inactive status = %+v", inactive)
	}
}
