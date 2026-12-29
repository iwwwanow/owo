package domain

import "testing"

func TestClassify(t *testing.T) {
	cases := []struct {
		name string
		dir  bool
		want Kind
	}{
		{"a.jpg", false, KindImage},
		{"a.jpeg", false, KindImage},
		{"a.png", false, KindImage},
		{"a.gif", false, KindImage},
		{"a.webp", false, KindImage},
		{"a.bmp", false, KindImage},
		{"a.JPG", false, KindImage},
		{"a.mp4", false, KindVideo},
		{"a.webm", false, KindVideo},
		{"a.mov", false, KindVideo},
		{"a.txt", false, KindText},
		{"a.md", false, KindText},
		{"a.csv", false, KindText},
		{"a.json", false, KindText},
		{"a.xml", false, KindText},
		{"a.html", false, KindText},
		{"a.css", false, KindText},
		{"a.js", false, KindText},
		{"a.link", false, KindOther},
		{"a.bin", false, KindOther},
		{"noext", false, KindOther},
		{"dir.jpg", true, KindDir},
	}

	for _, tc := range cases {
		if got := Classify(tc.name, tc.dir); got != tc.want {
			t.Errorf("Classify(%q, %v) = %q, want %q", tc.name, tc.dir, got, tc.want)
		}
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

func TestConfigFileNamesAndIsConfigFile(t *testing.T) {
	want := []string{"config.json", "config.yaml", "config.yml"}
	if len(ConfigFileNames) != len(want) {
		t.Fatalf("ConfigFileNames = %v, want %v", ConfigFileNames, want)
	}
	for i, name := range want {
		if ConfigFileNames[i] != name {
			t.Errorf("ConfigFileNames[%d] = %q, want %q", i, ConfigFileNames[i], name)
		}
		if !IsConfigFile(name) {
			t.Errorf("IsConfigFile(%q) = false, want true", name)
		}
	}
	if IsConfigFile("config.toml") {
		t.Error(`IsConfigFile("config.toml") = true, want false`)
	}
}

func TestIsServiceTmpPath(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{".owo.tmp", true},
		{".owo.tmp/x", true},
		{".owo.tmp/x/y", true},
		{".owo.tmpx", false},
		{"x/.owo.tmp", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsServiceTmpPath(tc.path); got != tc.want {
			t.Errorf("IsServiceTmpPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestSensitiveUploadNames(t *testing.T) {
	for _, name := range []string{".env", ".env.local", ".env.production"} {
		if !IsSensitiveUploadName(name) {
			t.Errorf("IsSensitiveUploadName(%q) = false", name)
		}
	}
	for _, name := range []string{"", ".envx", "env", "index.lua", ".meta"} {
		if IsSensitiveUploadName(name) {
			t.Errorf("IsSensitiveUploadName(%q) = true", name)
		}
	}
	for _, rel := range []string{".env", "foo/.env", "foo/.env.local/bar", "a/.env.b"} {
		if !IsSensitiveUploadPath(rel) {
			t.Errorf("IsSensitiveUploadPath(%q) = false", rel)
		}
	}
	for _, rel := range []string{"", "foo/bar", "config.yaml"} {
		if IsSensitiveUploadPath(rel) {
			t.Errorf("IsSensitiveUploadPath(%q) = true", rel)
		}
	}
}
