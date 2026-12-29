package core

import (
	"errors"
	"io"
	"mime"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/apps/core/registry"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeOpenStream struct {
	grpc.ServerStream
	msgs    []*contracts.OpenUploadResponse
	calls   int
	failAt  int
	sendErr error
}

func (f *fakeOpenStream) Send(msg *contracts.OpenUploadResponse) error {
	f.calls++
	if f.failAt > 0 && f.calls == f.failAt {
		if f.sendErr != nil {
			return f.sendErr
		}
		return errors.New("send failed")
	}
	f.msgs = append(f.msgs, msg)
	return nil
}

func openResult(t *testing.T, stream *fakeOpenStream) (*contracts.UploadMetadata, []byte) {
	t.Helper()
	if len(stream.msgs) == 0 {
		t.Fatal("no OpenUpload messages sent")
	}
	meta := stream.msgs[0].GetMetadata()
	if meta == nil {
		t.Fatalf("first OpenUpload message is not metadata: %+v", stream.msgs[0])
	}
	var data []byte
	for _, msg := range stream.msgs[1:] {
		if msg.GetData() == nil {
			t.Fatalf("non-data message after metadata: %+v", msg)
		}
		data = append(data, msg.GetData()...)
	}
	return meta, data
}

func TestOpenUpload(t *testing.T) {
	srv, uploads, cache := setupCore(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	writeTestFile(t, outside, "secret")
	if err := os.Symlink(outside, filepath.Join(uploads, "external.txt")); err != nil {
		t.Fatal(err)
	}

	open := func(t *testing.T, req *contracts.OpenUploadRequest) (*contracts.UploadMetadata, []byte, error) {
		t.Helper()
		stream := &fakeOpenStream{}
		err := srv.OpenUpload(req, stream)
		if err != nil {
			return nil, nil, err
		}
		meta, data := openResult(t, stream)
		return meta, data, nil
	}

	t.Run("plain file", func(t *testing.T) {
		meta, data, err := open(t, &contracts.OpenUploadRequest{Path: "plain.txt"})
		if err != nil {
			t.Fatalf("OpenUpload error: %v", err)
		}
		if meta.GetSize() != 5 || meta.GetFilename() != "plain.txt" ||
			meta.GetContentType() != "text/plain; charset=utf-8" ||
			meta.GetModTime() == nil || meta.GetResized() {
			t.Errorf("metadata = %+v", meta)
		}
		if string(data) != "plain" {
			t.Errorf("data = %q", data)
		}
	})

	t.Run("transliterated and alias paths", func(t *testing.T) {
		_, data, err := open(t, &contracts.OpenUploadRequest{Path: "fail.txt"})
		if err != nil || string(data) != "cyrillic" {
			t.Fatalf("transliterated OpenUpload = %q, %v", data, err)
		}
		meta, data, err := open(t, &contracts.OpenUploadRequest{Path: "alias.txt"})
		if err != nil || string(data) != "target" || meta.GetFilename() != "target.txt" {
			t.Fatalf("alias OpenUpload = %+v %q, %v", meta, data, err)
		}
	})

	t.Run("range", func(t *testing.T) {
		_, data, err := open(t, &contracts.OpenUploadRequest{Path: "plain.txt", Offset: 1, Length: 2})
		if err != nil || string(data) != "la" {
			t.Fatalf("range = %q, %v", data, err)
		}
		for _, offset := range []uint64{5, 9} {
			stream := &fakeOpenStream{}
			if err := srv.OpenUpload(&contracts.OpenUploadRequest{Path: "plain.txt", Offset: offset}, stream); err != nil {
				t.Fatalf("offset %d error: %v", offset, err)
			}
			meta, data := openResult(t, stream)
			if meta.GetSize() != 5 || len(data) != 0 {
				t.Errorf("offset %d metadata=%+v data=%q", offset, meta, data)
			}
		}
		_, data, err = open(t, &contracts.OpenUploadRequest{Path: "plain.txt", Length: 100})
		if err != nil || string(data) != "plain" {
			t.Fatalf("oversized length = %q, %v", data, err)
		}
	})

	t.Run("resize", func(t *testing.T) {
		meta, data, err := open(t, &contracts.OpenUploadRequest{Path: "photo.png", Resize: true, Width: 10, Height: 10})
		if err != nil {
			t.Fatalf("resize error: %v", err)
		}
		if !meta.GetResized() || meta.GetContentType() != "image/png" || meta.GetFilename() != "photo.png" || len(data) == 0 {
			t.Errorf("resize metadata = %+v len(data)=%d", meta, len(data))
		}
		if _, err := os.Stat(filepath.Join(cache, "10x10", "photo.png")); err != nil {
			t.Errorf("cache file missing: %v", err)
		}

		meta, data, err = open(t, &contracts.OpenUploadRequest{Path: "photo.png", Resize: true})
		if err != nil || meta.GetResized() || meta.GetContentType() != "image/png" || len(data) == 0 {
			t.Errorf("zero-dimension resize = %+v %v", meta, err)
		}

		meta, data, err = open(t, &contracts.OpenUploadRequest{Path: "clip.mp4", Resize: true, Width: 10, Height: 10})
		if err != nil || meta.GetResized() || meta.GetContentType() != "video/mp4" || string(data) != "video" {
			t.Errorf("video resize = %+v %q %v", meta, data, err)
		}

		for _, tc := range []struct {
			path string
			ct   string
		}{
			{"bad.jpg", "image/jpeg"},
			{"bad.jpeg", "image/jpeg"},
			{"bad.webp", "image/webp"},
			{"anim.gif", ""},
		} {
			meta, data, err := open(t, &contracts.OpenUploadRequest{Path: tc.path, Resize: true, Width: 10, Height: 10})
			if err != nil {
				t.Fatalf("%s resize error: %v", tc.path, err)
			}
			wantCT := tc.ct
			if wantCT == "" {
				wantCT = mime.TypeByExtension(filepath.Ext(tc.path))
			}
			if meta.GetResized() || meta.GetContentType() != wantCT || len(data) == 0 {
				t.Errorf("%s metadata = %+v want ct %q", tc.path, meta, wantCT)
			}
		}
	})

	t.Run("static content types", func(t *testing.T) {
		for _, tc := range []struct{ path, ct string }{
			{"plain.txt", "text/plain; charset=utf-8"},
			{"page/.meta/index.css", "text/css"},
			{"clip.mp4", "video/mp4"},
			{"clip.webm", "video/webm"},
			{"movie.mov", "video/quicktime"},
		} {
			meta, _, err := open(t, &contracts.OpenUploadRequest{Path: tc.path})
			if err != nil {
				t.Fatalf("%s error: %v", tc.path, err)
			}
			if meta.GetContentType() != tc.ct {
				t.Errorf("%s content type = %q, want %q", tc.path, meta.GetContentType(), tc.ct)
			}
		}
	})

	t.Run("not found and rejected paths", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			req  *contracts.OpenUploadRequest
		}{
			{"missing", &contracts.OpenUploadRequest{Path: "missing.txt"}},
			{"traversal", &contracts.OpenUploadRequest{Path: "../outside"}},
			{"symlink", &contracts.OpenUploadRequest{Path: "external.txt"}},
			{"directory", &contracts.OpenUploadRequest{Path: ""}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				stream := &fakeOpenStream{}
				err := srv.OpenUpload(tc.req, stream)
				if status.Code(err) != codes.NotFound {
					t.Errorf("code = %v, want NotFound (%v)", status.Code(err), err)
				}
				if len(stream.msgs) != 0 {
					t.Errorf("messages sent on error = %+v", stream.msgs)
				}
			})
		}
	})

	t.Run("feature disabled", func(t *testing.T) {
		disabled := newCoreServer(t, uploads, "", func(o *Options) {
			o.Registry = registry.New(registry.Options{DisabledFeatures: map[string]bool{domain.FeatureCoreFiles: true}})
		})
		stream := &fakeOpenStream{}
		err := disabled.OpenUpload(&contracts.OpenUploadRequest{Path: "plain.txt"}, stream)
		detail := featureDetail(t, err)
		if detail.GetFeatureId() != domain.FeatureCoreFiles {
			t.Errorf("detail = %+v", detail)
		}
	})
}

type fakeFileInfo struct {
	name string
	size int64
	dir  bool
}

func (f fakeFileInfo) Name() string       { return f.name }
func (f fakeFileInfo) Size() int64        { return f.size }
func (f fakeFileInfo) Mode() os.FileMode  { return 0 }
func (f fakeFileInfo) ModTime() time.Time { return time.Unix(1, 0) }
func (f fakeFileInfo) IsDir() bool        { return f.dir }
func (f fakeFileInfo) Sys() any           { return nil }

type fakeUploadFile struct {
	info    os.FileInfo
	statErr error
	seekErr error
	read    func([]byte) (int, error)
}

func (f *fakeUploadFile) Read(p []byte) (int, error) {
	if f.read != nil {
		return f.read(p)
	}
	return 0, io.EOF
}
func (f *fakeUploadFile) Seek(int64, int) (int64, error) { return 0, f.seekErr }
func (f *fakeUploadFile) Close() error                   { return nil }
func (f *fakeUploadFile) Stat() (os.FileInfo, error)     { return f.info, f.statErr }

func TestOpenUploadFileErrors(t *testing.T) {
	srv, _, _ := setupCore(t)
	oldOpen := openUploadFile
	t.Cleanup(func() { openUploadFile = oldOpen })

	t.Run("open error", func(t *testing.T) {
		openUploadFile = func(string) (uploadFile, error) { return nil, errors.New("open failed") }
		defer func() { openUploadFile = oldOpen }()
		stream := &fakeOpenStream{}
		err := srv.OpenUpload(&contracts.OpenUploadRequest{Path: "plain.txt"}, stream)
		if status.Code(err) != codes.Internal {
			t.Fatalf("code = %v, want Internal", status.Code(err))
		}
	})

	t.Run("stat error", func(t *testing.T) {
		openUploadFile = func(string) (uploadFile, error) {
			return &fakeUploadFile{statErr: errors.New("stat failed")}, nil
		}
		defer func() { openUploadFile = oldOpen }()
		stream := &fakeOpenStream{}
		err := srv.OpenUpload(&contracts.OpenUploadRequest{Path: "plain.txt"}, stream)
		if status.Code(err) != codes.Internal {
			t.Fatalf("code = %v, want Internal", status.Code(err))
		}
	})

	t.Run("seek error", func(t *testing.T) {
		openUploadFile = func(string) (uploadFile, error) {
			return &fakeUploadFile{info: fakeFileInfo{name: "plain.txt", size: 5}, seekErr: errors.New("seek failed")}, nil
		}
		defer func() { openUploadFile = oldOpen }()
		stream := &fakeOpenStream{}
		err := srv.OpenUpload(&contracts.OpenUploadRequest{Path: "plain.txt", Offset: 1}, stream)
		if status.Code(err) != codes.Internal {
			t.Fatalf("code = %v, want Internal", status.Code(err))
		}
		if len(stream.msgs) != 1 {
			t.Errorf("metadata not sent before seek error: %+v", stream.msgs)
		}
	})

	t.Run("read error", func(t *testing.T) {
		openUploadFile = func(string) (uploadFile, error) {
			return &fakeUploadFile{
				info: fakeFileInfo{name: "plain.txt", size: 5},
				read: func([]byte) (int, error) { return 0, errors.New("read failed") },
			}, nil
		}
		defer func() { openUploadFile = oldOpen }()
		stream := &fakeOpenStream{}
		err := srv.OpenUpload(&contracts.OpenUploadRequest{Path: "plain.txt"}, stream)
		if status.Code(err) != codes.Internal {
			t.Fatalf("code = %v, want Internal", status.Code(err))
		}
	})

	t.Run("early EOF", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			read func([]byte) (int, error)
			data string
		}{
			{"zero", func([]byte) (int, error) { return 0, io.EOF }, ""},
			{"partial", func(p []byte) (int, error) { copy(p, "ab"); return 2, io.EOF }, "ab"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				openUploadFile = func(string) (uploadFile, error) {
					return &fakeUploadFile{
						info: fakeFileInfo{name: "plain.txt", size: 5},
						read: tc.read,
					}, nil
				}
				defer func() { openUploadFile = oldOpen }()
				stream := &fakeOpenStream{}
				if err := srv.OpenUpload(&contracts.OpenUploadRequest{Path: "plain.txt"}, stream); err != nil {
					t.Fatalf("OpenUpload error: %v", err)
				}
				_, data := openResult(t, stream)
				if string(data) != tc.data {
					t.Errorf("data = %q, want %q", data, tc.data)
				}
			})
		}
	})

	t.Run("metadata send error", func(t *testing.T) {
		stream := &fakeOpenStream{failAt: 1}
		if err := srv.OpenUpload(&contracts.OpenUploadRequest{Path: "plain.txt"}, stream); err == nil {
			t.Fatal("expected metadata send error")
		}
	})

	t.Run("data send error", func(t *testing.T) {
		stream := &fakeOpenStream{failAt: 2}
		if err := srv.OpenUpload(&contracts.OpenUploadRequest{Path: "plain.txt"}, stream); err == nil {
			t.Fatal("expected data send error")
		}
	})
}

func TestSafeStaticPathRejectsInvalidPaths(t *testing.T) {
	srv, _, _ := setupCore(t)
	if _, ok := srv.safeStaticPath(srv.store.Root(), "../outside"); ok {
		t.Error("safeStaticPath accepted traversal path")
	}
	if _, ok := srv.safeStaticPath(srv.store.Root(), "missing.txt"); ok {
		t.Error("safeStaticPath accepted missing path")
	}
}

func TestUploadContentType(t *testing.T) {
	staticCases := []struct{ ext, want string }{
		{".css", "text/css"},
		{".js", "application/javascript"},
		{".png", "image/png"},
		{".jpg", "image/jpeg"},
		{".jpeg", "image/jpeg"},
		{".svg", "image/svg+xml"},
		{".mp4", "video/mp4"},
		{".webm", "video/webm"},
		{".mov", "video/quicktime"},
	}
	for _, tc := range staticCases {
		path := "file" + tc.ext
		if got := uploadContentType(path, path, false); got != tc.want {
			t.Errorf("static %s = %q, want %q", tc.ext, got, tc.want)
		}
	}
	resizeCases := []struct{ ext, want string }{
		{".png", "image/png"},
		{".jpg", "image/jpeg"},
		{".jpeg", "image/jpeg"},
		{".webp", "image/webp"},
	}
	for _, tc := range resizeCases {
		path := "file" + tc.ext
		if got := uploadContentType(path, path, true); got != tc.want {
			t.Errorf("resize %s = %q, want %q", tc.ext, got, tc.want)
		}
	}
	if got, want := uploadContentType("file.txt", "file.txt", false), mime.TypeByExtension(".txt"); got != want {
		t.Errorf("txt fallback = %q, want %q", got, want)
	}
	if got, want := uploadContentType("file.unknown", "file.unknown", false), mime.TypeByExtension(".unknown"); got != want {
		t.Errorf("unknown fallback = %q, want %q", got, want)
	}
	if got, want := uploadContentType("file.gif", "file.gif", true), mime.TypeByExtension(".gif"); got != want {
		t.Errorf("gif resize fallback = %q, want %q", got, want)
	}
}

func TestSafeStaticPathRejectsServiceTmp(t *testing.T) {
	srv, _, _ := setupCore(t)
	if _, ok := srv.safeStaticPath(srv.store.Root(), ".owo.tmp/secret"); ok {
		t.Error("safeStaticPath accepted service tmp path")
	}
	if _, ok := srv.safeStaticPath(srv.store.Root(), "/.owo.tmp/secret"); ok {
		t.Error("safeStaticPath accepted leading-slash service tmp path")
	}
}
