package admin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type featureSourceStub struct {
	statuses map[string]domain.FeatureStatus
	err      error
}

func activeFeatureSource() *featureSourceStub {
	return &featureSourceStub{statuses: map[string]domain.FeatureStatus{
		domain.FeatureAdminPanel:      {ID: domain.FeatureAdminPanel, State: domain.FeatureStateActive, Enabled: true},
		domain.FeatureAdminExtensions: {ID: domain.FeatureAdminExtensions, State: domain.FeatureStateActive, Enabled: true},
	}}
}

func (f *featureSourceStub) FeatureStatus(_ context.Context, id string) (domain.FeatureStatus, bool, error) {
	if f.err != nil {
		return domain.FeatureStatus{}, false, f.err
	}
	status, ok := f.statuses[id]
	return status, ok, nil
}

type stubBackend struct {
	list          func(context.Context, string) ([]FileEntry, error)
	stat          func(context.Context, string) (FileStat, error)
	read          func(context.Context, string, int64) ([]byte, FileStat, error)
	writeAtomic   func(context.Context, string, []byte, WritePrecondition) (FileStat, error)
	createFile    func(context.Context, string, []byte) (FileStat, error)
	mkdir         func(context.Context, string) error
	rename        func(context.Context, string, string) error
	delete        func(context.Context, string, bool) error
	openRead      func(context.Context, string) (ReadFile, error)
	upload        func(context.Context, string, io.Reader, bool) (FileStat, error)
	symlink       func(context.Context, string, string) (string, error)
	removeSymlink func(context.Context, string) error
	cleanupTemps  func(context.Context) error
}

func (b *stubBackend) List(ctx context.Context, p string) ([]FileEntry, error) {
	if b.list != nil {
		return b.list(ctx, p)
	}
	return nil, errors.New("unexpected List")
}
func (b *stubBackend) Stat(ctx context.Context, p string) (FileStat, error) {
	if b.stat != nil {
		return b.stat(ctx, p)
	}
	return FileStat{}, errors.New("unexpected Stat")
}
func (b *stubBackend) Read(ctx context.Context, p string, max int64) ([]byte, FileStat, error) {
	if b.read != nil {
		return b.read(ctx, p, max)
	}
	return nil, FileStat{}, errors.New("unexpected Read")
}
func (b *stubBackend) WriteAtomic(ctx context.Context, p string, content []byte, expected WritePrecondition) (FileStat, error) {
	if b.writeAtomic != nil {
		return b.writeAtomic(ctx, p, content, expected)
	}
	return FileStat{}, errors.New("unexpected WriteAtomic")
}
func (b *stubBackend) CreateFile(ctx context.Context, p string, content []byte) (FileStat, error) {
	if b.createFile != nil {
		return b.createFile(ctx, p, content)
	}
	return FileStat{}, errors.New("unexpected CreateFile")
}
func (b *stubBackend) Mkdir(ctx context.Context, p string) error {
	if b.mkdir != nil {
		return b.mkdir(ctx, p)
	}
	return errors.New("unexpected Mkdir")
}
func (b *stubBackend) Rename(ctx context.Context, from, to string) error {
	if b.rename != nil {
		return b.rename(ctx, from, to)
	}
	return errors.New("unexpected Rename")
}
func (b *stubBackend) Delete(ctx context.Context, p string, recursive bool) error {
	if b.delete != nil {
		return b.delete(ctx, p, recursive)
	}
	return errors.New("unexpected Delete")
}
func (b *stubBackend) OpenRead(ctx context.Context, p string) (ReadFile, error) {
	if b.openRead != nil {
		return b.openRead(ctx, p)
	}
	return nil, errors.New("unexpected OpenRead")
}
func (b *stubBackend) Upload(ctx context.Context, p string, r io.Reader, overwrite bool) (FileStat, error) {
	if b.upload != nil {
		return b.upload(ctx, p, r, overwrite)
	}
	return FileStat{}, errors.New("unexpected Upload")
}
func (b *stubBackend) Symlink(ctx context.Context, alias, target string) (string, error) {
	if b.symlink != nil {
		return b.symlink(ctx, alias, target)
	}
	return "", errors.New("unexpected Symlink")
}
func (b *stubBackend) RemoveSymlink(ctx context.Context, p string) error {
	if b.removeSymlink != nil {
		return b.removeSymlink(ctx, p)
	}
	return errors.New("unexpected RemoveSymlink")
}
func (b *stubBackend) CleanupTemps(ctx context.Context) error {
	if b.cleanupTemps != nil {
		return b.cleanupTemps(ctx)
	}
	return nil
}

type stubReadFile struct {
	reader  io.Reader
	stat    FileStat
	closeFn func() error
	closed  bool
}

func (f *stubReadFile) Read(p []byte) (int, error) { return f.reader.Read(p) }
func (f *stubReadFile) Close() error {
	f.closed = true
	if f.closeFn != nil {
		return f.closeFn()
	}
	return nil
}
func (f *stubReadFile) Stat() FileStat { return f.stat }

func writeStaticFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>admin</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newTestServer(t *testing.T, backend FileBackend, features FeatureSource, configure func(*Options)) *Server {
	t.Helper()
	options := Options{
		Backend:        backend,
		Features:       features,
		PublicURL:      "https://admin.example",
		PreviewBaseURL: "https://preview.example",
		GatewayURL:     "http://127.0.0.1:1",
		AdminToken:     "gateway-secret-token",
		StaticDir:      writeStaticFixture(t),
		MaxEditBytes:   64,
		Logger:         testLogger(),
	}
	if configure != nil {
		configure(&options)
	}
	return New(options)
}

func doRequest(t *testing.T, handler http.Handler, method, target string, body io.Reader, headers map[string]string) *http.Response {
	t.Helper()
	request := httptest.NewRequest(method, target, body)
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Result()
}

func responseBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(data)
}

func decodeJSONMap(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&value); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	return value
}
