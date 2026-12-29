package extensions

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/iwwwanow/owo/internal/packages/config"
	ext "github.com/iwwwanow/owo/internal/packages/extensions"
)

var (
	commitPinPattern       = regexp.MustCompile(`^[0-9a-f]{40}$`)
	tagSegmentPattern      = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	locationSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// CatalogFetcher retrieves a catalog archive for a source and pin.
type CatalogFetcher interface {
	Fetch(sourceKind, repoURL, pin string) (io.ReadCloser, error)
}

// HTTPCatalogFetcher downloads GitHub repository archives over HTTPS with a
// bounded redirect policy.
type HTTPCatalogFetcher struct {
	Timeout      time.Duration
	AllowedHosts []string
	ResolveURL   func(repoURL, pin string) (string, error)
	Transport    http.RoundTripper
}

// DefaultCatalogRedirectHosts are the hosts a GitHub archive may redirect to.
var DefaultCatalogRedirectHosts = []string{"github.com", "codeload.github.com"}

// NewHTTPCatalogFetcher creates a fetcher with production defaults.
func NewHTTPCatalogFetcher(timeout time.Duration, allowedHosts []string) *HTTPCatalogFetcher {
	if timeout <= 0 {
		timeout = config.DefaultCatalogHTTPTimeout
	}
	if len(allowedHosts) == 0 {
		allowedHosts = DefaultCatalogRedirectHosts
	}
	return &HTTPCatalogFetcher{Timeout: timeout, AllowedHosts: append([]string{}, allowedHosts...)}
}

func catalogHostAllowed(rawHost, rawPort string, allowedHosts []string) bool {
	host := strings.ToLower(rawHost)
	hostPort := host
	if rawPort != "" {
		hostPort = host + ":" + rawPort
	}
	for _, allowed := range allowedHosts {
		entry := strings.ToLower(strings.TrimSpace(allowed))
		if strings.Contains(entry, ":") {
			if entry == hostPort {
				return true
			}
			continue
		}
		if entry == host && (rawPort == "" || rawPort == "443") {
			return true
		}
	}
	return false
}

func (f *HTTPCatalogFetcher) client() *http.Client {
	timeout := f.Timeout
	if timeout <= 0 {
		timeout = config.DefaultCatalogHTTPTimeout
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: f.Transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 5 {
				return errors.New("too many redirects")
			}
			if req.URL == nil || req.URL.Scheme != "https" || req.URL.User != nil {
				return fmt.Errorf("redirect must be https without credentials")
			}
			if !catalogHostAllowed(req.URL.Hostname(), req.URL.Port(), f.AllowedHosts) {
				return fmt.Errorf("redirect host %q is not allowed", req.URL.Host)
			}
			return nil
		},
	}
}

func (f *HTTPCatalogFetcher) checkInitialURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" {
		return fmt.Errorf("%w: invalid catalog archive URL", ext.ErrInvalidArgument)
	}
	if !catalogHostAllowed(u.Hostname(), u.Port(), f.AllowedHosts) {
		return fmt.Errorf("%w: catalog archive host %q is not allowed", ext.ErrInvalidArgument, u.Host)
	}
	return nil
}

// Fetch downloads the archive for sourceKind/repoURL at pin.
func (f *HTTPCatalogFetcher) Fetch(_, repoURL, pin string) (io.ReadCloser, error) {
	resolve := f.ResolveURL
	if resolve == nil {
		resolve = BuildCatalogArchiveURL
	}
	target, err := resolve(repoURL, pin)
	if err != nil {
		return nil, err
	}
	if err := f.checkInitialURL(target); err != nil {
		return nil, err
	}
	req, err := httpNewRequestFn(http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid catalog archive URL", ext.ErrInvalidArgument)
	}
	resp, err := f.client().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("%w: catalog archive not found at pin %q", ext.ErrNotFound, pin)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("catalog archive request failed with status %d", resp.StatusCode)
	}
	return resp.Body, nil
}

// BuildCatalogArchiveURL builds the GitHub archive URL for a canonical repo
// URL and pin (tag or full commit SHA).
func BuildCatalogArchiveURL(repoURL, pin string) (string, error) {
	canonical, err := config.ParseCatalogURL(repoURL)
	if err != nil || canonical == "" {
		return "", fmt.Errorf("%w: invalid catalog repository URL", ext.ErrInvalidArgument)
	}
	pin, err = normalizePin(pin)
	if err != nil {
		return "", err
	}
	parts := strings.Split(strings.TrimPrefix(canonical, "https://github.com/"), "/")
	base := "https://github.com/" + parts[0] + "/" + parts[1]
	if commitPinPattern.MatchString(pin) {
		return base + "/archive/" + pin + ".tar.gz", nil
	}
	return base + "/archive/refs/tags/" + pin + ".tar.gz", nil
}

func normalizePin(raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("%w: pin is required for catalog sources", ext.ErrInvalidArgument)
	}
	if raw != strings.TrimSpace(raw) {
		return "", fmt.Errorf("%w: invalid pin %q", ext.ErrInvalidArgument, raw)
	}
	if strings.HasPrefix(raw, "refs/heads/") || (strings.HasPrefix(raw, "refs/") && !strings.HasPrefix(raw, "refs/tags/")) {
		return "", fmt.Errorf("%w: pin must be a tag or commit", ext.ErrInvalidArgument)
	}
	if commitPinPattern.MatchString(raw) {
		return raw, nil
	}
	tag := strings.TrimPrefix(raw, "refs/tags/")
	if tag == "" || strings.HasPrefix(tag, "/") || strings.HasSuffix(tag, "/") || strings.Contains(tag, "//") {
		return "", fmt.Errorf("%w: invalid pin %q", ext.ErrInvalidArgument, raw)
	}
	for _, segment := range strings.Split(tag, "/") {
		if segment == "" || segment == "." || segment == ".." || !tagSegmentPattern.MatchString(segment) {
			return "", fmt.Errorf("%w: invalid pin %q", ext.ErrInvalidArgument, raw)
		}
	}
	return tag, nil
}

func validateCatalogLocation(location string) error {
	if location == "" || strings.HasPrefix(location, "/") || strings.HasSuffix(location, "/") || strings.Contains(location, "//") || strings.Contains(location, `\`) || strings.ContainsRune(location, 0) {
		return fmt.Errorf("%w: invalid catalog location %q", ext.ErrInvalidArgument, location)
	}
	for _, segment := range strings.Split(location, "/") {
		if segment == "" || segment == "." || segment == ".." || !locationSegmentPattern.MatchString(segment) {
			return fmt.Errorf("%w: invalid catalog location %q", ext.ErrInvalidArgument, location)
		}
	}
	return nil
}

type extractLimits struct {
	maxExtractedBytes int64
	maxFiles          int64
}

func extractCatalogArchive(archive io.Reader, destDir string, limits extractLimits) (string, error) {
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return "", fmt.Errorf("%w: invalid archive: %v", ext.ErrInvalidArgument, err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	root := ""
	seen := make(map[string]bool)
	fileCount := int64(0)
	extractedBytes := int64(0)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("%w: invalid archive: %v", ext.ErrInvalidArgument, err)
		}
		switch hdr.Typeflag {
		case tar.TypeDir, tar.TypeReg, tar.TypeRegA:
		default:
			return "", fmt.Errorf("%w: unsupported archive entry type %d for %q", ext.ErrInvalidArgument, hdr.Typeflag, hdr.Name)
		}
		name := hdr.Name
		if name == "" || strings.HasPrefix(name, "/") || strings.ContainsRune(name, 0) || strings.Contains(name, `\`) {
			return "", fmt.Errorf("%w: invalid archive path %q", ext.ErrInvalidArgument, name)
		}
		trimmed := strings.TrimSuffix(name, "/")
		parts := strings.Split(trimmed, "/")
		for _, segment := range parts {
			if segment == "" || segment == "." || segment == ".." {
				return "", fmt.Errorf("%w: invalid archive path %q", ext.ErrInvalidArgument, name)
			}
		}
		if root == "" {
			root = parts[0]
		}
		if parts[0] != root {
			return "", fmt.Errorf("%w: archive has multiple roots", ext.ErrInvalidArgument)
		}
		if len(parts) == 1 {
			if hdr.Typeflag != tar.TypeDir {
				return "", fmt.Errorf("%w: archive root must be a directory", ext.ErrInvalidArgument)
			}
			if err := mkdirAllFn(filepath.Join(destDir, parts[0]), 0o755); err != nil {
				return "", fmt.Errorf("create archive root: %w", err)
			}
			continue
		}
		rel := strings.Join(parts, "/")
		if seen[rel] {
			return "", fmt.Errorf("%w: duplicate archive path %q", ext.ErrInvalidArgument, name)
		}
		seen[rel] = true
		target := filepath.Join(destDir, filepath.FromSlash(rel))
		if hdr.Typeflag == tar.TypeDir {
			if err := mkdirAllFn(target, 0o755); err != nil {
				return "", fmt.Errorf("create archive directory: %w", err)
			}
			continue
		}
		fileCount++
		if fileCount > limits.maxFiles {
			return "", fmt.Errorf("%w: archive file limit exceeded", ext.ErrLimitExceeded)
		}
		if extractedBytes+hdr.Size > limits.maxExtractedBytes {
			return "", fmt.Errorf("%w: archive extracted size limit exceeded", ext.ErrLimitExceeded)
		}
		if err := mkdirAllFn(filepath.Dir(target), 0o755); err != nil {
			return "", fmt.Errorf("create archive parent: %w", err)
		}
		f, err := openFileExclusiveFn(target, 0o644)
		if err != nil {
			return "", fmt.Errorf("create archive file: %w", err)
		}
		written, copyErr := io.Copy(f, tr)
		closeErr := closeFileFn(f)
		if copyErr != nil {
			return "", fmt.Errorf("%w: invalid archive entry: %v", ext.ErrInvalidArgument, copyErr)
		}
		if closeErr != nil {
			return "", fmt.Errorf("close archive file: %w", closeErr)
		}
		extractedBytes += written
	}
	if root == "" {
		return "", fmt.Errorf("%w: empty archive", ext.ErrInvalidArgument)
	}
	return filepath.Join(destDir, root), nil
}

type resolvedSource struct {
	sourceDir string
	sourceURL string
	location  string
	pin       string
}

func (m *Manager) resolveExtensionSourceLocked(req ext.InstallRequest, txDir string) (resolvedSource, error) {
	if req.SourceKind == ext.SourceLocal {
		sourceFull, err := resolveSource(m.paths.Uploads, req)
		if err != nil {
			return resolvedSource{}, err
		}
		return resolvedSource{
			sourceDir: sourceFull,
			sourceURL: "local:" + req.Location,
			location:  req.Location,
			pin:       req.Pin,
		}, nil
	}
	if err := validateCatalogLocation(req.Location); err != nil {
		return resolvedSource{}, err
	}
	pin, err := normalizePin(req.Pin)
	if err != nil {
		return resolvedSource{}, err
	}
	repoURL := m.nativeCatalogURL
	if req.SourceKind == ext.SourceCommunity {
		if m.communityCatalogURL == "" {
			return resolvedSource{}, fmt.Errorf("%w: community catalog is not configured", ext.ErrInvalidArgument)
		}
		repoURL = m.communityCatalogURL
	}
	canonicalURL, err := config.ParseCatalogURL(repoURL)
	if err != nil || canonicalURL == "" {
		return resolvedSource{}, fmt.Errorf("%w: invalid catalog repository URL", ext.ErrInvalidArgument)
	}
	body, err := m.catalogFetcher.Fetch(req.SourceKind, canonicalURL, pin)
	if err != nil {
		return resolvedSource{}, err
	}
	root, err := m.downloadCatalogArchiveLocked(body, txDir)
	if err != nil {
		return resolvedSource{}, err
	}
	sourceFull, err := archiveExtensionDir(root, req.Location)
	if err != nil {
		return resolvedSource{}, err
	}
	return resolvedSource{
		sourceDir: sourceFull,
		sourceURL: canonicalURL,
		location:  "extensions/" + req.Location,
		pin:       pin,
	}, nil
}

func (m *Manager) downloadCatalogArchiveLocked(body io.ReadCloser, txDir string) (string, error) {
	archivePath := filepath.Join(txDir, "archive.tar.gz")
	archiveFile, err := openFileExclusiveFn(archivePath, 0o600)
	if err != nil {
		_ = body.Close()
		return "", fmt.Errorf("create catalog archive: %w", err)
	}
	written, copyErr := io.Copy(archiveFile, io.LimitReader(body, m.catalogArchiveMaxBytes+1))
	closeArchiveErr := closeFileFn(archiveFile)
	_ = body.Close()
	if copyErr != nil {
		return "", fmt.Errorf("download catalog archive: %w", copyErr)
	}
	if closeArchiveErr != nil {
		return "", fmt.Errorf("close catalog archive: %w", closeArchiveErr)
	}
	if written > m.catalogArchiveMaxBytes {
		return "", fmt.Errorf("%w: catalog archive size limit exceeded", ext.ErrLimitExceeded)
	}
	archiveReader, err := openReadFn(archivePath)
	if err != nil {
		return "", fmt.Errorf("open catalog archive: %w", err)
	}
	extractedDir := filepath.Join(txDir, "extracted")
	if err := mkdirFn(extractedDir, 0o700); err != nil {
		_ = archiveReader.Close()
		return "", fmt.Errorf("create archive extraction directory: %w", err)
	}
	root, err := extractCatalogArchive(archiveReader, extractedDir, extractLimits{
		maxExtractedBytes: m.catalogExtractedMaxBytes,
		maxFiles:          m.catalogMaxFiles,
	})
	closeReadErr := archiveReader.Close()
	if err != nil {
		return "", err
	}
	if closeReadErr != nil {
		return "", fmt.Errorf("close catalog archive: %w", closeReadErr)
	}
	return root, nil
}

func (m *Manager) fetchAndListCatalogLocked(sourceKind, rawPin string) ([]ext.CatalogEntry, error) {
	if sourceKind != ext.SourceNative && sourceKind != ext.SourceCommunity {
		return nil, fmt.Errorf("%w: catalog source must be native or community", ext.ErrInvalidArgument)
	}
	pin, err := normalizePin(rawPin)
	if err != nil {
		return nil, err
	}
	repoURL := m.nativeCatalogURL
	if sourceKind == ext.SourceCommunity {
		if m.communityCatalogURL == "" {
			return nil, fmt.Errorf("%w: community catalog is not configured", ext.ErrInvalidArgument)
		}
		repoURL = m.communityCatalogURL
	}
	canonicalURL, err := config.ParseCatalogURL(repoURL)
	if err != nil || canonicalURL == "" {
		return nil, fmt.Errorf("%w: invalid catalog repository URL", ext.ErrInvalidArgument)
	}
	body, err := m.catalogFetcher.Fetch(sourceKind, canonicalURL, pin)
	if err != nil {
		return nil, err
	}
	txDir, err := m.newTx()
	if err != nil {
		_ = body.Close()
		return nil, err
	}
	defer func() {
		_ = removeAllFn(txDir)
		cleanupTmpRoot(m.paths.Uploads)
	}()
	root, err := m.downloadCatalogArchiveLocked(body, txDir)
	if err != nil {
		return nil, err
	}
	entries, err := listCatalogEntries(root)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, nil
}

// ListCatalog returns extensions available in a remote catalog source.
func (m *Manager) ListCatalog(sourceKind, pin string) ([]ext.CatalogEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.recoverLocked(); err != nil {
		return nil, err
	}
	return m.fetchAndListCatalogLocked(sourceKind, pin)
}

func validateClientExtensionDir(dir string) (ext.ParsedConfig, error) {
	configPath := filepath.Join(dir, "config.yaml")
	data, err := readConfigFile(configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ext.ParsedConfig{}, fmt.Errorf("%w: extension config.yaml not found", ext.ErrNotFound)
		}
		return ext.ParsedConfig{}, fmt.Errorf("%w: extension config.yaml: %v", ext.ErrInvalidArgument, err)
	}
	parsed, err := ext.ParseConfig(data)
	if err != nil {
		return ext.ParsedConfig{}, err
	}
	if parsed.Manifest.Type != ext.TypeClient {
		return ext.ParsedConfig{}, fmt.Errorf("%w: catalog source supports only client extensions, got %q", ext.ErrInvalidArgument, parsed.Manifest.Type)
	}
	entry, _ := ext.EntryFile(parsed.Manifest.Type)
	entryPath := filepath.Join(dir, entry)
	info, err := lstatFn(entryPath)
	if err != nil {
		return ext.ParsedConfig{}, fmt.Errorf("%w: entry file not found", ext.ErrNotFound)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return ext.ParsedConfig{}, fmt.Errorf("%w: entry file must be a regular file", ext.ErrInvalidManifest)
	}
	entryData, err := readFileFn(entryPath)
	if err != nil {
		return ext.ParsedConfig{}, fmt.Errorf("%w: read entry file: %v", ext.ErrInvalidArgument, err)
	}
	if err := ext.CheckMarker(entryData, parsed.Manifest.Type); err != nil {
		return ext.ParsedConfig{}, err
	}
	return parsed, nil
}

func archiveExtensionDir(root, location string) (string, error) {
	if err := validateCatalogLocation(location); err != nil {
		return "", err
	}
	catalogDir := filepath.Join(root, "extensions")
	if info, err := lstatFn(catalogDir); err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", fmt.Errorf("%w: catalog extensions directory not found", ext.ErrNotFound)
	}
	dir := filepath.Join(catalogDir, filepath.FromSlash(location))
	info, err := lstatFn(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%w: extension %q not found in catalog", ext.ErrNotFound, location)
		}
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", fmt.Errorf("%w: extension %q is not a directory", ext.ErrInvalidArgument, location)
	}
	return dir, nil
}

func listCatalogEntries(root string) ([]ext.CatalogEntry, error) {
	catalogDir := filepath.Join(root, "extensions")
	info, err := lstatFn(catalogDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: catalog extensions directory not found", ext.ErrNotFound)
		}
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, fmt.Errorf("%w: catalog extensions directory not found", ext.ErrNotFound)
	}
	var entries []ext.CatalogEntry
	var walk func(relDir string) error
	walk = func(relDir string) error {
		dir := catalogDir
		if relDir != "" {
			dir = filepath.Join(catalogDir, filepath.FromSlash(relDir))
		}
		dirEntries, err := readDirFn(dir)
		if err != nil {
			return err
		}
		for _, entry := range dirEntries {
			if strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			rel := entry.Name()
			if relDir != "" {
				rel = relDir + "/" + entry.Name()
			}
			full := filepath.Join(dir, entry.Name())
			fi, err := lstatFn(full)
			if err != nil {
				return err
			}
			if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
				continue
			}
			configPath := filepath.Join(full, "config.yaml")
			if _, err := lstatFn(configPath); err == nil {
				catalogEntry := ext.CatalogEntry{Path: rel}
				parsed, parseErr := validateClientExtensionDir(full)
				if parseErr != nil {
					catalogEntry.Error = parseErr.Error()
				} else {
					catalogEntry.Name = parsed.Manifest.Name
					catalogEntry.Description = parsed.Manifest.Description
					catalogEntry.Type = parsed.Manifest.Type
					catalogEntry.Version = parsed.Manifest.Version
					catalogEntry.APIVersion = parsed.Manifest.APIVersion
				}
				entries = append(entries, catalogEntry)
				continue
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if err := walk(rel); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(""); err != nil {
		return nil, err
	}
	return entries, nil
}
