package config

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	EnvCommunityCatalogURL      = "OWO_COMMUNITY_CATALOG_URL"
	EnvCatalogArchiveMaxBytes   = "CATALOG_ARCHIVE_MAX_BYTES"
	EnvCatalogExtractedMaxBytes = "CATALOG_EXTRACTED_MAX_BYTES"
	EnvCatalogMaxFiles          = "CATALOG_MAX_FILES"
	EnvCatalogHTTPTimeout       = "CATALOG_HTTP_TIMEOUT"

	DefaultNativeCatalogURL               = "https://github.com/iwwwanow/owo"
	DefaultCatalogArchiveMaxBytes   int64 = 64 << 20
	DefaultCatalogExtractedMaxBytes int64 = 128 << 20
	DefaultCatalogMaxFiles          int64 = 10000
	DefaultCatalogHTTPTimeout             = 2 * time.Minute
)

var githubRepoPartPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// ParseCatalogURL validates a public GitHub repository URL and returns its
// canonical form (no trailing slash).
func ParseCatalogURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", fmt.Errorf("invalid catalog URL %q: expected https://github.com/<owner>/<repo>", raw)
	}
	escaped := strings.TrimSuffix(u.EscapedPath(), "/")
	if escaped == "" || strings.Contains(escaped, "%") || strings.Contains(escaped, "\\") {
		return "", fmt.Errorf("invalid catalog URL %q: expected https://github.com/<owner>/<repo>", raw)
	}
	parts := strings.Split(strings.TrimPrefix(escaped, "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || parts[0] == "." || parts[0] == ".." || parts[1] == "." || parts[1] == ".." {
		return "", fmt.Errorf("invalid catalog URL %q: expected https://github.com/<owner>/<repo>", raw)
	}
	if !githubRepoPartPattern.MatchString(parts[0]) || !githubRepoPartPattern.MatchString(parts[1]) {
		return "", fmt.Errorf("invalid catalog URL %q: expected https://github.com/<owner>/<repo>", raw)
	}
	return "https://github.com/" + parts[0] + "/" + parts[1], nil
}
