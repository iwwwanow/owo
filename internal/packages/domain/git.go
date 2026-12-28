package domain

import (
	"net/url"
	"strings"
	"time"
)

// GitRepositoryConfig is one repository declared in the uploads root config.
type GitRepositoryConfig struct {
	Path      string
	OriginURL string
}

// GitRepositoryState is the worker projection of one repository.
type GitRepositoryState struct {
	Path          string
	OriginURL     string
	Head          string
	LastPullAt    time.Time
	LastAttemptAt time.Time
	Error         string
}

// GitPullCommand is one queued pull command claimed by the worker.
type GitPullCommand struct {
	ID        string
	Path      string
	OriginURL string
}

// GitPullResult is the outcome of one pull command reported by the worker.
type GitPullResult struct {
	ID          string
	Path        string
	Head        string
	Success     bool
	Error       string
	AttemptedAt time.Time
	PulledAt    time.Time
}

// ValidGitPath reports whether p is a safe uploads-relative repository path.
func ValidGitPath(p string) bool {
	if p == "" || strings.ContainsRune(p, '\\') || strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") {
		return false
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	for _, segment := range strings.Split(p, "/") {
		if segment == "" || segment == "." || segment == ".." || segment == ".git" {
			return false
		}
	}
	return true
}

// ValidGitOriginURL reports whether raw is an allowed owner-configured git
// remote URL or local path. Credentials and ext:: helpers are rejected; plain
// usernames are allowed only for SSH forms.
func ValidGitOriginURL(raw string) bool {
	if raw == "" || strings.TrimSpace(raw) != raw || strings.HasPrefix(raw, "-") {
		return false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "ext::") || strings.HasPrefix(lower, "fd::") {
		return false
	}
	if strings.Contains(raw, "://") {
		parsed, err := url.Parse(raw)
		if err != nil {
			return false
		}
		user := parsed.User
		scheme := strings.ToLower(parsed.Scheme)
		if scheme == "file" {
			if parsed.Host != "" || parsed.Path == "" || user != nil {
				return false
			}
		} else if parsed.Host == "" {
			return false
		}
		switch scheme {
		case "http", "https", "git", "file":
			if user != nil {
				return false
			}
		case "ssh":
			if user != nil {
				if _, hasPassword := user.Password(); hasPassword || strings.Contains(user.Username(), ":") || user.Username() == "" {
					return false
				}
			}
		default:
			return false
		}
		return true
	}
	if at := strings.Index(raw, "@"); at >= 0 {
		colon := strings.Index(raw[at+1:], ":")
		if colon <= 0 {
			return false
		}
		host, path := raw[at+1:at+1+colon], raw[at+1+colon+1:]
		if at == 0 || host == "" || path == "" || strings.Contains(raw[:at], ":") || strings.ContainsAny(raw[:at], "/ \\") {
			return false
		}
		return true
	}
	// Local filesystem path or relative mirror. A colon without a scheme or
	// scp-like user@ prefix is rejected because git would treat it as remote.
	if strings.Contains(raw, ":") {
		return false
	}
	return true
}
