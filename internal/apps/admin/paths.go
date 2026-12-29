package admin

import (
	"fmt"
	"strings"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

const (
	adminTempPrefix = ".owo-admin-tmp-"
	tempStaleAge    = time.Hour
)

func validateRelativePath(rel string) error {
	if rel == "" {
		return fmt.Errorf("%w: empty path", ErrInvalidPath)
	}
	if strings.HasPrefix(rel, "/") {
		return fmt.Errorf("%w: absolute paths are not allowed", ErrInvalidPath)
	}
	if strings.ContainsAny(rel, "\\\x00") {
		return fmt.Errorf("%w: unsafe character", ErrInvalidPath)
	}
	if strings.HasSuffix(rel, "/") {
		return fmt.Errorf("%w: trailing slash", ErrInvalidPath)
	}
	for _, segment := range strings.Split(rel, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return fmt.Errorf("%w: invalid segment", ErrInvalidPath)
		}
		for _, r := range segment {
			if r < 0x20 || r == 0x7f {
				return fmt.Errorf("%w: control character", ErrInvalidPath)
			}
		}
	}
	return nil
}

func validateUploadsPath(rel string) error {
	if err := validateRelativePath(rel); err != nil {
		return err
	}
	if domain.IsServiceTmpPath(rel) {
		return fmt.Errorf("%w: service tmp is reserved", ErrInvalidPath)
	}
	for _, segment := range strings.Split(rel, "/") {
		if segment == ".git" {
			return fmt.Errorf("%w: .git is reserved", ErrInvalidPath)
		}
		if strings.HasPrefix(segment, adminTempPrefix) {
			return fmt.Errorf("%w: admin temp is reserved", ErrInvalidPath)
		}
	}
	return nil
}

func validatePathOrRoot(rel string) error {
	if rel == "" {
		return nil
	}
	return validateUploadsPath(rel)
}

func shouldHideEntry(rel string, name string) bool {
	if name == "" || name == "." || name == ".." {
		return true
	}
	if name == ".git" || strings.HasPrefix(name, adminTempPrefix) {
		return true
	}
	if rel == "" && name == domain.ServiceTmpDir {
		return true
	}
	for _, segment := range strings.Split(rel, "/") {
		if segment == ".git" {
			return true
		}
	}
	return rel == domain.ServiceTmpDir
}

func parentAndBase(rel string) (string, string) {
	idx := strings.LastIndex(rel, "/")
	if idx < 0 {
		return "", rel
	}
	return rel[:idx], rel[idx+1:]
}

func joinServerPath(base, name string) string {
	if base == "/" {
		return "/" + name
	}
	if base == "" {
		return name
	}
	if strings.HasSuffix(base, "/") {
		return base + name
	}
	return base + "/" + name
}

func withinRoot(root, p string) bool {
	return p == root || strings.HasPrefix(p, root+"/")
}

func relativeServerPath(baseDir, target string) string {
	base := splitServerPath(baseDir)
	dest := splitServerPath(target)
	common := 0
	for common < len(base) && common < len(dest) && base[common] == dest[common] {
		common++
	}
	parts := make([]string, 0, len(base)-common+len(dest)-common)
	for i := common; i < len(base); i++ {
		parts = append(parts, "..")
	}
	parts = append(parts, dest[common:]...)
	if len(parts) == 0 {
		return "."
	}
	return strings.Join(parts, "/")
}

func splitServerPath(p string) []string {
	trimmed := strings.Trim(p, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}
