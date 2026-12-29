// Package serviceclient contains the shared gRPC clients and service
// registration loop used by gateway, renderer and worker.
package serviceclient

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Dial creates a lazy gRPC client connection to addr without TLS.
func Dial(addr string) (*grpc.ClientConn, error) {
	return grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
}

// Client groups the registry, core and renderer gRPC clients.
type Client struct {
	conn       *grpc.ClientConn
	Registry   contracts.ServiceRegistryClient
	Core       contracts.CoreClient
	Renderer   contracts.RendererClient
	Extensions contracts.ExtensionManagerClient
	Modules    contracts.ServerModulesClient
}

// New wraps an existing connection.
func New(conn *grpc.ClientConn) *Client {
	return &Client{
		conn:       conn,
		Registry:   contracts.NewServiceRegistryClient(conn),
		Core:       contracts.NewCoreClient(conn),
		Renderer:   contracts.NewRendererClient(conn),
		Extensions: contracts.NewExtensionManagerClient(conn),
		Modules:    contracts.NewServerModulesClient(conn),
	}
}

// Close closes the underlying connection.
func (c *Client) Close() error {
	return c.conn.Close()
}

// ListFeatures returns the core registry statuses.
func (c *Client) ListFeatures(ctx context.Context) ([]domain.FeatureStatus, error) {
	resp, err := c.Registry.ListFeatures(ctx, &contracts.ListFeaturesRequest{})
	if err != nil {
		return nil, err
	}
	return FeatureStatusesFromProto(resp.GetFeatures()), nil
}

// FeatureStatus returns the status of one feature and whether it is present.
func (c *Client) FeatureStatus(ctx context.Context, featureID string) (domain.FeatureStatus, bool, error) {
	statuses, err := c.ListFeatures(ctx)
	if err != nil {
		return domain.FeatureStatus{}, false, err
	}
	for _, status := range statuses {
		if status.ID == featureID {
			return status, true, nil
		}
	}
	return domain.FeatureStatus{}, false, nil
}

// GetPageData fetches page data from core.
func (c *Client) GetPageData(ctx context.Context, path, host string) (domain.PageData, error) {
	resp, err := c.Core.GetPageData(ctx, &contracts.GetPageDataRequest{Path: path, Host: host})
	if err != nil {
		return domain.PageData{}, err
	}
	return PageDataFromProto(resp.GetPage()), nil
}

// OpenUploadRequest describes a ranged/resized upload stream request.
type OpenUploadRequest struct {
	Path   string
	Offset uint64
	Length uint64
	Resize bool
	Width  int32
	Height int32
}

// UploadMetadata is the metadata sent first on an OpenUpload stream.
type UploadMetadata struct {
	Size        uint64
	ModTime     time.Time
	ContentType string
	Filename    string
	Resized     bool
}

// UploadReader streams requested upload bytes.
type UploadReader struct {
	stream   grpc.ServerStreamingClient[contracts.OpenUploadResponse]
	cancel   context.CancelFunc
	metadata UploadMetadata
	buf      []byte
	done     bool
}

// OpenUpload opens an upload stream and reads its metadata message.
func (c *Client) OpenUpload(ctx context.Context, req OpenUploadRequest) (*UploadReader, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	stream, err := c.Core.OpenUpload(streamCtx, &contracts.OpenUploadRequest{
		Path:   req.Path,
		Offset: req.Offset,
		Length: req.Length,
		Resize: req.Resize,
		Width:  req.Width,
		Height: req.Height,
	})
	if err != nil {
		cancel()
		return nil, err
	}
	first, err := stream.Recv()
	if err != nil {
		cancel()
		return nil, err
	}
	kind, ok := first.Kind.(*contracts.OpenUploadResponse_Metadata)
	if !ok {
		cancel()
		return nil, errors.New("serviceclient: expected upload metadata")
	}
	meta := kind.Metadata
	modTime := time.Time{}
	if meta.GetModTime() != nil {
		modTime = meta.GetModTime().AsTime()
	}
	return &UploadReader{
		stream: stream,
		cancel: cancel,
		metadata: UploadMetadata{
			Size:        meta.GetSize(),
			ModTime:     modTime,
			ContentType: meta.GetContentType(),
			Filename:    meta.GetFilename(),
			Resized:     meta.GetResized(),
		},
	}, nil
}

// Metadata returns the stream metadata received at open time.
func (r *UploadReader) Metadata() UploadMetadata {
	return r.metadata
}

// Read reads the next chunk of upload bytes.
func (r *UploadReader) Read(p []byte) (int, error) {
	for len(r.buf) == 0 {
		if r.done {
			return 0, io.EOF
		}
		msg, err := r.stream.Recv()
		if errors.Is(err, io.EOF) {
			r.done = true
			return 0, io.EOF
		}
		if err != nil {
			return 0, err
		}
		kind, ok := msg.Kind.(*contracts.OpenUploadResponse_Data)
		if !ok {
			return 0, errors.New("serviceclient: unexpected upload stream message")
		}
		r.buf = kind.Data
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}

// Close cancels the upload stream.
func (r *UploadReader) Close() error {
	r.cancel()
	return nil
}

// BackupMetadata is the metadata sent first on a Backup stream.
type BackupMetadata struct {
	Filename string
	Group    string
}

// BackupGroupInfo describes one downloadable backup group.
type BackupGroupInfo struct {
	Name         string
	Description  string
	Available    bool
	FileCount    uint64
	SizeBytes    uint64
	LastModified time.Time
}

// BackupReader streams a backup archive.
type BackupReader struct {
	stream   grpc.ServerStreamingClient[contracts.BackupResponse]
	cancel   context.CancelFunc
	metadata BackupMetadata
	buf      []byte
	done     bool
}

// Backup opens a backup stream for the default uploads group.
func (c *Client) Backup(ctx context.Context) (*BackupReader, error) {
	return c.backup(ctx, "")
}

// BackupGroup opens a backup stream for one group or "all".
func (c *Client) BackupGroup(ctx context.Context, group string) (*BackupReader, error) {
	return c.backup(ctx, group)
}

func (c *Client) backup(ctx context.Context, group string) (*BackupReader, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	stream, err := c.Core.Backup(streamCtx, &contracts.BackupRequest{Group: group})
	if err != nil {
		cancel()
		return nil, err
	}
	first, err := stream.Recv()
	if err != nil {
		cancel()
		return nil, err
	}
	kind, ok := first.Kind.(*contracts.BackupResponse_Metadata)
	if !ok {
		cancel()
		return nil, errors.New("serviceclient: expected backup metadata")
	}
	return &BackupReader{
		stream:   stream,
		cancel:   cancel,
		metadata: BackupMetadata{Filename: kind.Metadata.GetFilename(), Group: kind.Metadata.GetGroup()},
	}, nil
}

// GetBackupIndex returns metadata for all backup groups.
func (c *Client) GetBackupIndex(ctx context.Context) ([]BackupGroupInfo, error) {
	resp, err := c.Core.GetBackupIndex(ctx, &contracts.GetBackupIndexRequest{})
	if err != nil {
		return nil, err
	}
	groups := make([]BackupGroupInfo, 0, len(resp.GetGroups()))
	for _, g := range resp.GetGroups() {
		info := BackupGroupInfo{
			Name:        g.GetName(),
			Description: g.GetDescription(),
			Available:   g.GetAvailable(),
			FileCount:   g.GetFileCount(),
			SizeBytes:   g.GetSizeBytes(),
		}
		if g.GetLastModified() != nil {
			info.LastModified = g.GetLastModified().AsTime()
		}
		groups = append(groups, info)
	}
	return groups, nil
}

// Metadata returns the backup stream metadata.
func (r *BackupReader) Metadata() BackupMetadata {
	return r.metadata
}

// Read reads the next chunk of backup bytes.
func (r *BackupReader) Read(p []byte) (int, error) {
	for len(r.buf) == 0 {
		if r.done {
			return 0, io.EOF
		}
		msg, err := r.stream.Recv()
		if errors.Is(err, io.EOF) {
			r.done = true
			return 0, io.EOF
		}
		if err != nil {
			return 0, err
		}
		kind, ok := msg.Kind.(*contracts.BackupResponse_Data)
		if !ok {
			return 0, errors.New("serviceclient: unexpected backup stream message")
		}
		r.buf = kind.Data
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}

// Close cancels the backup stream.
func (r *BackupReader) Close() error {
	r.cancel()
	return nil
}

// ClearCache clears the core image cache.
func (c *Client) ClearCache(ctx context.Context) error {
	_, err := c.Core.ClearCache(ctx, &contracts.ClearCacheRequest{})
	return err
}

// ListSitemapEntries returns visible uploads entries from core.
func (c *Client) ListSitemapEntries(ctx context.Context) ([]domain.SitemapEntry, error) {
	resp, err := c.Core.ListSitemapEntries(ctx, &contracts.ListSitemapEntriesRequest{})
	if err != nil {
		return nil, err
	}
	entries := make([]domain.SitemapEntry, len(resp.GetEntries()))
	for i, entry := range resp.GetEntries() {
		item := domain.SitemapEntry{Path: entry.GetPath()}
		if entry.GetLastMod() != nil {
			item.LastMod = entry.GetLastMod().AsTime()
		}
		entries[i] = item
	}
	return entries, nil
}

// RenderResourcePage renders page HTML through the renderer service.
func (c *Client) RenderResourcePage(ctx context.Context, page domain.PageData, host, baseURL string) (string, error) {
	resp, err := c.Renderer.RenderResourcePage(ctx, &contracts.RenderResourcePageRequest{
		Page:    PageDataToProto(page),
		Host:    host,
		BaseUrl: baseURL,
	})
	if err != nil {
		return "", err
	}
	return resp.GetHtml(), nil
}

// RenderErrorPage renders an error page through the renderer service.
func (c *Client) RenderErrorPage(ctx context.Context, statusCode int, statusText, message, path, host, baseURL string) (string, error) {
	resp, err := c.Renderer.RenderErrorPage(ctx, &contracts.RenderErrorPageRequest{
		StatusCode: int32(statusCode),
		StatusText: statusText,
		Message:    message,
		Path:       path,
		Host:       host,
		BaseUrl:    baseURL,
	})
	if err != nil {
		return "", err
	}
	return resp.GetHtml(), nil
}

// RenderSitemap renders sitemap XML through the renderer service.
func (c *Client) RenderSitemap(ctx context.Context, entries []domain.SitemapEntry, baseURL string) (string, error) {
	protoEntries := make([]*contracts.SitemapEntry, len(entries))
	for i, entry := range entries {
		item := &contracts.SitemapEntry{Path: entry.Path}
		if !entry.LastMod.IsZero() {
			item.LastMod = timestamppb.New(entry.LastMod)
		}
		protoEntries[i] = item
	}
	resp, err := c.Renderer.RenderSitemap(ctx, &contracts.RenderSitemapRequest{
		Entries: protoEntries,
		BaseUrl: baseURL,
	})
	if err != nil {
		return "", err
	}
	return resp.GetBody(), nil
}

// RenderRobots renders robots.txt through the renderer service.
func (c *Client) RenderRobots(ctx context.Context, baseURL string) (string, error) {
	resp, err := c.Renderer.RenderRobots(ctx, &contracts.RenderRobotsRequest{BaseUrl: baseURL})
	if err != nil {
		return "", err
	}
	return resp.GetBody(), nil
}
