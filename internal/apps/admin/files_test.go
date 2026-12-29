package admin

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var fixedMtime = time.Date(2026, 12, 29, 12, 0, 0, 123000000, time.UTC)

func TestFileListAndDelete(t *testing.T) {
	var listPath string
	backend := &stubBackend{
		list: func(_ context.Context, p string) ([]FileEntry, error) {
			listPath = p
			return []FileEntry{{Name: "a.txt", Path: "dir/a.txt", Type: "file", Size: 3, Mtime: fixedMtime}}, nil
		},
	}
	handler := newTestServer(t, backend, activeFeatureSource(), nil).Handler()
	resp := doRequest(t, handler, http.MethodGet, "/api/files?path=dir", nil, nil)
	if resp.StatusCode != http.StatusOK || listPath != "dir" {
		t.Fatalf("list status=%d path=%q", resp.StatusCode, listPath)
	}
	body := decodeJSONMap(t, resp)
	if body["path"] != "dir" {
		t.Errorf("path = %v", body["path"])
	}
	entries, ok := body["entries"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("entries = %#v", body["entries"])
	}
	entry := entries[0].(map[string]any)
	if entry["name"] != "a.txt" || entry["type"] != "file" {
		t.Errorf("entry = %v", entry)
	}

	backend.list = func(context.Context, string) ([]FileEntry, error) { return nil, nil }
	resp = doRequest(t, handler, http.MethodGet, "/api/files", nil, nil)
	if entries, ok := decodeJSONMap(t, resp)["entries"].([]any); !ok || len(entries) != 0 {
		t.Errorf("nil entries should encode as []")
	}

	var deletedPath string
	var recursive bool
	backend.delete = func(_ context.Context, p string, r bool) error {
		deletedPath, recursive = p, r
		return nil
	}
	resp = doRequest(t, handler, http.MethodDelete, "/api/files?path=dir/a&recursive=true", nil, map[string]string{"Origin": "https://admin.example"})
	if resp.StatusCode != http.StatusNoContent || deletedPath != "dir/a" || !recursive {
		t.Fatalf("delete status=%d path=%q rec=%v", resp.StatusCode, deletedPath, recursive)
	}
	resp = doRequest(t, handler, http.MethodDelete, "/api/files?path=x&recursive=bad", nil, map[string]string{"Origin": "https://admin.example"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("bad recursive = %d", resp.StatusCode)
	}
	backend.delete = func(context.Context, string, bool) error { return ErrConflict }
	resp = doRequest(t, handler, http.MethodDelete, "/api/files?path=x", nil, map[string]string{"Origin": "https://admin.example"})
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("delete error = %d", resp.StatusCode)
	}
	resp = doRequest(t, handler, http.MethodPut, "/api/files", nil, map[string]string{"Origin": "https://admin.example"})
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != "GET, DELETE" {
		t.Errorf("files method = %d allow=%q", resp.StatusCode, resp.Header.Get("Allow"))
	}
}

func TestFileStatReadWrite(t *testing.T) {
	backend := &stubBackend{}
	handler := newTestServer(t, backend, activeFeatureSource(), nil).Handler()

	var statPath string
	backend.stat = func(_ context.Context, p string) (FileStat, error) {
		statPath = p
		return FileStat{Path: p, Type: "file", Size: 5, Mtime: fixedMtime}, nil
	}
	resp := doRequest(t, handler, http.MethodGet, "/api/files/stat?path=file.txt", nil, nil)
	if resp.StatusCode != http.StatusOK || statPath != "file.txt" {
		t.Fatalf("stat status=%d path=%q", resp.StatusCode, statPath)
	}
	if decodeJSONMap(t, resp)["type"] != "file" {
		t.Error("stat type mismatch")
	}
	backend.stat = func(context.Context, string) (FileStat, error) { return FileStat{}, ErrNotFound }
	resp = doRequest(t, handler, http.MethodGet, "/api/files/stat?path=missing", nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("stat missing = %d", resp.StatusCode)
	}
	resp = doRequest(t, handler, http.MethodPost, "/api/files/stat", nil, map[string]string{"Origin": "https://admin.example"})
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("stat method = %d", resp.StatusCode)
	}

	var readMax int64
	backend.read = func(_ context.Context, p string, max int64) ([]byte, FileStat, error) {
		readMax = max
		return []byte("hello"), FileStat{Path: p, Type: "file", Size: 5, Mtime: fixedMtime}, nil
	}
	resp = doRequest(t, handler, http.MethodGet, "/api/file?path=file.txt", nil, nil)
	if resp.StatusCode != http.StatusOK || readMax != 64 {
		t.Fatalf("read status=%d max=%d", resp.StatusCode, readMax)
	}
	body := decodeJSONMap(t, resp)
	if body["content"] != "hello" || body["path"] != "file.txt" {
		t.Errorf("read body = %v", body)
	}
	backend.read = func(context.Context, string, int64) ([]byte, FileStat, error) {
		return nil, FileStat{}, ErrTooLarge
	}
	resp = doRequest(t, handler, http.MethodGet, "/api/file?path=big", nil, nil)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("read too large = %d", resp.StatusCode)
	}
	resp = doRequest(t, handler, http.MethodPost, "/api/file?path=x", nil, map[string]string{"Origin": "https://admin.example"})
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != "GET, PUT" {
		t.Errorf("file method = %d allow=%q", resp.StatusCode, resp.Header.Get("Allow"))
	}

	var writeContent string
	var expected WritePrecondition
	var writePath string
	backend.writeAtomic = func(_ context.Context, p string, content []byte, pre WritePrecondition) (FileStat, error) {
		writePath, writeContent, expected = p, string(content), pre
		return FileStat{Path: p, Type: "file", Size: int64(len(content)), Mtime: fixedMtime}, nil
	}
	origin := map[string]string{"Origin": "https://admin.example"}
	resp = doRequest(t, handler, http.MethodPut, "/api/file?path=file.txt",
		strings.NewReader(`{"content":"new","expectedMtime":"2026-12-29T12:00:00.123Z","expectedSize":5}`), origin)
	if resp.StatusCode != http.StatusOK || writePath != "file.txt" || writeContent != "new" {
		t.Fatalf("write status=%d path=%q content=%q", resp.StatusCode, writePath, writeContent)
	}
	if expected.Size == nil || *expected.Size != 5 || expected.Mtime == nil || !expected.Mtime.Equal(fixedMtime) {
		t.Errorf("precondition = %+v", expected)
	}
	if decodeJSONMap(t, resp)["size"] != float64(3) {
		t.Error("write response size mismatch")
	}

	invalidBodies := []struct {
		name string
		body string
		want int
	}{
		{"invalid json", `{`, http.StatusBadRequest},
		{"multiple values", `{}{}`, http.StatusBadRequest},
		{"unknown field", `{"x":1}`, http.StatusBadRequest},
		{"trailing garbage", `{"content":"x"} trailing`, http.StatusBadRequest},
		{"bad mtime", `{"content":"x","expectedMtime":"bad"}`, http.StatusBadRequest},
		{"too large content", `{"content":"` + strings.Repeat("a", 65) + `"}`, http.StatusRequestEntityTooLarge},
		{"body too large", `{"content":"` + strings.Repeat("b", 2<<20) + `"}`, http.StatusRequestEntityTooLarge},
	}
	for _, tc := range invalidBodies {
		t.Run(tc.name, func(t *testing.T) {
			resp := doRequest(t, handler, http.MethodPut, "/api/file?path=file.txt", strings.NewReader(tc.body), origin)
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
	backend.writeAtomic = func(context.Context, string, []byte, WritePrecondition) (FileStat, error) {
		return FileStat{}, ErrConflict
	}
	resp = doRequest(t, handler, http.MethodPut, "/api/file?path=file.txt", strings.NewReader(`{"content":"x"}`), origin)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("write conflict = %d", resp.StatusCode)
	}
	resp = doRequest(t, handler, http.MethodDelete, "/api/file?path=file.txt", nil, origin)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("file delete method = %d", resp.StatusCode)
	}
}

func TestCreateMkdirRenameSymlinkPreview(t *testing.T) {
	backend := &stubBackend{}
	handler := newTestServer(t, backend, activeFeatureSource(), nil).Handler()
	origin := map[string]string{"Origin": "https://admin.example"}

	var createdPath string
	var createdContent string
	backend.createFile = func(_ context.Context, p string, content []byte) (FileStat, error) {
		createdPath, createdContent = p, string(content)
		return FileStat{Path: p, Type: "file", Size: int64(len(content)), Mtime: fixedMtime}, nil
	}
	resp := doRequest(t, handler, http.MethodPost, "/api/files/create", strings.NewReader(`{"path":"new.txt","content":"hi"}`), origin)
	if resp.StatusCode != http.StatusCreated || createdPath != "new.txt" || createdContent != "hi" {
		t.Fatalf("create status=%d path=%q content=%q", resp.StatusCode, createdPath, createdContent)
	}
	for name, body := range map[string]string{
		"invalid": `{`,
		"large":   `{"path":"new.txt","content":"` + strings.Repeat("a", 65) + `"}`,
	} {
		want := http.StatusBadRequest
		if name == "large" {
			want = http.StatusRequestEntityTooLarge
		}
		resp = doRequest(t, handler, http.MethodPost, "/api/files/create", strings.NewReader(body), origin)
		if resp.StatusCode != want {
			t.Errorf("create %s = %d, want %d", name, resp.StatusCode, want)
		}
	}
	backend.createFile = func(context.Context, string, []byte) (FileStat, error) { return FileStat{}, ErrConflict }
	resp = doRequest(t, handler, http.MethodPost, "/api/files/create", strings.NewReader(`{"path":"new.txt"}`), origin)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("create conflict = %d", resp.StatusCode)
	}
	resp = doRequest(t, handler, http.MethodGet, "/api/files/create", nil, origin)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("create method = %d", resp.StatusCode)
	}

	var mkdirPath string
	backend.mkdir = func(_ context.Context, p string) error { mkdirPath = p; return nil }
	resp = doRequest(t, handler, http.MethodPost, "/api/files/mkdir", strings.NewReader(`{"path":"dir"}`), origin)
	if resp.StatusCode != http.StatusCreated || mkdirPath != "dir" {
		t.Fatalf("mkdir status=%d path=%q", resp.StatusCode, mkdirPath)
	}
	resp = doRequest(t, handler, http.MethodPost, "/api/files/mkdir", strings.NewReader(`{`), origin)
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("mkdir invalid = %d", resp.StatusCode)
	}
	backend.mkdir = func(context.Context, string) error { return ErrConflict }
	resp = doRequest(t, handler, http.MethodPost, "/api/files/mkdir", strings.NewReader(`{"path":"dir"}`), origin)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("mkdir conflict = %d", resp.StatusCode)
	}
	resp = doRequest(t, handler, http.MethodGet, "/api/files/mkdir", nil, origin)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("mkdir method = %d", resp.StatusCode)
	}

	var renameFrom, renameTo string
	backend.rename = func(_ context.Context, from, to string) error { renameFrom, renameTo = from, to; return nil }
	resp = doRequest(t, handler, http.MethodPost, "/api/files/rename", strings.NewReader(`{"from":"a","to":"b"}`), origin)
	if resp.StatusCode != http.StatusOK || renameFrom != "a" || renameTo != "b" {
		t.Fatalf("rename status=%d from=%q to=%q", resp.StatusCode, renameFrom, renameTo)
	}
	resp = doRequest(t, handler, http.MethodPost, "/api/files/rename", strings.NewReader(`{`), origin)
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("rename invalid = %d", resp.StatusCode)
	}
	backend.rename = func(context.Context, string, string) error { return ErrNotFound }
	resp = doRequest(t, handler, http.MethodPost, "/api/files/rename", strings.NewReader(`{"from":"a","to":"b"}`), origin)
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("rename missing = %d", resp.StatusCode)
	}
	resp = doRequest(t, handler, http.MethodGet, "/api/files/rename", nil, origin)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("rename method = %d", resp.StatusCode)
	}

	var symlinkPath, symlinkTarget string
	backend.symlink = func(_ context.Context, p, target string) (string, error) {
		symlinkPath, symlinkTarget = p, target
		return "../file.txt", nil
	}
	resp = doRequest(t, handler, http.MethodPost, "/api/files/symlink", strings.NewReader(`{"path":"alias","target":"file.txt"}`), origin)
	if resp.StatusCode != http.StatusCreated || symlinkPath != "alias" || symlinkTarget != "file.txt" {
		t.Fatalf("symlink status=%d path=%q target=%q", resp.StatusCode, symlinkPath, symlinkTarget)
	}
	if body := decodeJSONMap(t, resp); body["target"] != "../file.txt" {
		t.Errorf("symlink response = %v", body)
	}
	resp = doRequest(t, handler, http.MethodPost, "/api/files/symlink", strings.NewReader(`{`), origin)
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("symlink invalid = %d", resp.StatusCode)
	}
	backend.symlink = func(context.Context, string, string) (string, error) { return "", ErrConflict }
	resp = doRequest(t, handler, http.MethodPost, "/api/files/symlink", strings.NewReader(`{"path":"alias","target":"file.txt"}`), origin)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("symlink conflict = %d", resp.StatusCode)
	}
	resp = doRequest(t, handler, http.MethodGet, "/api/files/symlink", nil, origin)
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != "POST, DELETE" {
		t.Errorf("symlink method = %d allow=%q", resp.StatusCode, resp.Header.Get("Allow"))
	}

	var removedSymlink string
	backend.removeSymlink = func(_ context.Context, p string) error { removedSymlink = p; return nil }
	resp = doRequest(t, handler, http.MethodDelete, "/api/files/symlink?path=alias", nil, origin)
	if resp.StatusCode != http.StatusNoContent || removedSymlink != "alias" {
		t.Fatalf("remove symlink status=%d path=%q", resp.StatusCode, removedSymlink)
	}
	backend.removeSymlink = func(context.Context, string) error { return ErrNotSymlink }
	resp = doRequest(t, handler, http.MethodDelete, "/api/files/symlink?path=plain", nil, origin)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("remove symlink not link = %d", resp.StatusCode)
	}
	resp = doRequest(t, handler, http.MethodPut, "/api/files/symlink", nil, origin)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("remove symlink method = %d", resp.StatusCode)
	}

	resp = doRequest(t, handler, http.MethodGet, "/api/preview?path=dir/файл%201.jpg", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("preview status = %d", resp.StatusCode)
	}
	if got := decodeJSONMap(t, resp)["url"]; got != "https://preview.example/dir/fail%201.jpg" {
		t.Errorf("preview url = %v", got)
	}
	resp = doRequest(t, handler, http.MethodGet, "/api/preview", nil, nil)
	if got := decodeJSONMap(t, resp)["url"]; got != "https://preview.example/" {
		t.Errorf("preview root = %v", got)
	}
	resp = doRequest(t, handler, http.MethodGet, "/api/preview?path=../bad", nil, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("preview invalid = %d", resp.StatusCode)
	}
	resp = doRequest(t, handler, http.MethodPost, "/api/preview?path=x", nil, origin)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("preview method = %d", resp.StatusCode)
	}
}

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	readDeadline  time.Time
	writeDeadline time.Time
	readCalls     int
	writeCalls    int
}

func (d *deadlineRecorder) SetReadDeadline(t time.Time) error {
	d.readDeadline = t
	d.readCalls++
	return nil
}

func (d *deadlineRecorder) SetWriteDeadline(t time.Time) error {
	d.writeDeadline = t
	d.writeCalls++
	return nil
}

func TestUploadDownload(t *testing.T) {
	var uploadPath, uploadBody string
	var overwrite bool
	backend := &stubBackend{
		upload: func(_ context.Context, p string, r io.Reader, o bool) (FileStat, error) {
			data, _ := io.ReadAll(r)
			uploadPath, uploadBody, overwrite = p, string(data), o
			return FileStat{Path: p, Type: "file", Size: int64(len(data)), Mtime: fixedMtime}, nil
		},
	}
	handler := newTestServer(t, backend, activeFeatureSource(), nil).Handler()
	origin := map[string]string{"Origin": "https://admin.example"}

	resp := doRequest(t, handler, http.MethodPost, "/api/files/upload?path=a.txt&overwrite=true", strings.NewReader("data"), origin)
	if resp.StatusCode != http.StatusOK || uploadPath != "a.txt" || uploadBody != "data" || !overwrite {
		t.Fatalf("upload status=%d path=%q body=%q overwrite=%v", resp.StatusCode, uploadPath, uploadBody, overwrite)
	}
	resp = doRequest(t, handler, http.MethodPost, "/api/files/upload?path=a.txt&overwrite=bad", strings.NewReader(""), origin)
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("upload bad overwrite = %d", resp.StatusCode)
	}
	backend.upload = func(context.Context, string, io.Reader, bool) (FileStat, error) {
		return FileStat{}, ErrConflict
	}
	resp = doRequest(t, handler, http.MethodPost, "/api/files/upload?path=a.txt", strings.NewReader(""), origin)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("upload conflict = %d", resp.StatusCode)
	}
	resp = doRequest(t, handler, http.MethodGet, "/api/files/upload?path=a.txt", nil, origin)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("upload method = %d", resp.StatusCode)
	}
	limitedHandler := newTestServer(t, backend, activeFeatureSource(), func(o *Options) { o.MaxUploadBytes = 4 }).Handler()
	backend.upload = func(_ context.Context, p string, r io.Reader, _ bool) (FileStat, error) {
		_, err := io.ReadAll(r)
		if err != nil {
			return FileStat{}, err
		}
		return FileStat{Path: p, Type: "file", Size: 4, Mtime: fixedMtime}, nil
	}
	resp = doRequest(t, limitedHandler, http.MethodPost, "/api/files/upload?path=big.txt", strings.NewReader("12345"), origin)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("upload limit = %d, want 413", resp.StatusCode)
	}

	// Direct deadline recorder verifies SetReadDeadline/SetWriteDeadline calls.
	backend.upload = func(_ context.Context, p string, r io.Reader, _ bool) (FileStat, error) {
		_, _ = io.ReadAll(r)
		return FileStat{Path: p, Type: "file", Size: 1, Mtime: fixedMtime}, nil
	}
	recorder := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	request := httptest.NewRequest(http.MethodPost, "/api/files/upload?path=a.txt", strings.NewReader("x"))
	request.Header.Set("Origin", "https://admin.example")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.readCalls == 0 || recorder.writeCalls == 0 {
		t.Fatalf("deadline recorder code=%d read=%d write=%d", recorder.Code, recorder.readCalls, recorder.writeCalls)
	}

	// Slow upload longer than the HTTP server read/write timeouts must succeed.
	slowBackend := &stubBackend{upload: func(_ context.Context, p string, r io.Reader, _ bool) (FileStat, error) {
		data, err := io.ReadAll(r)
		if err != nil {
			return FileStat{}, err
		}
		return FileStat{Path: p, Type: "file", Size: int64(len(data)), Mtime: fixedMtime}, nil
	}}
	slowHandler := newTestServer(t, slowBackend, activeFeatureSource(), func(o *Options) { o.MaxEditBytes = 1024 }).Handler()
	ts := httptest.NewUnstartedServer(slowHandler)
	ts.Config.ReadTimeout = 50 * time.Millisecond
	ts.Config.WriteTimeout = 50 * time.Millisecond
	ts.Start()
	defer ts.Close()
	reader, writer := io.Pipe()
	go func() {
		_, _ = writer.Write([]byte("first"))
		time.Sleep(120 * time.Millisecond)
		_, _ = writer.Write([]byte("second"))
		_ = writer.Close()
	}()
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/files/upload?path=slow.txt", reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", "https://admin.example")
	client := &http.Client{Timeout: 5 * time.Second}
	slowResp, err := client.Do(req)
	if err != nil {
		t.Fatalf("slow upload request failed: %v", err)
	}
	_ = slowResp.Body.Close()
	if slowResp.StatusCode != http.StatusOK {
		t.Fatalf("slow upload status = %d", slowResp.StatusCode)
	}

	// Download success and headers.
	handle := &stubReadFile{reader: strings.NewReader("data"), stat: FileStat{Path: "file.txt", Type: "file", Size: 4, Mtime: fixedMtime}}
	backend.openRead = func(_ context.Context, p string) (ReadFile, error) { return handle, nil }
	resp = doRequest(t, handler, http.MethodGet, "/api/files/download?path=file.txt", nil, nil)
	if resp.StatusCode != http.StatusOK || responseBody(t, resp) != "data" {
		t.Fatalf("download status = %d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Type") != "text/plain; charset=utf-8" ||
		resp.Header.Get("Content-Disposition") != `attachment; filename=file.txt` ||
		resp.Header.Get("Content-Length") != "4" || !handle.closed {
		t.Errorf("download headers = %v closed=%v", resp.Header, handle.closed)
	}

	// Download without extension and unknown size.
	handle = &stubReadFile{reader: strings.NewReader("x"), stat: FileStat{Path: "noext", Type: "file", Size: -1}}
	backend.openRead = func(context.Context, string) (ReadFile, error) { return handle, nil }
	resp = doRequest(t, handler, http.MethodGet, "/api/files/download?path=noext", nil, nil)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/octet-stream" || resp.Header.Get("Content-Length") != "" {
		t.Errorf("download noext headers = %v", resp.Header)
	}

	// Download stream error is logged and does not panic.
	handle = &stubReadFile{reader: strings.NewReader(strings.Repeat("data", 100)), stat: FileStat{Path: "file.txt", Type: "file", Size: 400}}
	backend.openRead = func(context.Context, string) (ReadFile, error) { return handle, nil }
	failWriter := &failingHeaderWriter{header: http.Header{}}
	req = httptest.NewRequest(http.MethodGet, "/api/files/download?path=file.txt", nil)
	handler.ServeHTTP(failWriter, req)
	if !handle.closed {
		t.Error("download handle was not closed on stream error")
	}

	backend.openRead = func(context.Context, string) (ReadFile, error) { return nil, ErrNotFound }
	resp = doRequest(t, handler, http.MethodGet, "/api/files/download?path=missing", nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("download missing = %d", resp.StatusCode)
	}
	resp = doRequest(t, handler, http.MethodPost, "/api/files/download?path=x", nil, origin)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("download method = %d", resp.StatusCode)
	}
}

type failingHeaderWriter struct {
	header http.Header
	code   int
}

func (w *failingHeaderWriter) Header() http.Header { return w.header }
func (w *failingHeaderWriter) WriteHeader(code int) {
	w.code = code
}
func (w *failingHeaderWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestLimitedBodyReadAfterLimit(t *testing.T) {
	body := &limitedBody{ReadCloser: io.NopCloser(strings.NewReader("x")), remaining: -1}
	if _, err := body.Read(make([]byte, 1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Read error = %v, want ErrTooLarge", err)
	}
}

func TestBackendErrorMapping(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{ErrInvalidPath, http.StatusBadRequest},
		{ErrNotFound, http.StatusNotFound},
		{ErrConflict, http.StatusConflict},
		{ErrTooLarge, http.StatusRequestEntityTooLarge},
		{ErrBinaryFile, http.StatusBadRequest},
		{ErrNotRegular, http.StatusBadRequest},
		{ErrNotSymlink, http.StatusConflict},
		{ErrInternal, http.StatusBadGateway},
		{errors.New("other error"), http.StatusBadGateway},
	}
	for _, tc := range cases {
		backend := &stubBackend{list: func(context.Context, string) ([]FileEntry, error) { return nil, tc.err }}
		handler := newTestServer(t, backend, activeFeatureSource(), nil).Handler()
		resp := doRequest(t, handler, http.MethodGet, "/api/files", nil, nil)
		if resp.StatusCode != tc.want {
			t.Errorf("error %v status = %d, want %d", tc.err, resp.StatusCode, tc.want)
		}
		body := decodeJSONMap(t, resp)
		if _, ok := body["error"]; !ok {
			t.Errorf("error body missing error field: %v", body)
		}
	}
}
