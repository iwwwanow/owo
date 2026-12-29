package admin

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateRelativePath(t *testing.T) {
	valid := []string{"a", "dir/file.txt", ".meta/index.md", "файл.txt"}
	for _, p := range valid {
		if err := validateRelativePath(p); err != nil {
			t.Errorf("validateRelativePath(%q) = %v", p, err)
		}
	}
	invalid := []string{
		"", "/abs", "a/", "a//b", ".", "..", "a/./b", "a/../b", `a\b`, "a\x00b",
		"a\nb", "a\x7fb",
	}
	for _, p := range invalid {
		if err := validateRelativePath(p); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("validateRelativePath(%q) = %v, want ErrInvalidPath", p, err)
		}
	}
}

func TestValidateUploadsPathAndRoot(t *testing.T) {
	if err := validateUploadsPath("dir/.owo.tmp"); err != nil {
		t.Errorf("nested .owo.tmp should be allowed: %v", err)
	}
	for _, p := range []string{".owo.tmp", ".owo.tmp/x", "a/.git/config", ".git", ".owo-admin-tmp-abc", "dir/.owo-admin-tmp-x"} {
		if err := validateUploadsPath(p); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("validateUploadsPath(%q) = %v, want ErrInvalidPath", p, err)
		}
	}
	if err := validatePathOrRoot(""); err != nil {
		t.Errorf("validatePathOrRoot root = %v", err)
	}
	if err := validatePathOrRoot(".git"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("validatePathOrRoot .git = %v", err)
	}
}

func TestShouldHideEntry(t *testing.T) {
	cases := []struct {
		rel  string
		name string
		want bool
	}{
		{"", "", true},
		{"", ".", true},
		{"", "..", true},
		{"", ".git", true},
		{"", ".owo-admin-tmp-1", true},
		{"", ".owo.tmp", true},
		{"dir", ".owo.tmp", false},
		{"a/.git", "file", true},
		{"", "visible", false},
		{"dir", "visible", false},
	}
	for _, tc := range cases {
		if got := shouldHideEntry(tc.rel, tc.name); got != tc.want {
			t.Errorf("shouldHideEntry(%q, %q) = %v, want %v", tc.rel, tc.name, got, tc.want)
		}
	}
}

func TestPathHelpers(t *testing.T) {
	cases := []struct {
		base, name, want string
	}{
		{"/", "x", "/x"},
		{"", "x", "x"},
		{"/root/", "x", "/root/x"},
		{"/root", "x", "/root/x"},
	}
	for _, tc := range cases {
		if got := joinServerPath(tc.base, tc.name); got != tc.want {
			t.Errorf("joinServerPath(%q, %q) = %q, want %q", tc.base, tc.name, got, tc.want)
		}
	}
	if p, b := parentAndBase("file"); p != "" || b != "file" {
		t.Errorf("parentAndBase(file) = %q %q", p, b)
	}
	if p, b := parentAndBase("dir/file"); p != "dir" || b != "file" {
		t.Errorf("parentAndBase(dir/file) = %q %q", p, b)
	}
	if !withinRoot("/root", "/root") || !withinRoot("/root", "/root/a") || withinRoot("/root", "/root2/a") {
		t.Error("withinRoot mismatch")
	}
	if got := relativeServerPath("/root", "/root/file"); got != "file" {
		t.Errorf("relative same root = %q", got)
	}
	if got := relativeServerPath("/root/dir", "/root/file"); got != "../file" {
		t.Errorf("relative parent = %q", got)
	}
	if got := relativeServerPath("/root/file", "/root/file"); got != "." {
		t.Errorf("relative self = %q", got)
	}
	if got := relativeServerPath("/", "/a/b"); got != "a/b" {
		t.Errorf("relative root = %q", got)
	}
	if got := splitServerPath("/a/b"); strings.Join(got, ",") != "a,b" {
		t.Errorf("splitServerPath = %v", got)
	}
}
