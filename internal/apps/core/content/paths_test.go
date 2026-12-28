package content

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTransliterateToLatin(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Привет мир", "Privet mir"},
		{"O'Brien", "OBrien"},
		{"ёЁ йЙ щЩ ъь", "ioIo iI shchShch "},
		{"test/путь с пробелом", "test/put s probelom"},
		{"user@example.com", "user@example.com"},
		{"100%", "100%"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := TransliterateToLatin(tc.in); got != tc.want {
			t.Errorf("TransliterateToLatin(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestTransliteratePathSegments(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"photo.png", "photo.png"},
		{"dir/файл 1.jpg", "dir/fail%201.jpg"},
		{"/dir/файл.jpg", "/dir/fail.jpg"},
		{"a//b", "a//b"},
	}
	for _, tc := range cases {
		if got := TransliteratePathSegments(tc.in); got != tc.want {
			t.Errorf("TransliteratePathSegments(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResolveTransliteratedPath(t *testing.T) {
	base := t.TempDir()
	writeTestFile(t, filepath.Join(base, "Привет мир.txt"), "hello")
	writeTestFile(t, filepath.Join(base, "Папка", "файл один.txt"), "nested")
	writeTestFile(t, filepath.Join(base, "plain.txt"), "plain")

	cases := []struct {
		path string
		want string
	}{
		{"", ""},
		{"/", ""},
		{"//", ""},
		{"/Privet mir.txt", "Привет мир.txt"},
		{"Privet mir.txt", "Привет мир.txt"},
		{"Papka/fail odin.txt", "Папка/файл один.txt"},
		{"Papka//fail odin.txt/", "Папка/файл один.txt"},
		{"./plain.txt", "plain.txt"},
		{"plain.txt", "plain.txt"},
		{"missing.txt", "missing.txt"},
		{"Papka/missing.txt", "Папка/missing.txt"},
		{"../outside.txt", ""},
		{"Papka/../plain.txt", ""},
	}
	for _, tc := range cases {
		if got := ResolveTransliteratedPath(base, tc.path); got != tc.want {
			t.Errorf("ResolveTransliteratedPath(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestResolveTransliteratedSegmentReadDirError(t *testing.T) {
	missingBase := filepath.Join(t.TempDir(), "missing")
	if got := ResolveTransliteratedPath(missingBase, "a/b"); got != "a/b" {
		t.Fatalf("ResolveTransliteratedPath on missing base = %q, want a/b", got)
	}

	// A regular file as base directory triggers ReadDir error as well.
	fileBase := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(fileBase, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveTransliteratedSegment(fileBase, "seg"); got != "seg" {
		t.Fatalf("resolveTransliteratedSegment on file base = %q, want seg", got)
	}
}

func TestResolveWithinRoot(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "dir", "file.txt"), "x")
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	rel, realPath, err := ResolveWithinRoot(root, filepath.Join(root, "dir", "file.txt"))
	if err != nil {
		t.Fatalf("ResolveWithinRoot valid error: %v", err)
	}
	if rel != "dir/file.txt" {
		t.Errorf("rel = %q, want dir/file.txt", rel)
	}
	if realPath != filepath.Join(realRoot, "dir", "file.txt") {
		t.Errorf("realPath = %q", realPath)
	}

	rel, realPath, err = ResolveWithinRoot(root, root)
	if err != nil {
		t.Fatalf("ResolveWithinRoot root error: %v", err)
	}
	if rel != "" || realPath != realRoot {
		t.Errorf("root rel/realPath = %q/%q, want empty/%q", rel, realPath, realRoot)
	}

	outside := filepath.Join(t.TempDir(), "outside.txt")
	writeTestFile(t, outside, "secret")
	link := filepath.Join(root, "outside-link.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveWithinRoot(root, link); err == nil {
		t.Fatal("ResolveWithinRoot outside symlink expected error")
	}

	loop := filepath.Join(root, "self-loop")
	if err := os.Symlink(".", loop); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveWithinRoot(root, loop); err == nil {
		t.Fatal("ResolveWithinRoot ancestor symlink expected error")
	}

	if _, _, err := ResolveWithinRoot(filepath.Join(t.TempDir(), "missing-root"), root); err == nil {
		t.Fatal("ResolveWithinRoot missing root expected error")
	}
	if _, _, err := ResolveWithinRoot(root, filepath.Join(root, "missing.txt")); err == nil {
		t.Fatal("ResolveWithinRoot missing path expected error")
	}
	if _, _, err := ResolveWithinRoot(root, "."); err == nil {
		t.Fatal("ResolveWithinRoot relative path against absolute root expected error")
	}
}

func TestSafeJoin(t *testing.T) {
	base := t.TempDir()

	valid := []struct {
		rel  string
		want string
	}{
		{"", base},
		{"plain.txt", filepath.Join(base, "plain.txt")},
		{"dir/file.css", filepath.Join(base, "dir", "file.css")},
		{"dir/./file.css", filepath.Join(base, "dir", "file.css")},
	}
	for _, tc := range valid {
		got, err := SafeJoin(base, tc.rel)
		if err != nil {
			t.Errorf("SafeJoin(%q) unexpected error: %v", tc.rel, err)
			continue
		}
		if got != tc.want {
			t.Errorf("SafeJoin(%q) = %q, want %q", tc.rel, got, tc.want)
		}
	}

	for _, rel := range []string{"..", "../secret.txt", "dir/../../secret.txt", "/etc/passwd"} {
		if _, err := SafeJoin(base, rel); err == nil {
			t.Errorf("SafeJoin(%q) expected error", rel)
		}
	}
}
