package domain

import (
	"errors"
	"slices"
	"strings"
)

// ErrInvalidRequestPath reports a malformed request path.
var ErrInvalidRequestPath = errors.New("invalid request path")

// ValidateRequestPath checks that an HTTP/request path starts with "/" and has
// no unsafe, empty or dot segments, backslash, query/fragment/NUL characters or
// control bytes.
func ValidateRequestPath(p string) error {
	if p == "" || p[0] != '/' {
		return ErrInvalidRequestPath
	}
	if strings.ContainsAny(p, "\\\x00?#") {
		return ErrInvalidRequestPath
	}
	if p == "/" {
		return nil
	}
	if strings.HasSuffix(p, "/") {
		return ErrInvalidRequestPath
	}
	for _, seg := range strings.Split(p[1:], "/") {
		if seg == "" || seg == "." || seg == ".." {
			return ErrInvalidRequestPath
		}
		for _, r := range seg {
			if r < 0x20 || r == 0x7f {
				return ErrInvalidRequestPath
			}
		}
	}
	return nil
}

const (
	MetaDirName      = ".meta"
	ServiceTmpDir    = ".owo.tmp"
	PreviewMaxLength = 50
)

// IsServiceTmpPath reports whether a slash-separated path is the reserved
// service staging directory or lies below it.
func IsServiceTmpPath(rel string) bool {
	return rel == ServiceTmpDir || len(rel) > len(ServiceTmpDir) && rel[:len(ServiceTmpDir)+1] == ServiceTmpDir+"/"
}

// IsSensitiveUploadName reports whether a file name is a secret env file that
// must never be served to clients or included in backups/scans.
func IsSensitiveUploadName(name string) bool {
	return name == ".env" || (len(name) > len(".env.") && name[:len(".env.")] == ".env.")
}

// IsSensitiveUploadPath reports whether any path segment is a secret env file.
func IsSensitiveUploadPath(rel string) bool {
	for _, segment := range strings.Split(rel, "/") {
		if IsSensitiveUploadName(segment) {
			return true
		}
	}
	return false
}

const (
	StaticHtmlName  = "index.html"
	StaticMdName    = "index.md"
	StaticCssName   = "index.css"
	StaticJsName    = "index.js"
	StaticCoverName = "cover"

	StaticHeaderMdName   = "header.md"
	StaticHeaderHtmlName = "header.html"
	StaticFooterMdName   = "footer.md"
	StaticFooterHtmlName = "footer.html"
)

const (
	ConfigFileJSON = "config.json"
	ConfigFileYAML = "config.yaml"
	ConfigFileYML  = "config.yml"
)

// ConfigFileNames lists the supported uploads root config files in priority
// order.
var ConfigFileNames = []string{ConfigFileJSON, ConfigFileYAML, ConfigFileYML}

// IsConfigFile reports whether name is one of the reserved root config names.
func IsConfigFile(name string) bool {
	return slices.Contains(ConfigFileNames, name)
}
