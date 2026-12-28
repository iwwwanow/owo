package domain

import "testing"

func TestValidGitPath(t *testing.T) {
	valid := []string{"repo", "projects/demo", "my repo", "имена/проект", ".hidden-ok"}
	for _, path := range valid {
		if !ValidGitPath(path) {
			t.Errorf("ValidGitPath(%q) = false, want true", path)
		}
	}
	invalid := []string{"", "/repo", "repo/", "a//b", ".", "..", "a/../b", "a\\b", ".git", "a/.git/b", "a\nb"}
	for _, path := range invalid {
		if ValidGitPath(path) {
			t.Errorf("ValidGitPath(%q) = true, want false", path)
		}
	}
}

func TestValidGitOriginURL(t *testing.T) {
	valid := []string{
		"https://github.com/iwwwanow/owo.git",
		"http://example.test/repo.git",
		"ssh://git@github.com/iwwwanow/owo.git",
		"ssh://github.com/iwwwanow/owo.git",
		"git@github.com:iwwwanow/owo.git",
		"git://example.test/repo.git",
		"file:///tmp/repo.git",
		"/tmp/local-repo",
		"../local-repo",
		"user@host:path",
	}
	for _, raw := range valid {
		if !ValidGitOriginURL(raw) {
			t.Errorf("ValidGitOriginURL(%q) = false, want true", raw)
		}
	}
	invalid := []string{
		"",
		" https://example.test/repo.git",
		"-uftp",
		"ext::sh -c evil",
		"EXT::helper",
		"fd::3",
		"https://user:pass@example.test/repo.git",
		"https://user@example.test/repo.git",
		"ssh://git:pass@example.test/repo.git",
		"ssh://:pass@example.test/repo.git",
		"ssh://user:pass@example.test/repo.git",
		"ftp://example.test/repo.git",
		"https:///repo.git",
		"https://%zz",
		"file://host/path",
		"file://",
		"file://user@/path",
		"ssh://git@",
		"@host:path",
		"host:path",
		"user@host",
		"user@host:",
		"us:er@host:path",
		"us/er@host:path",
		"repo\npath",
	}
	for _, raw := range invalid {
		if ValidGitOriginURL(raw) {
			t.Errorf("ValidGitOriginURL(%q) = true, want false", raw)
		}
	}
}
