// Package core implements the platform core gRPC services.
package core

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/iwwwanow/owo/internal/apps/core/content"
	"github.com/iwwwanow/owo/internal/apps/core/imagecache"
	"github.com/iwwwanow/owo/internal/apps/core/site"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// FeatureRegistry is the local core feature registry port.
type FeatureRegistry interface {
	Status(featureID string) (domain.FeatureStatus, bool)
}

// Options configures the core gRPC server.
type Options struct {
	Store          *content.Store
	Cache          *imagecache.Cache
	Registry       FeatureRegistry
	BackupMaxBytes int64
	BackupMaxFiles int64
	Logger         *slog.Logger
}

// Server implements the owo.v1.Core gRPC service.
type Server struct {
	contracts.UnimplementedCoreServer
	store          *content.Store
	site           *site.Service
	cache          *imagecache.Cache
	registry       FeatureRegistry
	backupMaxBytes int64
	backupMaxFiles int64
	backupActive   atomic.Bool
	logger         *slog.Logger
}

// NewGRPCServer creates the core gRPC service.
func NewGRPCServer(opts Options) *Server {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Store != nil {
		opts.Store.SetLogger(opts.Logger)
	}
	return &Server{
		store:          opts.Store,
		site:           site.NewService(opts.Store),
		cache:          opts.Cache,
		registry:       opts.Registry,
		backupMaxBytes: opts.BackupMaxBytes,
		backupMaxFiles: opts.BackupMaxFiles,
		logger:         opts.Logger,
	}
}

func (s *Server) requireFeature(featureID string) error {
	feature, ok := s.registry.Status(featureID)
	if ok && feature.State == domain.FeatureStateActive {
		return nil
	}
	reason := "feature inactive"
	if ok && feature.Reason != "" {
		reason = feature.Reason
	}
	st := status.New(codes.FailedPrecondition, fmt.Sprintf("feature %s unavailable: %s", featureID, reason))
	st, _ = st.WithDetails(&contracts.FeatureUnavailable{
		FeatureId: featureID,
		Reason:    reason,
	})
	return st.Err()
}

func (s *Server) GetPageData(_ context.Context, req *contracts.GetPageDataRequest) (*contracts.GetPageDataResponse, error) {
	if err := s.requireFeature(domain.FeatureCorePages); err != nil {
		return nil, err
	}
	resolved := content.ResolveTransliteratedPath(s.store.Root(), req.GetPath())
	if req.GetPath() != "" && resolved == "" {
		return nil, status.Error(codes.NotFound, "not found")
	}
	cfg, err := s.store.Config()
	if err != nil {
		s.logger.Warn("invalid uploads config, using defaults", "error", err)
	}
	page := s.site.ResourcePage(resolved, req.GetHost(), domain.PageConfig{
		HideItems:           cfg.HideItems,
		HeaderExtendContent: cfg.Header.ExtendContent,
		FooterExtendContent: cfg.Footer.ExtendContent,
	})
	if page.Resource.Type == "" {
		return nil, status.Error(codes.NotFound, "not found")
	}
	return &contracts.GetPageDataResponse{Page: pageDataToProto(page)}, nil
}

func (s *Server) ClearCache(_ context.Context, _ *contracts.ClearCacheRequest) (*contracts.ClearCacheResponse, error) {
	if err := s.requireFeature(domain.FeatureCoreCache); err != nil {
		return nil, err
	}
	if err := s.cache.Clear(); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &contracts.ClearCacheResponse{}, nil
}

var sitemapMaxURLs = 50000

func (s *Server) ListSitemapEntries(_ context.Context, _ *contracts.ListSitemapEntriesRequest) (*contracts.ListSitemapEntriesResponse, error) {
	if err := s.requireFeature(domain.FeatureCoreSitemap); err != nil {
		return nil, err
	}
	entries := s.collectSitemapEntries()
	out := make([]*contracts.SitemapEntry, len(entries))
	for i, entry := range entries {
		item := &contracts.SitemapEntry{Path: entry.Path}
		if !entry.LastMod.IsZero() {
			item.LastMod = timestamppb.New(entry.LastMod)
		}
		out[i] = item
	}
	return &contracts.ListSitemapEntriesResponse{Entries: out}, nil
}

func (s *Server) collectSitemapEntries() []domain.SitemapEntry {
	entries := make([]domain.SitemapEntry, 0, 1)
	root := s.store.Root()
	rootInfo, _ := os.Stat(root)
	s.addSitemapEntry(&entries, "", rootInfo)
	s.walkSitemapDir(root, root, "", &entries)
	return entries
}

func (s *Server) addSitemapEntry(entries *[]domain.SitemapEntry, relPath string, info os.FileInfo) bool {
	if len(*entries) >= sitemapMaxURLs {
		return false
	}
	entry := domain.SitemapEntry{Path: relPath}
	if info != nil {
		entry.LastMod = info.ModTime()
	}
	*entries = append(*entries, entry)
	return true
}

func (s *Server) walkSitemapDir(root, dirFull, relPath string, entries *[]domain.SitemapEntry) {
	dirEntries, _ := os.ReadDir(dirFull)
	for _, entry := range dirEntries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if relPath == "" && domain.IsConfigFile(name) {
			continue
		}
		childRel := name
		if relPath != "" {
			childRel = relPath + "/" + name
		}
		childFull := filepath.Join(dirFull, name)
		if _, _, err := content.ResolveWithinRoot(root, childFull); err != nil {
			continue
		}
		info, err := os.Stat(childFull)
		if err == nil {
			if !s.addSitemapEntry(entries, childRel, info) {
				return
			}
			if info.IsDir() && entry.Type()&os.ModeSymlink == 0 {
				s.walkSitemapDir(root, childFull, childRel, entries)
			}
		}
	}
}

func pageDataToProto(page domain.PageData) *contracts.PageData {
	return &contracts.PageData{
		Header: &contracts.Header{
			Title:     page.Header.Title,
			Extension: extensionToProto(page.Header.Extension),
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
		Footer: extensionToProto(page.Footer),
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
		},
		Resources:        childResourcesToProto(page.Resources),
		DemotedResources: childResourcesToProto(page.DemotedResources),
		HiddenResources:  childResourcesToProto(page.HiddenResources),
		Sections:         sectionsToProto(page.Sections),
	}
}

func extensionToProto(ext domain.PageExtension) *contracts.LoadedExtension {
	return &contracts.LoadedExtension{
		Markdown: ext.Markdown,
		Html:     ext.HTML,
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
