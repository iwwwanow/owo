package gateway

import (
	"context"
	"image/color"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/disintegration/imaging"
	core "github.com/iwwwanow/owo/internal/apps/core"
	"github.com/iwwwanow/owo/internal/apps/core/content"
	extmgr "github.com/iwwwanow/owo/internal/apps/core/extensions"
	"github.com/iwwwanow/owo/internal/apps/core/imagecache"
	coremodules "github.com/iwwwanow/owo/internal/apps/core/modules"
	"github.com/iwwwanow/owo/internal/apps/core/registry"
	"github.com/iwwwanow/owo/internal/apps/renderer"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/layout"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func writeTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func makeTestPNG(t *testing.T, path string, width, height int) {
	t.Helper()
	img := imaging.New(width, height, color.RGBA{R: 255, A: 255})
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := imaging.Save(img, path); err != nil {
		t.Fatalf("save png %s: %v", path, err)
	}
}

func repoTemplatesDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", "web", "templates"))
	if err != nil {
		t.Fatalf("abs templates path: %v", err)
	}
	return dir
}

func featuresFor(service string, disabled map[string]bool) []domain.Feature {
	features := domain.Catalog(service)
	for i := range features {
		if disabled[features[i].ID] {
			features[i].Enabled = false
		}
	}
	return features
}

type stackOptions struct {
	disabled       map[string]bool
	backupMaxBytes int64
	backupMaxFiles int64
	publicURL      string
	adminToken     string
	templatesDir   string
	skipPopulate   bool
}

type testStack struct {
	server   *Server
	uploads  string
	static   string
	cache    string
	layouts  layout.Paths
	registry *registry.Registry
	client   *serviceclient.Client
	conn     *grpc.ClientConn
	adminTok string
	modules  *coremodules.Runtime
}

const testAdminToken = "test-admin-token"

func newTestStack(t *testing.T, opts stackOptions) *testStack {
	t.Helper()
	root := t.TempDir()
	uploads := filepath.Join(root, "uploads")
	static := filepath.Join(root, "static")
	cacheDir := filepath.Join(root, "cache")
	for _, dir := range []string{uploads, static, cacheDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	layoutPaths := layout.Paths{
		Root: root, Uploads: uploads, Data: filepath.Join(root, "data"),
		Keys: filepath.Join(root, "keys"), Extensions: filepath.Join(root, "extensions"),
		Logs: filepath.Join(root, "logs"), Cache: cacheDir, Private: filepath.Join(root, "private"),
	}
	if err := layoutPaths.Ensure(); err != nil {
		t.Fatalf("layout Ensure: %v", err)
	}

	templatesDir := opts.templatesDir
	if templatesDir == "" {
		templatesDir = repoTemplatesDir(t)
	}
	adminToken := opts.adminToken
	if adminToken == "" {
		adminToken = testAdminToken
	}
	backupMaxBytes := opts.backupMaxBytes
	if backupMaxBytes == 0 {
		backupMaxBytes = 1 << 30
	}
	backupMaxFiles := opts.backupMaxFiles
	if backupMaxFiles == 0 {
		backupMaxFiles = 10000
	}

	reg := registry.New(registry.Options{LeaseTTL: time.Minute, DisabledFeatures: opts.disabled})
	if _, _, err := reg.Register(registry.RegisterRequest{
		Service:    domain.ServiceRenderer,
		InstanceID: "renderer-1",
		Features:   featuresFor(domain.ServiceRenderer, opts.disabled),
	}); err != nil {
		t.Fatalf("register renderer: %v", err)
	}
	if _, _, err := reg.Register(registry.RegisterRequest{
		Service:    domain.ServiceGateway,
		InstanceID: "gateway-1",
		Features:   featuresFor(domain.ServiceGateway, opts.disabled),
	}); err != nil {
		t.Fatalf("register gateway: %v", err)
	}

	htmlRenderer, err := renderer.New(templatesDir)
	if err != nil {
		t.Fatalf("renderer.New: %v", err)
	}
	logger := discardLogger()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	extManager := extmgr.New(extmgr.Options{Paths: layoutPaths, Logger: logger})
	moduleRuntime := coremodules.New(coremodules.Options{Paths: layoutPaths, Logger: logger})
	t.Cleanup(func() { _ = moduleRuntime.Close() })
	grpcServer := grpc.NewServer()
	contracts.RegisterServiceRegistryServer(grpcServer, registry.NewGRPCServer(reg))
	contracts.RegisterCoreServer(grpcServer, core.NewGRPCServer(core.Options{
		Store:          content.NewStore(uploads),
		Cache:          imagecache.New(uploads, cacheDir),
		Registry:       reg,
		BackupMaxBytes: backupMaxBytes,
		BackupMaxFiles: backupMaxFiles,
		Logger:         logger,
	}))
	contracts.RegisterExtensionManagerServer(grpcServer, extmgr.NewGRPCServer(extmgr.GRPCServerOptions{Manager: extManager, Registry: reg}))
	contracts.RegisterServerModulesServer(grpcServer, core.NewModulesServer(moduleRuntime, reg))
	contracts.RegisterRendererServer(grpcServer, renderer.NewGRPCServer(htmlRenderer, featureSourceFunc(func(id string) (domain.FeatureStatus, bool, error) {
		st, ok := reg.Status(id)
		return st, ok, nil
	})))
	go func() { _ = grpcServer.Serve(listener) }()
	t.Cleanup(func() {
		grpcServer.Stop()
		_ = listener.Close()
	})

	conn, err := serviceclient.Dial("passthrough:///" + listener.Addr().String())
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	client := serviceclient.New(conn)
	t.Cleanup(func() { _ = conn.Close() })

	gatewayServer := New(Options{
		Features:   client,
		Core:       client,
		Renderer:   client,
		Extensions: client,
		Modules:    client,
		StaticDir:  static,
		PublicURL:  opts.publicURL,
		AdminToken: adminToken,
		Logger:     logger,
	})
	stack := &testStack{
		server:   gatewayServer,
		uploads:  uploads,
		static:   static,
		cache:    cacheDir,
		layouts:  layoutPaths,
		registry: reg,
		client:   client,
		conn:     conn,
		adminTok: adminToken,
		modules:  moduleRuntime,
	}
	if !opts.skipPopulate {
		populateStack(t, stack)
	}
	return stack
}

func populateStack(t *testing.T, s *testStack) {
	t.Helper()
	writeTestFile(t, filepath.Join(s.uploads, "plain.txt"), "plain")
	writeTestFile(t, filepath.Join(s.uploads, "файл.txt"), "cyrillic")
	writeTestFile(t, filepath.Join(s.uploads, "page", domain.MetaDirName, domain.StaticMdName), "# Page\n")
	writeTestFile(t, filepath.Join(s.uploads, "page", domain.MetaDirName, domain.StaticCssName), "body{}")
	writeTestFile(t, filepath.Join(s.uploads, "page", domain.MetaDirName, domain.StaticJsName), "console.log(1)")
	writeTestFile(t, filepath.Join(s.uploads, "page", "child.txt"), "child")
	makeTestPNG(t, filepath.Join(s.uploads, "photo.png"), 20, 20)
	writeTestFile(t, filepath.Join(s.uploads, "bad.jpg"), "not an image")
	writeTestFile(t, filepath.Join(s.uploads, "bad.jpeg"), "not an image")
	writeTestFile(t, filepath.Join(s.uploads, "bad.webp"), "not an image")
	writeTestFile(t, filepath.Join(s.uploads, "anim.gif"), "not an image")
	writeTestFile(t, filepath.Join(s.uploads, "clip.mp4"), "video")
	writeTestFile(t, filepath.Join(s.uploads, "clip.webm"), "video")
	writeTestFile(t, filepath.Join(s.uploads, "movie.mov"), "video")

	writeTestFile(t, filepath.Join(s.uploads, "target.txt"), "target text")
	writeTestFile(t, filepath.Join(s.uploads, "target-dir", "child.txt"), "target child")
	writeTestFile(t, filepath.Join(s.uploads, "target-dir", domain.MetaDirName, domain.StaticMdName), "# Target\n")
	writeTestFile(t, filepath.Join(s.uploads, "target-dir", domain.MetaDirName, domain.StaticCssName), ".target{}")
	makeTestPNG(t, filepath.Join(s.uploads, "target-dir", domain.MetaDirName, "cover.png"), 20, 20)
	if err := os.Symlink("target.txt", filepath.Join(s.uploads, "alias.txt")); err != nil {
		t.Fatalf("symlink alias.txt: %v", err)
	}
	if err := os.Symlink("target-dir", filepath.Join(s.uploads, "alias-dir")); err != nil {
		t.Fatalf("symlink alias-dir: %v", err)
	}

	writeTestFile(t, filepath.Join(s.static, "style.css"), "css")
	writeTestFile(t, filepath.Join(s.static, "app.js"), "js")
	writeTestFile(t, filepath.Join(s.static, "img.png"), "png")
	writeTestFile(t, filepath.Join(s.static, "img.jpg"), "jpg")
	writeTestFile(t, filepath.Join(s.static, "img.jpeg"), "jpeg")
	writeTestFile(t, filepath.Join(s.static, "icon.svg"), "<svg></svg>")
	writeTestFile(t, filepath.Join(s.static, "video.mp4"), "mp4")
	writeTestFile(t, filepath.Join(s.static, "clip.webm"), "webm")
	writeTestFile(t, filepath.Join(s.static, "movie.mov"), "mov")
	writeTestFile(t, filepath.Join(s.static, "data.bin"), "bin")
}

type featureSourceFunc func(featureID string) (domain.FeatureStatus, bool, error)

func (f featureSourceFunc) FeatureStatus(_ context.Context, featureID string) (domain.FeatureStatus, bool, error) {
	return f(featureID)
}

type fakeCore struct {
	getPageData        func(ctx context.Context, path, host string) (domain.PageData, error)
	openUpload         func(ctx context.Context, req serviceclient.OpenUploadRequest) (*serviceclient.UploadReader, error)
	backup             func(ctx context.Context) (*serviceclient.BackupReader, error)
	backupGroup        func(ctx context.Context, group string) (*serviceclient.BackupReader, error)
	backupIndex        func(ctx context.Context) ([]serviceclient.BackupGroupInfo, error)
	clearCache         func(ctx context.Context) error
	listSitemapEntries func(ctx context.Context) ([]domain.SitemapEntry, error)
}

func (f *fakeCore) GetPageData(ctx context.Context, path, host string) (domain.PageData, error) {
	if f.getPageData != nil {
		return f.getPageData(ctx, path, host)
	}
	return domain.PageData{}, status.Error(codes.NotFound, "not found")
}

func (f *fakeCore) OpenUpload(ctx context.Context, req serviceclient.OpenUploadRequest) (*serviceclient.UploadReader, error) {
	if f.openUpload != nil {
		return f.openUpload(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "open upload not implemented")
}

func (f *fakeCore) BackupGroup(ctx context.Context, group string) (*serviceclient.BackupReader, error) {
	if f.backupGroup != nil {
		return f.backupGroup(ctx, group)
	}
	if f.backup != nil {
		return f.backup(ctx)
	}
	return nil, status.Error(codes.Unimplemented, "backup not implemented")
}

func (f *fakeCore) GetBackupIndex(ctx context.Context) ([]serviceclient.BackupGroupInfo, error) {
	if f.backupIndex != nil {
		return f.backupIndex(ctx)
	}
	return nil, status.Error(codes.Unimplemented, "backup index not implemented")
}

func (f *fakeCore) ClearCache(ctx context.Context) error {
	if f.clearCache != nil {
		return f.clearCache(ctx)
	}
	return status.Error(codes.Unimplemented, "cache clear not implemented")
}

func (f *fakeCore) ListSitemapEntries(ctx context.Context) ([]domain.SitemapEntry, error) {
	if f.listSitemapEntries != nil {
		return f.listSitemapEntries(ctx)
	}
	return nil, status.Error(codes.Unimplemented, "sitemap not implemented")
}

type fakeRenderer struct {
	renderResourcePage func(ctx context.Context, page domain.PageData, host, baseURL string) (string, error)
	renderErrorPage    func(ctx context.Context, code int, statusText, message, path, host, baseURL string) (string, error)
	renderSitemap      func(ctx context.Context, entries []domain.SitemapEntry, baseURL string) (string, error)
	renderRobots       func(ctx context.Context, baseURL string) (string, error)
}

func (f *fakeRenderer) RenderResourcePage(ctx context.Context, page domain.PageData, host, baseURL string) (string, error) {
	if f.renderResourcePage != nil {
		return f.renderResourcePage(ctx, page, host, baseURL)
	}
	return "<html>page</html>", nil
}

func (f *fakeRenderer) RenderErrorPage(ctx context.Context, code int, statusText, message, path, host, baseURL string) (string, error) {
	if f.renderErrorPage != nil {
		return f.renderErrorPage(ctx, code, statusText, message, path, host, baseURL)
	}
	return "<html>" + statusText + "</html>", nil
}

func (f *fakeRenderer) RenderSitemap(ctx context.Context, entries []domain.SitemapEntry, baseURL string) (string, error) {
	if f.renderSitemap != nil {
		return f.renderSitemap(ctx, entries, baseURL)
	}
	return "<urlset></urlset>", nil
}

func (f *fakeRenderer) RenderRobots(ctx context.Context, baseURL string) (string, error) {
	if f.renderRobots != nil {
		return f.renderRobots(ctx, baseURL)
	}
	return "User-agent: *\n", nil
}

func newFakeGateway(features FeatureSource, coreClient CoreClient, rendererClient RendererClient) *Server {
	if features == nil {
		features = featureSourceFunc(func(id string) (domain.FeatureStatus, bool, error) {
			return domain.FeatureStatus{ID: id, State: domain.FeatureStateActive}, true, nil
		})
	}
	if coreClient == nil {
		coreClient = &fakeCore{}
	}
	if rendererClient == nil {
		rendererClient = &fakeRenderer{}
	}
	return New(Options{
		Features:   features,
		Core:       coreClient,
		Renderer:   rendererClient,
		StaticDir:  t0StaticDir,
		AdminToken: testAdminToken,
		Logger:     discardLogger(),
	})
}

var t0StaticDir = filepath.Join(os.TempDir(), "owo-gateway-test-static")

type fakeGRPCCore struct {
	contracts.UnimplementedCoreServer
	openUpload  func(req *contracts.OpenUploadRequest, stream grpc.ServerStreamingServer[contracts.OpenUploadResponse]) error
	backup      func(stream grpc.ServerStreamingServer[contracts.BackupResponse]) error
	backupIndex func(req *contracts.GetBackupIndexRequest) (*contracts.GetBackupIndexResponse, error)
}

func (f *fakeGRPCCore) OpenUpload(req *contracts.OpenUploadRequest, stream grpc.ServerStreamingServer[contracts.OpenUploadResponse]) error {
	if f.openUpload != nil {
		return f.openUpload(req, stream)
	}
	return status.Error(codes.Unimplemented, "open upload not implemented")
}

func (f *fakeGRPCCore) Backup(_ *contracts.BackupRequest, stream grpc.ServerStreamingServer[contracts.BackupResponse]) error {
	if f.backup != nil {
		return f.backup(stream)
	}
	return status.Error(codes.Unimplemented, "backup not implemented")
}

func (f *fakeGRPCCore) GetBackupIndex(_ context.Context, req *contracts.GetBackupIndexRequest) (*contracts.GetBackupIndexResponse, error) {
	if f.backupIndex != nil {
		return f.backupIndex(req)
	}
	return &contracts.GetBackupIndexResponse{}, nil
}

func startFakeCoreGRPC(t *testing.T, fake *fakeGRPCCore) *serviceclient.Client {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	grpcServer := grpc.NewServer()
	contracts.RegisterCoreServer(grpcServer, fake)
	go func() { _ = grpcServer.Serve(listener) }()
	t.Cleanup(func() {
		grpcServer.Stop()
		_ = listener.Close()
	})
	conn, err := serviceclient.Dial("passthrough:///" + listener.Addr().String())
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return serviceclient.New(conn)
}

func containsAny(body string, wants ...string) (string, bool) {
	for _, want := range wants {
		if strings.Contains(body, want) {
			return want, true
		}
	}
	return "", false
}
