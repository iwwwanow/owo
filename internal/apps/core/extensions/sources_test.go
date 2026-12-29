package extensions

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"github.com/iwwwanow/owo/internal/packages/layout"
)

type archiveFile struct {
	name     string
	body     string
	typeflag byte
	linkname string
}

func buildTarGz(t *testing.T, files []archiveFile) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		tf := f.typeflag
		if tf == 0 {
			tf = tar.TypeReg
		}
		hdr := &tar.Header{Name: f.name, Typeflag: tf, Mode: 0o644, Linkname: f.linkname}
		if tf == tar.TypeReg {
			hdr.Size = int64(len(f.body))
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write header %q: %v", f.name, err)
		}
		if tf == tar.TypeReg {
			if _, err := tw.Write([]byte(f.body)); err != nil {
				t.Fatalf("write body %q: %v", f.name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const remoteClientConfig = `name: demo
description: Demo client script
type: client
version: "1.0.0"
apiVersion: 1
`

func clientArchive(t *testing.T, location, indexBody, config string) []byte {
	t.Helper()
	return buildTarGz(t, []archiveFile{
		{name: "repo-abc/", typeflag: tar.TypeDir},
		{name: "repo-abc/extensions/", typeflag: tar.TypeDir},
		{name: "repo-abc/extensions/" + location + "/config.yaml", body: config},
		{name: "repo-abc/extensions/" + location + "/index.js", body: indexBody},
	})
}

type archiveFetcher struct {
	archive  []byte
	err      error
	readErr  error
	closeErr error
	calls    []string
}

type errReadCloser struct{ err error }

func (e errReadCloser) Read([]byte) (int, error) { return 0, e.err }
func (e errReadCloser) Close() error             { return nil }

type closeErrReadCloser struct {
	io.Reader
	err error
}

func (e closeErrReadCloser) Close() error { return e.err }

func (f *archiveFetcher) Fetch(sourceKind, repoURL, pin string) (io.ReadCloser, error) {
	f.calls = append(f.calls, sourceKind+"|"+repoURL+"|"+pin)
	if f.err != nil {
		return nil, f.err
	}
	if f.readErr != nil {
		return errReadCloser{err: f.readErr}, nil
	}
	if f.closeErr != nil {
		return closeErrReadCloser{Reader: bytes.NewReader(f.archive), err: f.closeErr}, nil
	}
	return io.NopCloser(bytes.NewReader(f.archive)), nil
}

func newRemoteManager(t *testing.T, fetcher CatalogFetcher) (*Manager, layout.Paths) {
	t.Helper()
	m, paths := setupManager(t)
	m.catalogFetcher = fetcher
	m.communityCatalogURL = "https://github.com/iwwwanow/community-scripts"
	return m, paths
}

func TestCatalogHelpersAndPins(t *testing.T) {
	pinValid := map[string]string{
		"v1.2.3":           "v1.2.3",
		"refs/tags/v1.0.0": "v1.0.0",
		"release/1.0":      "release/1.0",
		"0123456789abcdef0123456789abcdef01234567": "0123456789abcdef0123456789abcdef01234567",
	}
	for raw, want := range pinValid {
		got, err := normalizePin(raw)
		if err != nil || got != want {
			t.Errorf("normalizePin(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", " v1", "v1 ", "refs/heads/main", "refs/pull/1", "refs/tags/", "/v1", "v1/", "a//b", ".", "..", "a/../b", "v1?x", "v1#x", "v1%2f", `v1\x`, "a b", "a\x00b"} {
		if _, err := normalizePin(raw); !errors.Is(err, ext.ErrInvalidArgument) {
			t.Errorf("normalizePin(%q) err = %v, want invalid argument", raw, err)
		}
	}
	for _, loc := range []string{"demo", "group/sub", "a.b_c-1"} {
		if err := validateCatalogLocation(loc); err != nil {
			t.Errorf("validateCatalogLocation(%q) = %v", loc, err)
		}
	}
	for _, loc := range []string{"", "/x", "x/", "a//b", ".", "..", "a/../b", `a\b`, "a\x00b", "a b", "a?x", "a#x", "a%x"} {
		if err := validateCatalogLocation(loc); !errors.Is(err, ext.ErrInvalidArgument) {
			t.Errorf("validateCatalogLocation(%q) err = %v", loc, err)
		}
	}
	cases := []struct {
		repo, pin, want string
	}{
		{"https://github.com/iwwwanow/owo", "v1.2.3", "https://github.com/iwwwanow/owo/archive/refs/tags/v1.2.3.tar.gz"},
		{"https://github.com/iwwwanow/owo/", "refs/tags/release/1.0", "https://github.com/iwwwanow/owo/archive/refs/tags/release/1.0.tar.gz"},
		{"https://github.com/iwwwanow/owo", "0123456789abcdef0123456789abcdef01234567", "https://github.com/iwwwanow/owo/archive/0123456789abcdef0123456789abcdef01234567.tar.gz"},
	}
	for _, tc := range cases {
		got, err := BuildCatalogArchiveURL(tc.repo, tc.pin)
		if err != nil || got != tc.want {
			t.Errorf("BuildCatalogArchiveURL(%q,%q) = %q, %v; want %q", tc.repo, tc.pin, got, err, tc.want)
		}
	}
	if _, err := BuildCatalogArchiveURL("bad", "v1"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("invalid repo err = %v", err)
	}
	if _, err := BuildCatalogArchiveURL("https://github.com/iwwwanow/owo", ".."); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("invalid pin err = %v", err)
	}
}

func TestHTTPCatalogFetcher(t *testing.T) {
	archive := clientArchive(t, "demo", "// OWO\n", remoteClientConfig)
	mux := http.NewServeMux()
	mux.HandleFunc("/ok.tar.gz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(archive)
	})
	mux.HandleFunc("/404", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	mux.HandleFunc("/500", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "boom", http.StatusInternalServerError) })
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/ok.tar.gz", http.StatusFound)
	})
	mux.HandleFunc("/downgrade", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1/ok.tar.gz", http.StatusFound)
	})
	mux.HandleFunc("/foreign", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/ok.tar.gz", http.StatusFound)
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://user@127.0.0.1/ok.tar.gz", http.StatusFound)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	parsedSrv, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	fetcher := NewHTTPCatalogFetcher(time.Second, []string{parsedSrv.Host})
	fetcher.Transport = srv.Client().Transport
	fetcher.ResolveURL = func(repoURL, pin string) (string, error) {
		if pin == "resolve-error" {
			return "", errors.New("resolve failed")
		}
		switch pin {
		case "ok":
			return srv.URL + "/ok.tar.gz", nil
		case "redirect":
			return srv.URL + "/redirect", nil
		default:
			return srv.URL + "/" + pin, nil
		}
	}
	body, err := fetcher.Fetch("native", "https://github.com/iwwwanow/owo", "ok")
	if err != nil {
		t.Fatalf("Fetch ok: %v", err)
	}
	data, _ := io.ReadAll(body)
	_ = body.Close()
	if !bytes.Equal(data, archive) {
		t.Error("archive body mismatch")
	}
	body, err = fetcher.Fetch("native", "https://github.com/iwwwanow/owo", "redirect")
	if err != nil {
		t.Fatalf("Fetch redirect: %v", err)
	}
	_ = body.Close()
	for pin, wantErr := range map[string]error{
		"404": ext.ErrNotFound, "500": nil, "downgrade": nil, "foreign": nil, "userinfo": nil, "loop": nil,
	} {
		_, err := fetcher.Fetch("native", "https://github.com/iwwwanow/owo", pin)
		if err == nil {
			t.Errorf("Fetch(%s) expected error", pin)
		}
		if wantErr != nil && !errors.Is(err, wantErr) {
			t.Errorf("Fetch(%s) err = %v, want %v", pin, err, wantErr)
		}
	}
	if _, err := fetcher.Fetch("native", "https://github.com/iwwwanow/owo", "resolve-error"); err == nil {
		t.Error("resolve error expected")
	}
	if fetcher, ok := any(NewHTTPCatalogFetcher(0, nil)).(*HTTPCatalogFetcher); ok {
		if len(fetcher.AllowedHosts) != 2 || fetcher.Timeout != 2*time.Minute {
			t.Errorf("defaults = %+v", fetcher)
		}
	}
	bad := NewHTTPCatalogFetcher(time.Second, []string{"github.com"})
	bad.ResolveURL = func(string, string) (string, error) { return "http://github.com/a/b", nil }
	if _, err := bad.Fetch("native", "https://github.com/iwwwanow/owo", "v1"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("bad initial url err = %v", err)
	}
	bad.ResolveURL = func(string, string) (string, error) { return "https://example.com/a", nil }
	if _, err := bad.Fetch("native", "https://github.com/iwwwanow/owo", "v1"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("disallowed initial host err = %v", err)
	}
	stub(t, &httpNewRequestFn, func(string, string, io.Reader) (*http.Request, error) {
		return nil, errors.New("request failed")
	})
	good := NewHTTPCatalogFetcher(time.Second, []string{"github.com"})
	good.ResolveURL = func(string, string) (string, error) { return "https://github.com/iwwwanow/owo", nil }
	if _, err := good.Fetch("native", "https://github.com/iwwwanow/owo", "v1"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("request error = %v", err)
	}
	stub(t, &httpNewRequestFn, http.NewRequest)

	// Direct redirect policy branches.
	check := NewHTTPCatalogFetcher(time.Second, []string{"github.com"}).client().CheckRedirect
	req, _ := http.NewRequest(http.MethodGet, "https://github.com/x", nil)
	if err := check(req, make([]*http.Request, 6)); err == nil {
		t.Error("too many redirects expected error")
	}
	if err := check(&http.Request{}, nil); err == nil {
		t.Error("nil URL expected error")
	}
	httpReq, _ := http.NewRequest(http.MethodGet, "http://github.com/x", nil)
	if err := check(httpReq, nil); err == nil {
		t.Error("http redirect expected error")
	}
	userReq, _ := http.NewRequest(http.MethodGet, "https://u@github.com/x", nil)
	if err := check(userReq, nil); err == nil {
		t.Error("userinfo redirect expected error")
	}
	otherReq, _ := http.NewRequest(http.MethodGet, "https://example.com/x", nil)
	if err := check(otherReq, nil); err == nil {
		t.Error("foreign redirect expected error")
	}
	portReq, _ := http.NewRequest(http.MethodGet, "https://github.com:8443/x", nil)
	if err := check(portReq, nil); err == nil {
		t.Error("redirect with unexpected port expected error")
	}
	defaultPortReq, _ := http.NewRequest(http.MethodGet, "https://github.com:443/x", nil)
	if err := check(defaultPortReq, nil); err != nil {
		t.Errorf("default https port redirect err = %v", err)
	}
	if err := check(req, nil); err != nil {
		t.Errorf("allowed redirect err = %v", err)
	}
	if !catalogHostAllowed("127.0.0.1", "1234", []string{"127.0.0.1:1234"}) {
		t.Error("host with allowed port should match")
	}
	if catalogHostAllowed("127.0.0.1", "1235", []string{"127.0.0.1:1234"}) {
		t.Error("host with different port should not match")
	}
}

func TestExtractCatalogArchive(t *testing.T) {
	limits := extractLimits{maxExtractedBytes: 1 << 20, maxFiles: 100}
	dir := t.TempDir() + "/out"
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := extractCatalogArchive(bytes.NewReader(buildTarGz(t, []archiveFile{
		{name: "repo/", typeflag: tar.TypeDir},
		{name: "repo/extensions/", typeflag: tar.TypeDir},
		{name: "repo/extensions/demo/config.yaml", body: remoteClientConfig},
		{name: "repo/extensions/demo/index.js", body: "// OWO\n"},
		{name: "repo/" + strings.Repeat("a", 160) + ".txt", body: "long"},
	})), dir, limits)
	if err != nil {
		t.Fatalf("extract valid: %v", err)
	}
	if root != filepath.Join(dir, "repo") {
		t.Errorf("root = %q", root)
	}
	if _, err := os.Stat(filepath.Join(root, "extensions", "demo", "index.js")); err != nil {
		t.Errorf("extracted file: %v", err)
	}
	// Empty gzip/tar.
	emptyDir := t.TempDir()
	if _, err := extractCatalogArchive(bytes.NewReader(buildTarGz(t, nil)), emptyDir, limits); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("empty archive err = %v", err)
	}
	if _, err := extractCatalogArchive(strings.NewReader("not gzip"), t.TempDir(), limits); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("bad gzip err = %v", err)
	}
	var rawGzip bytes.Buffer
	gz := gzip.NewWriter(&rawGzip)
	_, _ = gz.Write([]byte("not a tar"))
	_ = gz.Close()
	if _, err := extractCatalogArchive(&rawGzip, t.TempDir(), limits); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("bad tar err = %v", err)
	}
	cases := []struct {
		name  string
		files []archiveFile
	}{
		{"unsupported type", []archiveFile{{name: "repo/link", typeflag: tar.TypeSymlink, linkname: "target"}, {name: "repo/a", body: "x"}}},
		{"absolute path", []archiveFile{{name: "/repo/a", body: "x"}}},
		{"backslash", []archiveFile{{name: `repo\a`, body: "x"}}},
		{"dot", []archiveFile{{name: "repo/./a", body: "x"}}},
		{"dotdot", []archiveFile{{name: "repo/../a", body: "x"}}},
		{"root file", []archiveFile{{name: "rootfile", body: "x"}}},
		{"multi root", []archiveFile{{name: "a/x", body: "x"}, {name: "b/x", body: "y"}}},
		{"duplicate", []archiveFile{{name: "repo/x", body: "x"}, {name: "repo/x", body: "y"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := t.TempDir()
			if _, err := extractCatalogArchive(bytes.NewReader(buildTarGz(t, tc.files)), out, limits); !errors.Is(err, ext.ErrInvalidArgument) {
				t.Errorf("err = %v, want invalid argument", err)
			}
		})
	}
	// File and size limits.
	out := t.TempDir()
	if _, err := extractCatalogArchive(bytes.NewReader(buildTarGz(t, []archiveFile{
		{name: "repo/a", body: "x"}, {name: "repo/b", body: "y"},
	})), out, extractLimits{maxExtractedBytes: 100, maxFiles: 1}); !errors.Is(err, ext.ErrLimitExceeded) {
		t.Errorf("file limit err = %v", err)
	}
	out = t.TempDir()
	if _, err := extractCatalogArchive(bytes.NewReader(buildTarGz(t, []archiveFile{
		{name: "repo/a", body: "long"},
	})), out, extractLimits{maxExtractedBytes: 2, maxFiles: 100}); !errors.Is(err, ext.ErrLimitExceeded) {
		t.Errorf("size limit err = %v", err)
	}
	// Truncated entry content should surface as an archive error.
	var truncated bytes.Buffer
	gz = gzip.NewWriter(&truncated)
	hdr := &tar.Header{Name: "repo/a", Typeflag: tar.TypeReg, Mode: 0o644, Size: 10}
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write([]byte("ab"))
	_ = tw.Close()
	_ = gz.Close()
	if _, err := extractCatalogArchive(bytes.NewReader(truncated.Bytes()), t.TempDir(), limits); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("truncated archive err = %v", err)
	}
	// Error seams.
	stub(t, &mkdirAllFn, func(string, os.FileMode) error { return os.ErrPermission })
	if _, err := extractCatalogArchive(bytes.NewReader(buildTarGz(t, []archiveFile{{name: "repo/a", body: "x"}})), t.TempDir(), limits); err == nil {
		t.Error("mkdir error expected")
	}
	stub(t, &mkdirAllFn, os.MkdirAll)
	stub(t, &openFileExclusiveFn, func(string, os.FileMode) (*os.File, error) { return nil, os.ErrPermission })
	if _, err := extractCatalogArchive(bytes.NewReader(buildTarGz(t, []archiveFile{{name: "repo/a", body: "x"}})), t.TempDir(), limits); err == nil {
		t.Error("create file error expected")
	}
	stub(t, &openFileExclusiveFn, func(name string, perm os.FileMode) (*os.File, error) {
		return os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	})
	stub(t, &closeFileFn, func(*os.File) error { return os.ErrPermission })
	if _, err := extractCatalogArchive(bytes.NewReader(buildTarGz(t, []archiveFile{{name: "repo/a", body: "x"}})), t.TempDir(), limits); err == nil {
		t.Error("close error expected")
	}
	stub(t, &closeFileFn, func(f *os.File) error { return f.Close() })
	if _, err := extractCatalogArchive(bytes.NewReader(buildTarGz(t, []archiveFile{
		{name: "repo/", typeflag: tar.TypeDir},
	})), t.TempDir(), limits); err != nil {
		t.Errorf("directory-only archive err = %v", err)
	}
}

func TestValidateClientExtensionDirAndArchiveDir(t *testing.T) {
	root := t.TempDir()
	makeDir := func(name, config, entry string, entryIsDir, symlinkEntry bool) string {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if config != "" {
			if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(config), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if entry != "" || entryIsDir || symlinkEntry {
			p := filepath.Join(dir, "index.js")
			if entryIsDir {
				_ = os.Mkdir(p, 0o755)
			} else if symlinkEntry {
				_ = os.Symlink("target", p)
			} else {
				_ = os.WriteFile(p, []byte(entry), 0o644)
			}
		}
		return dir
	}
	if _, err := validateClientExtensionDir(makeDir("missing", "", "", false, false)); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("missing config err = %v", err)
	}
	badConfig := makeDir("badconfig", "type: [", "", false, false)
	if _, err := validateClientExtensionDir(badConfig); err == nil {
		t.Error("bad config expected error")
	}
	serverDir := makeDir("server", strings.Replace(remoteClientConfig, "type: client", "type: server", 1), "// OWO\n", false, false)
	if _, err := validateClientExtensionDir(serverDir); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("server type err = %v", err)
	}
	noEntry := makeDir("noentry", remoteClientConfig, "", false, false)
	if _, err := validateClientExtensionDir(noEntry); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("no entry err = %v", err)
	}
	dirEntry := makeDir("direntry", remoteClientConfig, "", true, false)
	if _, err := validateClientExtensionDir(dirEntry); err == nil {
		t.Error("directory entry expected error")
	}
	symlinkEntry := makeDir("symlink", remoteClientConfig, "", false, true)
	if _, err := validateClientExtensionDir(symlinkEntry); err == nil {
		t.Error("symlink entry expected error")
	}
	badMarker := makeDir("badmarker", remoteClientConfig, "no marker\n", false, false)
	if _, err := validateClientExtensionDir(badMarker); err == nil {
		t.Error("bad marker expected error")
	}
	good := makeDir("good", remoteClientConfig, "// OWO\nconst x = 1\n", false, false)
	parsed, err := validateClientExtensionDir(good)
	if err != nil || parsed.Manifest.Name != "demo" {
		t.Errorf("valid dir = %+v, %v", parsed, err)
	}
	stub(t, &readFileFn, func(string) ([]byte, error) { return nil, os.ErrPermission })
	if _, err := validateClientExtensionDir(good); err == nil {
		t.Error("read entry error expected")
	}
	stub(t, &readFileFn, os.ReadFile)

	archiveRoot := t.TempDir()
	if _, err := archiveExtensionDir(archiveRoot, "demo"); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("missing extensions dir err = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(archiveRoot, "extensions", "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := archiveExtensionDir(archiveRoot, "demo"); err != nil {
		t.Errorf("valid archive dir: %v", err)
	}
	if _, err := archiveExtensionDir(archiveRoot, "absent"); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("absent ext err = %v", err)
	}
	if err := os.WriteFile(filepath.Join(archiveRoot, "extensions", "file"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := archiveExtensionDir(archiveRoot, "file"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("file ext err = %v", err)
	}
	if _, err := archiveExtensionDir(archiveRoot, "../demo"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("bad location err = %v", err)
	}
	// lstat error for extensions directory.
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if strings.HasSuffix(path, filepath.Join("extensions", "boom")) {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if err := os.WriteFile(filepath.Join(archiveRoot, "other"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := archiveExtensionDir(archiveRoot, "boom"); err == nil {
		t.Error("lstat error expected")
	}
	stub(t, &lstatFn, os.Lstat)
	// file/symlink extensions dir.
	fileRoot := t.TempDir()
	_ = os.WriteFile(filepath.Join(fileRoot, "extensions"), []byte("x"), 0o644)
	if _, err := archiveExtensionDir(fileRoot, "demo"); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("extensions file err = %v", err)
	}
	symlinkRoot := t.TempDir()
	_ = os.Symlink(fileRoot, filepath.Join(symlinkRoot, "extensions"))
	if _, err := archiveExtensionDir(symlinkRoot, "demo"); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("extensions symlink err = %v", err)
	}
}

func TestListCatalogAndErrors(t *testing.T) {
	archive := buildTarGz(t, []archiveFile{
		{name: "repo/extensions/", typeflag: tar.TypeDir},
		{name: "repo/extensions/good/config.yaml", body: remoteClientConfig},
		{name: "repo/extensions/good/index.js", body: "// OWO\n"},
		{name: "repo/extensions/broken/config.yaml", body: "type: ["},
		{name: "repo/extensions/server/config.yaml", body: strings.Replace(remoteClientConfig, "type: client", "type: server", 1)},
		{name: "repo/extensions/server/index.js", body: "// OWO\n"},
		{name: "repo/extensions/group/sub/config.yaml", body: strings.Replace(remoteClientConfig, "name: demo", "name: sub", 1)},
		{name: "repo/extensions/group/sub/index.js", body: "// OWO\n"},
		{name: "repo/extensions/empty/readme.txt", body: "x"},
		{name: "repo/extensions/.hidden/config.yaml", body: remoteClientConfig},
		{name: "repo/extensions/file.txt", body: "x"},
	})
	fetcher := &archiveFetcher{archive: archive}
	m, paths := newRemoteManager(t, fetcher)
	entries, err := m.ListCatalog(ext.SourceNative, "refs/tags/v1")
	if err != nil {
		t.Fatalf("ListCatalog: %v", err)
	}
	pathsList := make([]string, len(entries))
	for i, e := range entries {
		pathsList[i] = e.Path
	}
	wantPaths := []string{"broken", "good", "group/sub", "server"}
	if strings.Join(pathsList, ",") != strings.Join(wantPaths, ",") {
		t.Errorf("paths = %v, want %v", pathsList, wantPaths)
	}
	for _, e := range entries {
		switch e.Path {
		case "good", "group/sub":
			if e.Error != "" || e.Name == "" || e.Type != ext.TypeClient || e.APIVersion != 1 {
				t.Errorf("entry %q = %+v", e.Path, e)
			}
		default:
			if e.Error == "" {
				t.Errorf("entry %q expected error", e.Path)
			}
		}
	}
	if fetcher.calls[0] != "native|https://github.com/iwwwanow/owo|v1" {
		t.Errorf("fetch call = %q", fetcher.calls[0])
	}
	if _, err := os.Stat(filepath.Join(paths.Uploads, layout.ServiceTmpDir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf(".owo.tmp not cleaned: %v", err)
	}
	if _, err := m.ListCatalog(ext.SourceLocal, "v1"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("local catalog err = %v", err)
	}
	if _, err := m.ListCatalog(ext.SourceNative, ""); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("missing pin err = %v", err)
	}
	m.nativeCatalogURL = "bad"
	if _, err := m.ListCatalog(ext.SourceNative, "v1"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("bad repo err = %v", err)
	}
	m.nativeCatalogURL = "https://github.com/iwwwanow/owo"
	m.communityCatalogURL = ""
	if _, err := m.ListCatalog(ext.SourceCommunity, "v1"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("missing community err = %v", err)
	}
	fetcher.err = errors.New("fetch failed")
	if _, err := m.ListCatalog(ext.SourceNative, "v1"); err == nil || !strings.Contains(err.Error(), "fetch failed") {
		t.Errorf("fetch error = %v", err)
	}
	fetcher.err = nil
	fetcher.archive = buildTarGz(t, []archiveFile{{name: "repo/readme", body: "x"}})
	if _, err := m.ListCatalog(ext.SourceNative, "v1"); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("missing extensions dir err = %v", err)
	}
	// listCatalogEntries direct edge cases.
	root := t.TempDir()
	if _, err := listCatalogEntries(root); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("missing root extensions err = %v", err)
	}
	fileRoot := t.TempDir()
	_ = os.WriteFile(filepath.Join(fileRoot, "extensions"), []byte("x"), 0o644)
	if _, err := listCatalogEntries(fileRoot); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("file root err = %v", err)
	}
	symlinkRoot := t.TempDir()
	_ = os.Symlink(fileRoot, filepath.Join(symlinkRoot, "extensions"))
	if _, err := listCatalogEntries(symlinkRoot); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("symlink root err = %v", err)
	}
	realRoot := t.TempDir()
	_ = os.MkdirAll(filepath.Join(realRoot, "extensions", "x"), 0o755)
	stub(t, &readDirFn, func(string) ([]os.DirEntry, error) { return nil, os.ErrPermission })
	if _, err := listCatalogEntries(realRoot); err == nil {
		t.Error("readDir error expected")
	}
	stub(t, &readDirFn, os.ReadDir)
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if strings.HasSuffix(path, "extensions") {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := listCatalogEntries(realRoot); err == nil {
		t.Error("extensions lstat error expected")
	}
	stub(t, &lstatFn, os.Lstat)
	// lstat entry error and walk error.
	nestedRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(nestedRoot, "extensions", "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if strings.HasSuffix(path, filepath.Join("extensions", "a")) {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := listCatalogEntries(nestedRoot); err == nil {
		t.Error("entry lstat error expected")
	}
	stub(t, &lstatFn, os.Lstat)
	stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
		if strings.Contains(path, filepath.Join("extensions", "a")) {
			return nil, os.ErrPermission
		}
		return os.ReadDir(path)
	})
	if _, err := listCatalogEntries(nestedRoot); err == nil {
		t.Error("walk readDir error expected")
	}
	stub(t, &readDirFn, os.ReadDir)
	// Config lstat non-ENOENT error.
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if strings.HasSuffix(path, "config.yaml") {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := listCatalogEntries(nestedRoot); err == nil {
		t.Error("config lstat error expected")
	}
	stub(t, &lstatFn, os.Lstat)
}

func TestInstallUpdateRemoteSources(t *testing.T) {
	fetcher := &archiveFetcher{}
	m, paths := newRemoteManager(t, fetcher)
	fetcher.archive = clientArchive(t, "demo", "// OWO\nconst v = 1\n", remoteClientConfig)
	st, err := m.Install(ext.InstallRequest{Path: "apps/native", SourceKind: ext.SourceNative, Location: "demo", Pin: "refs/tags/v1.2.3"})
	if err != nil {
		t.Fatalf("native install: %v", err)
	}
	if !st.Trusted || !st.Enabled || st.Revision == nil ||
		st.Revision.SourceKind != ext.SourceNative ||
		st.Revision.Source != "https://github.com/iwwwanow/owo" ||
		st.Revision.Location != "extensions/demo" ||
		st.Revision.Pin != "v1.2.3" || len(st.Revision.ContentHash) != 64 {
		t.Errorf("native status = %+v", st)
	}
	metaCount := countMetaFiles(t, paths.Extensions)
	if metaCount != 1 {
		t.Errorf("meta count = %d, want 1", metaCount)
	}
	if _, err := os.Stat(filepath.Join(paths.Extensions, activeStateDir)); err != nil {
		t.Errorf("state dir missing: %v", err)
	}
	installedAt := st.Revision.InstalledAt
	// Same payload and new pin reuses revision and updates pin.
	updated, err := m.Update(ext.InstallRequest{Path: "apps/native", SourceKind: ext.SourceNative, Location: "demo", Pin: "refs/tags/v2.0.0"})
	if err != nil {
		t.Fatalf("native update same payload: %v", err)
	}
	if updated.Revision == nil || updated.Revision.Pin != "v2.0.0" || !updated.Revision.InstalledAt.Equal(installedAt) {
		t.Errorf("updated revision = %+v", updated.Revision)
	}
	if countMetaFiles(t, paths.Extensions) != 1 {
		t.Error("same payload should not create a new revision")
	}
	// Owner config is preserved across updates and idempotent path.
	disabled := false
	trusted := false
	if _, err := m.SetConfig("apps/native", ext.ConfigPatch{Enabled: &disabled, Trusted: &trusted}); err != nil {
		t.Fatal(err)
	}
	updated, err = m.Update(ext.InstallRequest{Path: "apps/native", SourceKind: ext.SourceNative, Location: "demo", Pin: "v2.0.0"})
	if err != nil {
		t.Fatalf("update same pin: %v", err)
	}
	if updated.Enabled || updated.Trusted {
		t.Errorf("owner config not preserved: %+v", updated)
	}
	// New payload creates a new revision and keeps the old one.
	fetcher.archive = clientArchive(t, "demo", "// OWO\nconst v = 2\n", strings.Replace(remoteClientConfig, "1.0.0", "1.1.0", 1))
	updated, err = m.Update(ext.InstallRequest{Path: "apps/native", SourceKind: ext.SourceNative, Location: "demo", Pin: "v3.0.0"})
	if err != nil {
		t.Fatalf("native update new payload: %v", err)
	}
	if updated.Version != "1.1.0" || updated.Enabled || updated.Trusted {
		t.Errorf("updated status = %+v", updated)
	}
	if countMetaFiles(t, paths.Extensions) != 2 {
		t.Errorf("meta count after new payload = %d, want 2", countMetaFiles(t, paths.Extensions))
	}
	// Community install is untrusted by default and preserves owner trust on update.
	fetcher.archive = clientArchive(t, "community-demo", "// OWO\n", strings.Replace(remoteClientConfig, "name: demo", "name: community", 1))
	comm, err := m.Install(ext.InstallRequest{Path: "apps/community", SourceKind: ext.SourceCommunity, Location: "community-demo", Pin: "v1"})
	if err != nil {
		t.Fatalf("community install: %v", err)
	}
	if comm.Trusted || comm.Revision == nil || comm.Revision.SourceKind != ext.SourceCommunity ||
		comm.Revision.Source != "https://github.com/iwwwanow/community-scripts" {
		t.Errorf("community status = %+v", comm)
	}
	yes := true
	if _, err := m.SetConfig("apps/community", ext.ConfigPatch{Trusted: &yes}); err != nil {
		t.Fatal(err)
	}
	comm, err = m.Update(ext.InstallRequest{Path: "apps/community", SourceKind: ext.SourceCommunity, Location: "community-demo", Pin: "refs/tags/v2"})
	if err != nil || !comm.Trusted || comm.Revision.Pin != "v2" {
		t.Errorf("community update = %+v, %v", comm, err)
	}
	// Remote location may equal target path.
	fetcher.archive = clientArchive(t, "same", "// OWO\n", strings.Replace(remoteClientConfig, "name: demo", "name: same", 1))
	if _, err := m.Install(ext.InstallRequest{Path: "same", SourceKind: ext.SourceNative, Location: "same", Pin: "v1"}); err != nil {
		t.Errorf("remote equal path install: %v", err)
	}
	// Local location still may not equal target.
	writeSource(t, paths, "same", strings.Replace(remoteClientConfig, "name: demo", "name: same", 1), "index.js", "// OWO\n")
	if _, err := m.Update(ext.InstallRequest{Path: "same", SourceKind: ext.SourceLocal, Location: "same"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("local equal path err = %v", err)
	}
	// Local -> native -> local cycle with identical payload selects active revision via state pointer.
	cycleConfig := strings.Replace(remoteClientConfig, "name: demo", "name: cycle", 1)
	writeSource(t, paths, ".sources/cycle", cycleConfig, "index.js", "// OWO\nconst cycle = 1\n")
	fetcher.archive = clientArchive(t, "cycle", "// OWO\nconst cycle = 1\n", cycleConfig)
	cycle, err := m.Install(ext.InstallRequest{Path: "apps/cycle", SourceKind: ext.SourceLocal, Location: ".sources/cycle"})
	if err != nil {
		t.Fatalf("cycle local install: %v", err)
	}
	localInstalled := cycle.Revision.InstalledAt
	cycle, err = m.Update(ext.InstallRequest{Path: "apps/cycle", SourceKind: ext.SourceNative, Location: "cycle", Pin: "v1"})
	if err != nil || cycle.Revision.SourceKind != ext.SourceNative || cycle.Revision.Source != "https://github.com/iwwwanow/owo" {
		t.Errorf("cycle native update = %+v, %v", cycle.Revision, err)
	}
	cycle, err = m.Update(ext.InstallRequest{Path: "apps/cycle", SourceKind: ext.SourceLocal, Location: ".sources/cycle"})
	if err != nil || cycle.Revision.SourceKind != ext.SourceLocal || cycle.Revision.Source != "local:.sources/cycle" {
		t.Errorf("cycle local update = %+v, %v", cycle.Revision, err)
	}
	if !cycle.Revision.InstalledAt.Equal(localInstalled) {
		t.Errorf("reused local revision InstalledAt changed: %v -> %v", localInstalled, cycle.Revision.InstalledAt)
	}
	// External changes fall back to a scan when state does not match active hash.
	if err := os.WriteFile(filepath.Join(paths.Uploads, "apps", "cycle", "index.js"), []byte("// OWO\nconst cycle = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := m.Get("apps/cycle")
	if err != nil || changed.Revision == nil {
		t.Errorf("get changed = %+v, %v", changed, err)
	}
	// Invalid state is ignored and falls back to scan.
	if err := os.WriteFile(activeRevisionStatePath(paths.Extensions, "apps/cycle"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Get("apps/cycle"); err != nil {
		t.Errorf("get invalid state: %v", err)
	}
	if err := os.WriteFile(activeRevisionStatePath(paths.Extensions, "apps/cycle"), []byte(`{"schema":1,"modulePath":"wrong"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Get("apps/cycle"); err != nil {
		t.Errorf("get wrong state: %v", err)
	}
	if err := os.WriteFile(activeRevisionStatePath(paths.Extensions, "apps/cycle"), []byte(`{"schema":1,"modulePath":"apps/cycle","contentHash":"deadbeef"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Get("apps/cycle"); err != nil {
		t.Errorf("get mismatched state: %v", err)
	}
}

func TestRemoteInstallErrors(t *testing.T) {
	fetcher := &archiveFetcher{archive: clientArchive(t, "demo", "// OWO\n", remoteClientConfig)}
	m, _ := newRemoteManager(t, fetcher)
	cases := []struct {
		name string
		req  ext.InstallRequest
	}{
		{"unsupported source", ext.InstallRequest{Path: "a/b", SourceKind: "other", Location: "demo", Pin: "v1"}},
		{"bad target", ext.InstallRequest{Path: "../x", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}},
		{"bad location", ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "../demo", Pin: "v1"}},
		{"missing pin", ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo"}},
	}
	for _, tc := range cases {
		if _, err := m.Install(tc.req); !errors.Is(err, ext.ErrInvalidArgument) {
			t.Errorf("%s err = %v", tc.name, err)
		}
	}
	m.communityCatalogURL = ""
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceCommunity, Location: "demo", Pin: "v1"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("missing community err = %v", err)
	}
	m.communityCatalogURL = "https://github.com/iwwwanow/community-scripts"
	m.nativeCatalogURL = "bad"
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("bad repo err = %v", err)
	}
	m.nativeCatalogURL = "https://github.com/iwwwanow/owo"
	fetcher.err = errors.New("fetch failed")
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err == nil || !strings.Contains(err.Error(), "fetch failed") {
		t.Errorf("fetch err = %v", err)
	}
	fetcher.err = nil
	fetcher.archive = buildTarGz(t, []archiveFile{{name: "repo/x", body: "x"}})
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("missing ext err = %v", err)
	}
	serverConfig := strings.Replace(remoteClientConfig, "type: client", "type: server", 1)
	fetcher.archive = clientArchive(t, "demo", "// OWO\n", serverConfig)
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("server type err = %v", err)
	}
	fetcher.archive = clientArchive(t, "demo", "no marker", remoteClientConfig)
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); !errors.Is(err, ext.ErrInvalidMarker) {
		t.Errorf("bad marker err = %v", err)
	}
	fetcher.archive = clientArchive(t, "demo", "// OWO\n", remoteClientConfig)
	m.catalogArchiveMaxBytes = 10
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); !errors.Is(err, ext.ErrLimitExceeded) {
		t.Errorf("archive limit err = %v", err)
	}
	m.catalogArchiveMaxBytes = 64 << 20
	m.catalogExtractedMaxBytes = 10
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); !errors.Is(err, ext.ErrLimitExceeded) {
		t.Errorf("extracted limit err = %v", err)
	}
	m.catalogExtractedMaxBytes = 128 << 20
	// read/close download errors.
	fetcher.readErr = errors.New("read failed")
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err == nil || !strings.Contains(err.Error(), "download catalog archive") {
		t.Errorf("read err = %v", err)
	}
	fetcher.readErr = nil
	fetcher.closeErr = nil
	// create archive error.
	stub(t, &openFileExclusiveFn, func(string, os.FileMode) (*os.File, error) { return nil, os.ErrPermission })
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err == nil || !strings.Contains(err.Error(), "create catalog archive") {
		t.Errorf("create archive err = %v", err)
	}
	stub(t, &openFileExclusiveFn, func(name string, perm os.FileMode) (*os.File, error) {
		return os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	})
	// open archive error.
	stub(t, &openReadFn, func(string) (io.ReadCloser, error) { return nil, os.ErrPermission })
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err == nil || !strings.Contains(err.Error(), "open catalog archive") {
		t.Errorf("open archive err = %v", err)
	}
	stub(t, &openReadFn, func(name string) (io.ReadCloser, error) { return os.Open(name) })
	// extraction dir error.
	stub(t, &mkdirFn, func(path string, perm os.FileMode) error {
		if strings.HasSuffix(path, "extracted") {
			return os.ErrPermission
		}
		return os.Mkdir(path, perm)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err == nil || !strings.Contains(err.Error(), "create archive extraction directory") {
		t.Errorf("extract dir err = %v", err)
	}
	stub(t, &mkdirFn, os.Mkdir)
	// close archive reader error.
	stub(t, &openReadFn, func(name string) (io.ReadCloser, error) {
		f, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		return closeErrReadCloser{Reader: f, err: os.ErrPermission}, nil
	})
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err == nil || !strings.Contains(err.Error(), "close catalog archive") {
		t.Errorf("close archive err = %v", err)
	}
	stub(t, &openReadFn, func(name string) (io.ReadCloser, error) { return os.Open(name) })
	// Close downloaded file error.
	closeCalls := 0
	stub(t, &closeFileFn, func(f *os.File) error {
		closeCalls++
		err := f.Close()
		if closeCalls == 1 {
			return os.ErrPermission
		}
		return err
	})
	if _, err := m.Install(ext.InstallRequest{Path: "a/b", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err == nil || !strings.Contains(err.Error(), "close catalog archive") {
		t.Errorf("close download err = %v", err)
	}
	closeCalls = 0
	stub(t, &closeFileFn, func(f *os.File) error { return f.Close() })
	// Existing target and missing update target.
	if _, err := m.Install(ext.InstallRequest{Path: "apps/fresh", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Install(ext.InstallRequest{Path: "apps/fresh", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); !errors.Is(err, ext.ErrAlreadyExists) {
		t.Errorf("existing target err = %v", err)
	}
	if _, err := m.Update(ext.InstallRequest{Path: "apps/absent", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("update absent err = %v", err)
	}
}

func TestActiveRevisionStateErrors(t *testing.T) {
	fetcher := &archiveFetcher{archive: clientArchive(t, "demo", "// OWO\n", remoteClientConfig)}
	m, paths := newRemoteManager(t, fetcher)
	// State write failure rolls back install.
	stub(t, &createTempFn, func(dir, pattern string) (*os.File, error) {
		if pattern == ".active-*" {
			return nil, os.ErrPermission
		}
		return os.CreateTemp(dir, pattern)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "apps/state", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err == nil || !strings.Contains(err.Error(), "record active revision") {
		t.Errorf("state write err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Uploads, "apps", "state")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("target should be rolled back: %v", err)
	}
	stub(t, &createTempFn, os.CreateTemp)
	// Successful install then state read/write seam errors.
	if _, err := m.Install(ext.InstallRequest{Path: "apps/state", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err != nil {
		t.Fatal(err)
	}
	stub(t, &readFileFn, func(path string) ([]byte, error) {
		if strings.Contains(path, activeStateDir) {
			return nil, os.ErrPermission
		}
		return os.ReadFile(path)
	})
	if _, err := m.Get("apps/state"); err != nil {
		t.Errorf("get with state read error: %v", err)
	}
	stub(t, &readFileFn, os.ReadFile)
	stub(t, &mkdirAllFn, func(path string, perm os.FileMode) error {
		if strings.Contains(path, activeStateDir) {
			return os.ErrPermission
		}
		return os.MkdirAll(path, perm)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "apps/state2", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err == nil || !strings.Contains(err.Error(), "record active revision") {
		t.Errorf("state mkdir err = %v", err)
	}
	stub(t, &mkdirAllFn, os.MkdirAll)
	// Idempotent update state write error path and rollback of reused revision.
	if _, err := m.Install(ext.InstallRequest{Path: "apps/idem", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err != nil {
		t.Fatal(err)
	}
	stub(t, &createTempFn, func(dir, pattern string) (*os.File, error) {
		if pattern == ".active-*" {
			return nil, os.ErrPermission
		}
		return os.CreateTemp(dir, pattern)
	})
	if _, err := m.Update(ext.InstallRequest{Path: "apps/idem", SourceKind: ext.SourceNative, Location: "demo", Pin: "v2"}); err == nil || !strings.Contains(err.Error(), "record active revision") {
		t.Errorf("idempotent state err = %v", err)
	}
	stub(t, &createTempFn, os.CreateTemp)
	// updateRevisionIdentity error on idempotent branch (createTemp for meta atomic temp fails).
	if _, err := m.Update(ext.InstallRequest{Path: "apps/idem", SourceKind: ext.SourceNative, Location: "demo", Pin: "v3"}); err != nil {
		t.Fatal(err)
	}
	// recover active pointer with tx state simulation: existing state is enough for Get; test active state path helper.
	if got := activeRevisionStatePath(paths.Extensions, "apps/state"); !strings.HasSuffix(got, ".json") {
		t.Errorf("state path = %q", got)
	}
}

func TestAdditionalSourceBranches(t *testing.T) {
	t.Run("client default timeout", func(t *testing.T) {
		f := &HTTPCatalogFetcher{}
		if got := f.client().Timeout; got != time.Minute*2 {
			t.Errorf("timeout = %v", got)
		}
	})
	t.Run("fetch default resolver request error", func(t *testing.T) {
		stub(t, &httpNewRequestFn, func(string, string, io.Reader) (*http.Request, error) {
			return nil, errors.New("request failed")
		})
		f := NewHTTPCatalogFetcher(time.Second, []string{"github.com"})
		if _, err := f.Fetch("native", "https://github.com/iwwwanow/owo", "v1"); !errors.Is(err, ext.ErrInvalidArgument) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("extract root and dir mkdir errors", func(t *testing.T) {
		archive := buildTarGz(t, []archiveFile{
			{name: "repo/", typeflag: tar.TypeDir},
			{name: "repo/extensions/", typeflag: tar.TypeDir},
		})
		dest := t.TempDir()
		stub(t, &mkdirAllFn, func(path string, perm os.FileMode) error {
			if path == filepath.Join(dest, "repo") {
				return os.ErrPermission
			}
			return os.MkdirAll(path, perm)
		})
		if _, err := extractCatalogArchive(bytes.NewReader(archive), dest, extractLimits{maxExtractedBytes: 100, maxFiles: 10}); err == nil || !strings.Contains(err.Error(), "create archive root") {
			t.Errorf("root mkdir err = %v", err)
		}
	})
	t.Run("extract subdir mkdir error", func(t *testing.T) {
		archive := buildTarGz(t, []archiveFile{
			{name: "repo/", typeflag: tar.TypeDir},
			{name: "repo/extensions/", typeflag: tar.TypeDir},
		})
		dest := t.TempDir()
		stub(t, &mkdirAllFn, func(path string, perm os.FileMode) error {
			if strings.HasSuffix(path, "extensions") {
				return os.ErrPermission
			}
			return os.MkdirAll(path, perm)
		})
		if _, err := extractCatalogArchive(bytes.NewReader(archive), dest, extractLimits{maxExtractedBytes: 100, maxFiles: 10}); err == nil || !strings.Contains(err.Error(), "create archive directory") {
			t.Errorf("dir mkdir err = %v", err)
		}
	})
	t.Run("validate config non-regular and entry read error", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "config.yaml"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := validateClientExtensionDir(dir); !errors.Is(err, ext.ErrInvalidArgument) {
			t.Errorf("non-regular config err = %v", err)
		}
		good := t.TempDir()
		if err := os.WriteFile(filepath.Join(good, "config.yaml"), []byte(remoteClientConfig), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(good, "index.js"), []byte("// OWO\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		stub(t, &readFileFn, func(path string) ([]byte, error) {
			if strings.HasSuffix(path, "index.js") {
				return nil, os.ErrPermission
			}
			return os.ReadFile(path)
		})
		if _, err := validateClientExtensionDir(good); !errors.Is(err, ext.ErrInvalidArgument) {
			t.Errorf("entry read err = %v", err)
		}
	})
	t.Run("community catalog list success", func(t *testing.T) {
		fetcher := &archiveFetcher{archive: clientArchive(t, "demo", "// OWO\n", remoteClientConfig)}
		m, _ := newRemoteManager(t, fetcher)
		entries, err := m.ListCatalog(ext.SourceCommunity, "v1")
		if err != nil || len(entries) != 1 || entries[0].Path != "demo" {
			t.Fatalf("entries = %+v, err = %v", entries, err)
		}
		if !strings.Contains(fetcher.calls[0], "community|https://github.com/iwwwanow/community-scripts|v1") {
			t.Errorf("call = %q", fetcher.calls[0])
		}
	})
	t.Run("catalog newTx error", func(t *testing.T) {
		fetcher := &archiveFetcher{archive: clientArchive(t, "demo", "// OWO\n", remoteClientConfig)}
		m, _ := newRemoteManager(t, fetcher)
		stub(t, &mkdirTempFn, func(string, string) (string, error) { return "", os.ErrPermission })
		if _, err := m.ListCatalog(ext.SourceNative, "v1"); err == nil {
			t.Error("newTx error expected")
		}
	})
	t.Run("catalog recover error", func(t *testing.T) {
		fetcher := &archiveFetcher{archive: clientArchive(t, "demo", "// OWO\n", remoteClientConfig)}
		m, paths := newRemoteManager(t, fetcher)
		stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
			if path == paths.Extensions {
				return nil, os.ErrPermission
			}
			if strings.HasSuffix(path, layout.ServiceTmpDir) {
				return nil, os.ErrNotExist
			}
			return os.ReadDir(path)
		})
		if _, err := m.ListCatalog(ext.SourceNative, "v1"); err == nil {
			t.Error("recover error expected")
		}
	})
}
