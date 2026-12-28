package content

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClassify(t *testing.T) {
	root := t.TempDir()

	cases := []struct {
		name string
		want Kind
	}{
		{"a.jpg", KindImage},
		{"a.jpeg", KindImage},
		{"a.png", KindImage},
		{"a.gif", KindImage},
		{"a.webp", KindImage},
		{"a.bmp", KindImage},
		{"a.JPG", KindImage},
		{"a.mp4", KindVideo},
		{"a.webm", KindVideo},
		{"a.mov", KindVideo},
		{"a.txt", KindText},
		{"a.md", KindText},
		{"a.csv", KindText},
		{"a.json", KindText},
		{"a.xml", KindText},
		{"a.html", KindText},
		{"a.css", KindText},
		{"a.js", KindText},
		{"a.link", KindOther},
		{"a.bin", KindOther},
		{"noext", KindOther},
	}

	for _, tc := range cases {
		path := filepath.Join(root, tc.name)
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := Classify(tc.name, info); got != tc.want {
			t.Errorf("Classify(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}

	dirPath := filepath.Join(root, "dir.jpg")
	if err := os.Mkdir(dirPath, 0o755); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dirPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := Classify("dir.jpg", info); got != KindDir {
		t.Errorf("Classify(dir) = %q, want %q", got, KindDir)
	}
}

func TestIsVideoExt(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"a.mp4", true},
		{"a.MP4", true},
		{"a.webm", true},
		{"a.mov", true},
		{"a.jpg", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsVideoExt(tc.path); got != tc.want {
			t.Errorf("IsVideoExt(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}
